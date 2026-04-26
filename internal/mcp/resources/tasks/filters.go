// SPDX-FileCopyrightText: Amolith <amolith@secluded.site>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tasks

import (
	"time"

	"git.secluded.site/go-lunatask"
)

// FilterFunc filters a slice of tasks.
type FilterFunc func([]lunatask.Task) []lunatask.Task

// FilterToday returns tasks scheduled for today.
func FilterToday(tasks []lunatask.Task) []lunatask.Task {
	today := lunatask.Today()
	result := make([]lunatask.Task, 0)

	for _, task := range tasks {
		if task.ScheduledOn != nil && sameDay(task.ScheduledOn.Time, today.Time) {
			result = append(result, task)
		}
	}

	return result
}

// FilterOverdue returns tasks scheduled before today that are not completed.
func FilterOverdue(tasks []lunatask.Task) []lunatask.Task {
	today := lunatask.Today()
	result := make([]lunatask.Task, 0)

	for _, task := range tasks {
		if task.ScheduledOn == nil {
			continue
		}

		if task.ScheduledOn.Before(today.Time) && !isCompleted(&task) {
			result = append(result, task)
		}
	}

	return result
}

// Next7DaysWindow is the number of days to look ahead for the next 7 days filter.
const Next7DaysWindow = 7

// FilterNext7Days returns tasks scheduled within the next 7 days.
func FilterNext7Days(tasks []lunatask.Task) []lunatask.Task {
	today := lunatask.Today()
	weekFromNow := lunatask.NewDate(time.Now().AddDate(0, 0, Next7DaysWindow))
	result := make([]lunatask.Task, 0)

	for _, task := range tasks {
		if task.ScheduledOn == nil {
			continue
		}

		// Include today through 7 days from now
		if !task.ScheduledOn.Before(today.Time) && !task.ScheduledOn.After(weekFromNow.Time) {
			result = append(result, task)
		}
	}

	return result
}

// FilterHighPriority returns tasks with highest priority.
func FilterHighPriority(tasks []lunatask.Task) []lunatask.Task {
	result := make([]lunatask.Task, 0)

	for _, task := range tasks {
		if task.Priority != nil && *task.Priority == lunatask.PriorityHighest {
			result = append(result, task)
		}
	}

	return result
}

// FilterNow returns tasks that need attention now.
// Matches tasks where ANY of:
// - Status = in-progress
// - Priority = highest
// - Motivation = "must"
// - Eisenhower = urgent AND important.
func FilterNow(tasks []lunatask.Task) []lunatask.Task {
	result := make([]lunatask.Task, 0)

	for _, task := range tasks {
		if isNow(&task) {
			result = append(result, task)
		}
	}

	return result
}

//nolint:cyclop // Multiple independent conditions are inherently complex.
func isNow(task *lunatask.Task) bool {
	// Exclude completed tasks
	if isCompleted(task) {
		return false
	}

	// Status = in-progress
	if task.Status != nil && *task.Status == lunatask.StatusInProgress {
		return true
	}

	// Priority = highest
	if task.Priority != nil && *task.Priority == lunatask.PriorityHighest {
		return true
	}

	// Motivation = must
	if task.Motivation != nil && *task.Motivation == lunatask.MotivationMust {
		return true
	}

	// Eisenhower = urgent AND important
	if task.Eisenhower != nil && task.Eisenhower.IsUrgent() && task.Eisenhower.IsImportant() {
		return true
	}

	return false
}

// RecentCompletionsWindow is the time window for recent completions.
const RecentCompletionsWindow = 72 * time.Hour

// FilterRecentCompletions returns tasks completed in the last 72 hours.
func FilterRecentCompletions(tasks []lunatask.Task) []lunatask.Task {
	cutoff := time.Now().Add(-RecentCompletionsWindow)
	result := make([]lunatask.Task, 0)

	for _, task := range tasks {
		if task.CompletedAt != nil && task.CompletedAt.After(cutoff) {
			result = append(result, task)
		}
	}

	return result
}

// FilterByArea returns tasks in a specific area.
func FilterByArea(tasks []lunatask.Task, areaID string) []lunatask.Task {
	result := make([]lunatask.Task, 0)

	for _, task := range tasks {
		if task.AreaID != nil && *task.AreaID == areaID {
			result = append(result, task)
		}
	}

	return result
}

func isCompleted(task *lunatask.Task) bool {
	return task.Status != nil && *task.Status == lunatask.StatusCompleted
}

func sameDay(a, b time.Time) bool {
	y1, m1, d1 := a.Date()
	y2, m2, d2 := b.Date()

	return y1 == y2 && m1 == m2 && d1 == d2
}
