package cli

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/home"
	httpapi "github.com/guilbep/git-board/surface/http"
)

// newHome is home: many repositories at once (ADR 0026).
func newHome() *cobra.Command {
	var addr string
	var noOpen, notify bool
	var logs logFlags
	cmd := &cobra.Command{
		Use:   "home [folder]",
		Short: "One page over all the repositories of a folder: what waits for you",
		Long: `Opens a page over all the repositories under a folder (default: the one that
"git board home folder" keeps, else this one):
what waits for you, what waits for anyone, what is at work, and each
repository. It runs here until Ctrl-C. Where it runs already for the
folder, it opens that one. "git board home ls" prints the same.

It reads this computer's disk, and changes no file of a clone of yours. A
forge is asked only for the organizations that you add ("git board home add",
or on the page), and only to read; the page does so again every 15 minutes
while you look at it, with a switch to turn that off. A click on an issue opens that
repository's own board, which may fetch from origin and writes in its
.git/board. Ctrl-C stops home and the boards it started. A home that is
killed leaves them running.

It answers this computer only, and there the browser that it opened: run it
again for another. With --no-open it prints an address that works once, for
2 minutes. A board that it opens answers you alone on Linux and macOS, and every user
of this computer on another system, as git board does. A folder named as a command of home, such as
ls, is written ./ls.`,
		Example: `  git board home ~/git
  git board home ls ~/git
  git board home search --folder ~/git "is:open export"`,
		Args: cobra.MaximumNArgs(1),
		ValidArgsFunction: func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return nil, cobra.ShellCompDirectiveFilterDirs
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if addr != "" && !httpapi.LoopbackAddr(addr) {
				return usageError{fmt.Errorf("--addr %s: home answers this computer only: localhost:<port>", addr)}
			}
			h, err := homeOf(args, logs.me)
			if err != nil {
				return err
			}
			if me := resolveMe(logs.me); me != "" {
				h.Before = append(h.Before, "GIT_BOARD_ME="+me)
			}
			folder, _, err := h.Server()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			// the address to open works once: it is said only where no
			// browser is opened on it
			said := func(url string) string {
				if !noOpen {
					url, _, _ = strings.Cut(url, "#")
				}
				return url
			}
			show := func(url string) {
				flush(out)
				if noOpen {
					return
				}
				if err := openURL(url); err != nil {
					fmt.Fprintf(out, "opening the browser: %v\nopen this address, once: %s\n", err, url)
				}
			}
			if url, ok := httpapi.HomeRunning(cmd.Context(), h); ok {
				fmt.Fprintf(out, "git-board: home runs for this folder at %s\n", said(url))
				show(url)
				return nil
			}
			if err := h.StandAside(); err != nil { // its page can delete folders
				return err
			}
			self, err := os.Executable()
			if err != nil {
				return err
			}
			o, err := logs.options(cmd.ErrOrStderr(), "", addr, nil)
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			build := ""
			if notify {
				build = cmp.Or(home.Build(self), "unknown")
			}
			say := func(ctx context.Context, text, issue string) error {
				return h.Say(ctx, "git-board", text, []string{self, "home", "app", "--at", cmp.Or(issue, "new"), "--", folder})
			}
			install, err := installer(logs.me)
			if err != nil {
				return err
			}
			return httpapi.ServeHome(ctx, httpapi.HomeOptions{Home: h, Say: say, Notify: notify, Install: &install, Build: build, Addr: addr, Log: o.Log, Static: httpapi.WebApp(),
				Command: []string{self, "--no-open", "--log-level", "error"},
				Ready: func(url string) {
					fmt.Fprintf(out, "git-board: home is at %s (Ctrl-C stops it, and the boards it opened)\n", said(url))
					if f, err := home.FolderAt(folder); err == nil && f.Inside != "" {
						fmt.Fprintf(out, "%s is in the repository %s: what you add goes among its files. Choose another on the page, or with git board home folder.\n", f.Folder, f.Inside)
					}
					show(url)
				}})
		},
	}
	cmd.Flags().StringVar(&addr, "addr", "", "listen address, of this computer only (default: localhost, port 8080 or the next free one)")
	cmd.Flags().BoolVar(&noOpen, "no-open", false, "print an address to open once, without opening a browser")
	cmd.Flags().BoolVar(&notify, "notify", false, "show a notification when something is new for you, also with the page closed, unless git board home settings says otherwise; then the forges of the organizations that you added are asked every 15 minutes")
	cmd.Flags().StringVar(&logs.me, "me", "", homeMe)
	logs.add(cmd)
	cmd.AddCommand(newHomeApp(), newHomeInstall(), newHomeStop(), newHomeFolder(), newHomeLs(), newHomeRepos(), newHomeOpen(), newHomePrograms(), newHomeTheme(), newHomeSettings(), newHomeLogin(), newHomeNews(), newHomeRead(), newHomeSearch(), newHomeShow(),
		newHomeAdd(), newHomeRm(), newHomeRefresh(), newHomeSync(), newHomeGet(),
		newHomeClone(), newHomeDeclone(), newHomeSend(), newHomeKind(), newHomeFork(), newHomeWorktree(), newHomeTidy(), newHomeRun())
	return cmd
}

