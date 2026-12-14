package actions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

const (
	maxJobOutputBytes = 1 << 20
	outputTargetBytes = 32 << 20
	outputRetention   = 24 * time.Hour
	outputEvictBatch  = 1 << 20
)

var (
	ErrOutputNotFound    = errors.New("action output was not found")
	ErrOutputUnavailable = errors.New("action output recording is unavailable")
)

// OutputStore is an internal, single-owner store. It does not start or observe
// jobs and must not be used as evidence of an action's outcome.
type OutputStore struct {
	mu     sync.Mutex
	db     *sql.DB
	path   string
	target int64
}

type JobOutput struct {
	JobID       string
	UserID      string
	Path        string
	EngineID    string
	ProjectName string
	Action      Action
	CompletedAt *time.Time
	Data        []byte
	Truncated   bool
	Unavailable bool
}

// OpenOutputStore reserves a dedicated database for one output owner. Its
// target measures SQLite file lengths, not allocated blocks or peak usage.
func OpenOutputStore(ctx context.Context, dataDir string) (*OutputStore, error) {
	if dataDir == "" {
		return nil, errors.New("action output directory is required")
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("create action output directory: %w", err)
	}
	path, err := filepath.Abs(filepath.Join(dataDir, "action-output.db"))
	if err != nil {
		return nil, fmt.Errorf("resolve action output database: %w", err)
	}
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() {
			return nil, errors.New("action output database must be a regular file")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("inspect action output database: %w", err)
	}
	options := url.Values{"_pragma": {"foreign_keys(ON)", "busy_timeout(5000)", "synchronous(FULL)"}}
	uriPath := filepath.ToSlash(path)
	if uriPath[0] != '/' {
		uriPath = "/" + uriPath
	}
	dsn := (&url.URL{Scheme: "file", Path: uriPath, RawQuery: options.Encode()}).String()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open action output database: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	fail := func(err error) (*OutputStore, error) { return nil, errors.Join(err, db.Close()) }
	if err := db.PingContext(ctx); err != nil {
		return fail(fmt.Errorf("connect action output database: %w", err))
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return fail(fmt.Errorf("restrict action output database permissions: %w", err))
	}
	if _, err := db.ExecContext(ctx, `PRAGMA auto_vacuum = FULL`); err != nil {
		return fail(fmt.Errorf("configure action output vacuum: %w", err))
	}
	var journalMode, lockingMode string
	if err := db.QueryRowContext(ctx, `PRAGMA journal_mode = WAL`).Scan(&journalMode); err != nil {
		return fail(fmt.Errorf("configure action output journal: %w", err))
	}
	if err := db.QueryRowContext(ctx, `PRAGMA locking_mode = EXCLUSIVE`).Scan(&lockingMode); err != nil {
		return fail(fmt.Errorf("configure action output ownership: %w", err))
	}
	if journalMode != "wal" || lockingMode != "exclusive" {
		return fail(errors.New("action output requires WAL and exclusive locking"))
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fail(fmt.Errorf("begin action output initialization: %w", err))
	}
	defer func() { _ = tx.Rollback() }()
	failTx := func(err error) (*OutputStore, error) {
		return fail(errors.Join(err, tx.Rollback()))
	}
	var version int
	if err := tx.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		return failTx(fmt.Errorf("read action output schema: %w", err))
	}
	if version == 0 {
		var count int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`).Scan(&count); err != nil {
			return failTx(fmt.Errorf("inspect action output schema: %w", err))
		}
		if count != 0 {
			return failTx(errors.New("unversioned action output database contains tables"))
		}
		for _, statement := range []string{
			`CREATE TABLE output_jobs (
				job_id TEXT PRIMARY KEY NOT NULL, user_id TEXT NOT NULL, path TEXT NOT NULL,
				engine_id TEXT NOT NULL, project_name TEXT NOT NULL,
				action TEXT NOT NULL CHECK (action IN ('up', 'down', 'update')),
				started_order INTEGER NOT NULL DEFAULT 0,
				completed_ns INTEGER, truncated INTEGER NOT NULL DEFAULT 0 CHECK (truncated IN (0, 1)),
				unavailable INTEGER NOT NULL DEFAULT 0 CHECK (unavailable IN (0, 1))
			)`,
			`CREATE TABLE output_chunks (
				sequence INTEGER PRIMARY KEY AUTOINCREMENT,
				job_id TEXT NOT NULL REFERENCES output_jobs(job_id) ON DELETE CASCADE,
				data BLOB NOT NULL CHECK (length(data) BETWEEN 1 AND 1048576),
				progress_key TEXT
			)`,
			`CREATE INDEX output_chunks_job ON output_chunks(job_id, sequence)`,
			`CREATE UNIQUE INDEX output_chunks_progress ON output_chunks(job_id, progress_key)
				WHERE progress_key IS NOT NULL`,
			`CREATE INDEX output_jobs_latest ON output_jobs(path, started_order DESC)`,
			`PRAGMA user_version = 3`,
		} {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return failTx(fmt.Errorf("initialize action output schema: %w", err))
			}
		}
		version = 3
	} else if version == 1 {
		for _, statement := range []string{
			`ALTER TABLE output_chunks ADD COLUMN progress_key TEXT`,
			`CREATE UNIQUE INDEX output_chunks_progress ON output_chunks(job_id, progress_key)
				WHERE progress_key IS NOT NULL`,
			`PRAGMA user_version = 2`,
		} {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return failTx(fmt.Errorf("upgrade action output schema: %w", err))
			}
		}
		version = 2
	}
	if version == 2 {
		for _, statement := range []string{
			`ALTER TABLE output_jobs ADD COLUMN started_order INTEGER NOT NULL DEFAULT 0`,
			`UPDATE output_jobs SET started_order = rowid WHERE started_order = 0`,
			`CREATE INDEX output_jobs_latest ON output_jobs(path, started_order DESC)`,
			`PRAGMA user_version = 3`,
		} {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return failTx(fmt.Errorf("upgrade action output schema: %w", err))
			}
		}
		version = 3
	}
	if version == 3 {
		for _, statement := range []string{
			`CREATE TABLE work_durations (
				sequence INTEGER PRIMARY KEY AUTOINCREMENT,
				kind TEXT NOT NULL CHECK (kind IN ('image_local', 'image_pull', 'compose_apply')),
				duration_ns INTEGER NOT NULL CHECK (duration_ns > 0)
			)`,
			`CREATE INDEX work_durations_kind ON work_durations(kind, sequence DESC)`,
			`PRAGMA user_version = 4`,
		} {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return failTx(fmt.Errorf("upgrade action output timing history: %w", err))
			}
		}
		version = 4
	}
	if version != 4 {
		return failTx(fmt.Errorf("unsupported action output schema version %d", version))
	}
	var vacuum int
	if err := tx.QueryRowContext(ctx, `PRAGMA auto_vacuum`).Scan(&vacuum); err != nil {
		return failTx(fmt.Errorf("verify action output vacuum: %w", err))
	}
	if vacuum != 1 {
		return failTx(errors.New("action output requires full auto-vacuum"))
	}
	if _, err := tx.ExecContext(ctx, `UPDATE output_jobs SET job_id = job_id WHERE 0`); err != nil {
		return failTx(fmt.Errorf("acquire action output ownership: %w", err))
	}
	if err := tx.Commit(); err != nil {
		return fail(fmt.Errorf("commit action output initialization: %w", err))
	}
	return &OutputStore{db: db, path: path, target: outputTargetBytes}, nil
}

func (s *OutputStore) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.Close()
}

// Start records only independent identification, never the job outcome.
func (s *OutputStore) Start(ctx context.Context, job Job) error {
	if job.ID == "" || job.UserID == "" || job.Path == "" || job.EngineID == "" ||
		job.ProjectName == "" || (job.Action != Up && job.Action != Down && job.Action != Update) {
		return errors.New("action output requires a complete manual job identity")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var latest int64
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(started_order), 0) FROM output_jobs`).Scan(&latest); err != nil {
		return fmt.Errorf("read latest action output order: %w", err)
	}
	if latest == math.MaxInt64 {
		return errors.New("action output start order is exhausted")
	}
	started := latest + 1
	_, err := s.db.ExecContext(ctx, `INSERT INTO output_jobs
		(job_id, user_id, path, engine_id, project_name, action, started_order) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		job.ID, job.UserID, job.Path, job.EngineID, job.ProjectName, job.Action, started)
	if err != nil {
		return fmt.Errorf("start action output: %w", err)
	}
	if err := s.maintainTarget(ctx); err != nil {
		return errors.Join(ErrOutputUnavailable, err, s.markUnavailable(ctx, job.ID))
	}
	return nil
}

// Append preserves the newest 1 MiB for each job and then enforces the
// best-effort total target. Any error must be reported by the caller.
func (s *OutputStore) Append(ctx context.Context, id string, data []byte) (resultErr error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	trimmed := len(data) > maxJobOutputBytes
	if trimmed {
		data = data[len(data)-maxJobOutputBytes:]
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return errors.Join(ErrOutputUnavailable, fmt.Errorf("begin action output append: %w", err), s.markUnavailable(ctx, id))
	}
	recording := true
	defer func() {
		rollbackErr := tx.Rollback()
		if recording && resultErr != nil {
			if rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
				resultErr = errors.Join(resultErr, fmt.Errorf("roll back action output append: %w", rollbackErr))
			}
			resultErr = errors.Join(ErrOutputUnavailable, resultErr, s.markUnavailable(ctx, id))
		}
	}()
	var completed sql.NullInt64
	var unavailable bool
	if err := tx.QueryRowContext(ctx, `SELECT completed_ns, unavailable FROM output_jobs WHERE job_id = ?`, id).Scan(&completed, &unavailable); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			recording = false
			return ErrOutputNotFound
		}
		return fmt.Errorf("read action output state: %w", err)
	}
	if completed.Valid {
		recording = false
		return errors.New("cannot append output to a completed job")
	}
	if unavailable {
		recording = false
		return ErrOutputUnavailable
	}
	if len(data) == 0 {
		recording = false
		return nil
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO output_chunks(job_id, data) VALUES (?, ?)`, id, data); err != nil {
		return fmt.Errorf("append action output: %w", err)
	}
	var size int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(length(data)), 0) FROM output_chunks WHERE job_id = ?`, id).Scan(&size); err != nil {
		return fmt.Errorf("measure action output: %w", err)
	}
	if trimmed {
		if _, err := tx.ExecContext(ctx, `UPDATE output_jobs SET truncated = 1 WHERE job_id = ?`, id); err != nil {
			return fmt.Errorf("mark action output truncated: %w", err)
		}
	}
	if size > maxJobOutputBytes {
		if _, err := evictOutput(ctx, tx, id, size-maxJobOutputBytes); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit action output append: %w", err)
	}
	if err := s.maintainTarget(ctx); err != nil {
		return err
	}
	return nil
}

// WriteProgress replaces the current snapshot for a resource phase. When final
// is true, it seals the current snapshot as history or appends data when key is
// empty. The transaction keeps each job's retained bytes within its limit.
func (s *OutputStore) WriteProgress(ctx context.Context, id, key string, data []byte, final bool) (resultErr error) {
	return s.writeProgress(ctx, id, key, data, final, nil, false)
}

func (s *OutputStore) WriteWorkProgress(ctx context.Context, id string, data []byte, work *WorkProgress, sample bool) error {
	if work == nil || sample && (!work.Succeeded || work.DurationNS <= 0 || !validWorkKind(work.LastFinished)) {
		return errors.New("invalid work progress sample")
	}
	return s.writeProgress(ctx, id, "", data, true, work, sample)
}

func (s *OutputStore) writeProgress(ctx context.Context, id, key string, data []byte, final bool, work *WorkProgress, sample bool) (resultErr error) {
	if id == "" || len(data) == 0 || len(data) > maxJobOutputBytes || key == "" && !final {
		return errors.New("invalid action progress record")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return errors.Join(ErrOutputUnavailable, fmt.Errorf("begin action progress write: %w", err), s.markUnavailable(ctx, id))
	}
	recording := true
	defer func() {
		rollbackErr := tx.Rollback()
		if recording && resultErr != nil {
			if rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
				resultErr = errors.Join(resultErr, fmt.Errorf("roll back action progress write: %w", rollbackErr))
			}
			resultErr = errors.Join(ErrOutputUnavailable, resultErr, s.markUnavailable(ctx, id))
		}
	}()
	var completed sql.NullInt64
	var unavailable bool
	if err := tx.QueryRowContext(ctx, `SELECT completed_ns, unavailable FROM output_jobs WHERE job_id = ?`, id).
		Scan(&completed, &unavailable); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			recording = false
			return ErrOutputNotFound
		}
		return fmt.Errorf("read action progress state: %w", err)
	}
	if completed.Valid {
		recording = false
		return errors.New("cannot write progress to a completed job")
	}
	if unavailable {
		recording = false
		return ErrOutputUnavailable
	}
	if key != "" {
		if _, err := tx.ExecContext(ctx, `DELETE FROM output_chunks WHERE job_id = ? AND progress_key = ?`, id, key); err != nil {
			return fmt.Errorf("replace action progress: %w", err)
		}
	}
	var progressKey any
	if !final {
		progressKey = key
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO output_chunks(job_id, data, progress_key) VALUES (?, ?, ?)`,
		id, data, progressKey); err != nil {
		return fmt.Errorf("write action progress: %w", err)
	}
	if sample {
		if _, err := tx.ExecContext(ctx, `INSERT INTO work_durations(kind, duration_ns) VALUES (?, ?)`,
			work.LastFinished, work.DurationNS); err != nil {
			return fmt.Errorf("record work duration: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM work_durations WHERE kind = ? AND sequence NOT IN
			(SELECT sequence FROM work_durations WHERE kind = ? ORDER BY sequence DESC LIMIT 20)`,
			work.LastFinished, work.LastFinished); err != nil {
			return fmt.Errorf("bound work duration history: %w", err)
		}
	}
	var size int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(length(data)), 0) FROM output_chunks WHERE job_id = ?`, id).
		Scan(&size); err != nil {
		return fmt.Errorf("measure action progress: %w", err)
	}

	if size > maxJobOutputBytes {
		if _, err := evictOutput(ctx, tx, id, size-maxJobOutputBytes); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit action progress: %w", err)
	}
	if err := s.maintainTarget(ctx); err != nil {
		return errors.Join(ErrOutputUnavailable, err, s.markUnavailable(ctx, id))
	}
	return nil
}

func validWorkKind(kind string) bool {
	return kind == "image_local" || kind == "image_pull" || kind == "compose_apply"
}

// RecentWorkDurations returns at most 20 successful samples for one work type.
func (s *OutputStore) RecentWorkDurations(ctx context.Context, kind string) ([]time.Duration, error) {
	if !validWorkKind(kind) {
		return nil, errors.New("invalid work duration type")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.QueryContext(ctx, `SELECT duration_ns FROM work_durations WHERE kind = ?
		ORDER BY sequence DESC LIMIT 20`, kind)
	if err != nil {
		return nil, fmt.Errorf("read work duration history: %w", err)
	}
	defer rows.Close()
	var durations []time.Duration
	for rows.Next() {
		var duration int64
		if err := rows.Scan(&duration); err != nil {
			return nil, fmt.Errorf("read work duration history: %w", err)
		}
		if duration <= 0 {
			return nil, errors.New("invalid saved work duration")
		}
		durations = append(durations, time.Duration(duration))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read work duration history: %w", err)
	}
	return durations, nil
}

// evictOutput removes exactly the oldest requested bytes, globally or for one
// job, preserving sequence order for any remainder.
func evictOutput(ctx context.Context, tx *sql.Tx, id string, bytes int64) (int64, error) {
	var removed int64
	for removed < bytes {
		var sequence int64
		var jobID string
		var size int64
		query := `SELECT sequence, job_id, length(data) FROM output_chunks ORDER BY sequence LIMIT 1`
		var row *sql.Row
		if id == "" {
			row = tx.QueryRowContext(ctx, query)
		} else {
			row = tx.QueryRowContext(ctx, `SELECT sequence, job_id, length(data) FROM output_chunks
				WHERE job_id = ? ORDER BY sequence LIMIT 1`, id)
		}
		err := row.Scan(&sequence, &jobID, &size)
		if errors.Is(err, sql.ErrNoRows) {
			return removed, nil
		}
		if err != nil {
			return removed, fmt.Errorf("read oldest action output: %w", err)
		}
		if size <= 0 {
			return removed, errors.New("invalid empty action output chunk")
		}
		part := min(size, bytes-removed)
		if part == size {
			_, err = tx.ExecContext(ctx, `DELETE FROM output_chunks WHERE sequence = ?`, sequence)
		} else {
			_, err = tx.ExecContext(ctx, `UPDATE output_chunks SET data = substr(data, ?) WHERE sequence = ?`, part+1, sequence)
		}
		if err != nil {
			return removed, fmt.Errorf("evict action output: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE output_jobs SET truncated = 1 WHERE job_id = ?`, jobID); err != nil {
			return removed, fmt.Errorf("mark evicted action output: %w", err)
		}
		removed += part
	}
	return removed, nil
}

func (s *OutputStore) fileBytes() (int64, error) {
	var total int64
	for i, path := range []string{s.path, s.path + "-wal", s.path + "-shm", s.path + "-journal"} {
		info, err := os.Lstat(path)
		if i != 0 && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return 0, fmt.Errorf("inspect action output file: %w", err)
		}
		if !info.Mode().IsRegular() || info.Size() < 0 || total > math.MaxInt64-info.Size() {
			return 0, errors.New("invalid action output file accounting")
		}
		total += info.Size()
	}
	return total, nil
}

func (s *OutputStore) maintainTarget(ctx context.Context) error {
	var beforeEviction int64
	for {
		size, err := s.fileBytes()
		if err != nil {
			return err
		}
		if size <= s.target {
			return nil
		}
		var busy, frames, checkpointed int
		if err := s.db.QueryRowContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&busy, &frames, &checkpointed); err != nil {
			return fmt.Errorf("checkpoint action output: %w", err)
		}
		if busy != 0 {
			return fmt.Errorf("action output checkpoint blocked (%d of %d frames)", checkpointed, frames)
		}
		size, err = s.fileBytes()
		if err != nil {
			return err
		}
		if size <= s.target {
			return nil
		}
		if beforeEviction != 0 && size >= beforeEviction {
			return errors.New("action output eviction did not reclaim file space")
		}
		beforeEviction = size
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin action output eviction: %w", err)
		}
		removed, err := evictOutput(ctx, tx, "", max(size-s.target, outputEvictBatch))
		if err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit action output eviction: %w", err)
		}
		if removed == 0 {
			return errors.New("action output files exceed the target and no output can be reclaimed")
		}
	}
}

