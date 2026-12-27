package account

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{
		pool: pool,
	}
}

// Create inserts a new account into PostgreSQL.
func (r *Repository) Create(
	ctx context.Context,
	account *Account,
) error {

	query := `
        INSERT INTO payment.accounts (
            account_number,
            owner_name,
            currency,
			available_balance
        )
        VALUES ($1, $2, $3, $4)
        RETURNING
            id,
            account_number,
            owner_name,
            currency,
            available_balance,
            status,
            created_at,
            updated_at
    `

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	var currency string
	var status string

	err = tx.QueryRow(
		ctx,
		query,
		account.AccountNumber,
		account.OwnerName,
		account.Currency,
		account.AvailableBalance,
	).Scan(
		&account.ID,
		&account.AccountNumber,
		&account.OwnerName,
		&currency,
		&account.AvailableBalance,
		&status,
		&account.CreatedAt,
		&account.UpdatedAt,
	)

	if err != nil {
		return mapPostgresError(err)
	}

	account.Currency = Currency(currency)
	account.Status = AccountStatus(status)

	if account.AvailableBalance > 0 {
		_, err = tx.Exec(ctx, `
		INSERT INTO payment.ledger_entries
			(account_id, entry_type, entry_source, amount, currency)
		VALUES ($1, 'CREDIT', 'OPENING_BALANCE', $2, $3)`,
			account.ID, account.AvailableBalance, currency)
		if err != nil {
			return fmt.Errorf("insert opening balance: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit account: %w", err)
	}

	return nil
}

// GetByID retrieves an account using its UUID.
func (r *Repository) GetByID(
	ctx context.Context,
	id uuid.UUID,
) (Account, error) {

	query := `
        SELECT
            id,
            account_number,
            owner_name,
            currency,
            available_balance,
            status,
            created_at,
            updated_at
        FROM payment.accounts
        WHERE id = $1
    `

	var account Account
	var currency string
	var status string

	err := r.pool.QueryRow(
		ctx,
		query,
		id,
	).Scan(
		&account.ID,
		&account.AccountNumber,
		&account.OwnerName,
		&currency,
		&account.AvailableBalance,
		&status,
		&account.CreatedAt,
		&account.UpdatedAt,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrAccountNotFound
	}

	if err != nil {
		return Account{}, fmt.Errorf(
			"get account by ID: %w",
			err,
		)
	}

	account.Currency = Currency(currency)
	account.Status = AccountStatus(status)

	return account, nil
}

// List retrieves accounts with pagination.
func (r *Repository) List(
	ctx context.Context,
	limit int,
	offset int,
) ([]Account, int64, error) {

	var total int64

	err := r.pool.QueryRow(
		ctx,
		`SELECT COUNT(*) FROM payment.accounts`,
	).Scan(&total)

	if err != nil {
		return nil, 0, fmt.Errorf(
			"count accounts: %w",
			err,
		)
	}

	query := `
        SELECT
            id,
            account_number,
            owner_name,
            currency,
            available_balance,
            status,
            created_at,
            updated_at
        FROM payment.accounts
        ORDER BY created_at DESC, id DESC
        LIMIT $1 OFFSET $2
    `

	rows, err := r.pool.Query(
		ctx,
		query,
		limit,
		offset,
	)

	if err != nil {
		return nil, 0, fmt.Errorf(
			"list accounts: %w",
			err,
		)
	}

	defer rows.Close()

	accounts := make([]Account, 0)

	for rows.Next() {
		var account Account
		var currency string
		var status string

		err := rows.Scan(
			&account.ID,
			&account.AccountNumber,
			&account.OwnerName,
			&currency,
			&account.AvailableBalance,
			&status,
			&account.CreatedAt,
			&account.UpdatedAt,
		)

		if err != nil {
			return nil, 0, fmt.Errorf(
				"scan account: %w",
				err,
			)
		}

		account.Currency = Currency(currency)
		account.Status = AccountStatus(status)

		accounts = append(accounts, account)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf(
			"iterate accounts: %w",
			err,
		)
	}

	return accounts, total, nil
}

// GetBalance retrieves the current balance of an account.
func (r *Repository) GetBalance(
	ctx context.Context,
	id uuid.UUID,
) (AccountBalance, error) {

	query := `
        SELECT
            id,
            account_number,
            currency,
            available_balance
        FROM payment.accounts
        WHERE id = $1
    `

	var balance AccountBalance
	var currency string

	err := r.pool.QueryRow(
		ctx,
		query,
		id,
	).Scan(
		&balance.AccountID,
		&balance.AccountNumber,
		&currency,
		&balance.AvailableBalance,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return AccountBalance{}, ErrAccountNotFound
	}

	if err != nil {
		return AccountBalance{}, fmt.Errorf(
			"get account balance: %w",
			err,
		)
	}

	balance.Currency = Currency(currency)

	return balance, nil
}

// mapPostgresError translates known database errors.
func mapPostgresError(err error) error {
	var pgErr *pgconn.PgError

	if errors.As(err, &pgErr) {
		if pgErr.Code == "23505" &&
			pgErr.ConstraintName == "uq_accounts_account_number" {
			return ErrAccountNumberAlreadyExists
		}
	}

	return fmt.Errorf("postgres operation: %w", err)
}
