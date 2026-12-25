package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/guilbep/git-board/app"
)

// isTerminal says r is a terminal: stdin when someone types at it. Tests
// replace it.
var isTerminal = func(r io.Reader) bool {
	f, ok := r.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

// errNotConfirmed: the answer to a confirmation wasn't yes.
var errNotConfirmed = errors.New("aborted: nothing written")

// confirm asks question on stderr and reads the answer from stdin, unless
// yes. Without a terminal to ask at, it refuses: a script says --yes.
func confirm(cmd *cobra.Command, yes bool, question string) error {
	if yes {
		return nil
	}
	in := cmd.InOrStdin()
	if !isTerminal(in) {
		return usageError{fmt.Errorf("%s: --yes confirms it when no one is at a terminal to ask", strings.TrimSuffix(question, "?"))}
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "%s [y/N] ", question)
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && line == "" {
		return errNotConfirmed
	}
	if a := strings.ToLower(strings.TrimSpace(line)); a != "y" && a != "yes" {
		return errNotConfirmed
	}
	return nil
}

// answer is what a person says to a summary of what a run sends.
type answer int

const (
	sendNothing answer = iota
	sendIt
	receiveOnly
)

// errNoOneToAsk: something to send, no --yes, and no terminal to ask at.
var errNoOneToAsk = usageError{errors.New("nothing written: no one is at a terminal to say yes to this. --yes sends it")}

// sendAsker asks before a run sends, one summary after another: it keeps
// what it read of stdin past an answer for the next.
type sendAsker struct {
	cmd *cobra.Command
	in  *bufio.Reader
}

func newSendAsker(cmd *cobra.Command) *sendAsker {
	return &sendAsker{cmd: cmd, in: bufio.NewReader(cmd.InOrStdin())}
}

// say prints to stderr, where the summary and the question go: stdout is
// the run's own.
func (a *sendAsker) say(prefix string, lines ...string) {
	for _, l := range lines {
		fmt.Fprintln(a.cmd.ErrOrStderr(), prefix+l)
	}
}

// looking says a check goes on, to a person who waits for it.
func (a *sendAsker) looking(prefix string) {
	if isTerminal(a.cmd.InOrStdin()) {
		a.say(prefix, "looking at what this sends...")
	}
}

// ask prints what a run sends and asks, each line after prefix; receive
// offers to only receive. Anything but a clear yes sends nothing. Without a
// terminal it prints the summary and refuses (errNoOneToAsk). A further
// question about some of the writes goes here, after the yes.
func (a *sendAsker) ask(s *app.Sending, prefix string, receive bool) (answer, error) {
	if f, ok := a.cmd.OutOrStdout().(interface{ Flush() error }); ok {
		_ = f.Flush() // what the command said so far, before the question
	}
	a.say(prefix, s.Lines()...)
	if !isTerminal(a.cmd.InOrStdin()) {
		if s.Unknown != "" {
			a.say(prefix, s.Question())
		}
		return sendNothing, errNoOneToAsk
	}
	choices := "[y]es, [d]etails, [N]o"
	if receive {
		choices = "[y]es, [d]etails, [r]eceive only, [N]o"
	}
	for {
		fmt.Fprintf(a.cmd.ErrOrStderr(), "%s%s %s: ", prefix, s.Question(), choices)
		line, err := a.in.ReadString('\n')
		if err != nil && line == "" {
			return sendNothing, errNotConfirmed
		}
		switch l := strings.ToLower(strings.TrimSpace(line)); {
		case l == "y" || l == "yes":
			return sendIt, nil
		case l == "d" || l == "details":
			a.say(prefix, s.Details()...)
		case receive && (l == "r" || l == "receive" || l == "receive only"):
			return receiveOnly, nil
		default:
			return sendNothing, errNotConfirmed
		}
	}
}

const yesUsage = "send without the summary and the question, as a script needs"
