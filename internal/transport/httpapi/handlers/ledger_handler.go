package handlers

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/dewadityasanjaya/payment-switch/internal/ledger"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type LedgerRepository interface {
	ListByAccount(ctx context.Context, accountID uuid.UUID, limit, offset int) ([]ledger.Entry, int64, error)
}

type LedgerHandler struct{ repository LedgerRepository }

func NewLedgerHandler(repository LedgerRepository) *LedgerHandler {
	return &LedgerHandler{repository: repository}
}

func (h *LedgerHandler) ListByAccount(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ACCOUNT_ID", "Invalid account ID")
		return
	}

	limit, offset := 20, 0
	for name, target := range map[string]*int{"limit": &limit, "offset": &offset} {
		if value := r.URL.Query().Get(name); value != "" {
			if *target, err = strconv.Atoi(value); err != nil {
				writeError(w, http.StatusBadRequest, "INVALID_REQUEST", name+" must be an integer")
				return
			}
		}
	}

	entries, total, err := h.repository.ListByAccount(r.Context(), id, limit, offset)
	switch {
	case errors.Is(err, ledger.ErrInvalidPagination):
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
	case errors.Is(err, ledger.ErrAccountNotFound):
		writeError(w, http.StatusNotFound, "ACCOUNT_NOT_FOUND", err.Error())
	case err != nil:
		writeError(w, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", "An unexpected error occurred")
	default:
		writeJSON(w, http.StatusOK, map[string]any{
			"data":       entries,
			"pagination": paginationResponse{Limit: limit, Offset: offset, Total: total},
		})
	}
}
