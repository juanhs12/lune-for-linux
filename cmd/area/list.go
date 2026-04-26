// SPDX-FileCopyrightText: Amolith <amolith@secluded.site>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package area

import (
	"encoding/json"
	"fmt"

	"git.secluded.site/lune/internal/config"
	"git.secluded.site/lune/internal/db"
	"git.secluded.site/lune/internal/ui"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/lipgloss/table"
	"github.com/spf13/cobra"
)

type displayArea struct {
	ID    string        `json:"id"`
	Key   string        `json:"key"`
	Name  string        `json:"name"`
	Goals []config.Goal `json:"goals"`
}

// ListCmd lists configured areas and their goals.
var ListCmd = &cobra.Command{
	Use:     "list",
	Short:   "List areas",
	Long: `List areas configured in lune or found in your local database.

Proactive Features:
  - Local Database Discovery: Automatically lists all areas from your Lunatask
    database if experimental mode is enabled.`,
	RunE:         runList,
	SilenceUsage: true,
}

func init() {
	ListCmd.Flags().Bool("json", false, "Output as JSON")
}

func runList(cmd *cobra.Command, _ []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	areas := make([]displayArea, 0)
	for _, a := range cfg.Areas {
		areas = append(areas, displayArea{
			ID:    a.ID,
			Key:   a.Key,
			Name:  a.Name,
			Goals: a.Goals,
		})
	}

	if cfg.Experimental.LocalDB {
		localAreas, _ := db.ListLocalAreas()
		for _, la := range localAreas {
			found := false
			for i, a := range areas {
				if a.ID == la.ID {
					areas[i].Name = la.Name // Use real name from DB
					found = true
					break
				}
			}
			if !found {
				areas = append(areas, displayArea{
					ID:    la.ID,
					Key:   "-", // No key assigned yet
					Name:  la.Name,
					Goals: nil,
				})
			}
		}
	}

	if len(areas) == 0 {
		fmt.Fprintln(cmd.OutOrStdout(), "No areas found")

		return nil
	}

	jsonFlag, _ := cmd.Flags().GetBool("json")
	if jsonFlag {
		return outputJSON(cmd, areas)
	}

	return outputTable(cmd, areas)
}

func outputJSON(cmd *cobra.Command, areas []displayArea) error {
	enc := json.NewEncoder(cmd.OutOrStdout())
	enc.SetIndent("", "  ")

	if err := enc.Encode(areas); err != nil {
		return fmt.Errorf("encoding JSON: %w", err)
	}

	return nil
}

func outputTable(cmd *cobra.Command, areas []displayArea) error {
	rows := make([][]string, 0, len(areas))
	truncated := false

	for _, area := range areas {
		goals, wasTruncated := formatGoals(area.Goals)
		if wasTruncated {
			truncated = true
		}

		rows = append(rows, []string{area.Key, area.Name, goals})
	}

	tbl := table.New().
		Headers("KEY", "NAME", "GOALS").
		Rows(rows...).
		StyleFunc(func(row, col int) lipgloss.Style {
			if row == table.HeaderRow {
				return ui.TableHeaderStyle()
			}

			return lipgloss.NewStyle()
		}).
		Border(ui.TableBorder())

	fmt.Fprintln(cmd.OutOrStdout(), tbl.Render())

	if truncated {
		fmt.Fprintln(cmd.OutOrStdout(), ui.Hint.Render("(+N) = more goals; run 'lune goal list -a AREA' to see all"))
	}

	return nil
}

func formatGoals(goals []config.Goal) (string, bool) {
	if len(goals) == 0 {
		return "-", false
	}

	keys := make([]string, len(goals))
	for i, g := range goals {
		keys[i] = g.Key
	}

	if len(keys) <= 3 {
		return joinKeys(keys), false
	}

	return joinKeys(keys[:3]) + fmt.Sprintf(" (+%d)", len(keys)-3), true
}

func joinKeys(keys []string) string {
	result := ""

	for i, k := range keys {
		if i > 0 {
			result += ", "
		}

		result += k
	}

	return result
}
