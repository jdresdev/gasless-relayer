// Package queue claims signed requests from the Postgres-backed queue.
package queue

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jdresdev/gasless-relayer/services/relayer/internal/db"
)

// Queue claims rows of relay_requests for a worker.
type Queue struct {
	queries *db.Queries
}

// New returns a Queue running its statements on dbtx, usually a *pgxpool.Pool.
func New(dbtx db.DBTX) *Queue {
	return &Queue{queries: db.New(dbtx)}
}

// Claim moves up to limit of the oldest QUEUED requests to CLAIMED for workerID and returns them, oldest first.
// Each claimed row holds a lease of the given duration; a request that is not advanced before its lease
// expires is returned to the queue by ReleaseExpired. Concurrent callers never receive the same row.
func (q *Queue) Claim(ctx context.Context, workerID string, limit int32, lease time.Duration) ([]db.RelayRequest, error) {
	if workerID == "" {
		return nil, fmt.Errorf("claim requests: empty worker id")
	}
	if limit <= 0 {
		return nil, fmt.Errorf("claim requests: limit must be positive, got %d", limit)
	}
	if lease <= 0 {
		return nil, fmt.Errorf("claim requests: lease must be positive, got %s", lease)
	}

	rows, err := q.queries.ClaimRequests(ctx, db.ClaimRequestsParams{
		BatchSize:    limit,
		WorkerID:     workerID,
		LeaseSeconds: lease.Seconds(),
	})
	if err != nil {
		return nil, fmt.Errorf("claim requests: %w", err)
	}

	// UPDATE ... RETURNING does not guarantee the order of the CTE.
	slices.SortFunc(rows, func(a, b db.RelayRequest) int {
		if c := a.CreatedAt.Time.Compare(b.CreatedAt.Time); c != 0 {
			return c
		}
		return slices.Compare(a.ID.Bytes[:], b.ID.Bytes[:])
	})
	return rows, nil
}

// ReleaseExpired returns CLAIMED requests whose lease has expired to QUEUED and reports how many it moved.
func (q *Queue) ReleaseExpired(ctx context.Context) (int64, error) {
	n, err := q.queries.ReleaseExpiredLeases(ctx)
	if err != nil {
		return 0, fmt.Errorf("release expired leases: %w", err)
	}
	return n, nil
}
