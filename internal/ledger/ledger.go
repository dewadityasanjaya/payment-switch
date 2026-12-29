package ledger

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrAccountNotFound   = errors.New("account not found")
	ErrInvalidPagination = errors.New("limit must be 1-100 and offset 0 or more")
)

type Entry struct {
	ID            uuid.UUID  `json:"id"`
	TransactionID *uuid.UUID `json:"transaction_id"` // null for opening balance
	EntryType     string     `json:"entry_type"`
	EntrySource   string     `json:"entry_source"`
	Amount        int64      `json:"amount"`
	Currency      string     `json:"currency"`
	CreatedAt     time.Time  `json:"created_at"`
}

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) ListByAccount(ctx context.Context, accountID uuid.UUID, limit, offset int) ([]Entry, int64, error) {
	if limit < 1 || limit > 100 || offset < 0 {
		return nil, 0, ErrInvalidPagination
	}

	var exists bool
	var total int64
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM payment.accounts WHERE id = $1),
		       (SELECT COUNT(*) FROM payment.ledger_entries WHERE account_id = $1)`,
		accountID).Scan(&exists, &total)
	if err != nil {
		return nil, 0, fmt.Errorf("count ledger entries: %w", err)
	}
	if !exists {
		return nil, 0, ErrAccountNotFound
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, transaction_id, entry_type, entry_source, amount, currency, created_at
		FROM payment.ledger_entries
		WHERE account_id = $1
		ORDER BY created_at DESC, id DESC
		LIMIT $2 OFFSET $3`, accountID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list ledger entries: %w", err)
	}
	defer rows.Close()

	entries := []Entry{}
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.ID, &e.TransactionID, &e.EntryType, &e.EntrySource,
			&e.Amount, &e.Currency, &e.CreatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan ledger entry: %w", err)
		}
		entries = append(entries, e)
	}
	return entries, total, rows.Err()
}
