package payment

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

type lockedAccount struct {
	id               uuid.UUID
	currency, status string
	balance          int64
}

func (r *Repository) transfer(ctx context.Context, in CreateInput, key *IdempotencyKey) (Payment, bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Payment{}, false, fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	if key != nil {
		stored, status, err := findReplay(ctx, tx, *key, in)
		if err != nil {
			return Payment{}, false, err
		}
		if status != 0 {
			return stored, status == http.StatusCreated, nil
		}
	}

	rows, err := tx.Query(ctx, `
		SELECT account_number, id, currency, status, available_balance
		FROM payment.accounts
		WHERE account_number IN ($1, $2)
		ORDER BY id
		FOR NO KEY UPDATE`, in.SourceAccount, in.DestinationAccount)
	if err != nil {
		return Payment{}, false, fmt.Errorf("lock accounts: %w", err)
	}

	accounts := map[string]lockedAccount{}
	var number string
	var a lockedAccount
	_, err = pgx.ForEachRow(rows, []any{&number, &a.id, &a.currency, &a.status, &a.balance},
		func() error {
			accounts[number] = a
			return nil
		})
	if err != nil {
		return Payment{}, false, fmt.Errorf("read accounts: %w", err)
	}

	src, okSrc := accounts[in.SourceAccount]
	dst, okDst := accounts[in.DestinationAccount]
	if !okSrc || !okDst {
		return Payment{}, false, ErrAccountNotFound
	}
	if src.currency != in.Currency || dst.currency != in.Currency {
		return Payment{}, false, ErrCurrencyMismatch
	}

	p := Payment{
		ReferenceID: in.ReferenceID, SourceAccount: in.SourceAccount,
		DestinationAccount: in.DestinationAccount, Amount: in.Amount,
		Currency: in.Currency, Status: StatusSucceeded,
	}
	var failure string
	switch {
	case src.status != "ACTIVE" || dst.status != "ACTIVE":
		failure = FailureAccountNotActive
	case src.balance < in.Amount:
		failure = FailureInsufficientFunds
	}
	if failure != "" {
		p.Status, p.FailureCode = StatusRejected, &failure
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO payment.transactions (reference_id, source_account_id,
			destination_account_id, amount, currency, status, failure_code)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (reference_id) DO NOTHING
		RETURNING id, created_at`,
		p.ReferenceID, src.id, dst.id, p.Amount, p.Currency, p.Status, p.FailureCode,
	).Scan(&p.ID, &p.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return existing(ctx, tx, in)
	}
	if err != nil {
		return Payment{}, false, fmt.Errorf("insert payment: %w", err)
	}

	if p.Status == StatusSucceeded {
		_, err = tx.Exec(ctx, `
			UPDATE payment.accounts
			SET available_balance = available_balance +
				CASE WHEN id = $1 THEN -$3::BIGINT ELSE $3::BIGINT END,
				updated_at = NOW()
			WHERE id IN ($1, $2)`, src.id, dst.id, p.Amount)
		if err != nil {
			return Payment{}, false, fmt.Errorf("update balances: %w", err)
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO payment.ledger_entries
				(transaction_id, account_id, entry_type, entry_source, amount, currency)
			VALUES ($1, $2, 'DEBIT', 'TRANSFER', $4, $5),
			       ($1, $3, 'CREDIT', 'TRANSFER', $4, $5)`,
			p.ID, src.id, dst.id, p.Amount, p.Currency)
		if err != nil {
			return Payment{}, false, fmt.Errorf("insert ledger: %w", err)
		}
	}

	if key != nil {
		if err := saveKey(ctx, tx, *key, in, p); err != nil {
			return Payment{}, false, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return Payment{}, false, fmt.Errorf("commit payment: %w", err)
	}
	return p, true, nil
}

func existing(ctx context.Context, tx pgx.Tx, in CreateInput) (Payment, bool, error) {
	var p Payment
	err := tx.QueryRow(ctx, `
		SELECT t.id, t.reference_id, s.account_number, d.account_number,
		       t.amount, t.currency, t.status, t.failure_code, t.created_at
		FROM payment.transactions t
		JOIN payment.accounts s ON s.id = t.source_account_id
		JOIN payment.accounts d ON d.id = t.destination_account_id
		WHERE t.reference_id = $1`, in.ReferenceID,
	).Scan(&p.ID, &p.ReferenceID, &p.SourceAccount, &p.DestinationAccount,
		&p.Amount, &p.Currency, &p.Status, &p.FailureCode, &p.CreatedAt)
	if err != nil {
		return Payment{}, false, fmt.Errorf("get existing payment: %w", err)
	}

	if p.SourceAccount != in.SourceAccount || p.DestinationAccount != in.DestinationAccount ||
		p.Amount != in.Amount || p.Currency != in.Currency {
		return Payment{}, false, ErrReferenceConflict
	}
	return p, false, nil
}

func (r *Repository) GetByID(ctx context.Context, id uuid.UUID) (Payment, error) {
	var p Payment
	err := r.pool.QueryRow(ctx, `
		SELECT t.id, t.reference_id, s.account_number, d.account_number,
		       t.amount, t.currency, t.status, t.failure_code, t.created_at
		FROM payment.transactions t
		JOIN payment.accounts s ON s.id = t.source_account_id
		JOIN payment.accounts d ON d.id = t.destination_account_id
		WHERE t.id = $1`, id,
	).Scan(&p.ID, &p.ReferenceID, &p.SourceAccount, &p.DestinationAccount,
		&p.Amount, &p.Currency, &p.Status, &p.FailureCode, &p.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Payment{}, ErrPaymentNotFound
	}
	return p, err
}

func (r *Repository) List(ctx context.Context, limit, offset int) ([]Payment, int64, error) {
	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM payment.transactions`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count payments: %w", err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT t.id, t.reference_id, s.account_number, d.account_number,
		       t.amount, t.currency, t.status, t.failure_code, t.created_at
		FROM payment.transactions t
		JOIN payment.accounts s ON s.id = t.source_account_id
		JOIN payment.accounts d ON d.id = t.destination_account_id
		ORDER BY t.created_at DESC, t.id DESC
		LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list payments: %w", err)
	}

	payments, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Payment])
	return payments, total, err
}

func (r *Repository) Transfer(ctx context.Context, in CreateInput) (Payment, bool, error) {
	return r.transfer(ctx, in, nil)
}

func (r *Repository) TransferWithKey(ctx context.Context, in CreateInput, key IdempotencyKey) (Payment, bool, error) {
	return r.transfer(ctx, in, &key)
}
