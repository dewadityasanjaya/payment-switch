-- +goose Up

CREATE INDEX idx_ledger_transaction_currency
ON payment.ledger_entries (transaction_id, currency);


-- +goose Down

DROP INDEX payment.idx_ledger_transaction_currency;