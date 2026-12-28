package cli

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// The backup of the Forgejo that the Helm chart starts (docs/guide/deploy.md):
// its volume and its Secret, in one archive. It is stopped meanwhile, so that
// its database and its repositories are of one moment. It all goes through the
// person's own kubectl.

// forgejoAt is the chart's Forgejo in a cluster.
type forgejoAt struct {
	context, namespace, release string
	say                         func(format string, args ...any)

	name   string         // the Deployment's
	secret string         // the name of its Secret
	claim  string         // and of its volume
	pod    map[string]any // what the pod beside it takes over from it
	image  string
	apart  bool // its database is not in the volume
}

// kubectl runs it; in and out may be nil.
func (f *forgejoAt) kubectl(ctx context.Context, in io.Reader, out io.Writer, args ...string) (string, error) {
	at := []string{"--namespace", f.namespace}
	if f.context != "" {
		at = append(at, "--context", f.context)
	}
	cmd := exec.CommandContext(ctx, "kubectl", append(at, args...)...)
	var said, wrong bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, &said, &wrong
	if out != nil {
		cmd.Stdout = out
	}
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	if errors.Is(err, exec.ErrNotFound) {
		return "", errors.New("no kubectl here: it is what reaches the cluster")
	}
	if err != nil {
		err = fmt.Errorf("kubectl %s: %w: %s", args[0], err, strings.TrimSpace(wrong.String()))
	}
	return strings.TrimSpace(said.String()), err
}

func (f *forgejoAt) selector() string {
	return "app.kubernetes.io/name=forgejo,app.kubernetes.io/instance=" + f.release
}

// find reads the Deployment: the names that the chart's values gave.
func (f *forgejoAt) find(ctx context.Context) error {
	out, err := f.kubectl(ctx, nil, nil, "get", "deployment", "--selector", f.selector(), "--output", "json")
	if err != nil {
		return err
	}
	var all struct {
		Items []struct {
			Metadata struct{ Name string }
			Spec     struct {
				Template struct{ Spec json.RawMessage }
			}
		}
	}
	if err := json.Unmarshal([]byte(out), &all); err != nil {
		return err
	}
	if len(all.Items) != 1 {
		return fmt.Errorf("no Forgejo of the release %s in the namespace %s: say --release and --namespace", f.release, f.namespace)
	}
	f.name = all.Items[0].Metadata.Name
	raw := all.Items[0].Spec.Template.Spec
	var spec struct {
		Containers []struct {
			Image string
			Env   []struct {
				Name      string
				ValueFrom struct{ SecretKeyRef struct{ Name string } }
			}
		}
		Volumes []struct {
			Name                  string
			PersistentVolumeClaim struct{ ClaimName string }
		}
	}
	whole := map[string]any{}
	if err := errors.Join(json.Unmarshal(raw, &spec), json.Unmarshal(raw, &whole)); err != nil {
		return err
	}
	for _, c := range spec.Containers {
		f.image = c.Image
		for _, e := range c.Env {
			switch {
			case e.Name == "FORGEJO__security__SECRET_KEY":
				f.secret = e.ValueFrom.SecretKeyRef.Name
			case strings.HasPrefix(e.Name, "FORGEJO__database__"):
				f.apart = true
			}
		}
	}
	for _, v := range spec.Volumes {
		if v.Name == "data" {
			f.claim = v.PersistentVolumeClaim.ClaimName
		}
	}
	if f.image == "" || f.secret == "" || f.claim == "" {
		return fmt.Errorf("the deployment %s is not one of the chart's", f.name)
	}
	f.pod = map[string]any{}
	for _, k := range []string{"securityContext", "imagePullSecrets", "nodeSelector", "tolerations", "affinity"} {
		if v, ok := whole[k]; ok {
			f.pod[k] = v
		}
	}
	return nil
}

