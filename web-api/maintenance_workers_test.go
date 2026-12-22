package main

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestMaintenanceStatus(t *testing.T) {
	dsn := os.Getenv("AUTH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("test database not configured")
	}
	db, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	status, err := maintenanceStatus(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	queues := analysisMap(status["queues"])
	if len(queues) != 6 {
		t.Fatal(queues)
	}
	for name, raw := range queues {
		q := analysisMap(raw)
		if q["pending"] == nil || q["retrying"] == nil || q["oldestDueSeconds"] == nil {
			t.Fatal(name, q)
		}
	}
}
func TestNotificationWorkerRejectsInvalidLimits(t *testing.T) {
	if runNotificationWorker([]string{"--batch-size=0"}) == nil {
		t.Fatal("accepted invalid batch")
	}
}
