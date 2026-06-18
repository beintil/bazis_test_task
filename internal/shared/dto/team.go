package dto

import (
	"bazis_test_task/internal/domain"
	"bazis_test_task/models"

	"github.com/go-openapi/strfmt"
)

func ToTeamModel(t *domain.Team) *models.Team {
	return &models.Team{
		ID:          t.ID,
		Name:        t.Name,
		CreatedBy:   t.CreatedBy,
		Role:        string(t.Role),
		MemberCount: int64(t.MemberCount),
		CreatedAt:   strfmt.DateTime(t.CreatedAt),
	}
}

func ToTeamMemberModel(m *domain.TeamMember) *models.TeamMember {
	return &models.TeamMember{
		TeamID:   m.TeamID,
		UserID:   m.UserID,
		Role:     string(m.Role),
		JoinedAt: strfmt.DateTime(m.JoinedAt),
	}
}

func ToTeamStatsModel(s *domain.TeamStats) *models.TeamStats {
	return &models.TeamStats{
		TeamID:        s.TeamID,
		Name:          s.Name,
		MemberCount:   int64(s.MemberCount),
		DoneLast7Days: int64(s.DoneLast7Days),
	}
}

func ToTopCreatorModel(c *domain.TopCreator) *models.TopCreator {
	return &models.TopCreator{
		TeamID:       c.TeamID,
		TeamName:     c.TeamName,
		UserID:       c.UserID,
		UserName:     c.UserName,
		TasksCreated: int64(c.TasksCreated),
		Rank:         int64(c.Rank),
	}
}
