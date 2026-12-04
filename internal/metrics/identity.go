package metrics

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
)

type ContainerIdentity struct {
	EngineID  string
	Project   string
	Service   string
	Replica   int
	Ambiguous bool
}

func (identity ContainerIdentity) validate() error {
	for _, value := range []string{identity.EngineID, identity.Project, identity.Service} {
		if strings.TrimSpace(value) == "" || len(value) > 256 {
			return errors.New("container identity fields must contain 1 to 256 bytes")
		}
	}
	if identity.Replica < 1 {
		return errors.New("container replica must be positive")
	}
	return nil
}

func composeIdentity(container runtime.Container) *ContainerIdentity {
	if container.Project == "" || container.Service == "" || !strings.EqualFold(container.OneOff, "false") {
		return nil
	}
	replica, err := strconv.Atoi(container.Replica)
	if err != nil || replica < 1 || strconv.Itoa(replica) != container.Replica {
		return nil
	}
	return &ContainerIdentity{Project: container.Project, Service: container.Service, Replica: replica}
}

func (c *Collector) snapshotIdentities(ctx context.Context, snapshot *runtime.Snapshot, eligible map[string]bool) map[string]*ContainerIdentity {
	identities := make(map[string]*ContainerIdentity)
	active := make(map[ContainerIdentity]int)
	for _, container := range snapshot.Containers {
		identity := composeIdentity(container)
		if identity == nil {
			continue
		}
		if container.State != "exited" && container.State != "dead" && container.State != "removing" {
			active[*identity]++
		}
		if eligible[container.ID] {
			identities[container.ID] = identity
		}
	}
	if len(identities) == 0 {
		return identities
	}
	engineID, err := c.docker.EngineID(ctx)
	if err != nil {
		c.logger.WarnContext(ctx, "replacement history identity unavailable; collecting physical samples only", "error", err)
		return nil
	}
	for id, identity := range identities {
		identity.Ambiguous = active[*identity] > 1
		identity.EngineID = engineID
		if err := identity.validate(); err != nil {
			c.logger.WarnContext(ctx, "replacement history identity invalid; collecting physical samples only", "container_id", id, "error", err)
			delete(identities, id)
		}
	}
	return identities
}

func insertContainerIdentity(ctx context.Context, tx *sql.Tx, id string, identity ContainerIdentity) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO container_identities
		(container_id, engine_id, project, service, replica, ambiguous) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(container_id) DO UPDATE SET ambiguous = 1
		WHERE engine_id = excluded.engine_id AND project = excluded.project
			AND service = excluded.service AND replica = excluded.replica
			AND excluded.ambiguous = 1 AND ambiguous = 0`,
		id, identity.EngineID, identity.Project, identity.Service, identity.Replica, identity.Ambiguous)
	if err != nil {
		return fmt.Errorf("write container identity: %w", err)
	}
	var matches bool
	if err := tx.QueryRowContext(ctx, `SELECT engine_id = ? AND project = ? AND service = ? AND replica = ?
		FROM container_identities WHERE container_id = ?`,
		identity.EngineID, identity.Project, identity.Service, identity.Replica, id).Scan(&matches); err != nil {
		return fmt.Errorf("verify immutable container identity: %w", err)
	}
	if !matches {
		return errors.New("physical container identity conflicts with retained evidence")
	}
	return nil
}

const pruneContainerIdentitiesSQL = `DELETE FROM container_identities
	WHERE NOT EXISTS (SELECT 1 FROM samples WHERE samples.container_id = container_identities.container_id)`

// Endpoint seeks retain bounded bucket reads; no counter or value is combined
// across physical IDs. Any observed overlap or ambiguity closes the entire slot.
const replacementIDsSQL = `WITH members AS MATERIALIZED (
	SELECT member.container_id, member.ambiguous,
		(SELECT MIN(observed_ns) FROM samples WHERE container_id = member.container_id) AS first_ns,
		(SELECT MAX(observed_ns) FROM samples WHERE container_id = member.container_id) AS last_ns
	FROM container_identities member JOIN container_identities selected
		ON member.engine_id = selected.engine_id AND member.project = selected.project
		AND member.service = selected.service AND member.replica = selected.replica
	WHERE selected.container_id = ?
), intervals AS (
	SELECT *, MAX(last_ns) OVER (
		ORDER BY first_ns, container_id ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING
	) AS prior_end FROM members
)
SELECT container_id FROM intervals
	WHERE NOT EXISTS (SELECT 1 FROM intervals WHERE ambiguous = 1 OR first_ns <= prior_end)
UNION SELECT ?`
