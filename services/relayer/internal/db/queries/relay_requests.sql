-- name: ClaimRequests :many
-- Claims the oldest QUEUED rows. FOR UPDATE SKIP LOCKED makes concurrent claimers pick disjoint rows.
WITH picked AS (
    SELECT id
    FROM relay_requests
    WHERE status = 'QUEUED'
    ORDER BY created_at, id
    LIMIT sqlc.arg(batch_size)
    FOR UPDATE SKIP LOCKED
)
UPDATE relay_requests AS r
SET status = 'CLAIMED',
    claimed_by = sqlc.arg(worker_id)::text,
    lease_until = now() + make_interval(secs => sqlc.arg(lease_seconds)::double precision)
FROM picked
WHERE r.id = picked.id
RETURNING r.*;

-- name: ReleaseExpiredLeases :execrows
-- Returns CLAIMED rows whose lease has expired to QUEUED.
UPDATE relay_requests
SET status = 'QUEUED',
    claimed_by = NULL,
    lease_until = NULL
WHERE status = 'CLAIMED'
  AND lease_until < now();

-- name: MarkRequestSubmitted :execrows
-- Moves a request this worker claimed to SUBMITTED. It touches nothing if the claim was lost.
UPDATE relay_requests
SET status = 'SUBMITTED',
    claimed_by = NULL,
    lease_until = NULL
WHERE id = @id
  AND status = 'CLAIMED'
  AND claimed_by = @owner::text;

-- name: MarkRequestFailed :execrows
-- A submitted request whose execution reverted on chain.
UPDATE relay_requests
SET status = 'FAILED',
    last_error = @last_error
WHERE id = @id
  AND status = 'SUBMITTED';
