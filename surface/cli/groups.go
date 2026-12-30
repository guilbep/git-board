package cli

import (
	"strings"

	"github.com/spf13/cobra"
)

// groups are the commands as --help lists them: what a person does every
// day first. A command that is in none is a mistake (groups_test.go).
var groups = []struct{ title, commands string }{
	{"Every day", "ls show new set move comment close status sync"},
	{"One issue", "get edit reopen delete undo log diff branch follow unfollow"},
	{"The whole board", "view tui serve home sprint insights labels state"},
	{"Share it", "fetch pull push copy forge project library"},
	{"Release", "release deploy verify cycle"},
	{"Set it up", "init me config lint keys numbers datastore export import reset"},
}

func init() { cobra.EnableCommandSorting = false } // by use, not by letter

// addGroups puts each command in its group, in the group's order.
func addGroups(root *cobra.Command) {
	for _, g := range groups {
		root.AddGroup(&cobra.Group{ID: g.title, Title: g.title + ":"})
		for name := range strings.FieldsSeq(g.commands) {
			for _, c := range root.Commands() {
				if c.Name() == name {
					c.GroupID = g.title
					root.RemoveCommand(c)
					root.AddCommand(c) // last: the help keeps the order they were added in
					break
				}
			}
		}
	}
	last := groups[len(groups)-1].title
	root.SetHelpCommandGroupID(last) // cobra adds these two when it runs
	root.SetCompletionCommandGroupID(last)
}
