package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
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
		on := home.Notifies(s.o.Notify)
		if !on && !s.o.Notify {
			t = home.Teller{} // turned on again, it says what comes after that
		} else if r, err := s.look(s.ctx); err == nil {
			if lines := t.New(r); on && len(lines) > 0 {
				if err := s.say(lines); err != nil {
					s.o.Log.Error("no notification", "error", err)
				}
			}
			if home.RefreshesAlone() && slices.ContainsFunc(r.Organizations, func(o home.OrganizationRow) bool { return time.Since(o.Refreshed) > refreshEvery }) {
				_ = s.refreshed("") // one that goes on already is as good
			}
		}
		select {
		case <-s.ctx.Done():
			return
		case <-s.wake:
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

// say is one notification for all that came.
func (s *homeServer) say(all []home.Told) error {
	issue := ""
	if len(all) == 1 {
		issue = all[0].Issue
	}
	return s.o.Say(s.ctx, homeSays(all), issue)
}

func homeSays(all []home.Told) string {
	const most = 3
	var out []string
	for _, t := range all[:min(most, len(all))] {
		out = append(out, home.Short(t.Line))
	}
	if n := len(all) - most; n > 0 {
		out = append(out, fmt.Sprintf("and %d more", n))
	}
	return strings.Join(out, "\n")
}

type refreshAloneReq struct {
	Alone bool `json:"alone"`
}

// refreshAlone is PUT /api/home/refresh: the switch of the 15 minutes, for the
// page and for the app.
func refreshAlone(ctx context.Context, r refreshAloneReq) (struct{}, error) {
	return struct{}{}, home.RefreshAlone(ctx, r.Alone)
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

// HomeApp says that the home that runs for the folder is the app's, and of which
// build: one from a terminal is not the app's to stop.
func HomeApp(h *home.Home) (build string, ok bool) {
	inst, ok := homeInstance(h)
	return inst.Build, ok && inst.Build != ""
}

// AtIssue is the address of HomeRunning, to open at an issue of the list, or at
// what is new for "".
func AtIssue(address, issue string) string {
	if issue == "" {
		return address + "&to=today"
	}
	return address + "&to=" + url.QueryEscape("issue/"+url.PathEscape(issue))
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
