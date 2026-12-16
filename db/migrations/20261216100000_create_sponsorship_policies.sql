-- migrate:up

-- Sponsorship policies (D2): what the relayer is willing to pay for. Single operator, no tenants.
CREATE TABLE sponsorship_policies (
    id                bigint        GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    target            text          NOT NULL,
    max_gas           bigint        NOT NULL,
    signer_budget_wei numeric(78,0) NOT NULL,
    target_budget_wei numeric(78,0) NOT NULL,
    enabled           boolean       NOT NULL DEFAULT true,
    created_at        timestamptz   NOT NULL DEFAULT now(),
    updated_at        timestamptz   NOT NULL DEFAULT now(),

    CONSTRAINT sponsorship_policies_target_key UNIQUE (target),

    CONSTRAINT sponsorship_policies_target_format CHECK (target ~ '^0x[0-9a-f]{40}$'),
    CONSTRAINT sponsorship_policies_max_gas_positive CHECK (max_gas > 0),
    CONSTRAINT sponsorship_policies_budgets_range CHECK (
        signer_budget_wei >= 0 AND target_budget_wei >= 0
    )
);

CREATE TRIGGER sponsorship_policies_set_updated_at
    BEFORE UPDATE ON sponsorship_policies
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Function selectors a policy allows on its target, as 4-byte lowercase hex.
CREATE TABLE policy_selectors (
    policy_id bigint NOT NULL REFERENCES sponsorship_policies (id) ON DELETE CASCADE,
    selector  text   NOT NULL,

    PRIMARY KEY (policy_id, selector),
    CONSTRAINT policy_selectors_selector_format CHECK (selector ~ '^0x[0-9a-f]{8}$')
);

-- Settings that apply to every policy: the global spending cap and the length of the budget
-- window shared by the global, per-target and per-signer budgets. Exactly one row.
CREATE TABLE sponsorship_settings (
    singleton             boolean       PRIMARY KEY DEFAULT true,
    global_budget_wei     numeric(78,0) NOT NULL,
    budget_window_seconds integer       NOT NULL,
    updated_at            timestamptz   NOT NULL DEFAULT now(),

    CONSTRAINT sponsorship_settings_singleton CHECK (singleton),
    CONSTRAINT sponsorship_settings_global_budget_range CHECK (global_budget_wei >= 0),
    CONSTRAINT sponsorship_settings_window_positive CHECK (budget_window_seconds > 0)
);

CREATE TRIGGER sponsorship_settings_set_updated_at
    BEFORE UPDATE ON sponsorship_settings
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Default: 0.1 ETH per day across all policies.
INSERT INTO sponsorship_settings (global_budget_wei, budget_window_seconds)
VALUES (100000000000000000, 86400);

-- Wei reserved at enqueue and spent once settled, per scope and time window.
-- scope_key is the lowercase address for TARGET and SIGNER, and 'global' for GLOBAL.
CREATE TABLE budget_usage (
    scope        text          NOT NULL,
    scope_key    text          NOT NULL,
    window_start timestamptz   NOT NULL,
    reserved_wei numeric(78,0) NOT NULL DEFAULT 0,
    spent_wei    numeric(78,0) NOT NULL DEFAULT 0,
    updated_at   timestamptz   NOT NULL DEFAULT now(),

    PRIMARY KEY (scope, scope_key, window_start),
    CONSTRAINT budget_usage_scope CHECK (scope IN ('GLOBAL', 'TARGET', 'SIGNER')),
    CONSTRAINT budget_usage_scope_key CHECK (
        CASE scope
            WHEN 'GLOBAL' THEN scope_key = 'global'
            ELSE scope_key ~ '^0x[0-9a-f]{40}$'
        END
    ),
    CONSTRAINT budget_usage_amounts_range CHECK (reserved_wei >= 0 AND spent_wei >= 0)
);

CREATE TRIGGER budget_usage_set_updated_at
    BEFORE UPDATE ON budget_usage
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- A request always belongs to an existing policy.
ALTER TABLE relay_requests
    ADD CONSTRAINT relay_requests_policy_id_fkey
    FOREIGN KEY (policy_id) REFERENCES sponsorship_policies (id);

-- migrate:down

ALTER TABLE relay_requests DROP CONSTRAINT relay_requests_policy_id_fkey;
DROP TABLE budget_usage;
DROP TABLE sponsorship_settings;
DROP TABLE policy_selectors;
DROP TABLE sponsorship_policies;
