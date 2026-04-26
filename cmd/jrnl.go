// SPDX-FileCopyrightText: Amolith <amolith@secluded.site>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package cmd

import (
	"git.secluded.site/lune/cmd/journal"
	"github.com/spf13/cobra"
)

var jrnlCmd = &cobra.Command{
	Use:     "jrnl [CONTENT]",
	Short:   "Shortcut for 'journal add'",
	GroupID: "shortcuts",
	RunE: func(cmd *cobra.Command, args []string) error {
		return journal.AddCmd.RunE(cmd, args)
	},
}

func init() {
	jrnlCmd.Flags().AddFlagSet(journal.AddCmd.Flags())
}