const homeMe = "the login that is you in a clone without a board.me (env GIT_BOARD_ME)"

// homeOf is the home of the folder args name, the current one for none.
func homeOf(args []string, me string) (*home.Home, error) {
	folder, err := folderOf(args)
	if err != nil {
		return nil, err
	}
	if st, err := os.Stat(folder); err != nil {
		return nil, usageError{err}
	} else if !st.IsDir() {
		return nil, usageError{fmt.Errorf("%s is not a folder", folder)}
	}
	return home.New(home.Options{Folder: folder, Me: resolveMe(me), Panes: home.TmuxPanes, Program: program(),
		Runs: httpapi.MayRun})
}

// folderOf is the folder that args name, else the one the person kept
// ("git board home folder"), else this one.
func folderOf(args []string) (string, error) {
	if len(args) == 1 && args[0] != "" {
		return args[0], nil
	}
	kept, err := home.KeptFolder()
	return cmp.Or(kept, "."), err
}

// newHomeFolder is home folder: where home is when a command names no folder.
func newHomeFolder() *cobra.Command {
	return &cobra.Command{
		Use:   "folder [folder]",
		Short: "Choose the folder of your repositories, for every command of home",
		Long: `Keeps the folder that holds your repositories, for home and each of its commands
when they name none. Without a folder, it prints the one kept.

What home adds goes in it by host and organization, as ~/git/github.com/lab-a.
A folder that is not there is made. Nothing is moved: the repositories of the
folder before stay where they are.`,
		Example: `  git board home folder ~/git
  git board home`,
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: folders,
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			if len(args) == 0 {
				kept, err := home.KeptFolder()
				if err == nil && kept == "" {
					fmt.Fprintln(out, "none is kept: home uses the folder that it is started in")
					return nil
				}
				if err == nil {
					fmt.Fprintln(out, kept)
				}
				return err
			}
			text := args[0]
			if !strings.HasPrefix(text, "~") {
				abs, err := filepath.Abs(text)
				if err != nil {
					return err
				}
				text = abs
			}
			f, err := home.FolderAt(text)
			if err != nil {
				return err
			}
			if err := home.KeepFolder(cmd.Context(), f); err != nil {
				return err
			}
			fmt.Fprintf(out, "home uses %s\n", f.Folder)
			if f.Inside != "" {
				fmt.Fprintf(out, "It is in the repository %s: what you add goes among its files.\n", f.Inside)
			}
			return nil
		},
	}
}

