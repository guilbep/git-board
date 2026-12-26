package app

import (
	"os"
	"path/filepath"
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
	add := func(ago time.Duration, m SeenMark) {
		if err := addSeen(ctx, p, []SeenMark{m}, now.Add(-ago), 0); err != nil {
			t.Error(err)
		}
	}
	ahead := now.Add(-issues.Window + time.Hour).Unix() // an event of a clock two days ahead, still in the inbox
	add(issues.Window+48*time.Hour, SeenMark{Issue: "old", Events: []string{"e"}, Until: now.Add(-issues.Window - 49*time.Hour).Unix()})
	add(issues.Window+47*time.Hour, SeenMark{Issue: "ahead", Events: []string{"e"}, Until: ahead})
	add(issues.Window+47*time.Hour, SeenMark{Address: "Forge.example/a/b#1", Until: ahead})
	add(issues.Window, SeenMark{Issue: "last day", Events: []string{"e"}, Until: now.Add(-issues.Window).Unix()})
	var both sync.WaitGroup
	for w := range 2 {
		both.Go(func() {
			for i := range 25 {
				add(0, SeenMark{Issue: "new", Events: []string{strconv.Itoa(w*25 + i)}})
			}
		})
	}
	both.Wait()
	m := readSeen(p, now)
	if len(m.Events["new"]) != 50 || len(m.Events["ahead"]) != 1 || len(m.Events["last day"]) != 1 || m.Until["forge.example/a/b#1"] != ahead || len(m.Events["old"]) != 0 {
		t.Errorf("what was read: %v", m)
	}
	data, err := os.ReadFile(p)
	if err != nil || strings.Contains(string(data), `"old"`) || strings.Count(string(data), "\n") != 53 {
		t.Errorf("%v, the file keeps what no longer counts:\n%s", err, data)
	}
}
