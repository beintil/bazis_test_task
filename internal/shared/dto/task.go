package dto

import (
	"bazis_test_task/internal/domain"
	"bazis_test_task/models"

	"github.com/go-openapi/strfmt"
)

func ToTaskModel(t *domain.Task) *models.Task {
	m := &models.Task{
		ID:          t.ID,
		TeamID:      t.TeamID,
		Title:       t.Title,
		Description: t.Description,
		Status:      string(t.Status),
		CreatedBy:   t.CreatedBy,
		CreatedAt:   strfmt.DateTime(t.CreatedAt),
		UpdatedAt:   strfmt.DateTime(t.UpdatedAt),
	}
	if t.AssigneeID != nil {
		m.AssigneeID = *t.AssigneeID
	}
	return m
}

func ToTaskListModel(p domain.TaskPage) *models.TaskList {
	return &models.TaskList{
		Items: MapSlice(p.Items, ToTaskModel),
		Meta: &models.PageMeta{
			Limit:  int64(p.Limit),
			Offset: int64(p.Offset),
			Total:  int64(p.Total),
		},
	}
}

func ToHistoryModel(h *domain.TaskHistoryEntry) *models.TaskHistoryEntry {
	return &models.TaskHistoryEntry{
		ID:        h.ID,
		TaskID:    h.TaskID,
		ChangedBy: h.ChangedBy,
		Field:     h.Field,
		OldValue:  h.OldValue,
		NewValue:  h.NewValue,
		ChangedAt: strfmt.DateTime(h.ChangedAt),
	}
}

func ToCommentModel(c *domain.Comment) *models.Comment {
	return &models.Comment{
		ID:        c.ID,
		TaskID:    c.TaskID,
		UserID:    c.UserID,
		Body:      c.Body,
		CreatedAt: strfmt.DateTime(c.CreatedAt),
	}
}
