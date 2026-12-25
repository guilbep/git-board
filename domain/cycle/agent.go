package cycle

import (
	"fmt"
	"regexp"
	"strings"
)

// Agent is the coding agent that did an action for a person: its role (a
// planner, a coder, a reviewer) and its model. It is what the agent says
// of itself, not proof: a signed check result is.
type Agent struct {
	Role  string `json:"role"`
	Model string `json:"model,omitempty"`
}

// The metadata of an action's comment that name its agent.
const (
	AgentRole  = "agent:role"
	AgentModel = "agent:model"
)

var (
	agentRole  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
	agentModel = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@+-]{0,99}$`)
	agentLine  = regexp.MustCompile(`^(\S+)(?: \((\S+)\))?$`)
)

// NewAgent is the agent of a role and a model; nil for neither.
func NewAgent(role, model string) (*Agent, error) {
	switch {
	case role == "" && model == "":
		return nil, nil
	case role == "":
		return nil, fmt.Errorf("the agent's role goes with its model %q", model)
	case !agentRole.MatchString(role):
		return nil, fmt.Errorf("agent %q: a role in lower case, letters, digits and dashes, as reviewer", role)
	case model != "" && !agentModel.MatchString(model):
		return nil, fmt.Errorf("model %q: a model's id, with no space", model)
	}
	return &Agent{Role: role, Model: model}, nil
}

// String is an agent as a commit's Agent: trailer writes it: "coder", or
// "coder (model)".
func (a Agent) String() string {
	if a.Model == "" {
		return a.Role
	}
	return a.Role + " (" + a.Model + ")"
}

// ParseAgent reads String; nil for anything else.
func ParseAgent(s string) *Agent {
	m := agentLine.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return nil
	}
	a, err := NewAgent(m[1], m[2])
	if err != nil {
		return nil
	}
	return a
}

// AgentOf is the agent an action's comment names, nil for a person's.
func AgentOf(meta map[string]string) *Agent {
	a, err := NewAgent(meta[AgentRole], meta[AgentModel])
	if err != nil {
		return nil
	}
	return a
}
