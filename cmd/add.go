// SPDX-FileCopyrightText: Amolith <amolith@secluded.site>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package cmd

import (
	"git.secluded.site/lune/cmd/task"
	"github.com/spf13/cobra"
)

var addCmd = &cobra.Command{
	Use:     "add NAME",
	Short:   "Shortcut for 'task add'",
	GroupID: "shortcuts",
	Args:    cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return task.AddCmd.RunE(cmd, args)
	},
}

func init() {
	addCmd.Flags().AddFlagSet(task.AddCmd.Flags())
}
