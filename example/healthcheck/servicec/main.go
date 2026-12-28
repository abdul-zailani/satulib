package main

import (
	"database/sql"
	"log"
	"net/http"
	"os"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/opannapo/statulib/healthcheck"
)

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	port := getEnv("PORT", "8083")
	starrocksDSN := getEnv("STARROCKS_DSN", "root@tcp(localhost:9030)/sne?timeout=5s")
	starrocksURL := getEnv("STARROCKS_URL", "http://localhost:8030/api/health")

	srDB, err := sql.Open("mysql", starrocksDSN)
	if err != nil {
		log.Fatalf("open starrocks: %v", err)
	}
	defer func() { _ = srDB.Close() }()

	mux := http.NewServeMux()
	mux.HandleFunc("/health", healthcheck.NewHandler(healthcheck.Config{
		ServiceName:       "Service C",
		ServiceKey:        "servicec",
		Environment:       "production",
		Version:           "1.0.0",
		DegradedThreshold: 5 * time.Second,
		Timeout:           10 * time.Second,
		Checks: []healthcheck.Check{
			{
				Name:     "starrocks-sne",
				Critical: true,
				Fn:       healthcheck.StarRocksCheck(srDB),
			},
			{
				Name:     "starrocks-fe-http",
				Critical: false,
				Fn: healthcheck.HTTPCheck(healthcheck.HTTPConfig{
					Method: healthcheck.HTTPMethodGET,
					URL:    starrocksURL,
				}),
			},
		},
	}))

	log.Printf("servicec-service listening on :%s", port)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatal(err)
	}
}
