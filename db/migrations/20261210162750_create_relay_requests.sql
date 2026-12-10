-- migrate:up

-- Keeps updated_at current on every UPDATE, whichever service (API or relayer) writes the row.
CREATE FUNCTION set_updated_at() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    NEW.updated_at := now();
    RETURN NEW;
END;
$$;

-- Queue of signed ERC-2771 forward requests. The API inserts QUEUED rows; the relayer
-- claims and advances them. CONFIRMED is never stored: it is derived from the indexer (D1).
CREATE TABLE relay_requests (
    id              uuid          PRIMARY KEY DEFAULT gen_random_uuid(),

    -- ForwardRequest fields, kept so the request can be re-encoded byte for byte.
    signer          text          NOT NULL,
    forwarder_nonce numeric(78,0) NOT NULL,
    target          text          NOT NULL,
    value           numeric(78,0) NOT NULL DEFAULT 0,
    gas             bigint        NOT NULL,
    deadline        bigint        NOT NULL, -- uint48 unix timestamp, as signed
    data            bytea         NOT NULL,
    signature       bytea         NOT NULL,

    -- Sponsorship. The foreign key to the policies table is added by its own migration.
    policy_id       bigint        NOT NULL,
    reserved_wei    numeric(78,0) NOT NULL,

    status          text          NOT NULL DEFAULT 'QUEUED',
    claimed_by      text,
    lease_until     timestamptz,
    last_error      text,
    created_at      timestamptz   NOT NULL DEFAULT now(),
    updated_at      timestamptz   NOT NULL DEFAULT now(),

    -- Correlation key with the forwarder's ExecutedForwardRequest event (D1).
    CONSTRAINT relay_requests_signer_nonce_key UNIQUE (signer, forwarder_nonce),

    CONSTRAINT relay_requests_signer_format CHECK (signer ~ '^0x[0-9a-f]{40}$'),
    CONSTRAINT relay_requests_target_format CHECK (target ~ '^0x[0-9a-f]{40}$'),
    CONSTRAINT relay_requests_forwarder_nonce_range CHECK (forwarder_nonce >= 0),
    -- The relayer never funds ETH transfers (D2).
    CONSTRAINT relay_requests_value_zero CHECK (value = 0),
    CONSTRAINT relay_requests_gas_positive CHECK (gas > 0),
    CONSTRAINT relay_requests_deadline_uint48 CHECK (deadline BETWEEN 0 AND 281474976710655),
    -- OpenZeppelin's ECDSA recovery only accepts 65-byte (r, s, v) signatures.
    CONSTRAINT relay_requests_signature_length CHECK (octet_length(signature) = 65),
    CONSTRAINT relay_requests_reserved_wei_range CHECK (reserved_wei >= 0),
    CONSTRAINT relay_requests_status CHECK (
        status IN ('QUEUED', 'CLAIMED', 'SUBMITTED', 'FAILED', 'DROPPED')
    ),
    -- A queued row holds no lease; a claimed row always does.
    CONSTRAINT relay_requests_lease CHECK (
        CASE status
            WHEN 'QUEUED'  THEN claimed_by IS NULL AND lease_until IS NULL
            WHEN 'CLAIMED' THEN claimed_by IS NOT NULL AND lease_until IS NOT NULL
            ELSE true
        END
    )
);

-- Claim query: oldest QUEUED rows first, locked with FOR UPDATE SKIP LOCKED.
-- Partial, so it only holds pending work and stays small as the table grows.
CREATE INDEX relay_requests_queued_idx
    ON relay_requests (created_at, id)
    WHERE status = 'QUEUED';

-- Lease recovery: CLAIMED rows whose lease has expired go back to QUEUED.
CREATE INDEX relay_requests_claimed_lease_idx
    ON relay_requests (lease_until)
    WHERE status = 'CLAIMED';

CREATE TRIGGER relay_requests_set_updated_at
    BEFORE UPDATE ON relay_requests
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- migrate:down

DROP TABLE relay_requests;
DROP FUNCTION set_updated_at();
