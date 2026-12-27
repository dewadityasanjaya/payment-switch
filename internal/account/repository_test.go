package account

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

const (
	testDBName     = "payment_switch_test"
	testDBUser     = "postgres"
	testDBPassword = "postgres"
)

// setupTestDB starts a temporary PostgreSQL container,
// applies migrations, and returns a connection pool.
func setupTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	// Start PostgreSQL container.
	container, err := postgres.Run(
		ctx,
		"postgres:19-alpine",
		postgres.WithDatabase(testDBName),
		postgres.WithUsername(testDBUser),
		postgres.WithPassword(testDBPassword),
		postgres.BasicWaitStrategies(),
	)

	if err != nil {
		t.Fatalf("start PostgreSQL container: %v", err)
	}

	// Automatically remove the container after testing.
	testcontainers.CleanupContainer(t, container)

	// Get the temporary database connection string.
	connectionString, err := container.ConnectionString(
		ctx,
		"sslmode=disable",
	)
	if err != nil {
		t.Fatalf("get database connection string: %v", err)
	}

	// Open database connection for Goose.
	migrationDB, err := sql.Open("pgx", connectionString)
	if err != nil {
		t.Fatalf("open migration database: %v", err)
	}

	t.Cleanup(func() {
		if err := migrationDB.Close(); err != nil {
			t.Errorf("close migration database: %v", err)
		}
	})

	if err := migrationDB.PingContext(ctx); err != nil {
		t.Fatalf("ping migration database: %v", err)
	}

	// Locate the project migrations directory.
	migrationDir, err := filepath.Abs("../../migrations")
	if err != nil {
		t.Fatalf("resolve migration directory: %v", err)
	}

	// Initialize Goose migration provider.
	provider, err := goose.NewProvider(
		goose.DialectPostgres,
		migrationDB,
		os.DirFS(migrationDir),
	)
	if err != nil {
		t.Fatalf("create Goose provider: %v", err)
	}

	// Apply all database migrations.
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("apply database migrations: %v", err)
	}

	// Initialize the application connection pool.
	pool, err := pgxpool.New(ctx, connectionString)
	if err != nil {
		t.Fatalf("create PostgreSQL pool: %v", err)
	}

	t.Cleanup(func() {
		pool.Close()
	})

	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping PostgreSQL pool: %v", err)
	}

	return pool
}

// TestRepository_Create verifies account creation in PostgreSQL.
func TestRepository_Create(t *testing.T) {
	pool := setupTestDB(t)

	repository := NewRepository(pool)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	account := &Account{
		AccountNumber: "TEST-ACC-001",
		OwnerName:     "Integration Test User",
		Currency:      Currency("IDR"),
	}

	err := repository.Create(ctx, account)
	if err != nil {
		t.Fatalf("create account: %v", err)
	}

	// Verify generated account ID.
	if account.ID == [16]byte{} {
		t.Fatal("expected generated account ID")
	}

	// Verify default balance.
	if account.AvailableBalance != 0 {
		t.Errorf(
			"expected balance 0, got %d",
			account.AvailableBalance,
		)
	}

	// Verify default account status.
	if account.Status != AccountStatusActive {
		t.Errorf(
			"expected status ACTIVE, got %s",
			account.Status,
		)
	}

	// Verify generated timestamps.
	if account.CreatedAt.IsZero() {
		t.Error("expected created_at to be populated")
	}

	if account.UpdatedAt.IsZero() {
		t.Error("expected updated_at to be populated")
	}

	t.Logf(
		"Successfully created account: %s",
		account.ID,
	)
}

func TestRepository_Create_DuplicateAccountNumber(t *testing.T) {
	pool := setupTestDB(t)
	repository := NewRepository(pool)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	// Create the first account.
	firstAccount := &Account{
		AccountNumber: "TEST-ACC-001",
		OwnerName:     "First User",
		Currency:      Currency("IDR"),
	}

	err := repository.Create(ctx, firstAccount)
	if err != nil {
		t.Fatalf("create first account: %v", err)
	}

	// Attempt to create another account with the same number.
	duplicateAccount := &Account{
		AccountNumber: "TEST-ACC-001",
		OwnerName:     "Second User",
		Currency:      Currency("IDR"),
	}

	err = repository.Create(ctx, duplicateAccount)

	if !errors.Is(err, ErrAccountNumberAlreadyExists) {
		t.Fatalf(
			"expected ErrAccountNumberAlreadyExists, got %v",
			err,
		)
	}

	t.Log("Successfully rejected duplicate account number")
}

