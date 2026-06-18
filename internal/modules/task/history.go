package task

import (
	"bazis_test_task/internal/domain"
	"strconv"
)

func assigneeStr(id *int64) string {
	if id == nil {
		return ""
	}
	return strconv.FormatInt(*id, 10)
}

// diffHistory строит записи аудита по изменённым полям задачи.
func diffHistory(taskID, actorID int64, old domain.Task, in domain.UpdateTaskInput) []*domain.TaskHistoryEntry {
	var entries []*domain.TaskHistoryEntry
	add := func(field, oldV, newV string) {
		if oldV != newV {
			entries = append(entries, &domain.TaskHistoryEntry{
				TaskID:    taskID,
				ChangedBy: actorID,
				Field:     field,
				OldValue:  oldV,
				NewValue:  newV,
			})
		}
	}

	if in.Title != nil {
		add("title", old.Title, *in.Title)
	}
	if in.Description != nil {
		add("description", old.Description, *in.Description)
	}
	if in.Status != nil {
		add("status", string(old.Status), string(*in.Status))
	}
	if in.AssigneeID != nil {
		add("assignee_id", assigneeStr(old.AssigneeID), assigneeStr(in.AssigneeID))
	}
	return entries
}
