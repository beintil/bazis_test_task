package domain

import "time"

// Role роль пользователя внутри команды
type Role string

const (
	RoleOwner  Role = "owner"
	RoleAdmin  Role = "admin"
	RoleMember Role = "member"
)

func (r Role) Valid() bool {
	switch r {
	case RoleOwner, RoleAdmin, RoleMember:
		return true
	default:
		return false
	}
}

// CanManageMembers может ли роль приглашать участников (owner/admin)
func (r Role) CanManageMembers() bool {
	return r == RoleOwner || r == RoleAdmin
}

type Team struct {
	ID          int64
	Name        string
	CreatedBy   int64
	CreatedAt   time.Time
	Role        Role // роль текущего пользователя в команде
	MemberCount int
}

// TeamMember членство пользователя в команде с ролью
type TeamMember struct {
	TeamID   int64
	UserID   int64
	Role     Role
	JoinedAt time.Time
}

// CreateTeamInput входные данные создания команды
type CreateTeamInput struct {
	Name      string
	CreatedBy int64
}

// InviteInput  входные данные приглашения в команду
type InviteInput struct {
	TeamID  int64
	Email   string
	Role    Role
	Inviter int64
}

// TeamStats агрегат для аналитики
type TeamStats struct {
	TeamID        int64
	Name          string
	MemberCount   int
	DoneLast7Days int
}

// TopCreator топ создателей задач в команде за месяц
type TopCreator struct {
	TeamID       int64
	TeamName     string
	UserID       int64
	UserName     string
	TasksCreated int
	Rank         int
}