func newHomeLs() *cobra.Command {
	var me string
	var js *jsonOut
	cmd := &cobra.Command{
		Use:   "ls [folder]",
		Short: "Print what waits, what is at work, and the repositories of a folder",
		Long: `Walks down from the folder (default: this one) to each repository, and
prints these lists:

  what waits for you, then what waits for anyone, the oldest first;
  what else is new for you in the last 14 days, then on the forges, the newest first: what is new
  on an issue that waits for you is in its line above;
  what is at work: each worktree, and each checkout on an issue's branch;
  the organizations that you added, and when each was refreshed;
  the repositories, with their counts, or why one is not read.

You are who board.me names in each clone. In a clone without one, you are
the login of --me.

It reads the disk alone, and changes no repository. A PostgreSQL board is
listed, not read. What it computes is kept in your user cache folder
(git-board/home), which can be deleted at any time.

A repository that is broken is a line that says why: the exit code is 0.`,
		Example: `  git board home ls ~/git
  git board home ls --json waits --jq '.waits[] | select(.yours) | .address'`,
		Args: cobra.MaximumNArgs(1),
		ValidArgsFunction: func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return nil, cobra.ShellCompDirectiveFilterDirs
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			h, err := homeOf(args, me)
			if err != nil {
				return err
			}
			r, err := h.Look(cmd.Context(), nil)
			if err != nil {
				return err
			}
			if js.on() {
				return js.write(cmd.OutOrStdout(), r)
			}
			printHome(cmd.OutOrStdout(), r)
			return nil
		},
	}
	cmd.Flags().StringVar(&me, "me", "", homeMe)
	js = addJSON(cmd, "print the lists as JSON", jsonFields(home.Rows{}), true)
	return cmd
}

// printHome prints the lists. Every text comes from a repository: none
// moves the cursor or hides another.
func printHome(out io.Writer, r home.Rows) {
	list := func(title string, rows [][]string) {
		if len(rows) == 0 {
			return
		}
		fmt.Fprintln(out, title)
		for _, row := range rows {
			for i := range row {
				row[i] = app.PlainLine(row[i])
			}
			row[0] = "  " + row[0]
		}
		writeColumns(out, rows)
		fmt.Fprintln(out)
	}
	step := func(s *home.Step) string {
		if s == nil {
			return ""
		}
		return fmt.Sprintf("%d/%d %s", s.Number, s.Of, s.Name)
	}

	var yours, anyone [][]string
	for _, w := range r.Waits {
		row := []string{w.Address, clip(w.Title), step(w.Step), "since " + homeDay(w.Since), w.What}
		if w.New != nil {
			row[4] += "; new: " + strings.Replace(w.New.What, "new issue", "opened", 1) + ", by " + strings.Join(w.New.Who, ", ")
		}
		if w.Yours {
			yours = append(yours, row)
		} else {
			anyone = append(anyone, row)
		}
	}
	list("Waits for you", yours)
	list("New for you", newsRows(slices.DeleteFunc(slices.Clone(r.News), func(n home.News) bool { return n.Waits })))
	list("New for you on the forges", newsRows(slices.DeleteFunc(slices.Clone(r.OnForges), func(n home.News) bool { return n.Waits })))
	for _, line := range listLines(r) {
		fmt.Fprintln(out, app.PlainLine(line))
	}
	list("Waits for anyone", anyone)

	var work [][]string
	for _, c := range r.Work {
		name, last, who := c.Repository, "", c.Agent
		if c.Address != "" {
			name = c.Address
		}
		if c.Commit != nil {
			last = homeDay(c.Commit.At) + " " + clip(c.Commit.Subject)
		}
		if c.Terminal {
			if who != "" {
				who += ", "
			}
			who += "terminal open"
		}
		branch := c.Branch
		if branch == "" {
			branch = "(no branch)"
		}
		work = append(work, []string{name, clip(c.Title), step(c.Step), branch, who, last})
	}
	list("At work", work)

	var from [][]string
	for _, o := range r.Organizations {
		state := "not refreshed yet"
		if !o.Refreshed.IsZero() {
			state = "refreshed " + o.Refreshed.Local().Format("2006-01-02 15:04")
		}
		if o.Problem != "" {
			state += ": " + o.Problem
		}
		if o.Later != "" {
			state += "; " + o.Later
		}
		from = append(from, []string{o.Place, fmt.Sprintf("%d repositories, %d with a board, %d archived", o.Repositories, o.Boards, o.Archived), state})
	}
	list("Organizations", from)

	var repos [][]string
	archived := 0
	for _, x := range r.Repositories {
		var what string
		if x.State == home.Listed && x.Archived && x.Reason == "" && !x.Issues && x.Later == "" {
			archived++
			continue
		}
		if x.State == home.Read || x.Issues {
			what = fmt.Sprintf("%d open, %d for you, %d for anyone", x.Open, x.Yours, x.Anyone)
			if x.Reason != "" {
				what += ": " + x.Reason
			}
		} else if what = x.Reason; x.State == home.Broken {
			what = "broken: " + what
		}
		if x.Later != "" {
			what = strings.TrimPrefix(what+"; "+x.Later, "; ")
		}
		repos = append(repos, []string{x.Path, what})
	}
	if archived > 0 {
		repos = append(repos, []string{fmt.Sprintf("%d archived", archived), "no folder: --json names them"})
	}
	list("Repositories", repos)
	if len(repos) == 0 {
		fmt.Fprintf(out, "No repository under %s.\n", app.PlainLine(r.Folder))
	}
	if r.Cut != "" {
		fmt.Fprintln(out, "Not all is here: "+app.PlainLine(r.Cut)+".")
	}
	if len(repos) > 0 {
		fmt.Fprintln(out, "From this computer, without pull requests.")
	}
}

