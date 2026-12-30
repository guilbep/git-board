package cli

import (
	"io"
	"unicode/utf8"

	"github.com/guilbep/git-board/domain/issues"
)

// plainTerminal is a terminal that is shown text alone (issues.Plain): what a
// command prints holds titles and comments that anyone may have written. A
// file or a pipe gets every byte, and does not come through here.
type plainTerminal struct {
	to   io.Writer
	half []byte // the start of a character whose end is in the next write
}

func (p *plainTerminal) Write(b []byte) (int, error) {
	all := append(p.half, b...)
	end := len(all)
	for i := 1; i < utf8.UTFMax && i <= len(all); i++ {
		if c := all[len(all)-i]; utf8.RuneStart(c) {
			if !utf8.FullRune(all[len(all)-i:]) {
				end -= i
			}
			break
		}
	}
	p.half = append([]byte(nil), all[end:]...)
	if _, err := io.WriteString(p.to, issues.Plain(string(all[:end]))); err != nil {
		return 0, err
	}
	return len(b), nil
}
