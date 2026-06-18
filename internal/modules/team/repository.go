package team

import (
	"bazis_test_task/internal/domain"
	"bazis_test_task/internal/shared/database/mysql"
	"context"
	"database/sql"
	"errors"
	"fmt"
)

type repo struct{}

func NewRepository() repository {
	return &repo{}
}

func (r *repo) createTeam(ctx context.Context, q mysql.Querier, name string, createdBy int64) (int64, error) {
	res, err := q.ExecContext(ctx, `INSERT INTO teams (name, created_by) VALUES (?, ?)`, name, createdBy)
	if err != nil {
		return 0, fmt.Errorf("team.CreateTeam: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("team.CreateTeam/LastInsertId: %w", err)
	}
	return id, nil
}

func (r *repo) addMember(ctx context.Context, q mysql.Querier, teamID, userID int64, role domain.Role) error {
	_, err := q.ExecContext(ctx,
		`INSERT INTO team_members (team_id, user_id, role) VALUES (?, ?, ?)`,
		teamID, userID, string(role),
	)
	if err != nil {
		return fmt.Errorf("team.AddMember: %w", err)
	}
	return nil
}

func (r *repo) listTeamsForUser(ctx context.Context, q mysql.Querier, userID int64) ([]*domain.Team, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT t.id, t.name, t.created_by, t.created_at, tm.role,
		       (SELECT COUNT(*) FROM team_members x WHERE x.team_id = t.id) AS member_count
		FROM teams t
		JOIN team_members tm ON tm.team_id = t.id AND tm.user_id = ?
		ORDER BY t.id`, userID)
	if err != nil {
		return nil, fmt.Errorf("team.ListTeamsForUser: %w", err)
	}
	defer rows.Close()

	var teams []*domain.Team
	for rows.Next() {
		var t domain.Team
		var role string
		if err := rows.Scan(&t.ID, &t.Name, &t.CreatedBy, &t.CreatedAt, &role, &t.MemberCount); err != nil {
			return nil, fmt.Errorf("team.ListTeamsForUser/Scan: %w", err)
		}
		t.Role = domain.Role(role)
		teams = append(teams, &t)
	}
	return teams, rows.Err()
}

func (r *repo) getMemberRole(ctx context.Context, q mysql.Querier, teamID, userID int64) (domain.Role, bool, error) {
	var role string
	err := q.QueryRowContext(ctx,
		`SELECT role FROM team_members WHERE team_id = ? AND user_id = ?`,
		teamID, userID,
	).Scan(&role)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("team.GetMemberRole: %w", err)
	}
	return domain.Role(role), true, nil
}

func (r *repo) getUserByEmail(ctx context.Context, q mysql.Querier, email string) (*domain.User, error) {
	var u domain.User
	err := q.QueryRowContext(ctx,
		`SELECT id, email, name, created_at FROM users WHERE email = ?`, email,
	).Scan(&u.ID, &u.Email, &u.Name, &u.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, mysql.ErrNotFound
		}
		return nil, fmt.Errorf("team.getUserByEmail: %w", err)
	}
	return &u, nil
}

func (r *repo) teamExists(ctx context.Context, q mysql.Querier, teamID int64) (bool, error) {
	var exists int
	err := q.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM teams WHERE id = ?)`, teamID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("team.TeamExists: %w", err)
	}
	return exists == 1, nil
}

func (r *repo) teamStats(ctx context.Context, q mysql.Querier, userID int64) ([]*domain.TeamStats, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT t.id,
		       t.name,
		       COUNT(DISTINCT tm.user_id) AS member_count,
		       COUNT(DISTINCT CASE
		             WHEN tk.status = 'done' AND tk.updated_at >= (NOW() - INTERVAL 7 DAY)
		             THEN tk.id END) AS done_last_7_days
		FROM teams t
		JOIN team_members tm ON tm.team_id = t.id
		LEFT JOIN tasks tk ON tk.team_id = t.id
		WHERE t.id IN (SELECT team_id FROM team_members WHERE user_id = ?)
		GROUP BY t.id, t.name
		ORDER BY t.id`, userID)
	if err != nil {
		return nil, fmt.Errorf("team.TeamStats: %w", err)
	}
	defer rows.Close()

	var out []*domain.TeamStats
	for rows.Next() {
		var s domain.TeamStats
		if err := rows.Scan(&s.TeamID, &s.Name, &s.MemberCount, &s.DoneLast7Days); err != nil {
			return nil, fmt.Errorf("team.TeamStats/Scan: %w", err)
		}
		out = append(out, &s)
	}
	return out, rows.Err()
}

// Топ-3 создателя задач в каждой команде пользователя за последний месяц
func (r *repo) topCreators(ctx context.Context, q mysql.Querier, userID int64) ([]*domain.TopCreator, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT team_id, team_name, user_id, user_name, tasks_created, rnk
		FROM (
			SELECT t.team_id                AS team_id,
			       tm.name                  AS team_name,
			       t.created_by             AS user_id,
			       u.name                   AS user_name,
			       COUNT(*)                 AS tasks_created,
			       ROW_NUMBER() OVER (PARTITION BY t.team_id ORDER BY COUNT(*) DESC, t.created_by) AS rnk
			FROM tasks t
			JOIN teams tm ON tm.id = t.team_id
			JOIN users u  ON u.id = t.created_by
			WHERE t.created_at >= (NOW() - INTERVAL 1 MONTH)
			  AND t.team_id IN (SELECT team_id FROM team_members WHERE user_id = ?)
			GROUP BY t.team_id, tm.name, t.created_by, u.name
		) ranked
		WHERE rnk <= 3
		ORDER BY team_id, rnk`, userID)
	if err != nil {
		return nil, fmt.Errorf("team.TopCreators: %w", err)
	}
	defer rows.Close()

	var out []*domain.TopCreator
	for rows.Next() {
		var c domain.TopCreator
		if err := rows.Scan(&c.TeamID, &c.TeamName, &c.UserID, &c.UserName, &c.TasksCreated, &c.Rank); err != nil {
			return nil, fmt.Errorf("team.TopCreators/Scan: %w", err)
		}
		out = append(out, &c)
	}
	return out, rows.Err()
}
