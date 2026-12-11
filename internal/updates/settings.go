package updates

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var ErrStaleSettings = errors.New("image check settings changed; reload before saving")

type Settings struct {
	Enabled  bool
	Interval time.Duration
	Revision int64
}

type SettingsStore struct {
	db *sql.DB
}

func NewSettingsStore(db *sql.DB) *SettingsStore {
	return &SettingsStore{db: db}
}

func (s *SettingsStore) Settings(ctx context.Context) (Settings, error) {
	var settings Settings
	var interval int64
	if err := s.db.QueryRowContext(ctx, `SELECT enabled, interval_ns, revision
		FROM image_check_settings WHERE id = 1`).Scan(&settings.Enabled, &interval, &settings.Revision); err != nil {
		return Settings{}, fmt.Errorf("read image check settings: %w", err)
	}
	settings.Interval = time.Duration(interval)
	return settings, nil
}

func (s *SettingsStore) Save(ctx context.Context, settings Settings) error {
	if settings.Interval <= 0 || settings.Revision < 1 {
		return errors.New("invalid image check interval or revision")
	}
	result, err := s.db.ExecContext(ctx, `UPDATE image_check_settings
		SET enabled = ?, interval_ns = ?, revision = revision + 1
		WHERE id = 1 AND revision = ?`, settings.Enabled, int64(settings.Interval), settings.Revision)
	if err != nil {
		return fmt.Errorf("save image check settings: %w", err)
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify image check settings: %w", err)
	}
	if updated == 0 {
		var revision int64
		if err := s.db.QueryRowContext(ctx, `SELECT revision FROM image_check_settings WHERE id = 1`).Scan(&revision); err != nil {
			return fmt.Errorf("read image check settings after save: %w", err)
		}
		return ErrStaleSettings
	}
	return nil
}
