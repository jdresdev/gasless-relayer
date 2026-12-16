-- name: InsertTxAttempt :one
-- Stores a signed transaction before it is broadcast. sent_at stays NULL until the broadcast succeeds.
INSERT INTO tx_attempts (
    request_id, relayer_address, relayer_nonce, tx_hash, raw_tx, max_fee_per_gas, max_priority_fee_per_gas
) VALUES (
    @request_id, @relayer_address, @relayer_nonce, @tx_hash, @raw_tx, @max_fee_per_gas, @max_priority_fee_per_gas
)
RETURNING id;

-- name: MarkAttemptSent :exec
UPDATE tx_attempts
SET sent_at = COALESCE(sent_at, now())
WHERE id = @id;

-- name: ListPendingAttempts :many
-- Attempts still waiting for a receipt, oldest nonce first, which is the order a node needs them in.
SELECT *
FROM tx_attempts
WHERE relayer_address = @relayer_address
  AND status = 'PENDING'
ORDER BY relayer_nonce, id;