func TestRepository_GetByID(t *testing.T) {
	pool := setupTestDB(t)
	repository := NewRepository(pool)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	// Create an account first.
	createdAccount := &Account{
		AccountNumber: "TEST-ACC-002",
		OwnerName:     "Get Account Test",
		Currency:      Currency("IDR"),
	}

	err := repository.Create(ctx, createdAccount)
	if err != nil {
		t.Fatalf("create account: %v", err)
	}

	// Retrieve the account using its UUID.
	retrievedAccount, err := repository.GetByID(
		ctx,
		createdAccount.ID,
	)

	if err != nil {
		t.Fatalf("get account by ID: %v", err)
	}

	// Verify account information.
	if retrievedAccount.ID != createdAccount.ID {
		t.Errorf("account ID mismatch")
	}

	if retrievedAccount.AccountNumber != "TEST-ACC-002" {
		t.Errorf(
			"expected account number TEST-ACC-002, got %s",
			retrievedAccount.AccountNumber,
		)
	}

	if retrievedAccount.OwnerName != "Get Account Test" {
		t.Errorf(
			"expected owner name Get Account Test, got %s",
			retrievedAccount.OwnerName,
		)
	}

	if retrievedAccount.Currency != Currency("IDR") {
		t.Errorf(
			"expected currency IDR, got %s",
			retrievedAccount.Currency,
		)
	}

	if retrievedAccount.AvailableBalance != 0 {
		t.Errorf(
			"expected balance 0, got %d",
			retrievedAccount.AvailableBalance,
		)
	}

	if retrievedAccount.Status != AccountStatusActive {
		t.Errorf(
			"expected status ACTIVE, got %s",
			retrievedAccount.Status,
		)
	}

	if retrievedAccount.CreatedAt.IsZero() {
		t.Error("expected created_at to be populated")
	}

	t.Log("Successfully retrieved account by UUID")
}

func TestRepository_GetByID_NotFound(t *testing.T) {
	pool := setupTestDB(t)
	repository := NewRepository(pool)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	// Generate an account UUID that does not exist.
	nonexistentID := uuid.New()

	_, err := repository.GetByID(ctx, nonexistentID)

	if !errors.Is(err, ErrAccountNotFound) {
		t.Fatalf(
			"expected ErrAccountNotFound, got %v",
			err,
		)
	}

	t.Log("Successfully handled nonexistent account")
}

func TestRepository_List(t *testing.T) {
	pool := setupTestDB(t)
	repository := NewRepository(pool)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	// Create three test accounts.
	testAccounts := []Account{
		{
			AccountNumber: "TEST-LIST-001",
			OwnerName:     "User One",
			Currency:      Currency("IDR"),
		},
		{
			AccountNumber: "TEST-LIST-002",
			OwnerName:     "User Two",
			Currency:      Currency("IDR"),
		},
		{
			AccountNumber: "TEST-LIST-003",
			OwnerName:     "User Three",
			Currency:      Currency("USD"),
		},
	}

	for i := range testAccounts {
		err := repository.Create(ctx, &testAccounts[i])
		if err != nil {
			t.Fatalf("create account: %v", err)
		}
	}

	// Retrieve the first page.
	firstPage, total, err := repository.List(ctx, 2, 0)
	if err != nil {
		t.Fatalf("get first page: %v", err)
	}

	if total != 3 {
		t.Fatalf("expected total 3, got %d", total)
	}

	if len(firstPage) != 2 {
		t.Fatalf("expected 2 accounts, got %d", len(firstPage))
	}

	// Retrieve the second page.
	secondPage, secondTotal, err := repository.List(ctx, 2, 2)
	if err != nil {
		t.Fatalf("get second page: %v", err)
	}

	if secondTotal != 3 {
		t.Fatalf("expected total 3, got %d", secondTotal)
	}

	if len(secondPage) != 1 {
		t.Fatalf("expected 1 account, got %d", len(secondPage))
	}

	// Verify that pagination does not return duplicate accounts.
	seen := make(map[string]bool)

	for _, account := range firstPage {
		seen[account.ID.String()] = true
	}

	for _, account := range secondPage {
		if seen[account.ID.String()] {
			t.Errorf("duplicate account found: %s", account.ID)
		}

		seen[account.ID.String()] = true
	}

	if len(seen) != 3 {
		t.Errorf("expected 3 unique accounts, got %d", len(seen))
	}

	t.Log("Successfully retrieved accounts with pagination")
}

