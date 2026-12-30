package httpapi

import (
	"context"
	"fmt"
	"net/http"

	"github.com/guilbep/git-board/app"
)

// The checks' run (ADR 0001; docs/guide/configuration.md, Tests and
// checks): the base's checks at the head of the issue's branch, each
// result signed with this machine's key, in the background. It runs the
// branch's code: on loopback alone (localRoutes).

type checksReq struct {
	ID    string   `path:"id"`
	Names []string `json:"names"` // none: each check not proven at the head
	Red   bool     `json:"red"`   // at the commit that added the tests: they fail before the fix
}

type checksRes struct {
	Running []string `json:"running"`
	Commit  string   `json:"commit"`
}

// checkLog is GET /api/tests/log/{log}: a run's output, as its result names
// it. It is in the clone that ran it, and nowhere else.
func checkLog(ctx context.Context, r struct {
	Log string `path:"log"`
}) (app.CheckLog, error) {
	return board(ctx).CheckLog(ctx, r.Log)
}

// runChecks is POST /api/issues/{id}/tests/run: 202 at once, then a
// "checks" event after each check ends, and one with the step done when
// the run ends. The cycle's read shows the new verdicts.
// ponytail: one run per server, as v1: two runs append to one notes ref.
func (s *Server) runChecks(ctx context.Context, r checksReq) (Reply, error) {
	if err := runsCode(ctx, "the checks are run"); err != nil {
		return Reply{}, err
	}
	run, err := board(ctx).PrepareIssueChecks(ctx, r.ID, r.Names, r.Red)
	if err != nil {
		return Reply{}, err
	}
	s.checksMu.Lock()
	if s.checksOn != "" {
		s.checksMu.Unlock()
		return Reply{}, &app.Error{Class: app.Busy, Err: fmt.Errorf("the checks of %s run: try again once they end", s.checksOn)}
	}
	id := run.Issue // the whole id: the request's may be a prefix
	s.checksOn = id
	s.checksMu.Unlock()
	go func() {
		// the server's context, not the request's (it answered)
		ctx := context.WithValue(s.base, logKey{}, s.log)
		_, err := run.Run(ctx, func(name string, res app.CheckResult, err error) {
			st := Step{Name: name, State: res.Verdict}
			if err != nil {
				st.State, st.Line = "failed", err.Error()
			}
			s.publish(ctx, Event{Kind: "checks", ID: id, Step: &st})
		})
		s.checksMu.Lock()
		s.checksOn = ""
		s.checksMu.Unlock()
		// Line: the run's note on its proofs, "" when they reached origin
		end := Event{Kind: "checks", ID: id, Step: &Step{State: "done", Line: run.Pushed}}
		if err != nil {
			end.Error = err.Error()
			s.log.Error("checks failed", "issue", id, "error", err)
		}
		// no By: the page that asked listens for its own run's end
		s.publish(ctx, end)
	}()
	return Reply{Status: http.StatusAccepted, Body: checksRes{Running: run.Names, Commit: run.Commit}}, nil
}
