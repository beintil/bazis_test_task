package mysql

import (
	"context"
	"database/sql"
	"fmt"
)

// Querier интерфейс для *sql.DB и *sql.Tx
type Querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// TxManager управляет транзакциями
type TxManager interface {
	WithTx(ctx context.Context, fn func(q Querier) error) error
}

type txManager struct {
	db *sql.DB
}

func NewTxManager(db *sql.DB) TxManager {
	return &txManager{db: db}
}

// WithTx открывает транзакцию, выполняет fn и коммитит, при ошибке/панике откатывает
func (m *txManager) WithTx(ctx context.Context, fn func(q Querier) error) (err error) {
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}

	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p) // Посути мы отлавливаем панику для ролбека, и повторно ее же и вызываем, для того чтобы задача завершилась
			// Эта паника отловится в миддлеваре и вернет корректную ошибку в транспорт
		}
		if err != nil {
			if rbErr := tx.Rollback(); rbErr != nil {
				err = fmt.Errorf("%w (rollback: %v)", err, rbErr)
			}
		}
	}()

	if err = fn(tx); err != nil {
		return err
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}
