package tui

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/guilbep/git-board/domain/issues"
)

// Keys are the TUI's own keys and what each does, beside the list's
// (arrows, "/"). docs/spec/surfaces.md names them, and a test holds the
// two together. What has no key of its own is a command away, with ":".
var Keys = map[string]string{
	":":     "run any git board command, . the selected issue",
	"enter": "open the issue's fields",
	"e":     "edit a field of the open issue",
	"f":     "filter, in ls's grammar",
	"s":     "sort, as ls --sort",
	"c":     "filter by category",
	"i":     "preview the GitHub Project's pull",
	"o":     "apply it",
	"n":     "write a new issue in the editor",
	"m":     "comment on the issue in the editor",
	"y":     "type an action of the issue's cycle",
	"q":     "back, or quit",
}

// Exec is a git board command run in the terminal, which the TUI leaves
// to it meanwhile. The commands are the CLI's: what it learns to do, the
// TUI does.
type Exec func(args []string) tea.ExecCommand

// Self runs this program's own commands; me is --me ("": none given).
func Self(me string) Exec {
	return func(args []string) tea.ExecCommand {
		self, err := os.Executable()
		if err != nil {
			self = "git-board"
		}
		c := exec.Command(self, args...)
		if me != "" {
			c.Env = append(os.Environ(), "GIT_BOARD_ME="+me)
		}
		return &paused{c}
	}
}

// paused is a command whose output stays until enter: the TUI takes the
// screen back after it.
type paused struct{ cmd *exec.Cmd }

func (p *paused) SetStdin(r io.Reader)  { p.cmd.Stdin = r }
func (p *paused) SetStdout(w io.Writer) { p.cmd.Stdout = w }
func (p *paused) SetStderr(w io.Writer) { p.cmd.Stderr = w }

func (p *paused) Run() error {
	err := p.cmd.Run()
	fmt.Fprint(p.cmd.Stdout, "\nenter: back to the board ")
	_, _ = bufio.NewReader(p.cmd.Stdin).ReadString('\n')
	return err
}

type commandDoneMsg struct {
	line string
	err  error
}

// current is the issue a command is about: the one open, else the one
// the list is on.
func (m Model) current() (issues.Issue, bool) {
	if m.mode == modeDetail || m.mode == modeCommand && m.back == modeDetail {
		return m.selected, true
	}
	it, ok := m.list.SelectedItem().(item)
	return it.issue, ok
}

// dot says which issue "." is.
func (m Model) dot() string {
	is, ok := m.current()
	if !ok {
		return ": none here"
	}
	return issues.Plain(", " + ref(is) + " " + is.ShownTitle())
}

// commandKey is the keys that run a command, in the list and in an issue.
func (m Model) commandKey(key string) (Model, tea.Cmd, bool) {
	switch key {
	case ":", "y":
		m.command.SetValue("")
		if key == "y" {
			m.command.SetValue("cycle . ")
		}
		m.command.CursorEnd()
		m.command.Focus()
		m.back, m.mode, m.status = m.mode, modeCommand, ""
		return m, textinput.Blink, true
	case "n":
		next, cmd := m.runLine("new --editor")
		return next, cmd, true
	case "m":
		next, cmd := m.runLine("comment . --editor")
		return next, cmd, true
	}
	return m, nil, false
}

func (m Model) updateCommand(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode, m.status = m.back, ""
		return m, nil
	case "enter":
		return m.runLine(m.command.Value())
	}
	var cmd tea.Cmd
	m.command, cmd = m.command.Update(msg)
	return m, cmd
}

// runLine runs a command line; one that can't run says why and stays.
func (m Model) runLine(line string) (Model, tea.Cmd) {
	args, err := split(line)
	if err == nil && len(args) == 0 {
		err = errors.New("type a command, as: cycle .")
	}
	if err == nil && slices.Contains(args, ".") {
		is, ok := m.current()
		if !ok {
			err = errors.New("no issue is selected for .")
		}
		for i, a := range args {
			if a == "." {
				args[i] = string(is.ID)
			}
		}
	}
	if err == nil && m.exec == nil {
		err = errors.New("no command runs here")
	}
	if err != nil {
		m.status = err.Error()
		return m, nil
	}
	if m.mode == modeCommand {
		m.mode = m.back
	}
	return m, tea.Exec(m.exec(args), func(err error) tea.Msg { return commandDoneMsg{line, err} })
}

// commandDone shows the board as the command left it, under the filter
// and the sort of before.
func (m Model) commandDone(msg commandDoneMsg) Model {
	said := "ran: git board " + msg.line
	if msg.err != nil {
		said = fmt.Sprintf("git board %s: %v", msg.line, msg.err)
	}
	return m.reload(said)
}

// reload shows the board as it is now, under the filter and the sort of
// before, and says why.
func (m Model) reload(said string) Model {
	list, err := m.backend.List(m.defaultTitle)
	if err != nil {
		m.status = fmt.Sprintf("reading the board again: %v", err)
		return m
	}
	at := m.list.Index()
	m.allIssues = list
	m = m.applyStructuredFilter(m.filterExpr)
	m.list.Select(max(0, min(at, len(m.list.Items())-1)))
	for _, is := range list {
		if is.ID == m.selected.ID {
			m.selected = m.withForges(is)
		}
	}
	if m.mode == modeDetail && m.selected.ID != "" && !slices.ContainsFunc(list, func(is issues.Issue) bool { return is.ID == m.selected.ID }) {
		m.mode = modeList // closed or deleted: no longer in the list
	}
	m.status = said
	return m
}

// split cuts a line into arguments at its spaces, as a shell does with
// quotes and backslashes; nothing else of a shell's.
func split(line string) ([]string, error) {
	var args []string
	var cur strings.Builder
	var quote rune
	in, escaped := false, false
	for _, r := range line {
		switch {
		case escaped:
			cur.WriteRune(r)
			escaped = false
		case r == '\\' && quote != '\'':
			in, escaped = true, true
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			cur.WriteRune(r)
		case r == '"' || r == '\'':
			in, quote = true, r
		case r == ' ' || r == '\t':
			if in {
				args = append(args, cur.String())
				cur.Reset()
				in = false
			}
		default:
			in = true
			cur.WriteRune(r)
		}
	}
	if quote != 0 || escaped {
		return nil, errors.New("a quote is not closed")
	}
	if in {
		args = append(args, cur.String())
	}
	return args, nil
}
