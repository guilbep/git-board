package app

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guilbep/git-board/domain/issues"
)

// What was read does not come back: two writers that trim at each act lose
// no mark, and one is dropped only when the inbox shows none of its events.
func TestSeen(t *testing.T) {
	t.Parallel()
	ctx, p, now := t.Context(), filepath.Join(t.TempDir(), "git-board", "seen.jsonl"), time.Now()
	size := int64(seenSize)
	add := func(ago time.Duration, m SeenMark) {
		m.By = "ana"
		if err := addSeen(ctx, p, []SeenMark{m}, now.Add(-ago), size); err != nil {
			t.Error(err)
		}
	}
	// a line cut short, in a file that others can read
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(`{"by":"ana","iss`), 0o644); err != nil {
		t.Fatal(err)
	}
	ahead := now.Add(-issues.Window + time.Hour).Unix() // an event of a clock two days ahead, still in the inbox
	add(issues.Window+47*time.Hour, SeenMark{Issue: "ahead", Events: []string{"e"}, Until: ahead})
	if st, err := os.Stat(p); err != nil || runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("%v, the file is %v", err, st.Mode())
	}
	if len(readSeen(p, now).Of("ana").Events["ahead"]) != 1 {
		t.Error("a line cut short took the next one with it")
	}
	size = 0
	add(issues.Window, SeenMark{Issue: "last day", Events: []string{"e"}, Until: now.Add(-issues.Window).Unix()})
	old := strings.Repeat("e", 1<<14)
	add(issues.Window+48*time.Hour, SeenMark{Issue: "old", Events: []string{old}, Until: now.Add(-issues.Window - 49*time.Hour).Unix()})
	var both sync.WaitGroup
	for w := range 2 {
		both.Go(func() {
			for i := range 25 {
				add(0, SeenMark{Issue: "new", Events: []string{strconv.Itoa(w*25 + i)}})
			}
		})
	}
	both.Wait()
	m := readSeen(p, now).Of("ana")
	if len(m.Events["new"]) != 50 || len(m.Events["ahead"]) != 1 || len(m.Events["last day"]) != 1 {
		t.Errorf("what was read: %v", m)
	}
	if of := readSeen(p, now).Of("bot"); len(of.Events) > 0 {
		t.Errorf("another person has read: %v", of)
	}
	data, err := os.ReadFile(p)
	if err != nil || strings.Contains(string(data), old) || bytes.Count(data, []byte{'\n'}) != 52 {
		t.Errorf("%v, the file keeps what no longer counts:\n%.4000s", err, data)
	}
	was, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	add(0, SeenMark{Issue: "new", Events: []string{"last"}})
	if is, err := os.Stat(p); err != nil || !os.SameFile(was, is) {
		t.Errorf("%v: a file of marks that count is written again", err)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(p), "*.tmp")); len(left) > 0 {
		t.Errorf("left: %v", left)
	}

	// a pipe in the file's place would hold each inbox for good
	if runtime.GOOS == "windows" {
		return
	}
	pipe := filepath.Join(filepath.Dir(p), "pipe")
	if out, err := exec.Command("mkfifo", pipe).CombinedOutput(); err != nil {
		t.Fatalf("mkfifo: %v, %s", err, out)
	}
	if got := readSeen(pipe, now); len(got) > 0 {
		t.Errorf("read from a pipe: %v", got)
	}
	if err := addSeen(ctx, pipe, []SeenMark{{By: "ana", Issue: "x"}}, now, 0); err == nil {
		t.Error("written in a pipe")
	}
}
