package home

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

// TmuxPanes are the folders that tmux's panes are in, one question for all
// of them; none without tmux.
func TmuxPanes(ctx context.Context) []string {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "tmux", "list-panes", "-a", "-F", "#{pane_current_path}").Output()
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSpace(string(out)), "\n")
}
