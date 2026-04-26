// SPDX-FileCopyrightText: Amolith <amolith@secluded.site>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package note

import (
	"fmt"

	"git.secluded.site/go-lunatask"
	"git.secluded.site/lune/internal/client"
	"git.secluded.site/lune/internal/config"
	"git.secluded.site/lune/internal/db"
	"git.secluded.site/lune/internal/ui"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/lipgloss/table"
	"github.com/spf13/cobra"
)

// NotebookListCmd lists notebooks extracted from notes.
var NotebookListCmd = &cobra.Command{
	Use:   "notebook-list",
	Short: "List notebooks found in notes",
	Long:  `List all notebooks identified in your notes with their names and IDs.`,
	RunE:  runNotebookList,
}

func runNotebookList(cmd *cobra.Command, _ []string) error {
	apiClient, err := client.New()
	if err != nil {
		return err
	}

	notes, err := ui.Spin("Fetching notes…", func() ([]lunatask.Note, error) {
		return apiClient.ListNotes(cmd.Context(), nil)
	})
	if err != nil {
		return err
	}

	cfg, _ := config.Load()
	
	// Map to store unique notebooks: ID -> Name
	notebooks := make(map[string]string)
	
	for _, n := range notes {
		if n.NotebookID != nil {
			id := *n.NotebookID
			if _, exists := notebooks[id]; !exists {
				// Determine name
				name := id
				if cfg != nil {
					if nb := cfg.NotebookByID(id); nb != nil {
						name = nb.Name
					} else if cfg.Experimental.LocalDB {
						if dbName, _ := db.EnrichTask(id); dbName != "" {
							name = dbName
						}
					}
				}
				notebooks[id] = name
			}
		}
	}

	if len(notebooks) == 0 {
		fmt.Fprintln(cmd.OutOrStdout(), "No notebooks found")
		return nil
	}

	rows := make([][]string, 0)
	for id, name := range notebooks {
		rows = append(rows, []string{id[:8], name})
	}

	tbl := table.New().
		Headers("ID", "NAME").
		Rows(rows...).
		StyleFunc(func(row, col int) lipgloss.Style {
			if row == table.HeaderRow {
				return ui.TableHeaderStyle()
			}
			return lipgloss.NewStyle()
		}).
		Border(ui.TableBorder())

	fmt.Fprintln(cmd.OutOrStdout(), tbl.Render())
	return nil
}
