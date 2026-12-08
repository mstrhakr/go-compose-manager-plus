package actions

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"path/filepath"
	"time"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/mstrhakr/go-compose-manager-plus/internal/discovery"
)

type Store struct {
	db        *sql.DB
	ownerPath string
}

// OpenStore owns a FULL-synchronous connection to the existing application WAL.
// Ordinary application/session connections retain their existing settings.
func OpenStore(ctx context.Context, application *sql.DB) (*Store, error) {
	var path string
	if err := application.QueryRowContext(ctx, `SELECT file FROM pragma_database_list WHERE name = 'main'`).Scan(&path); err != nil {
		return nil, fmt.Errorf("locate authoritative action database: %w", err)
	}
	if !filepath.IsAbs(path) {
		return nil, errors.New("authoritative actions require a file-backed application database")
	}
	options := url.Values{
		"mode":    {"rw"},
		"_pragma": {"foreign_keys(ON)", "busy_timeout(5000)", "synchronous(FULL)"},
	}
	uriPath := filepath.ToSlash(path)
	if uriPath[0] != '/' {
		uriPath = "/" + uriPath
	}
	dsn := (&url.URL{Scheme: "file", Path: uriPath, RawQuery: options.Encode()}).String()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open authoritative action database: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	fail := func(err error) (*Store, error) {
		return nil, errors.Join(err, db.Close())
	}
	var mode string
	if err := db.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&mode); err != nil {
		return fail(fmt.Errorf("read authoritative action journal mode: %w", err))
	}
	if mode != "wal" {
		return fail(errors.New("authoritative actions require the application's WAL journal mode"))
	}
	var synchronous int
	if err := db.QueryRowContext(ctx, `PRAGMA synchronous`).Scan(&synchronous); err != nil {
		return fail(fmt.Errorf("read authoritative action durability: %w", err))
	}
	if synchronous != 2 {
		return fail(errors.New("authoritative actions require FULL synchronous durability"))
	}
	return &Store{db: db, ownerPath: filepath.Join(filepath.Dir(path), "actions-owner.db")}, nil
}

func (s *Store) Close() error { return s.db.Close() }

type rowReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func readSettings(ctx context.Context, db rowReader) (Settings, error) {
	var settings Settings
	var seconds int64
	err := db.QueryRowContext(ctx, `SELECT workers, placement, pending_limit, snapshot_budget_bytes,
		force_start_wait_seconds, force_recreate, wait, rebuild FROM action_settings WHERE id = 1`).
		Scan(&settings.Workers, &settings.Placement, &settings.PendingLimit, &settings.SnapshotBudgetBytes,
			&seconds, &settings.Defaults.ForceRecreate, &settings.Defaults.Wait, &settings.Defaults.Rebuild)
	if err != nil {
		return Settings{}, fmt.Errorf("read action settings: %w", err)
	}
	settings.ForceStartWait = time.Duration(seconds) * time.Second
	return settings, nil
}

func (s *Store) Settings(ctx context.Context) (Settings, error) { return readSettings(ctx, s.db) }

func (s *Store) SetSettings(ctx context.Context, settings Settings) error {
	if settings.Workers < 1 || settings.Workers > 16 || !validPlacement(settings.Placement) ||
		settings.PendingLimit < 1 || settings.PendingLimit > MaxPending || settings.SnapshotBudgetBytes < 1 ||
		settings.ForceStartWait < time.Second || settings.ForceStartWait > 300*time.Second ||
		settings.ForceStartWait%time.Second != 0 {
		return errors.New("invalid action settings")
	}
	result, err := s.db.ExecContext(ctx, `UPDATE action_settings SET workers = ?, placement = ?, pending_limit = ?,
		snapshot_budget_bytes = ?, force_start_wait_seconds = ?, force_recreate = ?, wait = ?, rebuild = ? WHERE id = 1`,
		settings.Workers, settings.Placement, settings.PendingLimit, settings.SnapshotBudgetBytes,
		int64(settings.ForceStartWait/time.Second), settings.Defaults.ForceRecreate, settings.Defaults.Wait, settings.Defaults.Rebuild)
	if err != nil {
		return fmt.Errorf("save action settings: %w", err)
	}
	return requireUpdated(result, "action settings are unavailable")
}

