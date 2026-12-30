package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/people"
)

func newShow() *cobra.Command {
	var md, noComments, web, forge, linked bool
	var at string
	var js *jsonOut
	cmd := &cobra.Command{
		Use:   "show <id>",
		Short: "Show an issue: its fields, description and comments",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if n := countTrue(md, js.on(), web, forge); n > 1 {
				return usageError{fmt.Errorf("one of --md, --json, --web and --forge")}
			}
			if linked && (md || web || forge || js.on() || at != "") {
				return usageError{fmt.Errorf("--linked goes with no other way to show it")}
			}
			if web || forge {
				if at != "" {
					return usageError{fmt.Errorf("--at shows the issue here: not with --web or --forge")}
				}
				return showOpen(cmd, args[0], forge)
			}
			var then time.Time
			if at != "" {
				var err error
				if then, err = parseAt(at, time.Now()); err != nil {
					return usageError{err}
				}
			}
			b, err := open(cmd, true)
			ctx := cmd.Context()
			if err != nil {
				return err
			}
			defer b.Close()
			if linked {
				l, err := b.issues.Linked(ctx, args[0])
				if err != nil {
					return err
				}
				writeLinked(cmd.OutOrStdout(), l)
				return nil
			}
			var th issues.Thread
			if then.IsZero() {
				th, err = b.issues.Show(issues.Reading(ctx), args[0])
			} else {
				th, err = b.issues.ShowAt(issues.Reading(ctx), args[0], then)
			}
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if !then.IsZero() && !js.on() {
				fmt.Fprintf(out, "As it was on %s.\n\n", when(then))
			}
			switch {
			case js.on():
				if th.Participants == nil {
					th.Participants = []people.Who{}
				}
				if th.Events == nil {
					th.Events = []issues.Event{}
				}
				return js.write(out, th)
			case md:
				writeThreadMarkdown(out, th, b.issues.Schema, !noComments)
			default:
				writeThread(out, th, b.issues.Schema, !noComments)
				if then.IsZero() {
					n, notes, err := b.FindingsNotSent(ctx, th)
					if err != nil { // the issue shows all the same
						fmt.Fprintf(cmd.ErrOrStderr(), "warning: %v\n", err)
					}
					if n+notes > 0 {
						fmt.Fprintf(out, "\n%s (git board cycle %s)\n", app.OnlyHereWords(n, notes), shortID(th.ID))
					}
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&at, "at", "", "as it was then: a date (its end), a time (2026-10-01T14:30) or a while ago (36h, 7d)")
	cmd.Flags().BoolVar(&md, "md", false, "render as Markdown")
	js = addJSON(cmd, "render as JSON", jsonFields(issues.Thread{}), true)
	cmd.Flags().BoolVar(&linked, "linked", false, "the issues it names in its fields, and those that name it: its parent, its sub-issues, what it blocks")
	cmd.Flags().BoolVar(&noComments, "no-comments", false, "leave the comments out")
	cmd.Flags().BoolVarP(&web, "web", "w", false, "open it in this repository's web UI")
	cmd.Flags().BoolVar(&forge, "forge", false, "open it on its forge")
	return cmd
}

// writeLinked lists an issue's links, a line each: what the other issue is to
// it, then the other issue.
func writeLinked(out io.Writer, l issues.LinkedIssues) {
	if len(l.Out)+len(l.In) == 0 {
		fmt.Fprintln(out, "No issue is linked to it.")
		return
	}
	tw := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)
	side := func(by map[string][]issues.Linked, say func(string) string) {
		for _, f := range slices.Sorted(maps.Keys(by)) {
			for _, i := range by[f] {
				if i.ID == "" {
					fmt.Fprintf(tw, "%s\t%s\t\tno such issue here\n", say(f), i.Value)
					continue
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", say(f), cmp.Or(i.Number, shortID(i.ID)), i.Status, i.Title)
			}
		}
	}
	side(l.Out, issues.DisplayName)
	side(l.In, issues.Inverse)
	tw.Flush()
}

func countTrue(bs ...bool) int {
	n := 0
	for _, b := range bs {
		if b {
			n++
		}
	}
	return n
}

// showOpen opens the issue in the browser: on its forge, the first it
// is on, or in the web UI (where its server runs, else started here).
func showOpen(cmd *cobra.Command, name string, forge bool) error {
	b, err := open(cmd, false)
	if err != nil {
		return err
	}
	is, err := b.issues.Get(issues.Reading(cmd.Context()), name)
	b.Close() // before a server opens the board
	if err != nil {
		return err
	}
	if !forge {
		return runBoardAt(cmd, &logFlags{}, true, "/#/issues/"+is.ID)
	}
	for _, f := range is.Forges {
		if f.URL != "" {
			fmt.Fprintln(cmd.OutOrStdout(), f.URL)
			return openURL(f.URL)
		}
	}
	return fmt.Errorf("%w: %s is on no forge yet (git board sync sends it)", issues.ErrNotFound, shortID(is.ID))
}

// when is a time as the commands print it, in local time.
func when(t time.Time) string { return t.Local().Format("2006-01-02 15:04") }

// headerLine is the line under the title: number, id, state, author,
// comments.
func headerLine(th issues.Thread) string {
	var parts []string
	if th.Number != "" {
		parts = append(parts, th.Number)
	}
	parts = append(parts, shortID(th.ID), th.Status, "opened by "+th.Author.Name+" on "+when(th.CreatedAt))
	n := 0
	for _, e := range th.Events {
		if e.Kind == "comment" {
			n++
		}
	}
	s := "s"
	if n == 1 {
		s = ""
	}
	return strings.Join(append(parts, fmt.Sprintf("%d comment%s", n, s)), " · ")
}

// fieldLines are an issue's fields, "name: values" each, then its plain
// labels, those it inherits, and its forges.
func fieldLines(is issues.Issue, s *issues.Schema) [][2]string {
	known, other := issues.ParseLabels(is.Labels)
	var res [][2]string
	for _, f := range known {
		res = append(res, [2]string{issues.DisplayName(f.Name), s.Format(f.Name, f.Values)})
	}
	if len(other) > 0 {
		res = append(res, [2]string{"labels", strings.Join(other, ", ")})
	}
	if len(is.Inherited) > 0 {
		res = append(res, [2]string{"inherited", strings.Join(is.Inherited, ", ")})
	}
	for _, f := range is.Forges {
		v := f.URL
		if f.Number != "" {
			v = "#" + f.Number + " " + f.URL
		}
		if s := f.State(); s != "" {
			v += "  " + s
		}
		res = append(res, [2]string{f.Name, v})
	}
	return res
}

// headLines are fieldLines, and the issue's full address.
func headLines(th issues.Thread, s *issues.Schema) [][2]string {
	lines := fieldLines(th.Issue, s)
	if th.Address != "" {
		lines = append(lines, [2]string{"address", th.Address})
	}
	if s := th.KeptOffWords(); s != "" {
		lines = append(lines, [2]string{"not sent", s})
	}
	return lines
}

// commentRef is a comment's id as people type it: abc1234:1.
func commentRef(id string) string {
	hash, n, ok := strings.Cut(id, ":")
	if !ok {
		return shortID(id)
	}
	return hash[:min(7, len(hash))] + ":" + n
}

func commentHead(e issues.Event) string {
	s := e.Author.Name + ", " + when(e.At)
	if e.Edited {
		s += " (edited)"
	}
	return s + sealWords(e) + " [" + commentRef(e.ID) + "]"
}

// sealWords are a comment's signature, of its last text; none is not said.
func sealWords(e issues.Event) string {
	seal := e.Seal
	if n := len(e.History); n > 0 {
		seal = e.History[n-1].Seal
	}
	switch {
	case seal == nil || seal.State == issues.SealNone:
		return ""
	case seal.State == issues.SealGood && seal.Agent != "":
		return " (signed by the agent " + seal.Agent + ")"
	case seal.State == issues.SealGood:
		return " (signed)"
	case seal.State == issues.SealUnlisted:
		return " (signed, and " + seal.Why + ")"
	}
	return " (the signature is not valid: " + seal.Why + ")"
}

func writeThread(out io.Writer, th issues.Thread, s *issues.Schema, comments bool) {
	fmt.Fprintln(out, th.ShownTitle())
	fmt.Fprintln(out, headerLine(th))
	if lines := headLines(th, s); len(lines) > 0 {
		fmt.Fprintln(out)
		width := 0
		for _, l := range lines {
			width = max(width, len(l[0]))
		}
		for _, l := range lines {
			fmt.Fprintf(out, "%-*s  %s\n", width+1, l[0]+":", l[1])
		}
	}
	for _, e := range th.Events {
		switch {
		case e.Kind == "created":
			fmt.Fprintln(out)
			if e.Body == "" {
				fmt.Fprintln(out, "No description.")
			} else {
				fmt.Fprintln(out, e.Body)
			}
		case e.Kind == "comment" && comments:
			fmt.Fprintf(out, "\n--- %s\n%s\n", commentHead(e), e.Body)
		}
	}
}

func writeThreadMarkdown(out io.Writer, th issues.Thread, s *issues.Schema, comments bool) {
	title := th.ShownTitle()
	if th.Number != "" {
		title += " (" + th.Number + ")"
	}
	fmt.Fprintf(out, "# %s\n\n%s\n", title, headerLine(th))
	if lines := headLines(th, s); len(lines) > 0 {
		fmt.Fprint(out, "\n| field | value |\n|---|---|\n")
		for _, l := range lines {
			fmt.Fprintf(out, "| %s | %s |\n", l[0], strings.ReplaceAll(l[1], "|", `\|`))
		}
	}
	for _, e := range th.Events {
		switch {
		case e.Kind == "created" && e.Body != "":
			fmt.Fprintf(out, "\n%s\n", e.Body)
		case e.Kind == "comment" && comments:
			fmt.Fprintf(out, "\n## %s\n\n%s\n", commentHead(e), e.Body)
		}
	}
}

func newLog() *cobra.Command {
	var field, since string
	var js *jsonOut
	cmd := &cobra.Command{
		Use:     "log <id>",
		Aliases: []string{"history"},
		Short:   "Every change made to an issue: who, when, what",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			req := issues.LogReq{Name: args[0], Field: field}
			if since != "" {
				var err error
				if req.Since, err = parseSince(since, time.Now()); err != nil {
					return usageError{err}
				}
			}
			b, err := open(cmd, true)
			ctx := cmd.Context()
			if err != nil {
				return err
			}
			defer b.Close()
			entries, th, err := b.issues.Log(issues.Reading(ctx), req)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if js.on() {
				return js.write(out, entries)
			}
			tw := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)
			for _, e := range entries {
				fmt.Fprintf(tw, "%s\t%s\t%s\n", when(e.At), e.Author.Name, describe(e, th))
			}
			return tw.Flush()
		},
	}
	cmd.Flags().StringVar(&field, "field", "", "only the changes of this field")
	cmd.Flags().StringVar(&since, "since", "", "only the changes from this date (YYYY-MM-DD) or this long ago (36h, 7d)")
	js = addJSON(cmd, "render as JSON", jsonFields(issues.LogEntry{}), true)
	return cmd
}

