package app

import (
	"bytes"
	"encoding/gob"
	"fmt"

	"github.com/guilbep/git-board/forge"
)

// Looked is what a look at one board's sync found, for a program that asks
// one question about many boards (git board home sync): each look and each
// sync is a process of its own, and a person can take their time between.
type Looked struct {
	Sends   bool     `json:"sends"`   // it writes on a forge or on the Project
	Lines   []string `json:"lines"`   // Sending.Lines, without the first
	Details []string `json:"details"` // each write
	Promise []byte   `json:"promise"` // for Promised
}

// Look is the summary as Looked.
func (s *Sending) Look() (Looked, error) {
	out := Looked{Sends: !s.Nothing(), Lines: []string{}, Details: []string{}}
	if lines := s.Lines(); len(lines) > 0 {
		out.Lines = lines[1:]
	}
	if s.Unknown != "" {
		out.Lines = append(out.Lines, "  what it sends can't be listed: "+PlainLine(s.Unknown))
	}
	out.Details = append(out.Details, s.Details()...)
	p := promise{ID: s.ID, Unknown: s.Unknown, Left: s.Left, Public: s.public, Keys: s.keys, Told: s.told, Counted: s.counted, Unread: s.unread}
	for _, f := range s.Forges {
		p.Forges = append(p.Forges, promisedForge{f.key, f.Name, f.Kind, f.Project, f.Visibility, f.Held})
	}
	var data bytes.Buffer
	err := gob.NewEncoder(&data).Encode(p) // not JSON: the keys are no text
	out.Promise = data.Bytes()
	return out, err
}

// promise is what of a Sending the run after the yes reads: which writes were
// shown, and who could read each forge.
type promise struct {
	ID, Unknown                 string
	Forges                      []promisedForge
	Left                        []SendingLeft
	Public                      map[string]forge.Visibility
	Keys, Told, Counted, Unread map[string]bool
}

type promisedForge struct {
	Key, Name, Kind, Project string
	Visibility               forge.Visibility
	Held                     int
}

// Promised is the Sending of a Looked's Promise: the run it is given to sends
// what that look showed, and nothing newer.
func Promised(data []byte) (*Sending, error) {
	var p promise
	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&p); err != nil {
		return nil, fmt.Errorf("no look at a sync: %w", err)
	}
	if p.ID == "" {
		return nil, usage(fmt.Errorf("no look at a sync"))
	}
	s := NewSending() // gob leaves out an empty map
	s.ID, s.Unknown, s.Left = p.ID, p.Unknown, append(s.Left, p.Left...)
	for k, v := range p.Public {
		s.public[k] = v
	}
	for to, from := range map[*map[string]bool]map[string]bool{&s.keys: p.Keys, &s.told: p.Told, &s.counted: p.Counted, &s.unread: p.Unread} {
		if from != nil {
			*to = from
		}
	}
	for _, f := range p.Forges {
		s.Forges = append(s.Forges, &SendingForge{key: f.Key, Name: f.Name, Kind: f.Kind, Project: f.Project, Visibility: f.Visibility, Held: f.Held, Writes: []SendingWrite{}})
	}
	return s, nil
}
