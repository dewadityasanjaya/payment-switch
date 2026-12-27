package payment

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"sync"
	"testing"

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

var testPool *pgxpool.Pool

func TestMain(m *testing.M) {
	flag.Parse() // needed before testing.Short()
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	if testing.Short() {
		return m.Run()
	}
	ctx := context.Background()

	container, err := postgres.Run(ctx, "postgres:19-alpine",
		postgres.WithDatabase(testDBName),
		postgres.WithUsername(testDBUser),
		postgres.WithPassword(testDBPassword),
		postgres.BasicWaitStrategies(),
	)
	defer testcontainers.TerminateContainer(container)
	if err != nil {
		log.Print(err)
		return 1
	}

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		log.Print(err)
		return 1
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		log.Print(err)
		return 1
	}
	defer db.Close()

	provider, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS("../../migrations"))
	if err != nil {
		log.Print(err)
		return 1
	}
	if _, err := provider.Up(ctx); err != nil {
		log.Print(err)
		return 1
	}

	testPool, err = pgxpool.New(ctx, dsn)
	if err != nil {
		log.Print(err)
		return 1
	}
	defer testPool.Close()

	return m.Run()
}

func setupTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping integration test")
	}
	if _, err := testPool.Exec(context.Background(), "TRUNCATE payment.accounts CASCADE"); err != nil {
		t.Fatalf("reset database: %v", err)
	}
	return testPool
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

func seed(t *testing.T, pool *pgxpool.Pool, number string, balance int64) {
	t.Helper()
	err := account.NewRepository(pool).Create(context.Background(), &account.Account{
		AccountNumber: number, OwnerName: number, Currency: "IDR", AvailableBalance: balance,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestRepository_Transfer_SameReferenceRunsOnce(t *testing.T) {
	pool := setupTestDB(t)
	seed(t, pool, "A", 100)
	seed(t, pool, "B", 0)
	repo := NewRepository(pool)
	ctx := context.Background()
	in := CreateInput{"REF-1", "A", "B", 100, "IDR"}

	var wg sync.WaitGroup
	results := make(chan bool, 5)
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, created, err := repo.Transfer(ctx, in)
			if err != nil {
				t.Error(err)
			}
			results <- created
		}()
	}
	wg.Wait()
	close(results)

	count := 0
	for created := range results {
		if created {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("created %d payments, want 1", count)
	}

	in.Amount = 50
	if _, _, err := repo.Transfer(ctx, in); !errors.Is(err, ErrReferenceConflict) {
		t.Fatalf("want conflict, got %v", err)
	}
}

func TestRepository_Transfer_OppositeDirections(t *testing.T) {
	pool := setupTestDB(t)
	seed(t, pool, "A", 1000)
	seed(t, pool, "B", 1000)
	repo := NewRepository(pool)

	var wg sync.WaitGroup
	for i := range 40 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			from, to := "A", "B"
			if i%2 == 1 {
				from, to = to, from
			}
			in := CreateInput{fmt.Sprintf("REF-%d", i), from, to, 10, "IDR"}
			if _, _, err := repo.Transfer(context.Background(), in); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
}
