package mysql

import "errors"

// ErrNotFound - запись не найдена в БД
var ErrNotFound = errors.New("mysql: record not found")
