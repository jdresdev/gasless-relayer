-- name: ClaimRequests :many
-- Claims the oldest QUEUED rows. FOR UPDATE SKIP LOCKED makes concurrent claimers pick disjoint rows.
-- A request is skipped while the same signer has an earlier forwarder nonce still QUEUED or CLAIMED, so one
-- signer's requests are submitted in nonce order (invariant 6). At most one request per signer is claimed at a
-- time; a SUBMITTED one does not block, because a single relayer account mines in relayer-nonce order.
WITH picked AS (
    SELECT r.id
    FROM relay_requests AS r
    WHERE r.status = 'QUEUED'
      AND NOT EXISTS (
          SELECT 1
          FROM relay_requests AS earlier
          WHERE earlier.signer = r.signer
            AND earlier.forwarder_nonce < r.forwarder_nonce
            AND earlier.status IN ('QUEUED', 'CLAIMED')
      )
    ORDER BY r.created_at, r.id
    LIMIT sqlc.arg(batch_size)
    FOR UPDATE OF r SKIP LOCKED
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
