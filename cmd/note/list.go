// SPDX-FileCopyrightText: Amolith <amolith@secluded.site>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package note

import (
	"encoding/json"
	"errors"
	"fmt"

	"git.secluded.site/go-lunatask"
	"git.secluded.site/lune/internal/client"
	"git.secluded.site/lune/internal/completion"
	"git.secluded.site/lune/internal/config"
	"git.secluded.site/lune/internal/db"
	"git.secluded.site/lune/internal/ui"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/lipgloss/table"
	"github.com/spf13/cobra"
)

type enrichedNote struct {
	lunatask.Note
	Name string `json:"name,omitempty"`
}

// ListCmd lists notes. Exported for potential use by shortcuts.
var ListCmd = &cobra.Command{
	Use:     "list",
	Short:   "List notes",
	Long: `List notes from Lunatask.

Proactive Features:
  - Local Database Enrichment: Retrieves real note and notebook names 
    from your local database using your master password.
  - Organized View: Shows notes grouped by their original notebooks.`,
	RunE:         runList,
	SilenceUsage: true,
}

func init() {
	ListCmd.Flags().StringP("notebook", "b", "", "Filter by notebook key")
	ListCmd.Flags().String("source", "", "Filter by source")
	ListCmd.Flags().String("source-id", "", "Filter by source ID")
	ListCmd.Flags().Bool("json", false, "Output as JSON")

	_ = ListCmd.RegisterFlagCompletionFunc("notebook", completion.Notebooks)
}

func runList(cmd *cobra.Command, _ []string) error {
	apiClient, err := client.New()
	if err != nil {
		return err
	}

	opts := buildListOptions(cmd)

	notes, err := ui.Spin("Fetching notes…", func() ([]lunatask.Note, error) {
		return apiClient.ListNotes(cmd.Context(), opts)
	})
	if err != nil {
		return err
	}

	cfg, _ := config.Load()
	enriched := make([]enrichedNote, 0, len(notes))
	for _, n := range notes {
		name := ""
		if cfg != nil && cfg.Experimental.LocalDB {
			name, _ = db.EnrichTask(n.ID) // EnrichTask is generic enough for IDs
		}
		enriched = append(enriched, enrichedNote{Note: n, Name: name})
	}

	notebookID, err := resolveNotebookFilter(cmd)
	if err != nil {
		return err
	}

	filtered := enriched
	if notebookID != "" {
		filtered = make([]enrichedNote, 0)
		for _, en := range enriched {
			if en.NotebookID != nil && *en.NotebookID == notebookID {
				filtered = append(filtered, en)
			}
		}
	}

	if len(filtered) == 0 {
		fmt.Fprintln(cmd.OutOrStdout(), "No notes found")

		return nil
	}

	if mustGetBoolFlag(cmd, "json") {
		return outputJSONEnriched(cmd, filtered)
	}

	return outputTableEnriched(cmd, filtered)
}

func buildListOptions(cmd *cobra.Command) *lunatask.ListNotesOptions {
	source, _ := cmd.Flags().GetString("source")
	sourceID, _ := cmd.Flags().GetString("source-id")

	if source == "" && sourceID == "" {
		return nil
	}

	opts := &lunatask.ListNotesOptions{}
	if source != "" {
		opts.Source = &source
	}

	if sourceID != "" {
		opts.SourceID = &sourceID
	}

	return opts
}

func resolveNotebookFilter(cmd *cobra.Command) (string, error) {
	notebookKey := mustGetStringFlag(cmd, "notebook")
	if notebookKey == "" {
		return "", nil
	}

	cfg, err := config.Load()
	if err != nil {
		if errors.Is(err, config.ErrNotFound) {
			return "", err
		}

		return "", err
	}

	notebook := cfg.NotebookByKey(notebookKey)
	if notebook == nil {
		return "", fmt.Errorf("%w: %s", ErrUnknownNotebook, notebookKey)
	}

	return notebook.ID, nil
}

func mustGetStringFlag(cmd *cobra.Command, name string) string {
	f := cmd.Flags().Lookup(name)
	if f == nil {
		panic("flag not defined: " + name)
	}

	return f.Value.String()
}

func mustGetBoolFlag(cmd *cobra.Command, name string) bool {
	f := cmd.Flags().Lookup(name)
	if f == nil {
		panic("flag not defined: " + name)
	}

	return f.Value.String() == "true"
}

func outputJSONEnriched(cmd *cobra.Command, notes []enrichedNote) error {
	enc := json.NewEncoder(cmd.OutOrStdout())
	enc.SetIndent("", "  ")

	if err := enc.Encode(notes); err != nil {
		return fmt.Errorf("encoding JSON: %w", err)
	}

	return nil
}

func outputTableEnriched(cmd *cobra.Command, notes []enrichedNote) error {
	cfg, _ := config.Load()
	rows := make([][]string, 0, len(notes))

	for _, note := range notes {
		// Resolve Area name
		notebookName := "-"
		if note.NotebookID != nil {
			notebookName = *note.NotebookID
			if cfg != nil {
				if nb := cfg.NotebookByID(*note.NotebookID); nb != nil {
					notebookName = nb.Key
				} else if cfg.Experimental.LocalDB {
					// Proactive area lookup in local DB
					if dbName, _ := db.EnrichTask(*note.NotebookID); dbName != "" {
						notebookName = dbName
					}
				}
			}
		}

		dateOn := "-"
		if note.DateOn != nil {
			dateOn = ui.FormatDate(note.DateOn.Time)
		}

		pinned := ""
		if note.Pinned {
			pinned = "📌"
		}

		name := note.Name
		if name == "" {
			name = note.ID[:8] + "..."
		}
		
		// Truncate notebook name for better table layout
		if len(notebookName) > 8 {
			notebookName = notebookName[:8] + "..."
		}

		notebookIDShort := ""
		if note.NotebookID != nil {
			notebookIDShort = (*note.NotebookID)[:8]
		}

		rows = append(rows, []string{note.ID[:8], name, notebookName, dateOn, pinned, notebookIDShort})
		}

		tbl := table.New().
		Headers("ID", "NAME", "NOTEBOOK", "DATE", "📌", "NB-ID").
		Rows(rows...).
		StyleFunc(func(row, col int) lipgloss.Style {
			style := lipgloss.NewStyle()

			// Set column widths via style
			switch col {
			case 0: // ID
				style = style.Width(10)
			case 1: // NAME
				style = style.Width(30)
			case 2: // NOTEBOOK
				style = style.Width(15)
			case 3: // DATE
				style = style.Width(12)
			case 4: // PIN
				style = style.Width(5)
			case 5: // NB-ID
				style = style.Width(10)
			}

			if row == table.HeaderRow {
				return style.Inherit(ui.TableHeaderStyle())
			}

			return style
		}).
		Border(ui.TableBorder()).
		BorderRow(true)

	fmt.Fprintln(cmd.OutOrStdout(), tbl.Render())

	return nil
}
