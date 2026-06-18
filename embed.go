package bazis_test_task

import "embed"

// MigrationsFS содержит SQL миграции, встроенные в бинарник
// По факту сделал фигню, можно было и без этого, напрямую гуся запустить через команды в докерфайле или через
// макфайл, но просто чтобы знали что я так умею
//
//go:embed migrations/*.sql
var MigrationsFS embed.FS
