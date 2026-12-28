package insights

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
	"time"
)

// Each day's counts are those of replaying each issue to the end of that day.
func TestComputeAsDayByDay(t *testing.T) {
	t.Parallel()
	rnd := rand.New(rand.NewPCG(1, 2))
	start := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	when := func() time.Time { return start.Add(time.Duration(rnd.IntN(60*24)) * time.Hour) }
	values := []string{"status:a", "status:b", "status:c", "sprint:s", "other"}
	var issues []Issue
	for range 300 {
		is := Issue{Created: when()}
		for range rnd.IntN(8) {
			c := Change{At: when()}
			switch v := values[rnd.IntN(len(values))]; rnd.IntN(4) {
			case 0:
				c.Status = []string{"open", "closed"}[rnd.IntN(2)]
			case 1:
				c.Removed = []string{v}
			default:
				c.Added = []string{v}
			}
			is.Changes = append(is.Changes, c)
		}
		slices.SortStableFunc(is.Changes, func(a, b Change) int { return a.At.Compare(b.At) })
		issues = append(issues, is)
	}
	sp := &Sprint{Field: "sprint", Slug: "s", Start: start.AddDate(0, 0, 20), End: start.AddDate(0, 0, 34)}
	r := Compute(issues, Options{Field: "status", From: start.AddDate(0, 0, 10), To: start.AddDate(0, 0, 50), Sprint: sp})

	then := func(is Issue, day string) (state, bool) {
		d, err := time.Parse(dayFmt, day)
		if err != nil {
			t.Fatal(err)
		}
		end := d.AddDate(0, 0, 1)
		s := state{labels: map[string]bool{}, open: true}
		for _, c := range is.Changes {
			if c.At.Before(end) {
				for _, l := range c.Removed {
					delete(s.labels, l)
				}
				for _, l := range c.Added {
					s.labels[l] = true
				}
				if c.Status != "" {
					s.open = c.Status == "open"
				}
			}
		}
		return s, is.Created.Before(end)
	}
	all, open := map[string][]int{}, map[string][]int{}
	for i, day := range r.Days {
		for _, is := range issues {
			if s, ok := then(is, day); ok {
				v := s.value("status")
				if all[v] == nil {
					all[v], open[v] = make([]int, len(r.Days)), make([]int, len(r.Days))
				}
				all[v][i]++
				if s.open {
					open[v][i]++
				}
			}
		}
	}
	if !reflect.DeepEqual(r.All, all) || !reflect.DeepEqual(r.Open, open) {
		t.Errorf("all %v\nwant %v\nopen %v\nwant %v", r.All, all, r.Open, open)
	}
	scope, done := make([]int, len(r.Burnup.Days)), make([]int, len(r.Burnup.Days))
	for i, day := range r.Burnup.Days {
		for _, is := range issues {
			if s, ok := then(is, day); ok && s.labels["sprint:s"] {
				scope[i]++
				if !s.open {
					done[i]++
				}
			}
		}
	}
	if !slices.Equal(r.Burnup.Scope, scope) || !slices.Equal(r.Burnup.Done, done) {
		t.Errorf("scope %v, want %v; done %v, want %v", r.Burnup.Scope, scope, r.Burnup.Done, done)
	}
}