func validPlacement(p Placement) bool { return p == Top || p == Bottom }

func (s *Store) SetProjectPolicy(ctx context.Context, path string, policy ProjectPolicy) error {
	if policy.Placement != nil && !validPlacement(*policy.Placement) ||
		policy.PendingLimit != nil && (*policy.PendingLimit < 1 || *policy.PendingLimit > MaxPending) {
		return errors.New("invalid project action policy")
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO action_project_policy(path, placement, pending_limit)
		VALUES (?, ?, ?) ON CONFLICT(path) DO UPDATE SET placement = excluded.placement, pending_limit = excluded.pending_limit`,
		path, policy.Placement, policy.PendingLimit)
	if err != nil {
		return fmt.Errorf("save project action policy: %w", err)
	}
	return nil
}

func validateActor(ctx context.Context, db rowReader, id string, version int64) error {
	var allowed bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users
		WHERE id = ? AND auth_version = ? AND must_change_password = 0)`, id, version).Scan(&allowed)
	if err != nil {
		return fmt.Errorf("validate action identity: %w", err)
	}
	if !allowed {
		return ErrActorUnavailable
	}
	return nil
}

func projectRoot(ctx context.Context, db rowReader, path string) (string, error) {
	var root string
	err := db.QueryRowContext(ctx, `SELECT p.root FROM discovered_projects p
		JOIN discovery_settings d ON d.id = 1 AND d.root = p.root
		WHERE p.path = ? AND p.active = 1`, path).Scan(&root)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrProjectUnavailable
	}
	if err != nil {
		return "", fmt.Errorf("read action project membership: %w", err)
	}
	return root, nil
}

func (s *Store) Prepare(ctx context.Context, request Request) (*Confirmation, error) {
	if request.Action != Up && request.Action != Down && request.Action != Update {
		return nil, errors.New("unsupported initial action")
	}
	if request.EngineID == "" || len(request.EngineID) > 256 || !filepath.IsAbs(request.Path) ||
		filepath.Clean(request.Path) != request.Path {
		return nil, errors.New("action requires an engine identity and clean absolute project path")
	}
	if request.Action != Up && (request.Options.ForceRecreate != nil || request.Options.Wait != nil) ||
		request.Action != Update && request.Options.Rebuild != nil {
		return nil, errors.New("action options do not match the selected action")
	}
	if err := validateActor(ctx, s.db, request.UserID, request.AuthVersion); err != nil {
		return nil, err
	}
	root, err := projectRoot(ctx, s.db, request.Path)
	if err != nil {
		return nil, err
	}
	settings, err := s.Settings(ctx)
	if err != nil {
		return nil, err
	}
	options := Options{}
	if request.Action == Up {
		options.ForceRecreate = optionValue(request.Options.ForceRecreate, settings.Defaults.ForceRecreate)
		options.Wait = optionValue(request.Options.Wait, settings.Defaults.Wait)
	} else if request.Action == Update {
		options.Rebuild = optionValue(request.Options.Rebuild, settings.Defaults.Rebuild)
	}
	id, err := newJobID()
	if err != nil {
		return nil, err
	}
	confirmation := &Confirmation{
		id:     id,
		userID: request.UserID, authVersion: request.AuthVersion,
		path: request.Path, root: root, engineID: request.EngineID,
		action: request.Action, options: options,
	}
	if err := resolveConfirmation(ctx, confirmation); err != nil {
		return nil, err
	}
	confirmation.expiresAt = time.Now().UTC().Add(confirmationLifetime)
	return confirmation, nil
}

