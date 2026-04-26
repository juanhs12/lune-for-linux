// SPDX-FileCopyrightText: Amolith <amolith@secluded.site>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package goal

import (
	"encoding/json"
	"fmt"

	"git.secluded.site/lune/internal/completion"
	"git.secluded.site/lune/internal/config"
	"git.secluded.site/lune/internal/db"
	"git.secluded.site/lune/internal/ui"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/lipgloss/table"
	"github.com/spf13/cobra"
)

// ListCmd lists configured goals.
var ListCmd = &cobra.Command{
	Use:     "list [AREA]",
	Short:   "List goals",
	Long: `List goals configured in lune or found in your local database.

By default, shows goals from the default area (if configured).
Use --area or provide the area name as an argument to filter.`,
	Args:         cobra.MaximumNArgs(1),
	RunE:         runList,
	SilenceUsage: true,
}

func init() {
	ListCmd.Flags().StringP("area", "a", "", "Filter by area key")
	ListCmd.Flags().Bool("all", false, "Show goals from all areas")
	ListCmd.Flags().Bool("json", false, "Output as JSON")

	_ = ListCmd.RegisterFlagCompletionFunc("area", completion.Areas)
}

func runList(cmd *cobra.Command, args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	if cfg != nil && cfg.Experimental.LocalDB {
		_ = db.WarmCache()
	}

	areaInput := ""
	if len(args) > 0 {
		areaInput = args[0]
	} else {
		areaInput, _ = cmd.Flags().GetString("area")
	}

	showAll, _ := cmd.Flags().GetBool("all")
	
	var areas []config.Area
	if showAll {
		areas = cfg.Areas
	} else {
		targetAreaID := ""
		if areaInput == "" && cfg.Defaults.Area != "" {
			areaInput = cfg.Defaults.Area
		}

		if areaInput != "" {
			// Try config
			if a := cfg.AreaByKey(areaInput); a != nil {
				targetAreaID = a.ID
				areas = []config.Area{*a}
			} else {
				// Try proactive DB
				targetAreaID = db.FindAreaIDByName(areaInput)
				if targetAreaID != "" {
					// We found an area in DB that isn't in config, 
					// we create a temporary config.Area to show its goals
					areas = []config.Area{{ID: targetAreaID, Name: areaInput, Key: "-"}}
				}
			}
		} else {
			areas = cfg.Areas
		}
	}
	goals := collectGoals(areas)
	if len(goals) == 0 {
		fmt.Fprintln(cmd.OutOrStdout(), "No goals configured")

		return nil
	}

	jsonFlag, _ := cmd.Flags().GetBool("json")
	if jsonFlag {
		return outputJSON(cmd, goals)
	}

	return outputTable(cmd, goals)
}

type goalWithArea struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	ID      string `json:"id"`
	AreaKey string `json:"area_key"`
}

func collectGoals(areas []config.Area) []goalWithArea {
	var goals []goalWithArea

	for _, area := range areas {
		for _, goal := range area.Goals {
			goals = append(goals, goalWithArea{
				Key:     goal.Key,
				Name:    goal.Name,
				ID:      goal.ID,
				AreaKey: area.Key,
			})
		}
	}

	return goals
}

func outputJSON(cmd *cobra.Command, goals []goalWithArea) error {
	enc := json.NewEncoder(cmd.OutOrStdout())
	enc.SetIndent("", "  ")

	if err := enc.Encode(goals); err != nil {
		return fmt.Errorf("encoding JSON: %w", err)
	}

	return nil
}

func outputTable(cmd *cobra.Command, goals []goalWithArea) error {
	rows := make([][]string, 0, len(goals))

	for _, goal := range goals {
		rows = append(rows, []string{goal.Key, goal.Name, goal.AreaKey})
	}

	tbl := table.New().
		Headers("KEY", "NAME", "AREA").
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
