package team

import (
	"bazis_test_task/internal/domain"
	"bazis_test_task/internal/shared/database/mysql"
	srverr "bazis_test_task/internal/shared/server_error"
	"bazis_test_task/pkg/client/email"
	"bazis_test_task/pkg/logger"
	"context"
	"database/sql"
	"errors"
)

type service struct {
	repo  repository
	db    *sql.DB
	tx    mysql.TxManager
	email email.Sender
	log   logger.Logger
}

func NewService(repo repository, db *sql.DB, tx mysql.TxManager, emailSender email.Sender, log logger.Logger) Service {
	return &service{repo: repo, db: db, tx: tx, email: emailSender, log: log}
}

func (s *service) Create(ctx context.Context, in domain.CreateTeamInput) (*domain.Team, srverr.ServerError) {
	if in.Name == "" {
		return nil, srverr.NewServerError(srverr.ErrBadRequest, "team.Create/name").SetDetails("name is required")
	}

	var teamID int64
	err := s.tx.WithTx(ctx, func(q mysql.Querier) error {
		id, err := s.repo.createTeam(ctx, q, in.Name, in.CreatedBy)
		if err != nil {
			return err
		}
		teamID = id
		// Создатель автоматически становится owner
		return s.repo.addMember(ctx, q, id, in.CreatedBy, domain.RoleOwner)
	})
	if err != nil {
		return nil, srverr.NewServerError(srverr.ErrInternalServerError, "team.Create/tx").SetError(err.Error())
	}

	return &domain.Team{
		ID:          teamID,
		Name:        in.Name,
		CreatedBy:   in.CreatedBy,
		Role:        domain.RoleOwner,
		MemberCount: 1,
	}, nil
}

func (s *service) List(ctx context.Context, userID int64) ([]*domain.Team, srverr.ServerError) {
	teams, err := s.repo.listTeamsForUser(ctx, s.db, userID)
	if err != nil {
		return nil, srverr.NewServerError(srverr.ErrInternalServerError, "team.List").SetError(err.Error())
	}
	return teams, nil
}

func (s *service) Invite(ctx context.Context, in domain.InviteInput) (*domain.TeamMember, srverr.ServerError) {
	role := in.Role
	if role == "" {
		role = domain.RoleMember
	}
	if role == domain.RoleOwner || !role.Valid() {
		return nil, srverr.NewServerError(srverr.ErrBadRequest, "team.Invite/role").SetDetails("role must be admin or member")
	}

	// Проверяем права приглашающего.
	inviterRole, ok, err := s.repo.getMemberRole(ctx, s.db, in.TeamID, in.Inviter)
	if err != nil {
		return nil, srverr.NewServerError(srverr.ErrInternalServerError, "team.Invite/role").SetError(err.Error())
	}
	if !ok {
		return nil, srverr.NewServerError(srverr.ErrForbidden, "team.Invite/notMember").SetDetails("you are not a member of this team")
	}
	if !inviterRole.CanManageMembers() {
		return nil, srverr.NewServerError(srverr.ErrForbidden, "team.Invite/perm").SetDetails("only owner or admin can invite")
	}

	invitee, err := s.repo.getUserByEmail(ctx, s.db, in.Email)
	if err != nil {
		if errors.Is(err, mysql.ErrNotFound) {
			return nil, srverr.NewServerError(srverr.ErrNotFound, "team.Invite/user").SetDetails("user with this email not found")
		}
		return nil, srverr.NewServerError(srverr.ErrInternalServerError, "team.Invite/user").SetError(err.Error())
	}

	if _, already, err := s.repo.getMemberRole(ctx, s.db, in.TeamID, invitee.ID); err != nil {
		return nil, srverr.NewServerError(srverr.ErrInternalServerError, "team.Invite/check").SetError(err.Error())
	} else if already {
		return nil, srverr.NewServerError(srverr.ErrConflict, "team.Invite/already").SetDetails("user already in team")
	}

	if err := s.repo.addMember(ctx, s.db, in.TeamID, invitee.ID, role); err != nil {
		return nil, srverr.NewServerError(srverr.ErrInternalServerError, "team.Invite/add").SetError(err.Error())
	}

	// Внешний вызов (мок email-сервиса) обёрнут в circuit breaker.
	// Сбой уведомления не отменяет добавление участника — членство уже создано.
	if err := s.email.SendInvite(ctx, invitee.Email, ""); err != nil {
		s.log.Warningf("invite email not sent to %s: %v", invitee.Email, err)
	}

	return &domain.TeamMember{
		TeamID: in.TeamID,
		UserID: invitee.ID,
		Role:   role,
	}, nil
}

func (s *service) Stats(ctx context.Context, userID int64) ([]*domain.TeamStats, srverr.ServerError) {
	stats, err := s.repo.teamStats(ctx, s.db, userID)
	if err != nil {
		return nil, srverr.NewServerError(srverr.ErrInternalServerError, "team.Stats").SetError(err.Error())
	}
	return stats, nil
}

func (s *service) TopCreators(ctx context.Context, userID int64) ([]*domain.TopCreator, srverr.ServerError) {
	top, err := s.repo.topCreators(ctx, s.db, userID)
	if err != nil {
		return nil, srverr.NewServerError(srverr.ErrInternalServerError, "team.TopCreators").SetError(err.Error())
	}
	return top, nil
}

func (s *service) MemberRole(ctx context.Context, teamID, userID int64) (domain.Role, bool, srverr.ServerError) {
	role, ok, err := s.repo.getMemberRole(ctx, s.db, teamID, userID)
	if err != nil {
		return "", false, srverr.NewServerError(srverr.ErrInternalServerError, "team.MemberRole").SetError(err.Error())
	}
	return role, ok, nil
}
