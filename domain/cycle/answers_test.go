package cycle

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/people"
)

// Whatever the order in which the entries came, and whatever the clocks say,
// each machine reads the same state, and an open answer that nobody saw wins.
func TestInOrder(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	at := func(id string, minutes int, meta ...string) issues.Event {
		e := issues.Event{Kind: "comment", ID: id, Author: people.Who{Login: "alice"}, At: start.Add(time.Duration(minutes) * time.Minute), Meta: map[string]string{}}
		for i := 0; i < len(meta); i += 2 {
			e.Meta[meta[i]] = meta[i+1]
		}
		return e
	}
	answer := func(id string, minutes int, state, after string) issues.Event {
		e := at(id, minutes, "security:of", "f", "security:state", state)
		if after != "" {
			e.Meta[After] = after
		}
		return e
	}
	still := func(id string, minutes int, after string) issues.Event {
		return at(id, minutes, "security:of", "f", "security:still", Reported, "security:tool", "gosec", After, after)
	}
	agent := func(e issues.Event) issues.Event { e.Meta[AgentRole] = "code"; return e }
	finding := at("f", 0, "security:severity", "high")
	for _, c := range []struct {
		name    string
		entries []issues.Event
		state   string
		still   bool
		last    string
	}{
		{"one answer", []issues.Event{answer("a", 1, "fixed", NoAnswer)}, "fixed", false, "a"},
		{"the second writer's clock is an hour late", []issues.Event{answer("a", 60, "fixed", NoAnswer), answer("b", 1, "open", "a"), answer("c", 2, "accepted", "b")}, "accepted", false, "c"},
		{"open wins over what did not see it", []issues.Event{answer("a", 1, "open", NoAnswer), answer("b", 5, "fixed", NoAnswer)}, "open", false, "a b"},
		{"and over a chain that did not", []issues.Event{answer("a", 1, "open", NoAnswer), answer("b", 2, "open", NoAnswer), answer("c", 9, "fixed", "b")}, "open", false, "a c"},
		{"until someone who saw all answers", []issues.Event{answer("a", 1, "open", NoAnswer), answer("b", 2, "open", NoAnswer), answer("c", 3, "fixed", "a b")}, "fixed", false, "c"},
		{"an answer that is not here yet", []issues.Event{answer("b", 3, "fixed", "gone")}, "fixed", false, "b"},
		{"a scan beside an agent's fix", []issues.Event{agent(answer("a", 1, "fixed", NoAnswer)), still("s", 0, NoAnswer)}, "fixed", true, "a s"},
		{"a person ends what the scan said", []issues.Event{agent(answer("a", 1, "fixed", NoAnswer)), still("s", 2, "a"), answer("b", 0, "fixed", "s")}, "fixed", false, "b"},
		{"an older git-board: by their time", []issues.Event{answer("a", 1, "fixed", ""), answer("b", 2, "open", ""), answer("c", 3, "accepted", "")}, "accepted", false, "c"},
		{"a circle is read all the same", []issues.Event{answer("a", 1, "fixed", "b"), answer("b", 2, "fixed", "a")}, "fixed", false, NoAnswer},
	} {
		all := append([]issues.Event{finding, at("l", 3, "security:look", "1")}, c.entries...)
		var first []string
		for range 30 {
			rand.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })
			w, order := &SecurityWork{}, []string{}
			for _, e := range InOrder(all) {
				w.security(e, "alice", true, AgentOf(e.Meta) == nil, true)
				order = append(order, e.ID)
			}
			if first == nil {
				first = order
			}
			if f := w.Findings[0]; f.State != c.state || (f.Still != "") != c.still || !slices.Equal(order, first) {
				t.Fatalf("%s: %s (still %q) in the order %v, want %s; first %v", c.name, f.State, f.Still, order, c.state, first)
			}
			if got := LastAnswers(all, "f"); got != c.last {
				t.Fatalf("%s: the last answers are %q, want %q", c.name, got, c.last)
			}
		}
	}
}
