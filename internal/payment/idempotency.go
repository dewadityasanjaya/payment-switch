package payment

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"
)

var ErrKeyReused = errors.New("idempotency key was used with a different request")

type IdempotencyKey struct {
	ClientID string
	Key      string
}

func hashInput(in CreateInput) string {
	data, _ := json.Marshal(in) // strings and ints can't fail
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

// findReplay locks the key until commit. Status 0 means first time.
func findReplay(ctx context.Context, tx pgx.Tx, key IdempotencyKey, in CreateInput) (p Payment, status int, err error) {
	_, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`,
		fmt.Sprintf("%q %q", key.ClientID, key.Key))
	if err != nil {
		return p, 0, fmt.Errorf("lock idempotency key: %w", err)
	}

	var hash string
	var body []byte
	err = tx.QueryRow(ctx, `
		SELECT request_hash, response_status, response_body
		FROM payment.idempotency_keys
		WHERE client_id = $1 AND idempotency_key = $2`,
		key.ClientID, key.Key).Scan(&hash, &status, &body)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, 0, nil
	}
	if err != nil {
		return p, 0, fmt.Errorf("find idempotency key: %w", err)
	}
	if hash != hashInput(in) {
		return p, 0, ErrKeyReused
	}
	return p, status, json.Unmarshal(body, &p)
}

func saveKey(ctx context.Context, tx pgx.Tx, key IdempotencyKey, in CreateInput, p Payment) error {
	body, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("encode response: %w", err)
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO payment.idempotency_keys
			(client_id, idempotency_key, request_hash, transaction_id, response_status, response_body)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		key.ClientID, key.Key, hashInput(in), p.ID, http.StatusCreated, body)
	if err != nil {
		return fmt.Errorf("save idempotency key: %w", err)
	}
	return nil
}
