package handler_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	handler "github.com/mjghr/goratelimiter/internal/http"
)

func TestHealthHandler(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	handler.HealthHandler(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}
