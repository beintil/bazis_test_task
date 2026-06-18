package tests

import (
	"bazis_test_task/internal/config"
	"bazis_test_task/internal/domain"
	"bazis_test_task/internal/modules/auth"
	"bazis_test_task/internal/modules/task"
	"bazis_test_task/internal/modules/team"
	dbmysql "bazis_test_task/internal/shared/database/mysql"
	srverr "bazis_test_task/internal/shared/server_error"
	"bazis_test_task/pkg/client/email"
	"bazis_test_task/pkg/logger"
	"context"
	"database/sql"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	tcmysql "github.com/testcontainers/testcontainers-go/modules/mysql"
)

// setupMySQL поднимает контейнер MySQL, применяет миграции и возвращает пул.
func setupMySQL(t *testing.T) *sql.DB {
	t.Helper()
	ctx := context.Background()

	ctr, err := tcmysql.Run(ctx, "mysql:8.0",
		tcmysql.WithDatabase("taskmanager"),
		tcmysql.WithUsername("app"),
		tcmysql.WithPassword("app_password"),
	)
	if err != nil {
		t.Fatalf("start mysql container: %v", err)
	}
	t.Cleanup(func() { _ = ctr.Terminate(ctx) })

	dsn, err := ctr.ConnectionString(ctx, "parseTime=true", "multiStatements=true", "loc=UTC")
	if err != nil {
		t.Fatalf("connection string: %v", err)
	}

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if err = db.Ping(); err == nil {
			break
		}
		time.Sleep(time.Second)
	}
	if err != nil {
		t.Fatalf("ping db: %v", err)
	}

	log, _ := logger.NewLogger()
	if err := dbmysql.Migrate(db, log); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