// stopped runs do while the Forgejo is stopped, with the name of a pod that
// has its volume at /backup/data and its Secret at /backup/secret. The Forgejo
// starts again whatever happens.
func (f *forgejoAt) stopped(ctx context.Context, do func(pod string) error) (err error) {
	helper := f.name + "-backup"
	if out, err := f.kubectl(ctx, nil, nil, "get", "pod", helper, "--ignore-not-found", "--output", "name"); err != nil {
		return err
	} else if out != "" {
		return fmt.Errorf("another backup or restore runs, or one was cut off. If none runs: kubectl --namespace %s delete pod %s, and kubectl --namespace %s scale deployment %s --replicas 1", f.namespace, helper, f.namespace, f.name)
	}
	end, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Minute)
	defer cancel()
	f.say("Stopping %s\n", f.name)
	defer func() {
		_, gone := f.kubectl(end, nil, nil, "delete", "pod", helper, "--ignore-not-found", "--grace-period", "1")
		_, up := f.kubectl(end, nil, nil, "scale", "deployment", f.name, "--replicas", "1")
		if up == nil {
			f.say("Starting %s again\n", f.name)
			_, up = f.kubectl(end, nil, nil, "rollout", "status", "deployment", f.name, "--timeout", "8m")
		}
		err = errors.Join(err, gone, up)
	}()
	if _, err := f.kubectl(ctx, nil, nil, "scale", "deployment", f.name, "--replicas", "0"); err != nil {
		return err
	}
	for { // the volume is one pod's at a time, and its database too
		out, err := f.kubectl(ctx, nil, nil, "get", "pod", "--selector", f.selector(), "--output", "name")
		if err != nil {
			return err
		}
		if out == "" {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	var keys []map[string]any
	for _, k := range secretKeys {
		keys = append(keys, map[string]any{"name": "secret", "mountPath": "/backup/secret/" + k, "subPath": k, "readOnly": true})
	}
	spec := map[string]any{
		"restartPolicy": "Never", "automountServiceAccountToken": false, "enableServiceLinks": false,
		"containers": []any{map[string]any{
			"name": "backup", "image": f.image, "command": []string{"sleep", "86400"},
			"securityContext": map[string]any{"allowPrivilegeEscalation": false, "readOnlyRootFilesystem": true, "capabilities": map[string]any{"drop": []string{"ALL"}}},
			"volumeMounts":    append(keys, map[string]any{"name": "data", "mountPath": "/backup/data"}),
		}},
		"volumes": []any{
			map[string]any{"name": "data", "persistentVolumeClaim": map[string]any{"claimName": f.claim}},
			map[string]any{"name": "secret", "secret": map[string]any{"secretName": f.secret}},
		},
	}
	for k, v := range f.pod {
		spec[k] = v
	}
	pod, err := json.Marshal(map[string]any{"apiVersion": "v1", "kind": "Pod", "metadata": map[string]any{"name": helper}, "spec": spec})
	if err != nil {
		return err
	}
	if _, err := f.kubectl(ctx, bytes.NewReader(pod), nil, "create", "--filename", "-"); err != nil {
		return err
	}
	if _, err := f.kubectl(ctx, nil, nil, "wait", "pod", helper, "--for", "condition=Ready", "--timeout", "5m"); err != nil {
		return err
	}
	return do(helper)
}

// the keys of the Secret, that open the Forgejo and what it encrypted
var secretKeys = []string{"username", "password", "secret-key"}

// a restore leaves what was there beside it, and a backup does not take that
const saveScript = `cd /backup && tar -czf - --exclude='data/.before-*' --exclude='data/lost+found' data secret`

const restoreScript = `set -eu
cd /backup/data
now=$(date -u +%Y%m%d-%H%M%S)
new=.before-$now-new
old=.before-$now
mkdir "$new"
tar -xzf - -C "$new" data
mkdir "$old"
move() { # what is in $1, to $2
  for f in "$1"/* "$1"/.[!.]*; do
    case "${f##*/}" in "*" | ".[!.]*" | lost+found | .before-*) continue ;; esac
    mv "$f" "$2/"
  done
}
move . "$old"
move "$new/data" .
rmdir "$new/data" "$new"
echo "$old"
`

// readBackup reads a whole archive: it is a good one to its end, and has the
// keys.
func readBackup(file string) (map[string]string, error) {
	in, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	broken := func(err error) error {
		return fmt.Errorf("%s is not a whole backup: %w", file, err)
	}
	zip, err := gzip.NewReader(in)
	if err != nil {
		return nil, broken(err)
	}
	keys, data := map[string]string{}, false
	for r := tar.NewReader(zip); ; {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, broken(err)
		}
		name := strings.TrimPrefix(h.Name, "./")
		data = data || strings.HasPrefix(name, "data/")
		if key, ok := strings.CutPrefix(name, "secret/"); ok && h.Typeflag == tar.TypeReg {
			v, err := io.ReadAll(io.LimitReader(r, 1<<20))
			if err != nil {
				return nil, broken(err)
			}
			keys[key] = string(v)
		}
	}
	if _, err := io.Copy(io.Discard, zip); err != nil {
		return nil, broken(err)
	}
	for _, k := range secretKeys {
		if keys[k] == "" {
			return nil, broken(fmt.Errorf("the key %s of the Secret is not in it", k))
		}
	}
	if !data {
		return nil, broken(errors.New("the Forgejo's files are not in it"))
	}
	return keys, nil
}

