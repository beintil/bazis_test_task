package team

import (
	"bazis_test_task/internal/domain"
	"bazis_test_task/internal/runner"
	"bazis_test_task/internal/shared/database/mysql"
	srverr "bazis_test_task/internal/shared/server_error"
	"context"
	"net/http"
)

type Handler interface {
	handleCreate(w http.ResponseWriter, r *http.Request)
	handleList(w http.ResponseWriter, r *http.Request)
	handleInvite(w http.ResponseWriter, r *http.Request)
	handleStats(w http.ResponseWriter, r *http.Request)
	handleTopCreators(w http.ResponseWriter, r *http.Request)

	runner.Runner
}

type Service interface {
	Create(ctx context.Context, in domain.CreateTeamInput) (*domain.Team, srverr.ServerError)
	List(ctx context.Context, userID int64) ([]*domain.Team, srverr.ServerError)
	Invite(ctx context.Context, in domain.InviteInput) (*domain.TeamMember, srverr.ServerError)
	Stats(ctx context.Context, userID int64) ([]*domain.TeamStats, srverr.ServerError)
	TopCreators(ctx context.Context, userID int64) ([]*domain.TopCreator, srverr.ServerError)

	// MemberRole используется для проверки прав
	MemberRole(ctx context.Context, teamID, userID int64) (domain.Role, bool, srverr.ServerError)
}

type repository interface {
	createTeam(ctx context.Context, q mysql.Querier, name string, createdBy int64) (int64, error)
	addMember(ctx context.Context, q mysql.Querier, teamID, userID int64, role domain.Role) error
	listTeamsForUser(ctx context.Context, q mysql.Querier, userID int64) ([]*domain.Team, error)
	getMemberRole(ctx context.Context, q mysql.Querier, teamID, userID int64) (domain.Role, bool, error)
	getUserByEmail(ctx context.Context, q mysql.Querier, email string) (*domain.User, error)
	teamExists(ctx context.Context, q mysql.Querier, teamID int64) (bool, error)
	teamStats(ctx context.Context, q mysql.Querier, userID int64) ([]*domain.TeamStats, error)
	topCreators(ctx context.Context, q mysql.Querier, userID int64) ([]*domain.TopCreator, error)
}
