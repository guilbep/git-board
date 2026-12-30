package issues

import (
	"fmt"
	"reflect"
	"testing"
)

// Each way to write a name finds the other side; a name that two issues have
// links neither, and a field that holds no issues is no link.
func TestLinked(t *testing.T) {
	t.Parallel()
	const gh, gl = "https://github.com/o/r/issues/", "https://gitlab.lab.ch/a/b/-/issues/"
	board := []Issue{
		on("a1b2c3d", "GB-1", "The parent", gh+"10"),
		on("b1", "GB-2", "By the forge's number", gh+"11"),
		on("c1", "GB-3", "By the project's number", gh+"12"),
		on("d1", "GB-4", "By the id", gh+"13"),
		on("e1", "GB-5", "By the address", gh+"14"),
		on("f1", "GB-6", "Not an issue field", gh+"15"),
		on("91", "GB-7", "Names two issues", gh+"16"),
		on("92", "GB-8", "The other 10", gl+"40"),
		on("93", "GB-9", "One more 40", gh+"40"),
	}
	labels := []string{"parent:#99", "parent:#10", "parent:gb-1", "blocked-by:a1b2c3d", "parent:github.com/o/r#10", "size:#10", "parent:#40", "", ""}
	for i, l := range labels {
		if l != "" {
			board[i].Labels = []string{l}
		}
		board[i].Status = "open"
	}
	sites := []Site{site("github.com", "o/r", isOrigin), site("gitlab.lab.ch", "a/b")}
	s := &Schema{Fields: map[string]Field{"size": {Options: []string{"s"}, Type: TypeSelect}}}
	fields := s.issueFields(board)
	if want := map[string]bool{"parent": true, "blocked-by": true}; !reflect.DeepEqual(fields, want) {
		t.Fatalf("issue fields = %v", fields)
	}
	say := func(by map[string][]Linked) string {
		out := map[string][]string{}
		for f, ls := range by {
			for _, l := range ls {
				out[f] = append(out[f], l.Value+" "+l.Number)
			}
		}
		return fmt.Sprint(out)
	}
	for _, c := range []struct {
		at      int
		out, in string
	}{
		{0, "map[parent:[#99 ]]", "map[blocked-by:[a1b2c3d GB-4] parent:[#10 GB-2 gb-1 GB-3 github.com/o/r#10 GB-5]]"},
		{1, "map[parent:[#10 GB-1]]", "map[]"},
		{6, "map[parent:[#40 ]]", "map[]"},
		{7, "map[]", "map[]"},
	} {
		got := linkedIn(board, board[c.at], fields, sites)
		if say(got.Out) != c.out || say(got.In) != c.in {
			t.Errorf("%s: out %s, in %s; want %s, %s", board[c.at].Number, say(got.Out), say(got.In), c.out, c.in)
		}
	}
}
