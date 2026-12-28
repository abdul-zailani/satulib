package healthcheck

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type mockSQLPinger struct {
	err error
}

func (m mockSQLPinger) PingContext(ctx context.Context) error {
	return m.err
}

func TestSQLChecks(t *testing.T) {
	ctx := context.Background()

	if err := PostgresCheck(mockSQLPinger{})(ctx); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
	if err := MySQLCheck(mockSQLPinger{err: errors.New("down")})(ctx); err == nil {
		t.Fatal("expected error for failing mysql ping")
	}
	if err := StarRocksCheck(nil)(ctx); err == nil {
		t.Fatal("expected error for nil starrocks pool")
	}
}

func TestRedisMongoAndGeneralChecks(t *testing.T) {
	ctx := context.Background()

	if err := RedisCheck(func(ctx context.Context) error { return nil })(ctx); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
	if err := MongoCheck(nil)(ctx); err == nil {
		t.Fatal("expected error for nil mongo ping fn")
	}
	if err := General(func(ctx context.Context) error { return nil })(ctx); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
}

func TestHTTPCheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if r.Header.Get("Authorization") != "Bearer secret" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusMethodNotAllowed)
	}))
	defer srv.Close()

	if err := HTTPCheck(HTTPConfig{
		Method: HTTPMethodGET,
		URL:    srv.URL,
	})(context.Background()); err != nil {
		t.Fatalf("expected nil for GET, got %v", err)
	}

	if err := HTTPCheck(HTTPConfig{
		Method: HTTPMethodPOST,
		URL:    srv.URL,
		Headers: map[string]string{
			"Authorization": "Bearer secret",
			"Content-Type":  "application/json",
		},
		Payload: []byte(`{"ping":true}`),
	})(context.Background()); err != nil {
		t.Fatalf("expected nil for POST, got %v", err)
	}
}
