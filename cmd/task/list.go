// SPDX-FileCopyrightText: Amolith <amolith@secluded.site>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package task

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"git.secluded.site/go-lunatask"
	"git.secluded.site/lune/internal/client"
	"git.secluded.site/lune/internal/config"
	"git.secluded.site/lune/internal/db"
	"git.secluded.site/lune/internal/ui"
	"git.secluded.site/lune/internal/validate"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/lipgloss/table"
	"github.com/spf13/cobra"
)

type enrichedTask struct {
	lunatask.Task
	Name string `json:"name,omitempty"`
}

// ErrUnknownArea indicates the specified area key was not found in config.
var ErrUnknownArea = errors.New("unknown area key")

// ListCmd lists tasks. Exported for potential use by shortcuts.
var ListCmd = &cobra.Command{
	Use:     "list [AREA]",
	Short:   "List tasks",
	Long: `List tasks from Lunatask.

By default, shows incomplete tasks and tasks completed today.
Use --all to show entire task history.

You can filter by area by providing its name as an argument 
or using the --area flag.

Proactive Features:
  - Local Database Enrichment: If enabled in config and master password is set, 
    real task names are retrieved from your local Lunatask database.
  - Status Coloring: Tasks are color-coded by their current status.
  - Scheduled Filtering: Filter tasks by when they are planned (today, tomorrow, or date).
  - Proactive Area Filtering: Filter by area names found in your local database.`,
	Args:         cobra.MaximumNArgs(1),
	RunE:         runList,
	SilenceUsage: true,
}

func init() {
	ListCmd.Flags().StringP("area", "a", "", "Filter by area key")
	ListCmd.Flags().StringP("status", "s", "", "Filter by status")
	ListCmd.Flags().StringP("scheduled", "d", "", "Filter by scheduled date (today, tomorrow, or YYYY-MM-DD)")
	ListCmd.Flags().Bool("all", false, "Show all tasks including completed")
	ListCmd.Flags().Bool("json", false, "Output as JSON")
}

