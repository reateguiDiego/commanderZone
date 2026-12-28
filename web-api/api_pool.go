package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func apiPool(ctx context.Context) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(databaseURL())
	if err != nil {
		return nil, err
	}
	for _, setting := range []struct {
		name    string
		target  *int32
		minimum int32
	}{
		{"API_DB_MAX_CONNS", &config.MaxConns, 1},
		{"API_DB_MIN_CONNS", &config.MinConns, 0},
	} {
		if raw := os.Getenv(setting.name); raw != "" {
			value, err := strconv.ParseInt(raw, 10, 32)
			if err != nil || value < int64(setting.minimum) || value > 100 {
				return nil, fmt.Errorf("invalid %s", setting.name)
			}
			*setting.target = int32(value)
		}
	}
	if config.MinConns > config.MaxConns {
		return nil, fmt.Errorf("API_DB_MIN_CONNS exceeds maximum")
	}
	config.MaxConnIdleTime = 5 * time.Minute
	if os.Getenv("API_METRICS_LISTEN") != "" {
		config.ConnConfig.Tracer = &apiDatabaseTracer{}
	}
	return pgxpool.NewWithConfig(ctx, config)
}