// TestIntegration_TeamAndTaskFlow прогоняет полный сценарий через сервисный слой
// (репозитории напрямую не вызываются) против реального MySQL.
func TestIntegration_TeamAndTaskFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test (requires Docker)")
	}

	ctx := context.Background()
	db := setupMySQL(t)
	log, _ := logger.NewLogger()

	cfg := config.NewTestConfig("integration-secret", 3600)
	tx := dbmysql.NewTxManager(db)
	emailSender := email.NewSender(email.Config{}, log)

	authSvc := auth.NewService(auth.NewRepository(), db, cfg, log)
	teamSvc := team.NewService(team.NewRepository(), db, tx, emailSender, log)
	// nil redis — кеш fail-open, для интеграции работаем напрямую с MySQL.
	taskSvc := task.NewService(task.NewRepository(), db, tx, teamSvc, nil, time.Minute, log)

	// --- Пользователи (через сервис аутентификации) ---
	owner := register(t, authSvc, "owner@example.com", "Owner")
	member := register(t, authSvc, "member@example.com", "Member")
	stranger := register(t, authSvc, "stranger@example.com", "Stranger")

	// --- Команда: создатель становится owner ---
	tm, srvErr := teamSvc.Create(ctx, domain.CreateTeamInput{Name: "Alpha", CreatedBy: owner})
	mustNoSrv(t, srvErr)

	// --- Приглашение участника (owner -> member) ---
	_, srvErr = teamSvc.Invite(ctx, domain.InviteInput{TeamID: tm.ID, Email: "member@example.com", Role: domain.RoleMember, Inviter: owner})
	mustNoSrv(t, srvErr)

	// member не может приглашать (нет прав) — проверка ролевой модели.
	if _, e := teamSvc.Invite(ctx, domain.InviteInput{TeamID: tm.ID, Email: "stranger@example.com", Role: domain.RoleMember, Inviter: member}); e == nil {
		t.Fatal("member must not be allowed to invite")
	}

	// --- Список команд пользователя ---
	teams, srvErr := teamSvc.List(ctx, owner)
	mustNoSrv(t, srvErr)
	if len(teams) != 1 || teams[0].MemberCount != 2 || teams[0].Role != domain.RoleOwner {
		t.Fatalf("unexpected teams: %+v", teams)
	}

	// --- Задачи ---
	done := domain.StatusDone
	todo := domain.StatusTodo
	t1, srvErr := taskSvc.Create(ctx, domain.CreateTaskInput{TeamID: tm.ID, Title: "T1", Status: done, CreatedBy: owner, AssigneeID: &member})
	mustNoSrv(t, srvErr)
	_, srvErr = taskSvc.Create(ctx, domain.CreateTaskInput{TeamID: tm.ID, Title: "T2", Status: todo, CreatedBy: member})
	mustNoSrv(t, srvErr)
	// Задача с assignee, не входящим в команду (нарушение целостности).
	_, srvErr = taskSvc.Create(ctx, domain.CreateTaskInput{TeamID: tm.ID, Title: "Bad", Status: todo, CreatedBy: owner, AssigneeID: &stranger})
	mustNoSrv(t, srvErr)

	// stranger не член команды — создавать задачи нельзя.
	if _, e := taskSvc.Create(ctx, domain.CreateTaskInput{TeamID: tm.ID, Title: "Nope", CreatedBy: stranger}); e == nil {
		t.Fatal("non-member must not create tasks")
	}

	// --- Фильтрация + пагинация на уровне БД ---
	page, srvErr := taskSvc.List(ctx, owner, domain.TaskFilter{TeamID: tm.ID, Limit: 2, Offset: 0})
	mustNoSrv(t, srvErr)
	if page.Total != 3 || len(page.Items) != 2 {
		t.Fatalf("expected total=3 page=2, got total=%d page=%d", page.Total, len(page.Items))
	}
	todoPage, srvErr := taskSvc.List(ctx, owner, domain.TaskFilter{TeamID: tm.ID, Status: &todo, Limit: 10})
	mustNoSrv(t, srvErr)
	if todoPage.Total != 2 {
		t.Fatalf("expected 2 todo tasks, got %d", todoPage.Total)
	}

	// --- Аналитика (а): JOIN 3 таблиц + агрегация ---
	stats, srvErr := teamSvc.Stats(ctx, owner)
	mustNoSrv(t, srvErr)
	if len(stats) != 1 || stats[0].MemberCount != 2 || stats[0].DoneLast7Days != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	// --- Аналитика (б): оконная функция ---
	top, srvErr := teamSvc.TopCreators(ctx, owner)
	mustNoSrv(t, srvErr)
	if len(top) == 0 {
		t.Fatal("expected top creators")
	}

	// --- Аналитика (в): нарушение целостности ---
	invalid, srvErr := taskSvc.InvalidAssignees(ctx, owner)
	mustNoSrv(t, srvErr)
	if len(invalid) != 1 || invalid[0].Title != "Bad" {
		t.Fatalf("expected 1 invalid-assignee task, got %+v", invalid)
	}

	// --- Обновление задачи -> история изменений (аудит) ---
	newTitle := "T1-renamed"
	_, srvErr = taskSvc.Update(ctx, owner, t1.ID, domain.UpdateTaskInput{Title: &newTitle})
	mustNoSrv(t, srvErr)
	hist, srvErr := taskSvc.History(ctx, owner, t1.ID)
	mustNoSrv(t, srvErr)
	if len(hist) != 1 || hist[0].Field != "title" || hist[0].NewValue != newTitle {
		t.Fatalf("unexpected history: %+v", hist)
	}

	// --- Комментарии ---
	_, srvErr = taskSvc.CreateComment(ctx, member, domain.CreateCommentInput{TaskID: t1.ID, Body: "looks good"})
	mustNoSrv(t, srvErr)
	comments, srvErr := taskSvc.ListComments(ctx, owner, t1.ID)
	mustNoSrv(t, srvErr)
	if len(comments) != 1 || comments[0].Body != "looks good" {
		t.Fatalf("unexpected comments: %+v", comments)
	}
}

func register(t *testing.T, svc auth.Service, email, name string) int64 {
	t.Helper()
	tokens, err := svc.Register(context.Background(), domain.RegisterInput{Email: email, Password: "Passw0rd!", Name: name})
	mustNoSrv(t, err)
	if tokens.AccessToken == "" {
		t.Fatalf("register %s: empty token", email)
	}
	return tokens.User.ID
}

func mustNoSrv(t *testing.T, e srverr.ServerError) {
	t.Helper()
	if e != nil {
		t.Fatalf("unexpected service error: %v", e.Error())
	}
}
