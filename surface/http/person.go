package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/kernel"
)

// Who writes behind a proxy that asks people to log in (--login-header). The
// proxy names each request's login, and each login writes as the person of the
// board that they chose, once. Which one is kept beside the clone's board.me,
// in this server's clone alone: a login is nobody else's to read.
//
// They choose among the board's people, as in any clone: those whom the proxy
// lets in trust each other. The log says who chose whom.

type persons struct {
	header string
	file   string

	mu sync.Mutex
	of map[string]kernel.ID // by login
}

type loginKey struct{}

var errNoLogin = &coded{code: "no-login", status: http.StatusForbidden, err: errors.New("the proxy did not say who logged in")}

func readPersons(header, gitDir string) (*persons, error) {
	if gitDir == "" {
		return nil, errors.New("--login-header needs a git repository: it is where git-board keeps who each login writes as")
	}
	p := &persons{header: header, file: filepath.Join(gitDir, "git-board", "logins.json"), of: map[string]kernel.ID{}}
	data, err := os.ReadFile(p.file)
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &p.of)
	}
	if err != nil {
		return nil, fmt.Errorf("who each login writes as: %s: %w", p.file, err)
	}
	if p.of == nil {
		p.of = map[string]kernel.ID{}
	}
	return p, nil
}

func (p *persons) who(login string) kernel.ID {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.of[login]
}

func (p *persons) set(login string, id kernel.ID) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	was, had := p.of[login]
	p.of[login] = id
	data, err := json.MarshalIndent(p.of, "", "  ")
	if err == nil {
		err = os.MkdirAll(filepath.Dir(p.file), 0o755)
	}
	if err == nil {
		err = os.WriteFile(p.file+".new", data, 0o600)
	}
	if err == nil {
		err = os.Rename(p.file+".new", p.file)
	}
	if err != nil {
		if delete(p.of, login); had {
			p.of[login] = was
		}
	}
	return err
}

// withLogin names the request's login, and refuses the API to one without:
// the proxy did not do its work.
func (s *Server) withLogin(next http.Handler) http.Handler {
	if s.persons == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		names := r.Header.Values(s.persons.header)
		if len(names) != 1 || strings.TrimSpace(names[0]) == "" {
			if !strings.HasPrefix(r.URL.Path, "/api/") { // the page's files: the same for all
				next.ServeHTTP(w, r)
				return
			}
			writeError(w, r, logOf(r.Context()), errNoLogin)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), loginKey{}, strings.TrimSpace(names[0]))))
	})
}

// as is the board for who asks: b itself, but for a login of a proxy.
func (s *Server) as(ctx context.Context, b *app.Board) *app.Board {
	if a := accessOf(ctx); a != nil {
		return b.As(a.person, func(context.Context, kernel.ID) error {
			return forbidden(errors.New("your login at the forge says who you are"))
		})
	}
	login, ok := ctx.Value(loginKey{}).(string)
	if s.persons == nil || !ok {
		if g, _ := ctx.Value(codeKey{}).(codeGate); !g.here {
			return b.Unsigned() // another machine writes as this person, and never with their key
		}
		return b
	}
	return b.As(s.persons.who(login), func(ctx context.Context, id kernel.ID) error {
		if err := s.persons.set(login, id); err != nil {
			return err
		}
		s.log.LogAttrs(ctx, slog.LevelInfo, "a login writes as", slog.String("login", login), slog.String("person", string(id)))
		return nil
	})
}
