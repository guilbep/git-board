package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/guilbep/git-board/app"
)

// isTerminal says a stream is a terminal: stdin when someone types at it.
// Tests replace it.
var isTerminal = func(stream any) bool {
	f, ok := stream.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

// errNotConfirmed: the answer to a confirmation wasn't yes.
var errNotConfirmed = errors.New("aborted: nothing written")

// canAsk says a person sees a question and can answer it: stdin and stderr
// are terminals, and GIT_BOARD_NO_PROMPT doesn't say there is no one.
func canAsk(cmd *cobra.Command) bool {
	return os.Getenv("GIT_BOARD_NO_PROMPT") == "" && isTerminal(cmd.InOrStdin()) && isTerminal(cmd.ErrOrStderr())
}

// confirm asks question on stderr and reads the answer from stdin, unless
// yes. With no one to ask (canAsk), it refuses: a script says --yes.
func confirm(cmd *cobra.Command, yes bool, question string) error {
	if yes {
		return nil
	}
	if !canAsk(cmd) {
		return usageError{fmt.Errorf("%s: --yes confirms it when no one is at a terminal to ask", strings.TrimSuffix(question, "?"))}
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "%s [y/N] ", question)
	line, err := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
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

// errNoOneToAsk: something to send, no --yes, and no one to ask (canAsk).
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

// errInterrupted: a Ctrl-C while it looked at what it sends.
var errInterrupted = errors.New("stopped: nothing written")

// look runs the check before the question, and says so to a person who
// waits for it. A Ctrl-C ends it cleanly: the copy of the board it works on
// goes.
func (a *sendAsker) look(prefix string, check func(context.Context) error) error {
	flush(a.cmd.OutOrStdout()) // the path before this one: its results come first
	if canAsk(a.cmd) {
		a.say(prefix, "looking at what this sends...")
	}
	ctx, stop := signal.NotifyContext(a.cmd.Context(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := check(ctx)
	switch {
	case ctx.Err() != nil && a.cmd.Context().Err() == nil:
		return errInterrupted
	case err != nil:
		return fmt.Errorf("nothing written: %w", err)
	}
	return nil
}

// ask prints what a run sends and asks, each line after prefix; receive
// offers to only receive. Anything but a clear yes sends nothing. With no
// one to ask it prints the summary and refuses (errNoOneToAsk). A further
// question about some of the writes goes here, after the yes.
func (a *sendAsker) ask(s *app.Sending, prefix string, receive bool) (answer, error) {
	flush(a.cmd.OutOrStdout()) // what the command said so far, before the question
	a.say(prefix, s.Lines()...)
	if !canAsk(a.cmd) {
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
