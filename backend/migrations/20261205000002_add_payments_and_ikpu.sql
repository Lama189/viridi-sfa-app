-- +goose Up
-- +goose StatementBegin
ALTER TABLE products
    ADD COLUMN IF NOT EXISTS ikpu VARCHAR(32),
    ADD COLUMN IF NOT EXISTS package_code VARCHAR(32),
    ADD COLUMN IF NOT EXISTS vat_percent INTEGER NOT NULL DEFAULT 0;

ALTER TABLE orders
    ADD COLUMN IF NOT EXISTS payment_method VARCHAR(20) NOT NULL DEFAULT 'cash',
    ADD COLUMN IF NOT EXISTS payment_status VARCHAR(20) NOT NULL DEFAULT 'unpaid',
    ADD COLUMN IF NOT EXISTS payment_provider VARCHAR(16),
    ADD COLUMN IF NOT EXISTS payment_ref VARCHAR(255),
    ADD COLUMN IF NOT EXISTS paid_at TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS payment_transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id UUID NOT NULL REFERENCES orders(id) ON DELETE RESTRICT,
    provider VARCHAR(16) NOT NULL,
    external_id VARCHAR(255) NOT NULL,
    paydoc_id BIGINT,
    amount_tiyin BIGINT NOT NULL,
    state INTEGER NOT NULL,
    create_time_ms BIGINT NOT NULL DEFAULT 0,
    perform_time_ms BIGINT NOT NULL DEFAULT 0,
    cancel_time_ms BIGINT NOT NULL DEFAULT 0,
    cancel_reason INTEGER,
    fiscal_data JSONB,
    raw_account JSONB,
    note VARCHAR(255),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_payment_tx_amount_positive CHECK (amount_tiyin > 0),
    CONSTRAINT uq_payment_tx_provider_external_id UNIQUE (provider, external_id)
);

CREATE INDEX IF NOT EXISTS idx_payment_tx_order_state
    ON payment_transactions (order_id, state);

CREATE INDEX IF NOT EXISTS idx_payment_tx_provider_create_time
    ON payment_transactions (provider, create_time_ms);

CREATE TABLE IF NOT EXISTS payme_keys (
    id INTEGER PRIMARY KEY DEFAULT 1,
    key_value TEXT NOT NULL,
    env_fingerprint VARCHAR(64) NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS payme_keys;
DROP TABLE IF EXISTS payment_transactions;

ALTER TABLE orders
    DROP COLUMN IF EXISTS paid_at,
    DROP COLUMN IF EXISTS payment_ref,
    DROP COLUMN IF EXISTS payment_provider,
    DROP COLUMN IF EXISTS payment_status,
    DROP COLUMN IF EXISTS payment_method;

ALTER TABLE products
    DROP COLUMN IF EXISTS vat_percent,
    DROP COLUMN IF EXISTS package_code,
    DROP COLUMN IF EXISTS ikpu;
-- +goose StatementEnd