func (s *Store) SaveConfirmation(ctx context.Context, confirmation *Confirmation) error {
	if confirmation == nil || confirmation.action != Update || confirmation.stored ||
		!validActionID(confirmation.id) || len(confirmation.payload) == 0 || len(confirmation.payload) > MaxSnapshotBytes {
		return errors.New("only a fresh, bounded Update confirmation can be saved")
	}
	options, err := json.Marshal(confirmation.options)
	if err != nil {
		return fmt.Errorf("encode action confirmation options: %w", err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin action confirmation save: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE action_settings SET id = id WHERE id = 1`)
	if err != nil {
		return fmt.Errorf("serialize action confirmation save: %w", err)
	}
	if err := requireUpdated(result, "action settings are unavailable"); err != nil {
		return err
	}
	if err := validateActor(ctx, tx, confirmation.userID, confirmation.authVersion); err != nil {
		return err
	}
	root, err := projectRoot(ctx, tx, confirmation.path)
	if err != nil {
		return err
	}
	if root != confirmation.root {
		return ErrProjectUnavailable
	}
	now := time.Now().UTC()
	if err := confirmation.checkExpiry(now); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM action_confirmations WHERE expires_at_ns <= ?`, now.UnixNano()); err != nil {
		return fmt.Errorf("expire old action confirmations: %w", err)
	}
	settings, err := readSettings(ctx, tx)
	if err != nil {
		return err
	}
	used, err := savedSnapshotBytes(ctx, tx, "")
	if err != nil {
		return err
	}
	if used > settings.SnapshotBudgetBytes || int64(len(confirmation.payload)) > settings.SnapshotBudgetBytes-used {
		return ErrSnapshotBudget
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO action_confirmations
		(id, user_id, auth_version, path, root, engine_id, action, options, fingerprint, payload, project_name, expires_at_ns)
		VALUES (?, ?, ?, ?, ?, ?, 'update', ?, ?, ?, ?, ?)`,
		confirmation.id, confirmation.userID, confirmation.authVersion, confirmation.path, confirmation.root,
		confirmation.engineID, options, confirmation.fingerprint, confirmation.payload, confirmation.projectName,
		confirmation.expiresAt.UnixNano())
	if err != nil {
		return fmt.Errorf("save action confirmation: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit action confirmation save: %w", err)
	}
	confirmation.stored = true
	return nil
}

func (s *Store) LoadConfirmation(ctx context.Context, id, userID string, authVersion int64) (*Confirmation, error) {
	if !validActionID(id) {
		return nil, ErrConfirmationNotFound
	}
	var confirmation Confirmation
	var optionsJSON []byte
	var expiresAt int64
	err := s.db.QueryRowContext(ctx, `SELECT id, user_id, auth_version, path, root, engine_id, action,
		options, fingerprint, payload, project_name, expires_at_ns FROM action_confirmations
		WHERE id = ? AND user_id = ? AND auth_version = ?`,
		id, userID, authVersion).Scan(
		&confirmation.id, &confirmation.userID, &confirmation.authVersion, &confirmation.path, &confirmation.root,
		&confirmation.engineID, &confirmation.action, &optionsJSON, &confirmation.fingerprint, &confirmation.payload,
		&confirmation.projectName, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrConfirmationNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read saved action confirmation: %w", err)
	}
	if err := json.Unmarshal(optionsJSON, &confirmation.options); err != nil {
		return nil, fmt.Errorf("decode saved action confirmation options: %w", err)
	}
	confirmation.expiresAt = time.Unix(0, expiresAt).UTC()
	confirmation.stored = true
	if confirmation.action != Update || len(confirmation.payload) == 0 || len(confirmation.payload) > MaxSnapshotBytes ||
		!filepath.IsAbs(confirmation.path) || filepath.Clean(confirmation.path) != confirmation.path ||
		confirmation.engineID == "" || len(confirmation.engineID) > 256 ||
		confirmation.options.ForceRecreate || confirmation.options.Wait {
		return nil, errors.New("saved action confirmation is inconsistent")
	}
	if err := validateActor(ctx, s.db, confirmation.userID, confirmation.authVersion); err != nil {
		return nil, err
	}
	if err := confirmation.checkExpiry(time.Now().UTC()); err != nil {
		return nil, err
	}
	project, err := discovery.UnmarshalConfiguration(confirmation.payload)
	if err != nil {
		return nil, fmt.Errorf("restore saved action confirmation configuration: %w", err)
	}
	fingerprint, err := discovery.ConfigurationFingerprint(project)
	if err != nil || fingerprint != confirmation.fingerprint || project.Name != confirmation.projectName ||
		project.WorkingDir != confirmation.path {
		return nil, errors.New("saved action confirmation configuration is inconsistent")
	}
	return &confirmation, nil
}

func (s *Store) CancelConfirmation(ctx context.Context, id, userID string, authVersion int64) error {
	if !validActionID(id) {
		return ErrConfirmationNotFound
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin action confirmation cancellation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE action_settings SET id = id WHERE id = 1`)
	if err != nil {
		return fmt.Errorf("serialize action confirmation cancellation: %w", err)
	}
	if err := requireUpdated(result, "action settings are unavailable"); err != nil {
		return err
	}
	if err := validateActor(ctx, tx, userID, authVersion); err != nil {
		return err
	}
	result, err = tx.ExecContext(ctx, `DELETE FROM action_confirmations
		WHERE id = ? AND user_id = ? AND auth_version = ?`, id, userID, authVersion)
	if err != nil {
		return fmt.Errorf("cancel action confirmation: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify action confirmation cancellation: %w", err)
	}
	if count != 1 {
		return ErrConfirmationNotFound
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit action confirmation cancellation: %w", err)
	}
	return nil
}

func (s *Store) ExpireConfirmations(ctx context.Context, now time.Time) (int64, error) {
	result, err := s.db.ExecContext(ctx, `DELETE FROM action_confirmations WHERE expires_at_ns <= ?`, now.UTC().UnixNano())
	if err != nil {
		return 0, fmt.Errorf("expire action confirmations: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count expired action confirmations: %w", err)
	}
	return count, nil
}

func optionValue(value *bool, fallback bool) bool {
	if value != nil {
		return *value
	}
	return fallback
}

func resolveConfirmation(ctx context.Context, c *Confirmation) error {
	project, err := discovery.ResolveActionProject(ctx, c.root, c.path)
	if err != nil {
		return err
	}
	payload, err := discovery.MarshalConfiguration(project)
	if err != nil {
		return err
	}
	if len(payload) > MaxSnapshotBytes {
		return ErrSnapshotTooLarge
	}
	fingerprint, err := discovery.ConfigurationFingerprint(project)
	if err != nil {
		return err
	}
	restored, err := discovery.UnmarshalConfiguration(payload)
	if err != nil {
		return err
	}
	restoredFingerprint, err := discovery.ConfigurationFingerprint(restored)
	if err != nil || fingerprint != restoredFingerprint {
		return errors.New("resolved configuration cannot be safely round-tripped for execution")
	}
	c.payload, c.fingerprint, c.projectName = payload, fingerprint, project.Name
	return nil
}

func (s *Store) Confirm(ctx context.Context, c *Confirmation, replaceID string) (Admission, error) {
	if c == nil || len(c.payload) == 0 {
		return Admission{}, errors.New("a prepared action confirmation is required")
	}
	if err := validateActor(ctx, s.db, c.userID, c.authVersion); err != nil {
		return Admission{}, err
	}
	if admission, found, err := admitted(ctx, s.db, c); found || err != nil {
		return admission, err
	}
	if err := c.checkExpiry(time.Now().UTC()); err != nil {
		return Admission{}, err
	}
	root, err := projectRoot(ctx, s.db, c.path)
	if err != nil {
		return Admission{}, err
	}
	if root != c.root {
		return Admission{}, ErrProjectUnavailable
	}
	current := *c
	if err := resolveConfirmation(ctx, &current); err != nil {
		return Admission{}, err
	}
	if current.fingerprint != c.fingerprint {
		if c.stored {
			if err := s.refreshConfirmation(ctx, c, &current); err != nil {
				return Admission{}, err
			}
			current.stored = true
		}
		return Admission{}, &ConfigurationChangedError{Confirmation: &current}
	}
	return s.admit(ctx, &current, replaceID)
}

func (s *Store) refreshConfirmation(ctx context.Context, previous, current *Confirmation) error {
	if previous.action != Update || current.action != previous.action || previous.id != current.id || previous.userID != current.userID ||
		previous.authVersion != current.authVersion || previous.path != current.path ||
		previous.root != current.root || previous.engineID != current.engineID ||
		previous.options != current.options || previous.expiresAt != current.expiresAt ||
		len(current.payload) == 0 || len(current.payload) > MaxSnapshotBytes || current.projectName == "" {
		return errors.New("updated action confirmation is inconsistent")
	}
	options, err := json.Marshal(current.options)
	if err != nil {
		return fmt.Errorf("encode updated action confirmation options: %w", err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin action confirmation refresh: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE action_settings SET id = id WHERE id = 1`)
	if err != nil {
		return fmt.Errorf("serialize action confirmation refresh: %w", err)
	}
	if err := requireUpdated(result, "action settings are unavailable"); err != nil {
		return err
	}
	if err := validateActor(ctx, tx, previous.userID, previous.authVersion); err != nil {
		return err
	}
	var settings Settings
	settings, err = readSettings(ctx, tx)
	if err != nil {
		return err
	}
	used, err := savedSnapshotBytes(ctx, tx, previous.id)
	if err != nil {
		return err
	}
	if used > settings.SnapshotBudgetBytes || int64(len(current.payload)) > settings.SnapshotBudgetBytes-used {
		return ErrSnapshotBudget
	}
	result, err = tx.ExecContext(ctx, `UPDATE action_confirmations SET fingerprint = ?, payload = ?,
		project_name = ?, options = ? WHERE id = ? AND user_id = ? AND auth_version = ? AND path = ?
		AND root = ? AND engine_id = ? AND action = 'update' AND options = ? AND fingerprint = ?
		AND payload = ? AND project_name = ? AND expires_at_ns = ? AND expires_at_ns > ?`,
		current.fingerprint, current.payload, current.projectName, options,
		previous.id, previous.userID, previous.authVersion, previous.path, previous.root, previous.engineID,
		options, previous.fingerprint, previous.payload, previous.projectName, previous.expiresAt.UnixNano(),
		time.Now().UTC().UnixNano())
	if err != nil {
		return fmt.Errorf("refresh action confirmation: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify action confirmation refresh: %w", err)
	}
	if count != 1 {
		return ErrConfirmationNotFound
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit action confirmation refresh: %w", err)
	}
	return nil
}

func (s *Store) admit(ctx context.Context, c *Confirmation, replaceID string) (Admission, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Admission{}, fmt.Errorf("begin action admission: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	// Acquire SQLite's writer ownership before checking mutable admission state.
	result, err := tx.ExecContext(ctx, `UPDATE action_settings SET id = id WHERE id = 1`)
	if err != nil {
		return Admission{}, fmt.Errorf("serialize action admission: %w", err)
	}
	if err := requireUpdated(result, "action settings are unavailable"); err != nil {
		return Admission{}, err
	}
	if err := validateActor(ctx, tx, c.userID, c.authVersion); err != nil {
		return Admission{}, err
	}
	if admission, found, err := admitted(ctx, tx, c); found || err != nil {
		return admission, err
	}
	if err := c.checkExpiry(time.Now().UTC()); err != nil {
		return Admission{}, err
	}
	if c.stored {
		if err := requireStoredConfirmation(ctx, tx, c); err != nil {
			return Admission{}, err
		}
	}
	root, err := projectRoot(ctx, tx, c.path)
	if err != nil {
		return Admission{}, err
	}
	if root != c.root {
		return Admission{}, ErrProjectUnavailable
	}
	settings, err := readSettings(ctx, tx)
	if err != nil {
		return Admission{}, err
	}
	var placement string
	var limit int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(p.placement, ?), COALESCE(p.pending_limit, ?)
		FROM (SELECT 1) seed LEFT JOIN action_project_policy p ON p.path = ?`,
		settings.Placement, settings.PendingLimit, c.path).Scan(&placement, &limit); err != nil {
		return Admission{}, fmt.Errorf("read project action policy: %w", err)
	}
	now := time.Now().UTC()
	var protected int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM action_jobs
		WHERE state = 'canceled' AND confirmation_expires_at_ns > ?`, now.UnixNano()).Scan(&protected); err != nil {
		return Admission{}, fmt.Errorf("count protected action retry records: %w", err)
	}
	if protected >= maxCanceledHistory {
		return Admission{}, ErrAdmissionHistoryFull
	}
	var pending, folderPending int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(CASE
		WHEN path = ? AND user_id IS NOT NULL AND action != 'check' THEN 1 ELSE 0 END), 0)
		FROM action_jobs WHERE state = 'pending'`, c.path).Scan(&pending, &folderPending); err != nil {
		return Admission{}, fmt.Errorf("count pending actions: %w", err)
	}
	if replaceID != "" {
		var replaceable int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM action_jobs
			WHERE id = ? AND path = ? AND state = 'pending' AND user_id IS NOT NULL AND action != 'check'`,
			replaceID, c.path).Scan(&replaceable); err != nil {
			return Admission{}, fmt.Errorf("check pending action replacement: %w", err)
		}
		if replaceable != 1 {
			return Admission{}, ErrReplacementUnavailable
		}
		if folderPending >= limit {
			result, err := tx.ExecContext(ctx, `UPDATE action_jobs SET state = 'canceled', completed_at_ns = ?
				WHERE id = ? AND path = ? AND state = 'pending' AND user_id IS NOT NULL AND action != 'check'`,
				now.UnixNano(), replaceID, c.path)
			if err != nil {
				return Admission{}, fmt.Errorf("reserve pending action replacement: %w", err)
			}
			updated, err := result.RowsAffected()
			if err != nil {
				return Admission{}, fmt.Errorf("verify pending action replacement: %w", err)
			}
			if updated != 1 {
				return Admission{}, ErrReplacementUnavailable
			}
			pending--
			folderPending--
		}
	}
	if folderPending >= limit {
		return Admission{}, ErrPendingLimit
	}
	if pending >= MaxPending {
		return Admission{}, ErrQueueFull
	}
	digest := sha256.Sum256(c.payload)
	snapshotID := hex.EncodeToString(digest[:])
	var existing []byte
	err = tx.QueryRowContext(ctx, `SELECT payload FROM action_snapshots WHERE id = ?`, snapshotID).Scan(&existing)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Admission{}, fmt.Errorf("read saved configuration identity: %w", err)
	}
	additional := len(c.payload)
	if err == nil {
		if !bytes.Equal(existing, c.payload) {
			return Admission{}, errors.New("saved configuration snapshot identity is inconsistent")
		}
		additional = 0
	}
	excludeConfirmation := ""
	if c.stored {
		excludeConfirmation = c.id
	}
	used, err := savedSnapshotBytes(ctx, tx, excludeConfirmation)
	if err != nil {
		return Admission{}, err
	}
	if used > settings.SnapshotBudgetBytes || int64(additional) > settings.SnapshotBudgetBytes-used {
		return Admission{}, ErrSnapshotBudget
	}
	if additional != 0 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO action_snapshots(id, fingerprint, payload) VALUES (?, ?, ?)`,
			snapshotID, c.fingerprint, c.payload); err != nil {
			return Admission{}, fmt.Errorf("save confirmed configuration snapshot: %w", err)
		}
	}
	var position int64
	if placement == string(Top) {
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(queue_position), 0) FROM action_jobs WHERE state = 'pending'
			AND (path = ? OR (engine_id = ? AND project_name = ?))`, c.path, c.engineID, c.projectName).Scan(&position); err != nil {
			return Admission{}, fmt.Errorf("locate shared action predecessors: %w", err)
		}
	} else if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(queue_position), 0) FROM action_jobs WHERE state = 'pending'`).Scan(&position); err != nil {
		return Admission{}, fmt.Errorf("locate pending queue end: %w", err)
	}
	if position == math.MaxInt64 {
		return Admission{}, errors.New("pending queue position range is exhausted")
	}
	position++
	if _, err := tx.ExecContext(ctx, `UPDATE action_jobs SET queue_position = queue_position + 1
		WHERE state = 'pending' AND queue_position >= ?`, position); err != nil {
		return Admission{}, fmt.Errorf("place pending action: %w", err)
	}
	options, err := json.Marshal(c.options)
	if err != nil {
		return Admission{}, fmt.Errorf("encode confirmed action options: %w", err)
	}
	job := Job{ID: c.id, UserID: c.userID, Path: c.path, Root: c.root, EngineID: c.engineID,
		ProjectName: c.projectName, Action: c.action, Options: c.options, SnapshotID: snapshotID,
		State: Pending, Position: position, CreatedAt: now}
	if _, err := tx.ExecContext(ctx, `INSERT INTO action_jobs
		(id, user_id, path, root, engine_id, project_name, action, options, snapshot_id, state, queue_position, created_at_ns, confirmation_expires_at_ns)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'pending', ?, ?, ?)`,
		job.ID, job.UserID, job.Path, job.Root, job.EngineID, job.ProjectName, job.Action, options, job.SnapshotID,
		job.Position, now.UnixNano(), c.expiresAt.UnixNano()); err != nil {
		return Admission{}, fmt.Errorf("save pending action: %w", err)
	}
	if c.stored {
		result, err := tx.ExecContext(ctx, `DELETE FROM action_confirmations
			WHERE id = ? AND user_id = ? AND auth_version = ? AND fingerprint = ? AND payload = ?`,
			c.id, c.userID, c.authVersion, c.fingerprint, c.payload)
		if err != nil {
			return Admission{}, fmt.Errorf("consume saved action confirmation: %w", err)
		}
		count, err := result.RowsAffected()
		if err != nil {
			return Admission{}, fmt.Errorf("verify saved action confirmation consumption: %w", err)
		}
		if count != 1 {
			return Admission{}, ErrConfirmationNotFound
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM action_jobs WHERE state = 'canceled'
		AND confirmation_expires_at_ns <= ? AND completed_at_ns < ?`,
		now.UnixNano(), now.Add(-24*time.Hour).UnixNano()); err != nil {
		return Admission{}, fmt.Errorf("expire canceled action history: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM action_jobs WHERE id IN (
		SELECT id FROM action_jobs WHERE state = 'canceled' AND confirmation_expires_at_ns <= ?
		ORDER BY completed_at_ns, id
		LIMIT MAX(0, (SELECT COUNT(*) FROM action_jobs WHERE state = 'canceled') - ?))`,
		now.UnixNano(), maxCanceledHistory); err != nil {
		return Admission{}, fmt.Errorf("bound canceled action history: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Admission{}, fmt.Errorf("commit action admission: %w", err)
	}
	return Admission{Job: job, PendingCount: pending + 1, WarnPending: pending+1 >= PendingWarning}, nil
}

func admitted(ctx context.Context, db rowReader, c *Confirmation) (Admission, bool, error) {
	job, err := scanJob(db.QueryRowContext(ctx, `SELECT `+jobColumns+` FROM action_jobs WHERE id = ?`, c.id))
	if errors.Is(err, ErrJobNotFound) {
		return Admission{}, false, nil
	}
	if err != nil {
		return Admission{}, false, err
	}
	if job.UserID != c.userID || job.Path != c.path || job.EngineID != c.engineID ||
		job.Action != c.action || job.Options != c.options {
		return Admission{}, false, errors.New("accepted action identity is inconsistent")
	}
	var pending int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM action_jobs WHERE state = 'pending'`).Scan(&pending); err != nil {
		return Admission{}, false, fmt.Errorf("read accepted action queue: %w", err)
	}
	return Admission{Job: job, PendingCount: pending, WarnPending: pending >= PendingWarning}, true, nil
}

func requireUpdated(result sql.Result, message string) error {
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify action state update: %w", err)
	}
	if count != 1 {
		return errors.New(message)
	}
	return nil
}

func validActionID(id string) bool {
	if len(id) != 32 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

func savedSnapshotBytes(ctx context.Context, db rowReader, excludeConfirmationID string) (int64, error) {
	var accepted, confirmations int64
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(SUM(length(payload)), 0) FROM action_snapshots`).Scan(&accepted); err != nil {
		return 0, fmt.Errorf("measure saved configuration snapshots: %w", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(SUM(length(payload)), 0) FROM action_confirmations
		WHERE id != ?`, excludeConfirmationID).Scan(&confirmations); err != nil {
		return 0, fmt.Errorf("measure pending action confirmation snapshots: %w", err)
	}
	if accepted < 0 || confirmations < 0 || accepted > math.MaxInt64-confirmations {
		return 0, errors.New("saved configuration snapshot size is invalid")
	}
	return accepted + confirmations, nil
}

func requireStoredConfirmation(ctx context.Context, db rowReader, c *Confirmation) error {
	options, err := json.Marshal(c.options)
	if err != nil {
		return fmt.Errorf("encode action confirmation options: %w", err)
	}
	var exists bool
	err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM action_confirmations WHERE id = ?
		AND user_id = ? AND auth_version = ? AND path = ? AND root = ? AND engine_id = ?
		AND action = ? AND options = ? AND fingerprint = ? AND payload = ? AND project_name = ?
		AND expires_at_ns = ? AND expires_at_ns > ?)`,
		c.id, c.userID, c.authVersion, c.path, c.root, c.engineID, c.action, options,
		c.fingerprint, c.payload, c.projectName, c.expiresAt.UnixNano(), time.Now().UTC().UnixNano()).Scan(&exists)
	if err != nil {
		return fmt.Errorf("verify saved action confirmation: %w", err)
	}
	if !exists {
		return ErrConfirmationNotFound
	}
	return nil
}

func newJobID() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", fmt.Errorf("generate action identity: %w", err)
	}
	return hex.EncodeToString(id[:]), nil
}