func homeDay(t time.Time) string { return t.Local().Format(time.DateOnly) }

// listLines say what the forges' own lists did not give.
func listLines(r home.Rows) (out []string) {
	for _, l := range r.ForgeLists {
		if l.Problem != "" {
			when := "never read"
			if !l.Read.IsZero() {
				when = "you see the list of " + l.Read.Local().Format("2006-01-02 15:04")
			}
			out = append(out, fmt.Sprintf("The list of %s did not come: %s (%s)", l.Host, l.Problem, when))
		}
		if l.Others > 0 {
			out = append(out, fmt.Sprintf("%d more on %s, in repositories of no organization that you added: %s", l.Others, l.Host, l.URL))
		}
		if l.Cut {
			out = append(out, fmt.Sprintf("%s has more than home reads: %s", l.Host, l.URL))
		}
	}
	return out
}

// newsRows are what is new, a row each.
func newsRows(news []home.News) [][]string {
	var rows [][]string
	for _, n := range news {
		rows = append(rows, []string{n.Address, clip(n.Title), n.What, strings.Join(n.Who, ", "), homeDay(n.At)})
		if n.URL != "" { // no command here shows it
			rows[len(rows)-1] = append(rows[len(rows)-1], n.URL)
		}
	}
	return rows
}

// clip is a title short enough for a column.
func clip(s string) string {
	if r := []rune(app.PlainLine(s)); len(r) > 50 {
		return string(r[:49]) + "…"
	}
	return s
}

// homeFolder adds the flags that name a home: its folder, and who you are.
func homeFolder(cmd *cobra.Command) func() (*home.Home, error) {
	var folder, me string
	cmd.Flags().StringVar(&folder, "folder", "", "the folder that holds the repositories (default: the one that git board home folder keeps, else this one)")
	cmd.Flags().StringVar(&me, "me", "", homeMe)
	_ = cmd.MarkFlagDirname("folder")
	return func() (*home.Home, error) { return homeOf([]string{folder}, me) }
}

