package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// a kubectl whose cluster is a folder: it runs what the pod would, and writes
// down what it was asked
const fakeKubectl = `#!/bin/sh
shift 2
echo "$*" | head -1 >> "$CLUSTER/asked"
case "$1 $2" in
"get deployment") cat "$CLUSTER/deployment.json" ;;
"get pod") ;;
"create --filename") cat > "$CLUSTER/pod.json" ;;
"patch secret") cat > "$CLUSTER/secret.json" ;;
"exec "*)
  for s; do :; done
  echo "$s" | sed "s#cd /backup#cd $CLUSTER/backup#" > "$CLUSTER/script"
  sh "$CLUSTER/script" ;;
esac
`

const deploymentJSON = `{"items":[{"metadata":{"name":"board-git-board-forgejo"},"spec":{"template":{"spec":{
"nodeSelector":{"disk":"fast"},
"containers":[{"image":"forgejo:15","env":[{"name":"FORGEJO__security__SECRET_KEY","valueFrom":{"secretKeyRef":{"name":"theirs"}}}]}],
"volumes":[{"name":"tmp"},{"name":"data","persistentVolumeClaim":{"claimName":"disk"}}]}}}}]}`

func TestLibraryBackup(t *testing.T) { // serial: a kubectl of its own in PATH
	at := t.TempDir()
	put := func(name, text string) {
		t.Helper()
		p := filepath.Join(at, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	has := func(name string) string { b, _ := os.ReadFile(filepath.Join(at, name)); return string(b) }
	put("bin/kubectl", fakeKubectl)
	put("deployment.json", deploymentJSON)
	put("backup/data/git/repositories/lab-a/maps.git/HEAD", "maps")
	put("backup/data/.ssh/keys", "keys")
	for _, k := range secretKeys {
		put("backup/secret/"+k, "the "+k)
	}
	t.Setenv("PATH", filepath.Join(at, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("CLUSTER", at)
	file := filepath.Join(at, "lab.tar.gz")

	must := func(args ...string) string {
		t.Helper()
		out, said, code := run(t, args...)
		if code != 0 {
			t.Fatalf("%v: %d: %s", args, code, said)
		}
		return out
	}
	must("library", "backup", file)
	if st, err := os.Stat(file); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("%v, %v", st, err)
	}
	if pod := has("pod.json"); !strings.Contains(pod, `"claimName":"disk"`) || !strings.Contains(pod, `"secretName":"theirs"`) || !strings.Contains(pod, `"disk":"fast"`) {
		t.Errorf("the pod: %s", pod)
	}
	asked := has("asked")
	down, up := strings.Index(asked, "--replicas 0"), strings.LastIndex(asked, "--replicas 1")
	if copying := strings.Index(asked, "exec"); down < 0 || copying < down || up < copying {
		t.Errorf("not stopped while it is copied:\n%s", asked)
	}
	if _, _, code := run(t, "library", "backup", file); code == 0 {
		t.Error("a backup is written over another")
	}

	// what changed since goes beside, and what was comes back
	put("backup/data/git/repositories/lab-a/maps.git/HEAD", "changed")
	put("backup/data/new", "new")
	out := must("library", "restore", "--yes", file)
	if got := has("backup/data/git/repositories/lab-a/maps.git/HEAD"); got != "maps" {
		t.Errorf("after the restore: %q", got)
	}
	if has("backup/data/.ssh/keys") != "keys" || has("backup/data/new") != "" {
		t.Error("the restore is not what was saved")
	}
	old := strings.TrimSpace(out[strings.LastIndex(out, " in ")+4:])
	if !strings.HasPrefix(old, ".before-") || has("backup/data/"+old+"/new") != "new" {
		t.Errorf("what was there is not in %q", old)
	}
	if s := has("secret.json"); !strings.Contains(s, `"secret-key":"dGhlIHNlY3JldC1rZXk="`) {
		t.Errorf("the Secret: %s", s)
	}
	if strings.Contains(has("asked"), "dGhl") {
		t.Error("a key is an argument of a command")
	}
	if !strings.Contains(has("asked"), "rollout restart deployment board-git-board\n") {
		t.Error("the board does not make its login again")
	}

	// half a file is none, and nothing is stopped for it
	whole := has("lab.tar.gz")
	put("half.tar.gz", whole[:len(whole)/2])
	put("asked", "")
	if _, _, code := run(t, "library", "restore", "--yes", filepath.Join(at, "half.tar.gz")); code == 0 || has("asked") != "" {
		t.Errorf("half a backup: %d, asked %q", code, has("asked"))
	}
}