const jobColumns = `id, user_id, path, root, engine_id, project_name, action, options,
	snapshot_id, state, queue_position, created_at_ns, completed_at_ns, failure_reason`

type rowScanner interface{ Scan(...any) error }

func scanJob(row rowScanner) (Job, error) {
	var job Job
	var userID, snapshotID sql.NullString
	var options []byte
	var created int64
	var completed sql.NullInt64
	if err := row.Scan(&job.ID, &userID, &job.Path, &job.Root, &job.EngineID, &job.ProjectName,
		&job.Action, &options, &snapshotID, &job.State, &job.Position, &created, &completed, &job.FailureReason); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Job{}, ErrJobNotFound
		}
		return Job{}, fmt.Errorf("read action job: %w", err)
	}
	job.UserID, job.SnapshotID = userID.String, snapshotID.String
	var saved struct {
		ForceRecreate *bool
		Wait          *bool
		Rebuild       *bool
	}
	if err := json.Unmarshal(options, &saved); err != nil ||
		saved.ForceRecreate == nil || saved.Wait == nil || saved.Rebuild == nil {
		return Job{}, errors.New("saved action options are invalid")
	}
	job.Options = Options{ForceRecreate: *saved.ForceRecreate, Wait: *saved.Wait, Rebuild: *saved.Rebuild}
	job.CreatedAt = time.Unix(0, created).UTC()
	if completed.Valid {
		value := time.Unix(0, completed.Int64).UTC()
		job.CompletedAt = &value
	}
	return job, nil
}

