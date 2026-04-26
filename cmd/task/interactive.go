// SPDX-FileCopyrightText: Amolith <amolith@secluded.site>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package task
import (
	"fmt"
	"strconv"

	"git.secluded.site/go-lunatask"
	"git.secluded.site/lune/internal/db"
	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"
)

func runUpdateInteractive(cmd *cobra.Command, task *lunatask.Task, builder *lunatask.TaskUpdateBuilder) error {
	// Existing fields
	name := ""
	dbName, _ := db.EnrichTask(task.ID)
	if dbName != "" {
		name = dbName
	} else if task.Name != nil {
		name = *task.Name
	}
	if name == "" {
		name = "Unnamed Task"
	}

	newStatus := ""
	if task.Status != nil {
		newStatus = string(*task.Status)
	}

	// New fields
	priority := "normal"
	if task.Priority != nil {
		priority = string(*task.Priority)
	}

	motivation := ""
	if task.Motivation != nil {
		motivation = string(*task.Motivation)
	}

	note := ""
	if task.Note != nil {
		note = *task.Note
	}

	estimate := 0
	if task.Estimate != nil {
		estimate = *task.Estimate
	}
	estStr := fmt.Sprintf("%d", estimate)

	important := task.Eisenhower != nil && task.Eisenhower.IsImportant()
	urgent := task.Eisenhower != nil && task.Eisenhower.IsUrgent()

	form := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().Title("Task Name").Value(&name),
			huh.NewSelect[string]().
				Title("Status").
				Options(
					huh.NewOption("Later", "later"),
					huh.NewOption("Next", "next"),
					huh.NewOption("In Progress", "in-progress"),
					huh.NewOption("Waiting", "waiting"),
					huh.NewOption("Completed", "completed"),
				).Value(&newStatus),
		),
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("Priority").
				Options(
					huh.NewOption("Lowest", "lowest"),
					huh.NewOption("Low", "low"),
					huh.NewOption("Normal", "normal"),
					huh.NewOption("High", "high"),
					huh.NewOption("Highest", "highest"),
				).Value(&priority),
			huh.NewSelect[string]().
				Title("Motivation").
				Options(
					huh.NewOption("Must", "must"),
					huh.NewOption("Should", "should"),
					huh.NewOption("Want", "want"),
				).Value(&motivation),
			huh.NewInput().Title("Note").Value(&note),
			huh.NewInput().Title("Estimate (minutes)").Value(&estStr),
		),
		huh.NewGroup(
			huh.NewConfirm().Title("Important?").Value(&important),
			huh.NewConfirm().Title("Urgent?").Value(&urgent),
		),
	)

	if err := form.Run(); err != nil {
		return err
	}

	// Apply updates
	builder.Name(name)
	if newStatus != "" {
		builder.WithStatus(lunatask.TaskStatus(newStatus))
	}
	if priority != "" {
		p, _ := lunatask.ParsePriority(priority)
		builder.Priority(p)
	}
	if motivation != "" {
		m, _ := lunatask.ParseMotivation(motivation)
		builder.WithMotivation(m)
	}
	builder.WithNote(note)
	
	if est, err := strconv.Atoi(estStr); err == nil {
		builder.WithEstimate(est)
	}
	
	if important { builder.Important() } else { builder.NotImportant() }
	if urgent { builder.Urgent() } else { builder.NotUrgent() }

	return nil
}
