package httpapi

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/guilbep/git-board/home"
)

// Who home answers (ADR 0010, section 6): every user of this computer
// reaches its port, and only the one who started it gets an answer.
//
//   - A program of theirs reads the home's secret in its server file, and
//     sends it. It is made anew at each start.
//   - Their browser is opened on an address with a code that works once,
//     for a short time. The page gives it back for a session: a cookie that
//     no script reads, and a key that the page keeps. Neither is enough
//     alone: a browser sends its cookies to every port of this computer,
//     and the key is read by pages of this port alone.
//
// One browser has a session at a time. A code used twice ends it: one of
// the two was not the person.

// codeLasts is how long the code of an address works.
const codeLasts = 2 * time.Minute

// homeKeyHeader carries the page's key.
const homeKeyHeader = "X-Git-Board-Home"

var (
	errNoSession = notConnected("home answers the browser that it opened, and no other: run git board home again")
	errOldCode   = notConnected("this address is too old: run git board home again")
	errUsedCode  = notConnected("this address was used already. If that was not you, it was another user of this computer. Home has closed to both: run git board home again")
)

func notConnected(why string) error {
	return &coded{code: "not-connected", status: http.StatusUnauthorized, err: errors.New(why)}
}

type door struct {
	secret string // the server file's

	mu          sync.Mutex
	code        string // the last one made
	until       time.Time
	used        bool
	cookie, key string // the session's; "" for none
}

func newDoor() *door { return &door{secret: rand.Text()} }

func same(got, want string) bool {
	return want != "" && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

// invite makes a code, the only one that works from now on.
func (d *door) invite() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.code, d.until, d.used = rand.Text(), time.Now().Add(codeLasts), false
	return d.code
}

// enter gives a session for a code, in place of the one before.
func (d *door) enter(code string) (cookie, key string, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case !same(code, d.code) || time.Now().After(d.until):
		return "", "", errOldCode
	case d.used:
		d.cookie, d.key = "", ""
		return "", "", errUsedCode
	}
	d.used, d.cookie, d.key = true, rand.Text(), rand.Text()
	return d.cookie, d.key, nil
}

// owner says that the request has the server file's secret.
func (d *door) owner(r *http.Request) bool {
	got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return ok && same(got, d.secret)
}

func (d *door) session(r *http.Request) bool {
	c, err := r.Cookie(cookieOf(r))
	if err != nil {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return same(c.Value, d.cookie) && same(r.Header.Get(homeKeyHeader), d.key)
}

// cookieOf is the cookie's name: two homes of one computer have a port each,
// and one jar.
func cookieOf(r *http.Request) string {
	_, port, _ := net.SplitHostPort(r.Host)
	return "git-board-home-" + cmp.Or(port, "80")
}

// known answers next to the person who started home.
func (d *door) known(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !d.owner(r) && !d.session(r) {
			writeError(w, r, logOf(r.Context()), errNoSession)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// enter is POST /api/home/enter: a session for the code of an address.
func (s *homeServer) enter(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil {
		writeError(w, r, logOf(r.Context()), invalid("code", errors.New("the body is {code}")))
		return
	}
	cookie, key, err := s.door.enter(req.Code)
	if err != nil {
		if errors.Is(err, errUsedCode) {
			s.o.Log.Warn("the page's address was used twice: home has closed to both")
		}
		writeError(w, r, logOf(r.Context()), err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookieOf(r), Value: cookie, Path: "/api/home", HttpOnly: true, SameSite: http.SameSiteStrictMode})
	writeJSON(w, r, http.StatusOK, map[string]string{"key": key})
}

// invited is what a second git board home is told.
type invited struct {
	Folder string `json:"folder"`
	Code   string `json:"code"`
}

// code is POST /api/home/code, for the secret alone: a session can't make
// itself another.
func (s *homeServer) code(w http.ResponseWriter, r *http.Request) {
	if !s.door.owner(r) {
		writeError(w, r, logOf(r.Context()), errNoSession)
		return
	}
	folder, _, err := s.o.Home.Server()
	if err != nil {
		writeError(w, r, logOf(r.Context()), err)
		return
	}
	writeJSON(w, r, http.StatusOK, invited{folder, s.door.invite()})
}

// pageAt is the address to open once. The code is after the #, which a
// browser sends to no server.
func pageAt(at, code string) string { return at + homePage + "#/code=" + code }

// homeFile is what home's server file holds.
type homeFile struct {
	Instance
	Secret string `json:"secret"`
	Build  string `json:"build,omitempty"` // of the app: HomeOptions.Build
}

// writeHome writes a file that its owner alone reads, whatever was there.
func writeHome(file string, inst homeFile) error {
	data, err := json.Marshal(inst)
	if err != nil {
		return err
	}
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o700); err != nil { // it may be there already
		return err
	}
	if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

// readHome reads it, unless another user could have read or written it.
func readHome(file string) (homeFile, error) {
	var inst homeFile
	for _, path := range []string{filepath.Dir(file), file} {
		st, err := os.Lstat(path)
		if err != nil {
			return inst, err
		}
		if runtime.GOOS != "windows" && st.Mode().Perm()&0o077 != 0 { // Windows has no such bits
			return inst, fmt.Errorf("%s is open to other users", path)
		}
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return inst, err
	}
	return inst, json.Unmarshal(data, &inst)
}

// HomeRunning is the address that opens the page once, where a home runs
// for the folder already.
func HomeRunning(ctx context.Context, h *home.Home) (string, bool) {
	folder, _, err := h.Server()
	if err != nil {
		return "", false
	}
	inst, ok := homeInstance(h)
	if !ok {
		return "", false
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, inst.URL+"/api/home/code", nil)
	if err != nil {
		return "", false
	}
	req.Header.Set("Authorization", "Bearer "+inst.Secret)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", false
	}
	defer res.Body.Close()
	var got invited
	ok = res.StatusCode == http.StatusOK && json.NewDecoder(res.Body).Decode(&got) == nil && got.Folder == folder && got.Code != ""
	return pageAt(inst.URL, got.Code), ok
}

// keepHome writes the server file, and answers how to remove it. Without
// one home works, and a second git board home does not find it.
func (s *homeServer) keepHome(at string) (remove func()) {
	_, file, err := s.o.Home.Server()
	if err == nil {
		err = writeHome(file, homeFile{Instance{URL: at, PID: os.Getpid()}, s.door.secret, s.o.Build})
	}
	if err != nil {
		s.o.Log.LogAttrs(s.ctx, slog.LevelWarn, "another git board home won't find this one", slog.String("error", err.Error()))
		return func() {}
	}
	return func() { _ = os.Remove(file) }
}