var (
	daysAgo  = regexp.MustCompile(`^(\d+)d$`)
	whileAgo = regexp.MustCompile(`^(\d+)([dw])$`)
)

// parseWhen is the span a moment names: a date its day, a time its
// minute or second, a while ago (7d, 2w, 36h) its second.
func parseWhen(s string, now time.Time) (from, until time.Time, err error) {
	if t, err := time.ParseInLocation(time.DateOnly, s, time.Local); err == nil {
		return t, t.AddDate(0, 0, 1), nil
	}
	for _, f := range []struct {
		layout string
		d      time.Duration
	}{{"2006-01-02T15:04", time.Minute}, {"2006-01-02 15:04", time.Minute}, {"2006-01-02T15:04:05", time.Second}, {"2006-01-02 15:04:05", time.Second}} {
		if t, err := time.ParseInLocation(f.layout, s, time.Local); err == nil {
			return t, t.Add(f.d), nil
		}
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, t.Add(time.Second), nil
	}
	if m := whileAgo.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(m[1])
		if m[2] == "w" {
			n *= 7
		}
		t := now.AddDate(0, 0, -n)
		return t, t.Add(time.Second), nil
	}
	if d, err := time.ParseDuration(s); err == nil && d >= 0 {
		t := now.Add(-d)
		return t, t.Add(time.Second), nil
	}
	return time.Time{}, time.Time{}, fmt.Errorf("%q: a date (2026-10-01), a time (2026-10-01T14:30) or a while ago (36h, 7d)", s)
}

