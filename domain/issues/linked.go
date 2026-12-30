package issues

import (
	"context"
	"slices"
	"strings"
)

// Linked is an issue that an issue field names, or one that names this issue
// in its own: Value as written (#12, GB-7, an id, an address). ID is empty
// where no issue here has that name, or several have.
type Linked struct {
	Value  string `json:"value"`
	ID     string `json:"id,omitempty"`
	Number string `json:"number,omitempty"` // the project's, else ""
	Title  string `json:"title,omitempty"`
	Status string `json:"status,omitempty"`
}

// LinkedIssues are an issue's links through the board's issue fields, by
// field: Out, the issues it names (its parent, what blocks it); In, those that
// name it (its sub-issues, what waits for it).
type LinkedIssues struct {
	Out map[string][]Linked `json:"out"`
	In  map[string][]Linked `json:"in"`
}

// inverses is what an issue is to those that name it in a field.
var inverses = map[string]string{"parent": "Sub-issues", "blocked-by": "Blocks", "blocks": "Blocked by", "depends-on": "Needed by", "duplicate-of": "Duplicates"}

// Inverse names the other side of an issue field: Sub-issues, for parent.
func Inverse(field string) string {
	if s, ok := inverses[field]; ok {
		return s
	}
	return "Named in " + field
}

// Linked reads them in one pass over the list. A name is looked up as every
// command does it (FindIn), and only one that may be this issue's.
func (s *Service) Linked(ctx context.Context, name string) (LinkedIssues, error) {
	id, err := s.Resolve(Reading(ctx), name)
	if err != nil {
		return LinkedIssues{}, err
	}
	all, err := s.List(ctx, ListReq{})
	if err != nil {
		return LinkedIssues{}, err
	}
	at := slices.IndexFunc(all, func(is Issue) bool { return is.ID == string(id) })
	if at < 0 {
		return LinkedIssues{}, ErrNotFound
	}
	fields := s.Schema.issueFields(all)
	if len(fields) == 0 {
		return linkedIn(nil, all[at], nil, nil), nil
	}
	return linkedIn(all, all[at], fields, s.sites(ctx)), nil
}

func linkedIn(all []Issue, me Issue, fields map[string]bool, sites []Site) LinkedIssues {
	res := LinkedIssues{Out: map[string][]Linked{}, In: map[string][]Linked{}}
	seen := map[string]Issue{} // a name -> the issue it gives, none: zero
	find := func(v string) Issue {
		is, ok := seen[v]
		if !ok {
			is, _, _ = FindIn(all, sites, v, 7)
			seen[v] = is
		}
		return is
	}
	link := func(v string, is Issue) Linked {
		return Linked{Value: v, ID: is.ID, Number: is.Number, Title: is.ShownTitle(), Status: is.Status}
	}
	for _, l := range me.Labels {
		if f, v, _ := strings.Cut(l, ":"); fields[f] {
			res.Out[f] = append(res.Out[f], link(v, find(v)))
		}
	}
	for _, is := range all {
		if is.ID == me.ID {
			continue
		}
		for _, l := range is.Labels {
			if f, v, _ := strings.Cut(l, ":"); fields[f] && mayName(v, me) && find(v).ID == me.ID {
				res.In[f] = append(res.In[f], link(v, is))
			}
		}
	}
	for _, ls := range res.In {
		slices.SortFunc(ls, func(a, b Linked) int { return strings.Compare(a.ID, b.ID) })
	}
	return res
}

// issueFields are the fields whose values are issues: those the schema says,
// and those whose labels show it.
func (s *Schema) issueFields(all []Issue) map[string]bool {
	values := map[string][]string{}
	for name := range s.Fields {
		values[name] = nil
	}
	seen := map[string]bool{}
	for _, is := range all {
		for _, l := range is.Labels {
			if f, v, ok := strings.Cut(l, ":"); ok && !seen[l] {
				seen[l] = true
				values[f] = append(values[f], v)
			}
		}
	}
	res := map[string]bool{}
	for name, vs := range values {
		if s.TypeOf(name, vs) == TypeIssue {
			res[name] = true
		}
	}
	return res
}

// mayName says cheaply that a name could be this issue's: FindIn, which reads
// the whole list, then says whether it is.
func mayName(v string, is Issue) bool {
	if IsAddress(v) {
		if strings.Contains(v, shortID(is.ID)) {
			return true
		}
		a, err := ParseAddress(v)
		if err != nil {
			return false
		}
		v = a.Name
	}
	n := strings.TrimPrefix(v, "#")
	return n != "" && (is.HasForgeNumber(n) || is.Number != "" && (strings.EqualFold(is.Number, n) || strings.HasSuffix(is.Number, "-"+n)) ||
		len(n) >= 7 && strings.HasPrefix(is.ID, strings.ToLower(n)))
}
