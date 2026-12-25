package http

import (
	"errors"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
)

func TestParseTimeQuery(t *testing.T) {
	fallback := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for raw, want := range map[string]string{
		"":                          "2026-01-01T00:00:00Z",
		"2026-12-01T00:00:00.000":   "2026-11-30T19:00:00Z",
		"2026-12-01":                "2026-11-30T19:00:00Z",
		"2026-12-01T00:00:00Z":      "2026-12-01T00:00:00Z",
		"2026-12-01T05:00:00+05:00": "2026-12-01T00:00:00Z",
	} {
		r := httptest.NewRequest("GET", "/?date_from="+url.QueryEscape(raw), nil)
		got, err := parseTimeQuery(r, "date_from", fallback)
		if err != nil || got.UTC().Format(time.RFC3339) != want {
			t.Errorf("%q: got %s err=%v, want %s", raw, got.UTC(), err, want)
		}
	}
	r := httptest.NewRequest("GET", "/?date_from=yesterday", nil)
	if _, err := parseTimeQuery(r, "date_from", fallback); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected a validation error, got %v", err)
	}
}
