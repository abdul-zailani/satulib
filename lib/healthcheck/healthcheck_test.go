package healthcheck

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNewHandler_AllUp(t *testing.T) {
	handler := NewHandler(Config{
		ServiceName: "SATUSEHAT Auth",
		ServiceKey:  "auth_url",
		Environment: "production",
		Version:     "1.0.0",
		Checks: []Check{
			{Name: "db", Critical: true, Fn: func(ctx context.Context) error { return nil }},
			{Name: "redis", Critical: false, Fn: func(ctx context.Context) error { return nil }},
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	handler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}

	var resp Response
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if resp.Status != StatusUp {
		t.Fatalf("expected status %q, got %q", StatusUp, resp.Status)
	}
	if len(resp.Checks) != 2 {
		t.Fatalf("expected 2 checks, got %d", len(resp.Checks))
	}
}

func TestNewHandler_NonCriticalFailureDegraded(t *testing.T) {
	handler := NewHandler(Config{
		ServiceName: "SATUSEHAT FHIR R4",
		ServiceKey:  "base_url",
		Checks: []Check{
			{Name: "db", Critical: true, Fn: func(ctx context.Context) error { return nil }},
			{Name: "cache", Critical: false, Fn: func(ctx context.Context) error { return errors.New("cache miss") }},
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	handler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200 for degraded, got %d", rec.Code)
	}

	var resp Response
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if resp.Status != StatusDegraded {
		t.Fatalf("expected status %q, got %q", StatusDegraded, resp.Status)
	}
}

func TestNewHandler_CriticalFailureDown(t *testing.T) {
	handler := NewHandler(Config{
		ServiceName: "SATUSEHAT Master Data",
		ServiceKey:  "masterdata",
		Checks: []Check{
			{Name: "db", Critical: true, Fn: func(ctx context.Context) error { return errors.New("connection refused") }},
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	handler(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status 503 for down, got %d", rec.Code)
	}

	var resp Response
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if resp.Status != StatusDown {
		t.Fatalf("expected status %q, got %q", StatusDown, resp.Status)
	}
}

func TestNewHandler_SlowCheckDegraded(t *testing.T) {
	handler := NewHandler(Config{
		ServiceName:       "Slow Service",
		DegradedThreshold: 20 * time.Millisecond,
		Checks: []Check{
			{
				Name:     "slow-dep",
				Critical: true,
				Fn: func(ctx context.Context) error {
					time.Sleep(30 * time.Millisecond)
					return nil
				},
			},
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	handler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}

	var resp Response
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if resp.Status != StatusDegraded {
		t.Fatalf("expected status %q, got %q", StatusDegraded, resp.Status)
	}
}

func TestNewHandler_MethodNotAllowedAndHead(t *testing.T) {
	handler := NewHandler(Config{ServiceName: "Test"})

	postReq := httptest.NewRequest(http.MethodPost, "/health", nil)
	postRec := httptest.NewRecorder()
	handler(postRec, postReq)
	if postRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for POST, got %d", postRec.Code)
	}

	headReq := httptest.NewRequest(http.MethodHead, "/health", nil)
	headRec := httptest.NewRecorder()
	handler(headRec, headReq)
	if headRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for HEAD, got %d", headRec.Code)
	}
	if headRec.Body.Len() != 0 {
		t.Fatalf("expected empty body for HEAD, got %d bytes", headRec.Body.Len())
	}
}