func (f *forgejoAt) flags(cmd *cobra.Command) {
	cmd.Flags().StringVarP(&f.namespace, "namespace", "n", "default", "the namespace of the chart's release")
	cmd.Flags().StringVar(&f.release, "release", "board", "the name of the chart's release")
	cmd.Flags().StringVar(&f.context, "context", "", "the cluster, as kubectl names it; default: the one that kubectl uses now")
	f.say = func(format string, args ...any) { fmt.Fprintf(cmd.ErrOrStderr(), format, args...) }
}

const databaseApart = "This Forgejo has a database of its own (FORGEJO__database__ in forgejo.extraEnv), which is not in this backup: keep a copy of it from the same moment.\n"

func newLibraryBackup() *cobra.Command {
	f := &forgejoAt{}
	cmd := &cobra.Command{
		Use:   "backup <file.tar.gz>",
		Short: "Copy the chart's Forgejo to a file: repositories, boards, accounts and keys",
		Long: `Writes the Forgejo that the Helm chart started (forgejo.enabled) to one file: its
volume and its Secret. It uses your kubectl. The Forgejo is stopped while it is
copied, so that its database and its repositories are of one moment. The board says
meanwhile that the forge does not answer.

Whoever has the file has all of it, passwords too: keep it as you keep those. The
board's own volume is not in it: the board is in the repositories.

"git board library restore" puts it back.`,
		Example: `  git board library backup --namespace lab lab-2026-12-28.tar.gz`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) (err error) {
			ctx := cmd.Context()
			out, err := os.OpenFile(args[0], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
			if err != nil {
				return usageError{err} // one that is there stays
			}
			defer func() {
				if err != nil {
					_ = os.Remove(args[0]) // half a backup looks like one
				}
			}()
			if err := f.find(ctx); err != nil {
				return errors.Join(err, out.Close())
			}
			err = f.stopped(ctx, func(pod string) error {
				f.say("Copying\n")
				_, err := f.kubectl(ctx, nil, out, "exec", pod, "--", "sh", "-c", saveScript)
				return err
			})
			if err = errors.Join(err, out.Close()); err != nil {
				return err
			}
			if _, err := readBackup(args[0]); err != nil { // the whole of it came
				return err
			}
			if f.apart {
				f.say(databaseApart)
			}
			st, err := os.Stat(args[0])
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s has the Forgejo of %s, %.1f MB\n", args[0], f.release, float64(st.Size())/1e6)
			return nil
		},
	}
	f.flags(cmd)
	return cmd
}

func newLibraryRestore() *cobra.Command {
	f := &forgejoAt{}
	var yes bool
	cmd := &cobra.Command{
		Use:   "restore <file.tar.gz>",
		Short: "Put a backup back in the chart's Forgejo",
		Long: `Puts what "git board library backup" wrote in the Forgejo of a chart that is
installed: the same one, or a new one in another cluster. It has then the accounts,
the repositories and the keys of the backup, and no other.

What was in the volume before is not deleted. It moves to a folder there, that the
command names. The volume needs the room for both.

After a restore, a board that knows newer changes sends them to the Forgejo again.`,
		Example: `  git board library restore --namespace lab lab-2026-12-28.tar.gz`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			keys, err := readBackup(args[0])
			if err != nil {
				return usageError{err}
			}
			if err := f.find(ctx); err != nil {
				return err
			}
			if err := confirm(cmd, yes, fmt.Sprintf("Replace all that %s in the namespace %s has with this backup?", f.name, f.namespace)); err != nil {
				return err
			}
			in, err := os.Open(args[0])
			if err != nil {
				return err
			}
			defer in.Close()
			var before string
			err = f.stopped(ctx, func(pod string) error {
				f.say("Copying\n")
				if before, err = f.kubectl(ctx, in, nil, "exec", "--stdin", pod, "--", "sh", "-c", restoreScript); err != nil {
					return err
				}
				data := map[string]string{}
				for _, k := range secretKeys {
					data[k] = base64.StdEncoding.EncodeToString([]byte(keys[k]))
				}
				patch, _ := json.Marshal(map[string]any{"data": data})
				// by its input: an argument shows in the list of processes
				_, err := f.kubectl(ctx, bytes.NewReader(patch), nil, "patch", "secret", f.secret, "--patch-file", "/dev/stdin")
				return err
			})
			if err != nil {
				return err
			}
			// the board made its token and its login in the Forgejo from before
			if _, err := f.kubectl(ctx, nil, nil, "rollout", "restart", "deployment", strings.TrimSuffix(f.name, "-forgejo")); err != nil {
				return err
			}
			if f.apart {
				f.say(databaseApart)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s has what %s has. What it had before is in its volume, in %s\n", f.name, args[0], before)
			return nil
		},
	}
	f.flags(cmd)
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask")
	return cmd
}
