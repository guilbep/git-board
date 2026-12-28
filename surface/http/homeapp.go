package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/guilbep/git-board/home"
)

// Home without a terminal or a page that is open (home/desktop.go): it says
// what is new by itself, and something has to stop it.

const (
	tellEvery    = 5 * time.Minute  // the rows, from the disk
	refreshEvery = 15 * time.Minute // the forges, as a page that is open does
)

// tell says what came, for as long as home runs.
func (s *homeServer) tell(every time.Duration) {
	var t home.Teller
	for {
		if r, err := s.look(s.ctx); err == nil {
			if lines := t.New(r); len(lines) > 0 {
				if err := s.o.Say(s.ctx, homeSays(lines)); err != nil {
					s.o.Log.Error("no notification", "error", err)
				}
			}
			if slices.ContainsFunc(r.Organizations, func(o home.OrganizationRow) bool { return time.Since(o.Refreshed) > refreshEvery }) {
				_ = s.refreshed("") // one that goes on already is as good
			}
		}
		select {
		case <-s.ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

// look are the rows once they are read.
func (s *homeServer) look(ctx context.Context) (home.Rows, error) {
	for again := true; ; again = false {
		r, err := s.rows(ctx, homeReq{Again: again})
		if err != nil || !r.Reading {
			return r.Rows, err
		}
		select {
		case <-ctx.Done():
			return home.Rows{}, ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// homeSays is one notification for all that came.
func homeSays(lines []string) string {
	const most = 3
	var out []string
	for _, l := range lines[:min(most, len(lines))] {
		out = append(out, home.Short(l))
	}
	if n := len(lines) - most; n > 0 {
		out = append(out, fmt.Sprintf("and %d more", n))
	}
	return strings.Join(out, "\n")
}

// stopHome is POST /api/home/stop: home ends, and the boards that it opened.
func (s *homeServer) stopHome(context.Context, struct{}) (struct{}, error) {
	if s.stop == nil {
		return struct{}{}, errors.New("this home does not stop from here")
	}
	time.AfterFunc(200*time.Millisecond, s.stop) // the answer goes first
	return struct{}{}, nil
}

// StopHome stops the home that runs for the folder. false: none does.
func StopHome(ctx context.Context, h *home.Home) (bool, error) {
	inst, ok := homeInstance(h)
	if !ok {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, inst.URL+"/api/home/stop", strings.NewReader("{}"))
	if err != nil {
		return false, err
	}
	req.Header.Set("Authorization", "Bearer "+inst.Secret)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return false, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return false, fmt.Errorf("home at %s answered %s", inst.URL, res.Status)
	}
	return true, nil
}

// homeInstance is what the server file says, of a home that runs.
func homeInstance(h *home.Home) (homeFile, bool) {
	_, file, err := h.Server()
	if err != nil {
		return homeFile{}, false
	}
	inst, err := readHome(file)
	return inst, err == nil && inst.Secret != "" && isRunning(inst.PID) && ownBoard(inst.URL)
}
