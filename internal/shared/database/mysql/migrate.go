package mysql

import (
	root "bazis_test_task"
	"bazis_test_task/pkg/logger"
	"database/sql"
	"fmt"

	"github.com/pressly/goose/v3"
)

// Migrate применяет все миграции (goose) из встроенной FS к базе MySQL
func Migrate(db *sql.DB, log logger.Logger) error {
	goose.SetBaseFS(root.MigrationsFS)
	goose.SetLogger(gooseLogger{log})

	if err := goose.SetDialect("mysql"); err != nil {
		return fmt.Errorf("goose set dialect: %w", err)
	}
	if err := goose.Up(db, "migrations"); err != nil {
		return fmt.Errorf("goose up: %w", err)
	}
	log.Info("migrations applied successfully")
	return nil
}

type gooseLogger struct{ log logger.Logger }

func (g gooseLogger) Printf(format string, v ...interface{}) { g.log.Infof(format, v...) }
func (g gooseLogger) Fatalf(format string, v ...interface{}) { g.log.Fatalf(format, v...) }
