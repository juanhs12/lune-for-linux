// SPDX-FileCopyrightText: Amolith <amolith@secluded.site>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package task

import (
	"fmt"

	"git.secluded.site/go-lunatask"
	"git.secluded.site/lune/internal/client"
	"git.secluded.site/lune/internal/completion"
	"git.secluded.site/lune/internal/config"
	"git.secluded.site/lune/internal/dateutil"
	"git.secluded.site/lune/internal/db"
	"git.secluded.site/lune/internal/ui"
	"git.secluded.site/lune/internal/validate"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// UpdateCmd updates a task. Exported for potential use by shortcuts.
var UpdateCmd = &cobra.Command{
	Use:   "update ID",
	Short: "Update a task",
	Long: `Update an existing task in Lunatask.

Accepts a UUID or lunatask:// deep link.
Only specified flags are modified; other fields remain unchanged.

If no flags are provided, lune opens an interactive TUI menu to guide 
you through updating all available fields.`,
	Args: cobra.ExactArgs(1),
	RunE: runUpdate,
}

func init() {
	UpdateCmd.Flags().String("name", "", "New task name (use - for stdin)")
	UpdateCmd.Flags().StringP("area", "a", "", "Move to area key")
	UpdateCmd.Flags().StringP("goal", "g", "", "Move to goal key")
	UpdateCmd.Flags().StringP("status", "s", "", "Status: later, next, in-progress, waiting, completed")
	UpdateCmd.Flags().StringP("note", "n", "", "Task note (use - for stdin)")
	UpdateCmd.Flags().StringP("priority", "p", "", "Priority: lowest, low, normal, high, highest")
	UpdateCmd.Flags().IntP("estimate", "e", 0, "Estimate in minutes (0-720)")
	UpdateCmd.Flags().StringP("motivation", "m", "", "Motivation: must, should, want")
	UpdateCmd.Flags().Bool("important", false, "Mark as important (Eisenhower matrix)")
	UpdateCmd.Flags().Bool("not-important", false, "Mark as not important")
	UpdateCmd.Flags().Bool("urgent", false, "Mark as urgent (Eisenhower matrix)")
	UpdateCmd.Flags().Bool("not-urgent", false, "Mark as not urgent")
	UpdateCmd.Flags().String("schedule", "", "Schedule date (natural language)")

	_ = UpdateCmd.RegisterFlagCompletionFunc("area", completion.Areas)
	_ = UpdateCmd.RegisterFlagCompletionFunc("goal", completion.Goals)
	_ = UpdateCmd.RegisterFlagCompletionFunc("status", completion.TaskStatuses)
	_ = UpdateCmd.RegisterFlagCompletionFunc("priority", completion.Priorities)
	_ = UpdateCmd.RegisterFlagCompletionFunc("motivation", completion.Motivations)
}

func runUpdate(cmd *cobra.Command, args []string) error {
	idInput := args[0]
	id := db.CompleteID(idInput)

	id, err := validate.Reference(id)
	if err != nil {
		return err
	}

	apiClient, err := client.New()
	if err != nil {
		return err
	}

	task, err := apiClient.GetTask(cmd.Context(), id)
	if err != nil {
		return err
	}

	builder := apiClient.NewTaskUpdate(id)

	// Check if any flag is set
	hasFlags := false
	cmd.Flags().Visit(func(f *pflag.Flag) {
		hasFlags = true
	})

	if !hasFlags {
		if err := runUpdateInteractive(cmd, task, builder); err != nil {
			return err
		}
	} else {
		if err := applyUpdateName(cmd, builder); err != nil {
			return err
		}

		area, err := applyUpdateAreaAndGoal(cmd, builder)
		if err != nil {
			return err
		}

		if err := applyUpdateFlags(cmd, builder, area); err != nil {
			return err
		}
	}

	updatedTask, err := ui.Spin("Updating task…", func() (*lunatask.Task, error) {
		return builder.Update(cmd.Context())
	})
	if err != nil {
		return err
	}

	fmt.Fprintln(cmd.OutOrStdout(), ui.Success.Render("Updated task: "+updatedTask.ID))

	return nil
}

func applyUpdateName(cmd *cobra.Command, builder *lunatask.TaskUpdateBuilder) error {
	name, _ := cmd.Flags().GetString("name")
	if name == "" {
		return nil
	}

	resolved, err := resolveName(name)
	if err != nil {
		return err
	}

	builder.Name(resolved)

	return nil
}

//nolint:nilnil // nil area with no error is valid when area flag not provided
func applyUpdateAreaAndGoal(cmd *cobra.Command, builder *lunatask.TaskUpdateBuilder) (*config.Area, error) {
	areaKey, _ := cmd.Flags().GetString("area")
	goalKey, _ := cmd.Flags().GetString("goal")

	if areaKey == "" && goalKey == "" {
		return nil, nil
	}

	if areaKey == "" && goalKey != "" {
		fmt.Fprintln(cmd.ErrOrStderr(), ui.Warning.Render("Goal specified without area; ignoring"))

		return nil, nil
	}

	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}

	area := cfg.AreaByKey(areaKey)
	if area == nil {
		return nil, fmt.Errorf("%w: %s", ErrUnknownArea, areaKey)
	}

	builder.InArea(area.ID)

	if goalKey == "" {
		return area, nil
	}

	goal := area.GoalByKey(goalKey)
	if goal == nil {
		return nil, fmt.Errorf("%w: %s", ErrUnknownGoal, goalKey)
	}

	builder.InGoal(goal.ID)

	return area, nil
}