func (s *OutputStore) MarkUnavailable(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.markUnavailable(ctx, id)
}

func (s *OutputStore) markUnavailable(ctx context.Context, id string) error {
	result, err := s.db.ExecContext(ctx, `UPDATE output_jobs SET unavailable = 1, truncated = 1 WHERE job_id = ?`, id)
	if err != nil {
		return fmt.Errorf("mark action output unavailable: %w", err)
	}
	if err := requireUpdated(result, "action output was not found"); err != nil {
		return err
	}
	return nil
}

func (s *OutputStore) Complete(ctx context.Context, id string, completed time.Time) error {
	if completed.IsZero() {
		return errors.New("action output completion time is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	result, err := s.db.ExecContext(ctx, `UPDATE output_jobs SET completed_ns = ? WHERE job_id = ? AND completed_ns IS NULL`,
		completed.UTC().UnixNano(), id)
	if err != nil {
		return fmt.Errorf("complete action output: %w", err)
	}
	if err := requireUpdated(result, "action output is missing or already completed"); err != nil {
		return err
	}
	if err := s.maintainTarget(ctx); err != nil {
		return errors.Join(ErrOutputUnavailable, err, s.markUnavailable(ctx, id))
	}
	return nil
}

// Expire removes only completed output older than the approved retention
// window. Interrupted output and cross-database recovery are not decided.
func (s *OutputStore) Expire(ctx context.Context, now time.Time) error {
	if now.IsZero() {
		return errors.New("action output expiry time is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `DELETE FROM output_jobs WHERE completed_ns <= ?`, now.Add(-outputRetention).UTC().UnixNano())
	if err != nil {
		return fmt.Errorf("expire action output: %w", err)
	}
	if err := s.maintainTarget(ctx); err != nil {
		return errors.Join(ErrOutputUnavailable, err)
	}
	return nil
}

func (s *OutputStore) Read(ctx context.Context, id string) (JobOutput, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return JobOutput{}, fmt.Errorf("begin action output read: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var output JobOutput
	var completed sql.NullInt64
	err = tx.QueryRowContext(ctx, `SELECT job_id, user_id, path, engine_id, project_name, action, completed_ns,
		truncated, unavailable FROM output_jobs WHERE job_id = ?`, id).Scan(&output.JobID, &output.UserID, &output.Path,
		&output.EngineID, &output.ProjectName, &output.Action, &completed, &output.Truncated, &output.Unavailable)
	if errors.Is(err, sql.ErrNoRows) {
		return JobOutput{}, ErrOutputNotFound
	}
	if err != nil {
		return JobOutput{}, fmt.Errorf("read action output: %w", err)
	}
	if completed.Valid {
		value := time.Unix(0, completed.Int64).UTC()
		output.CompletedAt = &value
	}
	rows, err := tx.QueryContext(ctx, `SELECT data FROM output_chunks WHERE job_id = ? ORDER BY sequence`, id)
	if err != nil {
		return JobOutput{}, fmt.Errorf("read action output chunks: %w", err)
	}
	for rows.Next() {
		var chunk []byte
		if err := rows.Scan(&chunk); err != nil {
			_ = rows.Close()
			return JobOutput{}, fmt.Errorf("read action output chunk: %w", err)
		}
		if len(chunk) > maxJobOutputBytes-len(output.Data) {
			_ = rows.Close()
			return JobOutput{}, errors.New("stored action output exceeds the per-job limit")
		}
		output.Data = append(output.Data, chunk...)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return JobOutput{}, fmt.Errorf("read action output chunks: %w", err)
	}
	if err := rows.Close(); err != nil {
		return JobOutput{}, fmt.Errorf("close action output chunks: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return JobOutput{}, fmt.Errorf("finish action output read: %w", err)
	}
	return output, nil
}

// LatestForPath returns the most recently started retained output for a stack.
func (s *OutputStore) LatestForPath(ctx context.Context, path string) (JobOutput, error) {
	if path == "" || filepath.Clean(path) != path || !filepath.IsAbs(path) {
		return JobOutput{}, errors.New("action output lookup requires a clean absolute project path")
	}
	s.mu.Lock()
	var id string
	err := s.db.QueryRowContext(ctx, `SELECT job_id FROM output_jobs WHERE path = ?
		ORDER BY started_order DESC, job_id DESC LIMIT 1`, path).Scan(&id)
	s.mu.Unlock()
	if errors.Is(err, sql.ErrNoRows) {
		return JobOutput{}, ErrOutputNotFound
	}
	if err != nil {
		return JobOutput{}, fmt.Errorf("find latest action output: %w", err)
	}
	return s.Read(ctx, id)
}
