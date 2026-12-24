-- +goose Up
CREATE SCHEMA payment;

CREATE TABLE payment.accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    account_number VARCHAR(34) NOT NULL,
    owner_name VARCHAR(150) NOT NULL,

    currency VARCHAR(3) NOT NULL DEFAULT 'IDR',

    available_balance BIGINT NOT NULL DEFAULT 0,

    status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_accounts_account_number
        UNIQUE (account_number),

    CONSTRAINT uq_accounts_id_currency
        UNIQUE (id, currency),

    CONSTRAINT chk_accounts_currency
        CHECK (currency ~ '^[A-Z]{3}$'),

    CONSTRAINT chk_accounts_balance
        CHECK (available_balance >= 0),

    CONSTRAINT chk_accounts_status
        CHECK (status IN ('ACTIVE', 'SUSPENDED', 'CLOSED'))
);

CREATE TABLE payment.transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    reference_id VARCHAR(64) NOT NULL,

    source_account_id UUID NOT NULL,
    destination_account_id UUID NOT NULL,

    amount BIGINT NOT NULL,
    currency VARCHAR(3) NOT NULL,

    status VARCHAR(20) NOT NULL DEFAULT 'PROCESSING',

    failure_code VARCHAR(50),

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_transactions_reference
        UNIQUE (reference_id),

    CONSTRAINT uq_transactions_id_currency
        UNIQUE (id, currency),

    CONSTRAINT fk_transactions_source_account
        FOREIGN KEY (source_account_id, currency)
        REFERENCES payment.accounts (id, currency),

    CONSTRAINT fk_transactions_destination_account
        FOREIGN KEY (destination_account_id, currency)
        REFERENCES payment.accounts (id, currency),

    CONSTRAINT chk_transactions_amount
        CHECK (amount > 0),

    CONSTRAINT chk_transactions_currency
        CHECK (currency ~ '^[A-Z]{3}$'),

    CONSTRAINT chk_transactions_different_accounts
        CHECK (source_account_id <> destination_account_id),

    CONSTRAINT chk_transactions_status
        CHECK (status IN ('PROCESSING', 'SUCCEEDED', 'REJECTED')),

    CONSTRAINT chk_transactions_failure_code
        CHECK (
            (status = 'REJECTED' AND failure_code IS NOT NULL)
            OR
            (status <> 'REJECTED' AND failure_code IS NULL)
        )
);

CREATE TABLE payment.ledger_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    transaction_id UUID,
    account_id UUID NOT NULL,

    entry_type VARCHAR(6) NOT NULL,
    entry_source VARCHAR(20) NOT NULL,

    amount BIGINT NOT NULL,
    currency VARCHAR(3) NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_ledger_transaction
        FOREIGN KEY (transaction_id, currency)
        REFERENCES payment.transactions (id, currency),

    CONSTRAINT fk_ledger_account
        FOREIGN KEY (account_id, currency)
        REFERENCES payment.accounts (id, currency),

    CONSTRAINT chk_ledger_entry_type
        CHECK (entry_type IN ('DEBIT', 'CREDIT')),

    CONSTRAINT chk_ledger_entry_source
        CHECK (
            entry_source IN ('TRANSFER', 'OPENING_BALANCE')
        ),

    CONSTRAINT chk_ledger_amount
        CHECK (amount > 0),

    CONSTRAINT chk_ledger_currency
        CHECK (currency ~ '^[A-Z]{3}$'),

    CONSTRAINT chk_ledger_source_transaction
        CHECK (
            (
                entry_source = 'TRANSFER'
                AND transaction_id IS NOT NULL
            )
            OR
            (
                entry_source = 'OPENING_BALANCE'
                AND transaction_id IS NULL
                AND entry_type = 'CREDIT'
            )
        )
);

CREATE UNIQUE INDEX uq_ledger_transfer_debit
ON payment.ledger_entries (transaction_id)
WHERE transaction_id IS NOT NULL
  AND entry_source = 'TRANSFER'
  AND entry_type = 'DEBIT';


CREATE UNIQUE INDEX uq_ledger_transfer_credit
ON payment.ledger_entries (transaction_id)
WHERE transaction_id IS NOT NULL
  AND entry_source = 'TRANSFER'
  AND entry_type = 'CREDIT';


CREATE UNIQUE INDEX uq_ledger_opening_balance
ON payment.ledger_entries (account_id)
WHERE entry_source = 'OPENING_BALANCE';

CREATE TABLE payment.idempotency_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    client_id VARCHAR(100) NOT NULL,
    idempotency_key VARCHAR(255) NOT NULL,

    request_hash VARCHAR(64) NOT NULL,

    transaction_id UUID NOT NULL UNIQUE,

    response_status SMALLINT NOT NULL,
    response_body JSONB NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_idempotency_client_key
        UNIQUE (client_id, idempotency_key),

    CONSTRAINT fk_idempotency_transaction
        FOREIGN KEY (transaction_id)
        REFERENCES payment.transactions (id),

    CONSTRAINT chk_idempotency_request_hash
        CHECK (request_hash ~ '^[0-9a-f]{64}$'),

    CONSTRAINT chk_idempotency_response_status
        CHECK (response_status BETWEEN 100 AND 599)
);

-- Transaction history by source account
CREATE INDEX idx_transactions_source_created
ON payment.transactions (source_account_id, created_at DESC);

-- Transaction history by destination account
CREATE INDEX idx_transactions_destination_created
ON payment.transactions (destination_account_id, created_at DESC);

-- Transaction status monitoring
CREATE INDEX idx_transactions_status_created
ON payment.transactions (status, created_at DESC);

-- Ledger history by account
CREATE INDEX idx_ledger_account_created
ON payment.ledger_entries (account_id, created_at DESC);

-- +goose Down

DROP TABLE payment.idempotency_keys;

DROP TABLE payment.ledger_entries;

DROP TABLE payment.transactions;

DROP TABLE payment.accounts;

DROP SCHEMA payment;