package cycle

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/guilbep/git-board/domain/issues"
)

// Which decisions of a thread count, by their signatures (docs/spec/forge.md,
// Signed changes).

// Uncounted is a decision on the issue that does not count: whose, what, and
// why.
type Uncounted struct {
	ID   string    `json:"id"`
	By   string    `json:"by"`
	What string    `json:"what"`
	Why  string    `json:"why"`
	At   time.Time `json:"at"`
}

// Decision is what a text's metadata decides, in words; "" for nothing: a
// comment, a run, a line comment.
func Decision(meta map[string]string) string {
	switch {
	case meta["plan:approve"] != "":
		return "approval of the plan"
	case meta["plan:return"] != "":
		return "return of the plan"
	case meta["signoff:status"] != "":
		return "sign-off"
	case meta["verify:return"] != "":
		return "return of the work"
	case meta["spec:verdict"] == "approve":
		return "approval of the description"
	case meta["spec:verdict"] != "":
		return "request for changes of the description"
	case meta["intent:criteria"] != "":
		return "acceptance without criteria"
	case meta["review:state"] == "APPROVE":
		return "approval of the change"
	case meta["review:state"] == "REQUEST_CHANGES":
		return "request for changes"
	case meta["security:look"] != "":
		return "security look"
	case meta["security:state"] == "accepted" || meta["security:state"] == "fixed":
		return "answer to a security finding"
	}
	return ""
}

var decisionKeys = []string{"plan:approve", "plan:return", "plan:commit", "plan:solo", "signoff:status", "signoff:commit", "signoff:why", "verify:return",
	"spec:verdict", "spec:on", "intent:criteria", "review:state", "review:commit", "security:look", "security:state", "security:commit", AgentRole, AgentModel}

// SetsRisk says a change of labels sets the risk.
func SetsRisk(labels []string) bool {
	return slices.ContainsFunc(labels, func(l string) bool { return strings.HasPrefix(l, "risk:") })
}

// counts says a decision with this signature counts. Where the project does
// not ask for signatures, an unsigned one does, and so does one by a key that
// the project does not list: its author could have left the signature out.
func counts(s *issues.Seal, required bool) bool {
	if required {
		return s != nil && s.State == issues.SealGood
	}
	return s == nil || s.State != issues.SealBad
}

func why(e issues.Event) string {
	switch {
	case e.Pulled:
		return "it was given on the forge, without a signature"
	case e.Seal == nil || e.Seal.State == issues.SealNone:
		return "it is not signed"
	}
	return e.Seal.Why
}

// counted is the thread's events as the cycle reads them: the decisions that
// count, everything else as it is, and the ones left out. risk is the class
// that a person set, for a project that asks for signatures.
func counted(th issues.Thread, required bool) (events []issues.Event, left []Uncounted, risk string) {
	events = th.Events
	if required {
		for _, e := range th.Gone {
			if Decision(e.Made) != "" && counts(e.Seal, true) && !(counts(e.Taken.Seal, true) && e.Taken.Author.ID == e.Author.ID) {
				events = append(slices.Clip(events), e)
			}
		}
		if len(events) > len(th.Events) {
			slices.SortStableFunc(events, func(a, b issues.Event) int { return cmp.Compare(a.Place, b.Place) })
		}
	} else if !slices.ContainsFunc(events, func(e issues.Event) bool { return e.Seal != nil }) {
		return events, nil, ""
	}
	events = slices.Clone(events)
	out := func(e issues.Event, what string) {
		left = append(left, Uncounted{ID: e.ID, By: cmp.Or(e.Author.Login, e.Author.Name), What: what, Why: why(e), At: e.At})
	}
	for i := range events {
		e := &events[i]
		if e.Kind == "labels" && SetsRisk(slices.Concat(e.Added, e.Removed)) {
			if person := e.Seal == nil || e.Seal.Agent == ""; !person || !counts(e.Seal, required) {
				if required {
					why := *e
					if !person {
						why.Seal = &issues.Seal{Why: "it is signed by the agent " + e.Seal.Agent + ", and a person sets it"}
					}
					out(why, "risk")
				}
				continue
			}
			risk = ""
			for _, l := range e.Added {
				if v, ok := strings.CutPrefix(l, "risk:"); ok {
					risk = v
				}
			}
			continue
		}
		if e.Kind != "comment" && e.Kind != "created" || !required && e.Seal == nil {
			continue
		}
		if what := Decision(e.Made); what != "" && !counts(e.Seal, required) {
			out(*e, what)
			e.Meta, e.Review = nil, nil
			continue
		}
		meta := maps.Clone(e.Made)
		for _, m := range e.MetaHistory {
			good := counts(m.Seal, required) && (!required || m.Author.ID == e.Author.ID)
			for k, v := range m.Meta {
				if !good && slices.Contains(decisionKeys, k) {
					continue
				}
				if meta == nil {
					meta = map[string]string{}
				}
				meta[k] = v
			}
		}
		if e.Seal != nil && e.Seal.Agent != "" && meta != nil && AgentOf(meta) == nil {
			meta[AgentRole] = e.Seal.Agent
		}
		e.Meta = meta
		if r := e.Review; r != nil && r.State != meta["review:state"] {
			x := *r
			x.State, x.Commit = meta["review:state"], meta["review:commit"]
			e.Review = &x
		}
	}
	return events, left, risk
}
