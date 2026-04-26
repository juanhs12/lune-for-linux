// SPDX-FileCopyrightText: Amolith <amolith@secluded.site>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package note provides commands for managing Lunatask notes.
package note

import "github.com/spf13/cobra"

// Cmd is the parent command for note operations.
var Cmd = &cobra.Command{
	Use:     "note",
	Short:   "Manage notes",
	GroupID: "resources",
}

func init() {
	Cmd.AddCommand(AddCmd)
	Cmd.AddCommand(ListCmd)
	Cmd.AddCommand(NotebookListCmd)
	Cmd.AddCommand(ShowCmd)
	Cmd.AddCommand(ShowContentCmd)
	Cmd.AddCommand(UpdateCmd)
	Cmd.AddCommand(DeleteCmd)
}
