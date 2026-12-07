package actions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
)

// schedulerOwnership holds a SQLite write transaction for the scheduler's
// lifetime. The separate database leaves the application WAL writable.
type schedulerOwnership struct {
	db *sql.DB
	tx *sql.Tx
}

func acquireSchedulerOwnership(ctx context.Context, path string) (*schedulerOwnership, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("action scheduler requires an absolute ownership database path")
	}
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() {
			return nil, errors.New("action scheduler ownership database must be a regular file")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("inspect action scheduler ownership database: %w", err)
	}
	uriPath := filepath.ToSlash(path)
	if uriPath[0] != '/' {
		uriPath = "/" + uriPath
	}
	dsn := (&url.URL{Scheme: "file", Path: uriPath}).String()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open action scheduler ownership database: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	fail := func(err error) (*schedulerOwnership, error) {
		return nil, errors.Join(err, db.Close())
	}
	if err := db.PingContext(ctx); err != nil {
		return fail(fmt.Errorf("connect action scheduler ownership database: %w", err))
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return fail(fmt.Errorf("restrict action scheduler ownership database permissions: %w", err))
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS owner (id INTEGER PRIMARY KEY CHECK (id = 1))`); err != nil {
		return fail(fmt.Errorf("initialize action scheduler ownership: %w", err))
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fail(fmt.Errorf("begin action scheduler ownership: %w", err))
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO owner(id) VALUES (1)`); err != nil {
		return fail(errors.Join(fmt.Errorf("acquire exclusive action scheduler ownership: %w", err), tx.Rollback()))
	}
	return &schedulerOwnership{db: db, tx: tx}, nil
}

func (owner *schedulerOwnership) close() error {
	return errors.Join(owner.tx.Rollback(), owner.db.Close())
}
