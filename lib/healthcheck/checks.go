package healthcheck

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
)

// SQLPinger is satisfied by *sql.DB (MySQL, Postgres, StarRocks) and any SQL pool
// implementing PingContext.
type SQLPinger interface {
	PingContext(ctx context.Context) error
}

// General wraps a custom CheckFunc.
func General(fn CheckFunc) CheckFunc {
	return fn
}

// PostgresCheck returns a CheckFunc that pings a Postgres connection pool (*sql.DB).
func PostgresCheck(db SQLPinger) CheckFunc {
	return sqlPingCheck("postgres", db)
}

// MySQLCheck returns a CheckFunc that pings a MySQL connection pool (*sql.DB).
func MySQLCheck(db SQLPinger) CheckFunc {
	return sqlPingCheck("mysql", db)
}

// StarRocksCheck returns a CheckFunc that pings a StarRocks connection pool (*sql.DB).
func StarRocksCheck(db SQLPinger) CheckFunc {
	return sqlPingCheck("starrocks", db)
}

// RedisCheck returns a CheckFunc that executes a Redis ping function (e.g. func(ctx) error { return rdb.Ping(ctx).Err() }).
func RedisCheck(pingFn CheckFunc) CheckFunc {
	return namedPingCheck("redis", pingFn)
}

// MongoCheck returns a CheckFunc that executes a MongoDB ping function (e.g. func(ctx) error { return client.Ping(ctx, nil) }).
func MongoCheck(pingFn CheckFunc) CheckFunc {
	return namedPingCheck("mongodb", pingFn)
}

func sqlPingCheck(name string, db SQLPinger) CheckFunc {
	return func(ctx context.Context) error {
		if db == nil {
			return fmt.Errorf("%s: nil connection pool", name)
		}
		if err := db.PingContext(ctx); err != nil {
			return fmt.Errorf("%s ping: %w", name, err)
		}
		return nil
	}
}

func namedPingCheck(name string, fn CheckFunc) CheckFunc {
	return func(ctx context.Context) error {
		if fn == nil {
			return errors.New(name + ": nil ping function")
		}
		if err := fn(ctx); err != nil {
			return fmt.Errorf("%s ping: %w", name, err)
		}
		return nil
	}
}

// TCPCheck returns a CheckFunc that verifies a TCP connection can be established to addr.
func TCPCheck(addr string) CheckFunc {
	return func(ctx context.Context) error {
		var d net.Dialer
		conn, err := d.DialContext(ctx, "tcp", addr)
		if err != nil {
			return fmt.Errorf("tcp dial %s: %w", addr, err)
		}
		_ = conn.Close()
		return nil
	}
}

// HTTPMethod represents supported HTTP methods for HTTPCheck.
type HTTPMethod string

const (
	HTTPMethodGET  HTTPMethod = http.MethodGet
	HTTPMethodPOST HTTPMethod = http.MethodPost
	HTTPMethodHEAD HTTPMethod = http.MethodHead
)

// HTTPConfig configures an HTTP health check request.
type HTTPConfig struct {
	Method  HTTPMethod
	URL     string
	Headers map[string]string
	Payload []byte
}

// HTTPCheck returns a CheckFunc that performs an HTTP request using cfg
// and expects a 2xx status code. Defaults to GET if Method is empty.
func HTTPCheck(cfg HTTPConfig) CheckFunc {
	method := cfg.Method
	if method == "" {
		method = HTTPMethodGET
	}

	return func(ctx context.Context) error {
		var body io.Reader
		if len(cfg.Payload) > 0 {
			body = bytes.NewReader(cfg.Payload)
		}

		req, err := http.NewRequestWithContext(ctx, string(method), cfg.URL, body)
		if err != nil {
			return fmt.Errorf("build request %s %s: %w", method, cfg.URL, err)
		}

		for k, v := range cfg.Headers {
			req.Header.Set(k, v)
		}

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return fmt.Errorf("http %s %s: %w", method, cfg.URL, err)
		}
		_ = resp.Body.Close()

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return fmt.Errorf("http %s %s: unexpected status %d", method, cfg.URL, resp.StatusCode)
		}
		return nil
	}
}