func newHomeRepos() *cobra.Command {
	var js *jsonOut
	var kind string
	var open func() (*home.Home, error)
	cmd := &cobra.Command{
		Use:   "repos [word]...",
		Short: "Find a repository of a folder by what it is",
		Long: `Prints the repositories of the folder that have all the words in their
name, their kind, their languages, what they are built with or their own
words for themselves, the last changed first. How much of each is here is one of:

  code     cloned
  issues   its issues alone
  listed   its name alone, from an organization that you added

A kind is a guess, from the files of the repository or its topics on its
forge: ` + strings.Join(home.Kinds, ", ") + `.

It reads the disk alone, and runs nothing of a repository.`,
		Example: `  git board home repos --folder ~/git python compose
  git board home repos --kind map --json path,about`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if kind != "" && !slices.Contains(home.Kinds, kind) {
				return usageError{fmt.Errorf("--kind %s: one of %s", kind, strings.Join(home.Kinds, ", "))}
			}
			h, err := open()
			if err != nil {
				return err
			}
			if _, err := h.Look(cmd.Context(), nil); err != nil {
				return err
			}
			h.Describe(cmd.Context())
			found := slices.DeleteFunc(h.Now().Repositories, func(r home.Repository) bool {
				return !r.Matches(args) || kind != "" && (r.About == nil || r.About.Kind != kind)
			})
			slices.SortStableFunc(found, func(a, b home.Repository) int { return b.Changed.Compare(a.Changed) })
			out := cmd.OutOrStdout()
			if js.on() {
				return js.write(out, found)
			}
			var rows [][]string
			for _, r := range found {
				what, with := "", ""
				if a := r.About; a != nil {
					what, with = a.Kind, strings.Join(append(slices.Clone(a.Languages), a.Stack...), ", ")
				}
				rows = append(rows, []string{app.PlainLine(r.Path), r.Level, what, clip(app.PlainLine(with))})
			}
			writeColumns(out, rows)
			if len(rows) == 0 {
				fmt.Fprintln(out, "No repository has all of that.")
			}
			return nil
		},
	}
	open = homeFolder(cmd)
	cmd.Flags().StringVar(&kind, "kind", "", "only this kind: "+strings.Join(home.Kinds, ", "))
	js = addJSON(cmd, "print the repositories as JSON", jsonFields(home.Repository{}), true)
	return cmd
}

func newHomeOpen() *cobra.Command {
	var with, branch string
	var open func() (*home.Home, error)
	cmd := &cobra.Command{
		Use:   "open <repository>",
		Short: "Open a repository, or one of its worktrees, in your editor",
		Long: `Opens the code of a repository of the folder with a program of this
computer: your editor, your terminal, your file manager, or the tmux session
that an agent works in there. The repository is named by its path in the
folder, or by the end of it when no other has the same.

git board home programs says which programs, and changes them.`,
		Example: `  git board home open --folder ~/git heat-map
  git board home open lab-a/maps --worktree 28-read-files --with terminal`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			h, err := open()
			if err != nil {
				return err
			}
			r, err := h.Look(cmd.Context(), nil)
			if err != nil {
				return err
			}
			path, err := repositoryNamed(r, args[0])
			if err != nil {
				return err
			}
			dir, err := worktreeOn(h, path, branch)
			if err != nil {
				return err
			}

			return h.OpenWith(cmd.Context(), path, dir, with)
		},
	}
	open = homeFolder(cmd)
	cmd.Flags().StringVar(&with, "with", home.WithEditor, "editor, terminal, files or agent")
	cmd.Flags().StringVar(&branch, "worktree", "", "the worktree on this branch")
	return cmd
}

func newHomePrograms() *cobra.Command {
	var editor, terminal string
	var js *jsonOut
	cmd := &cobra.Command{
		Use:   "programs",
		Short: "Say which editor and terminal home opens a repository with, or choose them",
		Long: `Prints the editors and the terminals that home knows and finds on this
computer, yours marked. Without a choice of yours, it is the one that VISUAL,
EDITOR or TERMINAL names, else the first.`,
		Example: `  git board home programs
  git board home programs --editor zed --terminal ghostty`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			h, err := homeOf(nil, "")
			if err == nil && editor+terminal != "" {
				err = h.Choose(cmd.Context(), editor, terminal)
			}
			if err != nil {
				return err
			}
			all, err := h.Programs()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if js.on() {
				return js.write(out, all)
			}
			if all.Why != "" {
				fmt.Fprintln(out, "None: "+all.Why+".")
				return nil
			}
			var rows [][]string
			for _, x := range []struct {
				what, yours string
				of          []home.Program
			}{{"editor", all.Editor, all.Editors}, {"terminal", all.Terminal, all.Terminals}} {
				for _, p := range x.of {
					mark := ""
					if p.ID == x.yours {
						mark = "yours"
					}
					rows = append(rows, []string{x.what, p.ID, p.Name, mark})
				}
				if len(x.of) == 0 {
					rows = append(rows, []string{x.what, "none that home knows", "", ""})
				}
			}
			writeColumns(out, rows)
			return nil
		},
	}
	cmd.Flags().StringVar(&editor, "editor", "", "open with this editor from now on, by its id")
	cmd.Flags().StringVar(&terminal, "terminal", "", "open with this terminal from now on, by its id")
	js = addJSON(cmd, "print them as JSON", jsonFields(home.Programs{}), true)
	return cmd
}

