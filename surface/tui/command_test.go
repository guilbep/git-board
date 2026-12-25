package tui

import (
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestSplit(t *testing.T) {
	t.Parallel()
	for in, want := range map[string][]string{
		"": nil, "  ": nil, "cycle .": {"cycle", "."}, ` set . "title=a b" `: {"set", ".", "title=a b"},
		`comment . -b 'it''s "fine"'`: {"comment", ".", "-b", `its "fine"`}, `a\ b ""`: {"a b", ""}, `x '\n'`: {"x", `\n`},
	} {
		if got, err := split(in); err != nil || !slices.Equal(got, want) {
			t.Errorf("split(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
	for _, in := range []string{`a "b`, `a 'b`, `a\`} {
		if got, err := split(in); err == nil {
			t.Errorf("split(%q) = %q, want an error", in, got)
		}
	}
}

type noCommand struct{}

func (noCommand) Run() error          { return nil }
func (noCommand) SetStdin(io.Reader)  {}
func (noCommand) SetStdout(io.Writer) {}
func (noCommand) SetStderr(io.Writer) {}

// ":" runs a command on the selected issue, and the board shows what it
// changed; an issue it closed leaves the list, and its open page.
func TestCommandPrompt(t *testing.T) {
	t.Parallel()
	m, b := model(t, map[string][]string{"alpha": nil, "beta": nil})
	var ran [][]string
	m.exec = func(args []string) tea.ExecCommand { ran = append(ran, args); return noCommand{} }
	m = send(m, enter) // the issue open
	id := string(m.selected.ID)
	m = send(m, key(':'))
	m = typed(m, `close . "`)
	m = send(m, enter)
	if m.mode != modeCommand || m.status == "" || len(ran) != 0 {
		t.Fatalf("an open quote: mode %v, status %q, ran %v", m.mode, m.status, ran)
	}
	m = send(m, tea.KeyMsg{Type: tea.KeyBackspace})
	m = send(m, enter)
	if len(ran) != 1 || !slices.Equal(ran[0], []string{"close", id}) || m.mode != modeDetail {
		t.Fatalf("ran %v, mode %v", ran, m.mode)
	}
	if err := b.Issues.SetStatus(t.Context(), id, "closed"); err != nil {
		t.Fatal(err)
	}
	m = send(m, commandDoneMsg{line: "close ."})
	if got := titles(m.list.Items()); len(got) != 1 || got[0] == m.selected.Title || m.mode != modeList {
		t.Errorf("after the close: %v, mode %v", got, m.mode)
	}
	m = send(m, key('m'))
	if len(ran) != 2 || ran[1][0] != "comment" || ran[1][1] == id {
		t.Errorf("m on the other issue ran %v", ran)
	}
	m = send(m, key('y'))
	if m.command.Value() != "cycle . " {
		t.Errorf("y opens %q", m.command.Value())
	}
}

// Each key the table names does something: the list or an open issue
// answers it.
func TestKeysAnswer(t *testing.T) {
	t.Parallel()
	m, _ := model(t, map[string][]string{"alpha": nil})
	m.exec = func([]string) tea.ExecCommand { return noCommand{} }
	open := send(m, enter)
	for k := range Keys {
		msg := enter
		if k != "enter" {
			msg = key([]rune(k)[0])
		}
		answers := func(m Model) bool {
			next, cmd := m.Update(msg)
			n := next.(Model)
			return cmd != nil || n.mode != m.mode || n.status != m.status
		}
		if !answers(m) && !answers(open) {
			t.Errorf("%q does nothing", k)
		}
	}
}

// ": sync" runs the command as it is typed, with no --yes, in the terminal:
// the question it asks reaches the person, and its answer comes from them.
// The enter that brings the board back is the next line, not the answer.
func TestCommandAsksInTheTerminal(t *testing.T) {
	t.Parallel()
	m, _ := model(t, map[string][]string{"alpha": nil})
	var ran []string
	m.exec = func(args []string) tea.ExecCommand { ran = args; return noCommand{} }
	m = send(typed(send(m, key(':')), "sync"), enter)
	if !slices.Equal(ran, []string{"sync"}) {
		t.Fatalf("ran %q", ran)
	}
	// publishing a security finding too: the text and its question are the
	// command's, in the terminal
	is, _ := m.current()
	m = send(typed(send(m, key('y')), "publish-findings"), enter)
	if !slices.Equal(ran, []string{"cycle", string(is.ID), "publish-findings"}) {
		t.Fatalf("ran %q", ran)
	}
	// and a scan's file goes to the command as typed
	m = send(typed(send(m, key('y')), `import-findings "my scan.sarif" --all`), enter)
	if !slices.Equal(ran, []string{"cycle", string(is.ID), "import-findings", "my scan.sarif", "--all"}) {
		t.Fatalf("ran %q", ran)
	}

	in, person, err := os.Pipe() // a file, as the terminal is: the command reads it itself
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	if _, err := person.WriteString("y\n\n"); err != nil {
		t.Fatal(err)
	}
	person.Close()
	var out, asked strings.Builder
	p := &paused{exec.Command("sh", "-c", `printf 'Send? ' >&2; read answer; echo "answered $answer"`)}
	p.SetStdin(in)
	p.SetStdout(&out)
	p.SetStderr(&asked)
	if err := p.Run(); err != nil {
		t.Fatal(err)
	}
	if asked.String() != "Send? " || !strings.HasPrefix(out.String(), "answered y\n") {
		t.Errorf("asked %q, said %q", asked.String(), out.String())
	}
	if left, _ := io.ReadAll(in); len(left) != 0 {
		t.Errorf("the enter back to the board was not read: %q", left)
	}
}
