-- name: RegisterAccount :exec
-- Adds a relayer account the first time it is seen. next_nonce starts at 0 and is reconciled with the chain.
INSERT INTO relayer_accounts (address)
VALUES (@address)
ON CONFLICT (address) DO NOTHING;

-- name: LeaseAccount :one
-- Leases one account that is free or whose lease has expired. FOR UPDATE SKIP LOCKED lets concurrent
-- workers pick different accounts instead of waiting for each other.
UPDATE relayer_accounts
SET leased_by = @owner::text,
    lease_until = now() + make_interval(secs => @lease_seconds::double precision)
WHERE address = (
    SELECT a.address
    FROM relayer_accounts AS a
    WHERE a.leased_by IS NULL OR a.lease_until < now()
    ORDER BY a.address
    LIMIT 1
    FOR UPDATE SKIP LOCKED
)
RETURNING *;

-- name: RenewAccountLease :one
-- Extends a lease that is still valid and held by owner.
UPDATE relayer_accounts
SET lease_until = now() + make_interval(secs => @lease_seconds::double precision)
WHERE address = @address
  AND leased_by = @owner::text
  AND lease_until > now()
RETURNING *;

-- name: ReleaseAccount :execrows
UPDATE relayer_accounts
SET leased_by = NULL,
    lease_until = NULL
WHERE address = @address
  AND leased_by = @owner::text;

-- name: ReserveNonce :one
-- Hands out the current next_nonce and moves the counter in one statement, only to the lease holder.
UPDATE relayer_accounts
SET next_nonce = next_nonce + 1
WHERE address = @address
  AND leased_by = @owner::text
  AND lease_until > now()
RETURNING (next_nonce - 1)::bigint AS nonce;

-- name: ReconcileNextNonce :one
-- Sets next_nonce to the larger of the chain's latest transaction count and the nonce after the highest
-- PENDING attempt we persisted. Only the lease holder may do it.
WITH acct AS (
    SELECT a.address, a.next_nonce
    FROM relayer_accounts AS a
    WHERE a.address = sqlc.arg(address)
      AND a.leased_by = sqlc.arg(owner)::text
      AND a.lease_until > now()
    FOR UPDATE OF a
),
pending AS (
    SELECT COALESCE(max(t.relayer_nonce) + 1, 0)::bigint AS next
    FROM tx_attempts AS t
    WHERE t.relayer_address = sqlc.arg(address)
      AND t.status = 'PENDING'
)
UPDATE relayer_accounts AS r
SET next_nonce = GREATEST(@chain_nonce::bigint, pending.next)
FROM acct, pending
WHERE r.address = acct.address
RETURNING acct.next_nonce AS previous, r.next_nonce AS current;