func newHomeNews() *cobra.Command {
	var js *jsonOut
	var open func() (*home.Home, error)
	cmd := &cobra.Command{
		Use:   "news",
		Short: "Print what is new for you in all the repositories of a folder",
		Long: `Prints what the inbox of each board under the folder has for you, the newest
first: mentions, assignments, and comments and changes of the issues you
follow, in the last 14 days. An issue that two boards mirror comes once.
Those that wait for you are here too ("waits" in the JSON).

Then what the forges' own lists have for you beside that, as GitHub's
notifications and GitLab's to-dos: reviews, and answers in pull requests of
the organizations that you added, each with its link ("url" in the JSON). They
are as of the last "git board home refresh".

It reads the disk alone, and marks nothing as read (git board home read).`,
		Example: `  git board home news --folder ~/git
  git board home news --json --jq '.[].address'`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			h, err := open()
			if err != nil {
				return err
			}
			r, err := h.Look(cmd.Context(), nil)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if js.on() {
				return js.write(out, append(r.News, r.OnForges...))
			}
			rows := newsRows(append(r.News, r.OnForges...))
			for _, row := range rows {
				for i := range row {
					row[i] = app.PlainLine(row[i])
				}
			}
			writeColumns(out, rows)
			if len(rows) == 0 {
				fmt.Fprintln(out, "Nothing new for you.")
			}
			for _, line := range listLines(r) {
				fmt.Fprintln(cmd.ErrOrStderr(), app.PlainLine(line))
			}
			return nil
		},
	}
	open = homeFolder(cmd)
	js = addJSON(cmd, "print it as JSON", jsonFields(home.News{}), true)
	return cmd
}

func newHomeRead() *cobra.Command {
	var all bool
	var open func() (*home.Home, error)
	cmd := &cobra.Command{
		Use:   "read [address]...",
		Short: "Mark issues as read, in home and in each board's inbox",
		Long: `Marks what is new on the issues as read, or with --all, all that home news
prints. An issue is named as for "git board home show". What came since you
looked is marked too: the page marks only what it showed.

What you have read is kept beside your settings, in
~/.config/git-board/seen.jsonl: not in a clone, not in a board, not on a
forge. The inbox of each board on this computer reads it too.`,
		Example: `  git board home read --folder ~/git github.com/lab-a/project#12
  git board home read --folder ~/git --all`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if all == (len(args) > 0) {
				return usageError{fmt.Errorf("name the issues, or --all")}
			}
			h, err := open()
			if err != nil {
				return err
			}
			// for one issue too: another board may mirror it
			r, err := h.Look(cmd.Context(), nil)
			if err != nil {
				return err
			}
			var items []home.ReadItem
			for _, name := range args {
				listed := false
				for _, n := range r.OnForges { // a pull request is on no board
					if strings.EqualFold(n.Address, name) {
						items, listed = append(items, home.ReadItem{Repository: n.Repository, ID: n.ID, Events: n.Events}), true
					}
				}
				th, err := h.Issue(cmd.Context(), name)
				if err != nil && listed {
					continue
				}
				if err != nil {
					return err
				}
				items = append(items, home.ReadItem{Repository: th.Repository, ID: th.ID})
			}
			if all {
				for _, n := range append(r.News, r.OnForges...) {
					items = append(items, home.ReadItem{Repository: n.Repository, ID: n.ID, Events: n.Events})
				}
			}
			if err := h.MarkRead(cmd.Context(), items); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%d marked as read\n", len(items))
			return nil
		},
	}
	open = homeFolder(cmd)
	cmd.Flags().BoolVar(&all, "all", false, "all that is new for you")
	return cmd
}