//nolint:cyclop // flag handling inherently has many branches
func applyUpdateFlags(cmd *cobra.Command, builder *lunatask.TaskUpdateBuilder, area *config.Area) error {
	if status, _ := cmd.Flags().GetString("status"); status != "" {
		var (
			parsedStatus lunatask.TaskStatus
			err          error
		)

		if area != nil {
			parsedStatus, err = validate.TaskStatusForWorkflow(status, area.Workflow)
		} else {
			parsedStatus, err = validate.TaskStatus(status)
		}

		if err != nil {
			return err
		}

		builder.WithStatus(parsedStatus)
	}

	if note, _ := cmd.Flags().GetString("note"); note != "" {
		resolved, err := resolveNote(note)
		if err != nil {
			return err
		}

		builder.WithNote(resolved)
	}

	if priority, _ := cmd.Flags().GetString("priority"); priority != "" {
		p, err := lunatask.ParsePriority(priority)
		if err != nil {
			return err
		}

		builder.Priority(p)
	}

	if estimate, _ := cmd.Flags().GetInt("estimate"); estimate != 0 {
		builder.WithEstimate(estimate)
	}

	if motivation, _ := cmd.Flags().GetString("motivation"); motivation != "" {
		m, err := validate.Motivation(motivation)
		if err != nil {
			return err
		}

		builder.WithMotivation(m)
	}

	applyUpdateEisenhower(cmd, builder)

	return applyUpdateSchedule(cmd, builder)
}

func applyUpdateEisenhower(cmd *cobra.Command, builder *lunatask.TaskUpdateBuilder) {
	if important, _ := cmd.Flags().GetBool("important"); important {
		builder.Important()
	} else if notImportant, _ := cmd.Flags().GetBool("not-important"); notImportant {
		builder.NotImportant()
	}

	if urgent, _ := cmd.Flags().GetBool("urgent"); urgent {
		builder.Urgent()
	} else if notUrgent, _ := cmd.Flags().GetBool("not-urgent"); notUrgent {
		builder.NotUrgent()
	}
}

func applyUpdateSchedule(cmd *cobra.Command, builder *lunatask.TaskUpdateBuilder) error {
	schedule, _ := cmd.Flags().GetString("schedule")
	if schedule == "" {
		return nil
	}

	date, err := dateutil.Parse(schedule)
	if err != nil {
		return err
	}

	builder.ScheduledOn(date)

	return nil
}