func (s *Store) Job(ctx context.Context, id string) (Job, error) {
	return scanJob(s.db.QueryRowContext(ctx, `SELECT `+jobColumns+` FROM action_jobs WHERE id = ?`, id))
}

func (s *Store) Pending(ctx context.Context) ([]Job, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+jobColumns+` FROM action_jobs
		WHERE state = 'pending' ORDER BY queue_position, id`)
	if err != nil {
		return nil, fmt.Errorf("read pending action queue: %w", err)
	}
	defer rows.Close()
	jobs := []Job{}
	for rows.Next() {
		job, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read pending action queue: %w", err)
	}
	return jobs, nil
}

func (s *Store) Configuration(ctx context.Context, id string) (*types.Project, error) {
	return configuration(ctx, s.db, id)
}

func configuration(ctx context.Context, db rowReader, id string) (*types.Project, error) {
	var payload []byte
	var snapshotID, fingerprint, name, path string
	err := db.QueryRowContext(ctx, `SELECT s.payload, s.id, s.fingerprint, j.project_name, j.path
		FROM action_jobs j JOIN action_snapshots s ON s.id = j.snapshot_id WHERE j.id = ?`, id).
		Scan(&payload, &snapshotID, &fingerprint, &name, &path)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrJobNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read saved action configuration: %w", err)
	}
	digest := sha256.Sum256(payload)
	if len(payload) > MaxSnapshotBytes || hex.EncodeToString(digest[:]) != snapshotID {
		return nil, errors.New("saved action configuration payload is inconsistent")
	}
	project, err := discovery.UnmarshalConfiguration(payload)
	if err != nil {
		return nil, err
	}
	matches, err := discovery.MatchesSavedConfigurationFingerprint(project, fingerprint)
	if err != nil || !matches || project.Name != name || project.WorkingDir != path {
		return nil, errors.New("saved action configuration identity is inconsistent")
	}
	return project, nil
}