func newHomeSearch() *cobra.Command {
	var limit int
	var js *jsonOut
	var open func() (*home.Home, error)
	cmd := &cobra.Command{
		Use:   "search <filter>",
		Short: "Find issues in all the repositories of a folder",
		Long: `Prints the issues that a filter matches, in every board under the folder,
the last changed first. The filter is the one of "git board ls", and each
board reads it with its own fields. One word more: repo:lab-a/project is one
repository, and repo:lab-a all those of a folder.

It reads the disk alone. The end says which repositories were not searched.`,
		Example: `  git board home search --folder ~/git "is:open assignee:@me"
  git board home search "repo:lab-a export in:title,comments"`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if limit < 0 {
				return usageError{fmt.Errorf("--limit %d: a count, 0 for all", limit)}
			}
			h, err := open()
			if err != nil {
				return err
			}
			r, err := h.Search(cmd.Context(), home.SearchReq{Filter: strings.Join(args, " "), Limit: limit, Wait: true})
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if js.on() {
				return js.write(out, r)
			}
			var rows [][]string
			for _, x := range r.Issues {
				rows = append(rows, []string{app.PlainLine(x.Address), app.PlainLine(clip(x.Title)), x.Status, x.Updated.Local().Format(time.DateOnly)})
			}
			writeColumns(out, rows)
			if n := r.Total - len(r.Issues); n > 0 {
				fmt.Fprintf(out, "%d more: --limit 0 prints all\n", n)
			}
			if r.Total == 0 {
				fmt.Fprintln(out, "No issue matches.")
			}
			for _, m := range r.Missing {
				fmt.Fprintf(cmd.ErrOrStderr(), "not searched: %s: %s\n", app.PlainLine(m.Path), app.PlainLine(m.Reason))
			}
			if r.Comments > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "%d issues have comments that are not read yet: git board home refresh goes on\n", r.Comments)
			}
			return nil
		},
	}
	open = homeFolder(cmd)
	cmd.Flags().IntVarP(&limit, "limit", "L", 50, "print at most this many issues, 0 for all")
	js = addJSON(cmd, "print the answer as JSON", jsonFields(home.Results{}), true)
	return cmd
}

func newHomeShow() *cobra.Command {
	var js *jsonOut
	var open func() (*home.Home, error)
	cmd := &cobra.Command{
		Use:   "show <address>",
		Short: "Show an issue of any repository of a folder",
		Long: `Shows an issue by its full address, from the disk, without opening its
board: its fields, description and comments. An issue that is on no forge
has no address: name its repository, # and its number or id.

It marks nothing as read.`,
		Example: `  git board home show --folder ~/git github.com/lab-a/project#12
  git board home show "lab-a/notes#1f3c222"`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			h, err := open()
			if err != nil {
				return err
			}
			th, err := h.Issue(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if js.on() {
				return js.write(cmd.OutOrStdout(), th)
			}
			var text strings.Builder
			writeThread(&text, th.Thread, th.Schema, true)
			if _, err = io.WriteString(cmd.OutOrStdout(), plainText(text.String())); err == nil && th.Later != "" {
				fmt.Fprintln(cmd.ErrOrStderr(), th.Later)
			}
			return err
		},
	}
	open = homeFolder(cmd)
	js = addJSON(cmd, "print the issue as JSON, as show does", jsonFields(home.Shown{}), true)
	return cmd
}

// plainText is a text of several lines without what moves a terminal's
// cursor or turns the text around.
func plainText(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, s)
}
