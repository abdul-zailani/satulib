package healthcheck

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// Status represents the health state of a service or dependency check.
type Status string

const (
	StatusUp       Status = "up"
	StatusDegraded Status = "degraded"
	StatusDown     Status = "down"

	defaultDegradedThreshold = 5 * time.Second
	defaultTimeout           = 10 * time.Second
)

// CheckFunc is a function that verifies the health of a single dependency.
type CheckFunc func(ctx context.Context) error

// Check defines a named dependency check.
type Check struct {
	Name     string
	Critical bool
	Fn       CheckFunc
}

// Config configures the healthcheck HTTP handler.
type Config struct {
	ServiceName       string
	ServiceKey        string
	Environment       string
	Version           string
	DegradedThreshold time.Duration
	Timeout           time.Duration
	Checks            []Check
}

// CheckResult represents the outcome of an individual dependency check.
type CheckResult struct {
	Name      string `json:"name"`
	Status    Status `json:"status"`
	LatencyMs int64  `json:"latency_ms"`
	Error     string `json:"error,omitempty"`
}

// Response is the JSON payload returned by the healthcheck endpoint.
type Response struct {
	ServiceName string        `json:"service_name"`
	ServiceKey  string        `json:"service_key,omitempty"`
	Environment string        `json:"environment,omitempty"`
	Version     string        `json:"version,omitempty"`
	Status      Status        `json:"status"`
	Timestamp   string        `json:"timestamp"`
	LatencyMs   int64         `json:"latency_ms"`
	Checks      []CheckResult `json:"checks,omitempty"`
}

// NewHandler returns an http.HandlerFunc that executes configured health checks
// concurrently and responds with a JSON health status payload.
func NewHandler(cfg Config) http.HandlerFunc {
	if cfg.DegradedThreshold <= 0 {
		cfg.DegradedThreshold = defaultDegradedThreshold
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultTimeout
	}

	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}

		start := time.Now()
		ctx, cancel := context.WithTimeout(r.Context(), cfg.Timeout)
		defer cancel()

		results := runChecks(ctx, cfg.Checks)
		totalLatency := time.Since(start)

		overallStatus := evaluateStatus(cfg.Checks, results, totalLatency, cfg.DegradedThreshold)
		statusCode := http.StatusOK
		if overallStatus == StatusDown {
			statusCode = http.StatusServiceUnavailable
		}

		resp := Response{
			ServiceName: cfg.ServiceName,
			ServiceKey:  cfg.ServiceKey,
			Environment: cfg.Environment,
			Version:     cfg.Version,
			Status:      overallStatus,
			Timestamp:   time.Now().UTC().Format(time.RFC3339),
			LatencyMs:   totalLatency.Milliseconds(),
			Checks:      results,
		}

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(statusCode)
		if r.Method == http.MethodHead {
			return
		}
		_ = json.NewEncoder(w).Encode(resp)
	}
}

func runChecks(ctx context.Context, checks []Check) []CheckResult {
	if len(checks) == 0 {
		return nil
	}

	results := make([]CheckResult, len(checks))
	var wg sync.WaitGroup
	wg.Add(len(checks))

	for i, chk := range checks {
		go func(idx int, c Check) {
			defer wg.Done()
			chkStart := time.Now()
			err := c.Fn(ctx)
			elapsed := time.Since(chkStart)

			res := CheckResult{
				Name:      c.Name,
				Status:    StatusUp,
				LatencyMs: elapsed.Milliseconds(),
			}
			if err != nil {
				res.Status = StatusDown
				res.Error = err.Error()
			}
			results[idx] = res
		}(i, chk)
	}

	wg.Wait()
	return results
}

func evaluateStatus(checks []Check, results []CheckResult, totalLatency, degradedThreshold time.Duration) Status {
	hasNonCriticalFailure := false
	for i, res := range results {
		if res.Status == StatusDown {
			if checks[i].Critical {
				return StatusDown
			}
			hasNonCriticalFailure = true
		}
	}

	if hasNonCriticalFailure || totalLatency >= degradedThreshold {
		return StatusDegraded
	}
	return StatusUp
}
