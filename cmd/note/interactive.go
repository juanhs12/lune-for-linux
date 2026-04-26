// SPDX-FileCopyrightText: Amolith <amolith@secluded.site>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package note

import (
	"git.secluded.site/go-lunatask"
	"git.secluded.site/lune/internal/db"
	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"
)

func runUpdateInteractive(cmd *cobra.Command, note *lunatask.Note, builder *lunatask.NoteUpdateBuilder) error {
	name := ""
	dbName, _ := db.EnrichTask(note.ID)
	if dbName != "" {
		name = dbName
	}
	if name == "" {
		name = "Unnamed Note"
	}

	dateStr := ""
	if note.DateOn != nil {
		dateStr = note.DateOn.Time.Format("2006-01-02")
	}

	notebookID := ""
	if note.NotebookID != nil {
		notebookID = *note.NotebookID
	}

	form := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().Title("Note Name").Value(&name),
			huh.NewInput().Title("Date (YYYY-MM-DD)").Value(&dateStr),
			huh.NewInput().Title("Notebook ID").Value(&notebookID),
		),
	)
	
	if err := form.Run(); err != nil {
		return err
	}

	builder.WithName(name)
	if notebookID != "" {
		resolvedNotebookID := db.CompleteID(notebookID)
		builder.InNotebook(resolvedNotebookID)
	}
	
	return nil
}
