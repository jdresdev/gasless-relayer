-- migrate:up

-- Relayer accounts that own on-chain nonces. Postgres is the source of truth for next_nonce
-- (D3); the relayer leases an account with FOR UPDATE SKIP LOCKED before using it.
CREATE TABLE relayer_accounts (
    address     text        PRIMARY KEY,
    next_nonce  bigint      NOT NULL DEFAULT 0,
    leased_by   text,
    lease_until timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT relayer_accounts_address_format CHECK (address ~ '^0x[0-9a-f]{40}$'),
    CONSTRAINT relayer_accounts_next_nonce_range CHECK (next_nonce >= 0),
    -- An account is either free or leased by someone until a given time.
    CONSTRAINT relayer_accounts_lease CHECK ((leased_by IS NULL) = (lease_until IS NULL))
);

CREATE TRIGGER relayer_accounts_set_updated_at
    BEFORE UPDATE ON relayer_accounts
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- One row per broadcast. A gas bump reuses the relayer nonce but produces a new tx hash, so
-- several rows of one request may share (relayer_address, relayer_nonce).
-- The row is inserted before the tx is broadcast (invariant 1): sent_at stays NULL until then.
CREATE TABLE tx_attempts (
    id                       bigint        GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    request_id               uuid          NOT NULL REFERENCES relay_requests (id),
    relayer_address          text          NOT NULL REFERENCES relayer_accounts (address),
    relayer_nonce            bigint        NOT NULL,
    tx_hash                  text          NOT NULL,
    raw_tx                   bytea         NOT NULL,
    max_fee_per_gas          numeric(78,0) NOT NULL,
    max_priority_fee_per_gas numeric(78,0) NOT NULL,
    status                   text          NOT NULL DEFAULT 'PENDING',
    sent_at                  timestamptz,
    -- Receipt data, set when the attempt is mined.
    gas_used                 bigint,
    effective_gas_price      numeric(78,0),
    block_number             bigint,
    created_at               timestamptz   NOT NULL DEFAULT now(),
    updated_at               timestamptz   NOT NULL DEFAULT now(),

    CONSTRAINT tx_attempts_tx_hash_key UNIQUE (tx_hash),

    CONSTRAINT tx_attempts_tx_hash_format CHECK (tx_hash ~ '^0x[0-9a-f]{64}$'),
    CONSTRAINT tx_attempts_relayer_nonce_range CHECK (relayer_nonce >= 0),
    CONSTRAINT tx_attempts_fees_range CHECK (
        max_fee_per_gas >= 0
        AND max_priority_fee_per_gas >= 0
        AND max_priority_fee_per_gas <= max_fee_per_gas
    ),
    -- PENDING: persisted and possibly broadcast. REPLACED: superseded by a gas bump.
    -- SUCCEEDED / REVERTED: mined with that receipt status. DROPPED: not mined within the timeout.
    CONSTRAINT tx_attempts_status CHECK (
        status IN ('PENDING', 'REPLACED', 'SUCCEEDED', 'REVERTED', 'DROPPED')
    ),
    -- Mined attempts carry their full receipt data; the others carry none.
    CONSTRAINT tx_attempts_receipt CHECK (
        CASE
            WHEN status IN ('SUCCEEDED', 'REVERTED') THEN
                gas_used IS NOT NULL AND effective_gas_price IS NOT NULL AND block_number IS NOT NULL
            ELSE
                gas_used IS NULL AND effective_gas_price IS NULL AND block_number IS NULL
        END
    )
);

CREATE INDEX tx_attempts_request_idx ON tx_attempts (request_id);

-- Gas bumps and drop detection look up every attempt of a nonce.
CREATE INDEX tx_attempts_nonce_idx ON tx_attempts (relayer_address, relayer_nonce);

-- Receipt tracker: only attempts still waiting for a receipt.
CREATE INDEX tx_attempts_pending_idx ON tx_attempts (created_at) WHERE status = 'PENDING';

CREATE TRIGGER tx_attempts_set_updated_at
    BEFORE UPDATE ON tx_attempts
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- migrate:down

DROP TABLE tx_attempts;
DROP TABLE relayer_accounts;
