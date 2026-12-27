package payment

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/dewadityasanjaya/payment-switch/internal/account"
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

func TestRepository_Transfer_NoOverspending(t *testing.T) {
	pool := setupTestDB(t)
	ctx := context.Background()
	for number, balance := range map[string]int64{"A": 100, "B": 0} {
		err := account.NewRepository(pool).Create(ctx, &account.Account{
			AccountNumber: number, OwnerName: number, Currency: "IDR", AvailableBalance: balance,
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	repo := NewRepository(pool)
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			in := CreateInput{fmt.Sprintf("REF-%d", i), "A", "B", 10, "IDR"}
			if _, _, err := repo.Transfer(ctx, in); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()

	var a, b int64
	err := pool.QueryRow(ctx, `
		SELECT (SELECT available_balance FROM payment.accounts WHERE account_number = 'A'),
		       (SELECT available_balance FROM payment.accounts WHERE account_number = 'B')`,
	).Scan(&a, &b)
	if err != nil || a != 0 || b != 100 {
		t.Fatalf("A=%d B=%d err=%v", a, b, err)
	}
}