func runList(cmd *cobra.Command, args []string) error {
	cfg, _ := config.Load()
	if cfg != nil && cfg.Experimental.LocalDB {
		_ = db.WarmCache()
	}

	apiClient, err := client.New()
	if err != nil {
		return err
	}

	tasks, err := ui.Spin("Fetching tasks…", func() ([]lunatask.Task, error) {
		return apiClient.ListTasks(cmd.Context(), nil)
	})
	if err != nil {
		return err
	}

	enriched := make([]enrichedTask, 0, len(tasks))
	for _, t := range tasks {
		name := ""
		if cfg != nil && cfg.Experimental.LocalDB {
			name, _ = db.EnrichTask(t.ID)
		}
		enriched = append(enriched, enrichedTask{Task: t, Name: name})
	}

	areaID, err := resolveAreaFilterSmart(cmd, args)
	if err != nil {
		return err
	}
// ...

	statusFilter, err := resolveStatusFilter(cmd)
	if err != nil {
		return err
	}

	scheduledFilter, err := resolveScheduledFilter(cmd)
	if err != nil {
		return err
	}

	showAll := mustGetBoolFlag(cmd, "all")
	filtered := applyFiltersEnriched(enriched, areaID, statusFilter, scheduledFilter, showAll)

	if len(filtered) == 0 {
		fmt.Fprintln(cmd.OutOrStdout(), "No tasks found")

		return nil
	}

	if mustGetBoolFlag(cmd, "json") {
		return outputJSONEnriched(cmd, filtered)
	}

	sortTasks(filtered)

	return outputTableEnriched(cmd, filtered)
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

func resolveAreaFilterSmart(cmd *cobra.Command, args []string) (string, error) {
	areaInput := ""
	if len(args) > 0 {
		areaInput = args[0]
	} else {
		areaInput = mustGetStringFlag(cmd, "area")
	}

	if areaInput == "" {
		cfg, err := config.Load()
		if err == nil && cfg.Defaults.Area != "" {
			areaInput = cfg.Defaults.Area
		} else {
			return "", nil
		}
	}

	cfg, err := config.Load()
	if err == nil {
		area := cfg.AreaByKey(areaInput)
		if area != nil {
			return area.ID, nil
		}
	}

	// Try local DB (proactive)
	if id := db.FindAreaIDByName(areaInput); id != "" {
		return id, nil
	}

	// Fallback to error if it's not a UUID
	if len(areaInput) == 36 && strings.Count(areaInput, "-") == 4 {
		return areaInput, nil
	}

	return "", fmt.Errorf("%w: %s", ErrUnknownArea, areaInput)
}

func resolveStatusFilter(cmd *cobra.Command) (string, error) {
	status := mustGetStringFlag(cmd, "status")
	if status == "" {
		return "", nil
	}

	s, err := validate.TaskStatus(status)
	if err != nil {
		return "", err
	}

	return string(s), nil
}

func resolveScheduledFilter(cmd *cobra.Command) (string, error) {
	val := mustGetStringFlag(cmd, "scheduled")
	if val == "" {
		return "", nil
	}

	today := time.Now().Format("2006-01-02")
	tomorrow := time.Now().AddDate(0, 0, 1).Format("2006-01-02")

	switch val {
	case "today":
		return today, nil
	case "tomorrow":
		return tomorrow, nil
	default:
		_, err := time.Parse("2006-01-02", val)
		if err != nil {
			return "", fmt.Errorf("invalid date format for --scheduled, use YYYY-MM-DD: %w", err)
		}
		return val, nil
	}
}

func applyFiltersEnriched(tasks []enrichedTask, areaID, statusFilter, scheduledFilter string, showAll bool) []enrichedTask {
	baseTasks := make([]lunatask.Task, len(tasks))
	for i, t := range tasks {
		baseTasks[i] = t.Task
	}

	opts := &lunatask.TaskFilterOptions{
		IncludeCompleted: showAll,
		Today:            time.Now(),
	}
	if areaID != "" {
		opts.AreaID = &areaID
	}
	if statusFilter != "" {
		s := lunatask.TaskStatus(statusFilter)
		opts.Status = &s
	}

	filteredBase := lunatask.FilterTasks(baseTasks, opts)
	
	res := make([]enrichedTask, 0, len(filteredBase))
	for _, fb := range filteredBase {
		if scheduledFilter != "" {
			taskDate := ""
			if fb.ScheduledOn != nil {
				taskDate = fb.ScheduledOn.Time.Format("2006-01-02")
			}
			if taskDate != scheduledFilter {
				continue
			}
		}

		for _, et := range tasks {
			if et.ID == fb.ID {
				res = append(res, et)
				break
			}
		}
	}
	return res
}

func outputJSONEnriched(cmd *cobra.Command, tasks []enrichedTask) error {
	enc := json.NewEncoder(cmd.OutOrStdout())
	enc.SetIndent("", "  ")
	return enc.Encode(tasks)
}

func outputTableEnriched(cmd *cobra.Command, tasks []enrichedTask) error {
	cfg, _ := config.Load()
	rows := make([][]string, 0, len(tasks))

	for _, task := range tasks {
		status := "-"
		if task.Status != nil {
			status = string(*task.Status)
		}

		scheduled := "-"
		if task.ScheduledOn != nil {
			scheduled = ui.FormatDate(task.ScheduledOn.Time)
		}

		name := task.Name
		if name == "" {
			name = task.ID[:8] + "..."
		}

		// Resolve Area name
		area := "-"
		if task.AreaID != nil {
			area = *task.AreaID
			if cfg != nil {
				if a := cfg.AreaByID(*task.AreaID); a != nil {
					area = a.Key
				} else if cfg.Experimental.LocalDB {
					// Proactive area lookup in local DB
					if dbName, _ := db.EnrichTask(*task.AreaID); dbName != "" {
						area = dbName
					}
				}
			}
		}

		// Truncate name and area for clean table layout
		if len(name) > 50 {
			name = name[:47] + "..."
		}
		if len(area) > 20 {
			area = area[:17] + "..."
		}

		rows = append(rows, []string{task.ID[:8], name, status, scheduled, area})
	}

	tbl := table.New().
		Headers("ID", "NAME", "STATUS", "SCHEDULED", "AREA").
		Rows(rows...).
		StyleFunc(func(row, col int) lipgloss.Style {
			style := lipgloss.NewStyle()

			// Set column widths via style
			switch col {
			case 0: // ID
				style = style.Width(10)
			case 1: // NAME
				style = style.Width(52)
			case 2: // STATUS
				style = style.Width(12)
			case 3: // SCHEDULED
				style = style.Width(12)
			case 4: // AREA
				style = style.Width(22)
			}

			if row == table.HeaderRow {
				return style.Inherit(ui.TableHeaderStyle())
			}

			// Color logic based on status
			if row >= 0 && row < len(tasks) {
				t := tasks[row]
				if t.Status != nil {
					switch *t.Status {
					case lunatask.StatusLater:
						style = style.Inherit(ui.StatusLater)
					case lunatask.StatusNext:
						style = style.Inherit(ui.StatusNext)
					case lunatask.StatusInProgress:
						style = style.Inherit(ui.StatusInProgress)
					case lunatask.StatusWaiting:
						style = style.Inherit(ui.StatusWaiting)
					case lunatask.StatusCompleted:
						style = style.Inherit(ui.StatusCompleted)
					}
				}
			}

			return style
		}).
		Border(ui.TableBorder()).
		BorderRow(true)

	fmt.Fprintln(cmd.OutOrStdout(), tbl.Render())
	return nil
}

func sortTasks(tasks []enrichedTask) {
	priority := map[lunatask.TaskStatus]int{
		lunatask.StatusInProgress: 1,
		lunatask.StatusNext:       2,
		lunatask.StatusWaiting:    3,
		lunatask.StatusLater:      4,
		lunatask.StatusCompleted:  5,
	}

	sort.Slice(tasks, func(i, j int) bool {
		pI := 100
		if tasks[i].Status != nil {
			if p, ok := priority[*tasks[i].Status]; ok {
				pI = p
			}
		}

		pJ := 100
		if tasks[j].Status != nil {
			if p, ok := priority[*tasks[j].Status]; ok {
				pJ = p
			}
		}

		if pI != pJ {
			return pI < pJ
		}

		// Secondary sort by creation date (newest first)
		return tasks[i].CreatedAt.After(tasks[j].CreatedAt)
	})
}
