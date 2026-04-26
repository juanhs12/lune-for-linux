// SPDX-FileCopyrightText: Amolith <amolith@secluded.site>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package shared provides common types and utilities for MCP resources and tools.
package shared

import "git.secluded.site/go-lunatask"

// Keyed is an interface for types that have ID, Name, and Key fields.
type Keyed interface {
	GetID() string
	GetName() string
	GetKey() string
}

// AreaProvider represents an area with its goals for MCP resources.
type AreaProvider struct {
	ID       string
	Name     string
	Key      string
	Workflow lunatask.Workflow
	Goals    []GoalProvider
}

// GoalProvider represents a goal within an area.
type GoalProvider struct {
	ID   string
	Name string
	Key  string
}

// HabitProvider represents a habit for MCP resources.
type HabitProvider struct {
	ID   string
	Name string
	Key  string
}

// NotebookProvider represents a notebook for MCP resources.
type NotebookProvider struct {
	ID   string
	Name string
	Key  string
}

// ToHabitProviders converts a slice of Keyed items to HabitProviders.
func ToHabitProviders[T Keyed](items []T) []HabitProvider {
	providers := make([]HabitProvider, 0, len(items))
	for _, item := range items {
		providers = append(providers, HabitProvider{
			ID:   item.GetID(),
			Name: item.GetName(),
			Key:  item.GetKey(),
		})
	}

	return providers
}

// ToNotebookProviders converts a slice of Keyed items to NotebookProviders.
func ToNotebookProviders[T Keyed](items []T) []NotebookProvider {
	providers := make([]NotebookProvider, 0, len(items))
	for _, item := range items {
		providers = append(providers, NotebookProvider{
			ID:   item.GetID(),
			Name: item.GetName(),
			Key:  item.GetKey(),
		})
	}

	return providers
}

// ToGoalProviders converts a slice of Keyed items to GoalProviders.
func ToGoalProviders[T Keyed](items []T) []GoalProvider {
	providers := make([]GoalProvider, 0, len(items))
	for _, item := range items {
		providers = append(providers, GoalProvider{
			ID:   item.GetID(),
			Name: item.GetName(),
			Key:  item.GetKey(),
		})
	}

	return providers
}
