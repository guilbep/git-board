package cycle

import "testing"

func TestAgent(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"coder": "coder", "reviewer (model-1.5)": "reviewer (model-1.5)", " qa (org/m:free)\n": "qa (org/m:free)",
		"": "", "Coder": "", "two words": "", "coder (a b)": "", "coder,reviewer": "", "coder ()": "",
	} {
		got := ""
		if a := ParseAgent(in); a != nil {
			got = a.String()
		}
		if got != want {
			t.Errorf("ParseAgent(%q) = %q, want %q", in, got, want)
		}
	}
	if a, err := NewAgent("", ""); a != nil || err != nil {
		t.Errorf("none: %v, %v", a, err)
	}
	for _, x := range [][2]string{{"", "m"}, {"a b", ""}, {"-x", ""}, {"qa", "a b"}} {
		if _, err := NewAgent(x[0], x[1]); err == nil {
			t.Errorf("NewAgent(%q, %q) is taken", x[0], x[1])
		}
	}
	got := Commits("\x1eaaa\x1fadd a\x1fcoder (m1)\n\n2\t1\ta.txt\n")
	if len(got) != 1 || got[0].Subject != "add a" || got[0].Agent == nil || *got[0].Agent != (Agent{"coder", "m1"}) || got[0].Added != 2 {
		t.Errorf("Commits = %+v", got)
	}
}

func TestAgentSignoffConfig(t *testing.T) {
	t.Parallel()
	if err := check(Config{AgentSignoff: []string{"low", "normal"}}); err != nil {
		t.Error(err)
	}
	if err := check(Config{AgentSignoff: []string{"all"}}); err == nil {
		t.Error("a class no project has is taken")
	}
}