// parseAt is --at: the last second of the span named, so a date is the
// board at the end of that day.
func parseAt(s string, now time.Time) (time.Time, error) {
	_, until, err := parseWhen(s, now)
	return until.Add(-time.Second), err
}

// parseSince is a date, or a while before now: 36h, 7d.
func parseSince(s string, now time.Time) (time.Time, error) {
	if t, err := time.ParseInLocation(time.DateOnly, s, time.Local); err == nil {
		return t, nil
	}
	if m := daysAgo.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(m[1])
		return now.AddDate(0, 0, -n), nil
	}
	if d, err := time.ParseDuration(s); err == nil && d >= 0 {
		return now.Add(-d), nil
	}
	return time.Time{}, fmt.Errorf("--since %q: a date (2026-10-01) or a while ago (36h, 7d)", s)
}

// describe is what a change did, in a line.
func describe(e issues.LogEntry, th issues.Thread) string {
	switch e.Kind {
	case "created":
		return fmt.Sprintf("created %q", e.Title)
	case "comment":
		return "commented [" + commentRef(e.ID) + "]: " + excerpt(e.Body)
	case "edit":
		if len(th.Events) > 0 && e.Target == th.Events[0].ID {
			return "edited the description: " + excerpt(e.Body)
		}
		return "edited comment [" + commentRef(e.Target) + "]: " + excerpt(e.Body)
	case "title":
		return fmt.Sprintf("retitled %q → %q", e.Was, e.Title)
	case "state":
		return map[string]string{"open": "reopened", "closed": "closed"}[e.State]
	case "labels":
		var parts []string
		for _, l := range e.Added {
			parts = append(parts, "+"+l)
		}
		for _, l := range e.Removed {
			parts = append(parts, "-"+l)
		}
		return strings.Join(parts, " ")
	}
	return e.Kind
}

// excerpt is a text's first line, cut at 60 characters.
func excerpt(s string) string {
	line, _, more := strings.Cut(strings.TrimSpace(s), "\n")
	if r := []rune(line); len(r) > 60 {
		line, more = string(r[:59]), true
	}
	if more {
		line += "…"
	}
	return line
}

// writeJSON prints v as indented JSON.
func writeJSON(out io.Writer, v any) error {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
