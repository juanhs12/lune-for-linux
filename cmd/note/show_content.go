// SPDX-FileCopyrightText: Amolith <amolith@secluded.site>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package note

import (
	"fmt"
	"strings"

	"git.secluded.site/lune/internal/db"
	"github.com/spf13/cobra"
)

// ShowContentCmd displays a note's content by ID.
var ShowContentCmd = &cobra.Command{
	Use:   "show-content ID",
	Short: "Show note content",
	Long: `Retrieve and print the content of a note from your local database.

Requires master password configuration and local DB support enabled.`,
	Args:         cobra.ExactArgs(1),
	RunE:         runShowContent,
	SilenceUsage: true,
}

func runShowContent(cmd *cobra.Command, args []string) error {
	idInput := args[0]
	id := db.CompleteID(idInput)

	content, err := db.GetNoteContent(id)
	if err != nil {
		return err
	}

	// Replace literal '\n' sequences with real newlines, and literal '\\' with spaces
	formattedContent := strings.ReplaceAll(content, "\\n", "\n")
	formattedContent = strings.ReplaceAll(formattedContent, "\\\\", " ")

	fmt.Fprintln(cmd.OutOrStdout(), formattedContent)
	return nil
}