func TestRepository_GetBalance(t *testing.T) {
	pool := setupTestDB(t)
	repository := NewRepository(pool)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	// Create test account.
	createdAccount := &Account{
		AccountNumber: "TEST-BALANCE-001",
		OwnerName:     "Balance Test User",
		Currency:      Currency("IDR"),
	}

	err := repository.Create(ctx, createdAccount)
	if err != nil {
		t.Fatalf("create account: %v", err)
	}

	// Set test balance directly in PostgreSQL.
	// We do this because account creation starts with zero balance.
	_, err = pool.Exec(
		ctx,
		`
        UPDATE payment.accounts
        SET available_balance = $1
        WHERE id = $2
        `,
		int64(750000),
		createdAccount.ID,
	)

	if err != nil {
		t.Fatalf("update test balance: %v", err)
	}

	// Retrieve balance through repository.
	balance, err := repository.GetBalance(
		ctx,
		createdAccount.ID,
	)

	if err != nil {
		t.Fatalf("get account balance: %v", err)
	}

	// Verify returned balance information.
	if balance.AccountID != createdAccount.ID {
		t.Error("account ID mismatch")
	}

	if balance.AccountNumber != "TEST-BALANCE-001" {
		t.Errorf(
			"expected account number TEST-BALANCE-001, got %s",
			balance.AccountNumber,
		)
	}

	if balance.Currency != Currency("IDR") {
		t.Errorf(
			"expected currency IDR, got %s",
			balance.Currency,
		)
	}

	if balance.AvailableBalance != 750000 {
		t.Errorf(
			"expected balance 750000, got %d",
			balance.AvailableBalance,
		)
	}

	t.Log("Successfully retrieved account balance")
}

func TestRepository_GetBalance_NotFound(t *testing.T) {
	pool := setupTestDB(t)
	repository := NewRepository(pool)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	nonexistentID := uuid.New()

	_, err := repository.GetBalance(ctx, nonexistentID)

	if !errors.Is(err, ErrAccountNotFound) {
		t.Fatalf(
			"expected ErrAccountNotFound, got %v",
			err,
		)
	}

	t.Log("Successfully handled nonexistent account balance")
}

func TestMapPostgresError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want error
	}{
		{
			name: "duplicate account number",
			err: &pgconn.PgError{
				Code:           "23505",
				ConstraintName: "uq_accounts_account_number",
			},
			want: ErrAccountNumberAlreadyExists,
		},
		{
			name: "different unique constraint",
			err: &pgconn.PgError{
				Code:           "23505",
				ConstraintName: "some_other_constraint",
			},
			want: nil,
		},
		{
			name: "foreign key violation",
			err: &pgconn.PgError{
				Code: "23503",
			},
			want: nil,
		},
		{
			name: "generic application error",
			err:  errors.New("unexpected database error"),
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mapPostgresError(tt.err)

			if tt.want != nil {
				if !errors.Is(got, tt.want) {
					t.Fatalf(
						"expected %v, got %v",
						tt.want,
						got,
					)
				}

				return
			}

			if got == nil {
				t.Fatal("expected wrapped error, got nil")
			}

			if errors.Is(got, ErrAccountNumberAlreadyExists) {
				t.Fatal("unexpected duplicate account error")
			}
		})
	}
}

func TestRepository_Create_OpeningBalance(t *testing.T) {
	pool := setupTestDB(t)
	ctx := context.Background()
	acc := &Account{AccountNumber: "ACC001", OwnerName: "A", Currency: "IDR", AvailableBalance: 500}

	if err := NewRepository(pool).Create(ctx, acc); err != nil {
		t.Fatal(err)
	}

	var total int64
	err := pool.QueryRow(ctx,
		`SELECT COALESCE(SUM(amount), 0) FROM payment.ledger_entries WHERE account_id = $1`,
		acc.ID).Scan(&total)
	if err != nil {
		t.Fatal(err)
	}
	if total != acc.AvailableBalance {
		t.Fatalf("ledger=%d balance=%d", total, acc.AvailableBalance)
	}
}
