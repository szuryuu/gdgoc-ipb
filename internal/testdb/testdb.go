// Package testdb menyiapkan database Postgres sementara (dimigrasi penuh) untuk tes.
// Memakai TEST_DATABASE_URL, atau DATABASE_URL bila kosong. Tanpa keduanya tes dilewati,
// kecuali REQUIRE_DB diisi (make test mengisinya): tes DB tidak boleh lolos diam-diam.
package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"saksiretur/internal/platform"
)

func New(t testing.TB) *pgxpool.Pool {
	t.Helper()
	unavailable := func(format string, args ...any) {
		t.Helper()
		if os.Getenv("REQUIRE_DB") != "" {
			t.Fatalf("REQUIRE_DB diisi tetapi database tidak tersedia: "+format, args...)
		}
		t.Skipf("tes DB dilewati: "+format, args...)
	}

	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		base = os.Getenv("DATABASE_URL")
	}
	if base == "" {
		unavailable("TEST_DATABASE_URL/DATABASE_URL kosong")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	admin, err := pgxpool.New(ctx, base)
	if err == nil {
		err = admin.Ping(ctx)
	}
	if err != nil {
		unavailable("tidak bisa terhubung: %v", err)
	}

	b := make([]byte, 6)
	_, _ = rand.Read(b)
	name := "saksiretur_test_" + hex.EncodeToString(b)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		admin.Close()
		t.Fatalf("buat database uji: %v", err)
	}
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name

	t.Cleanup(func() {
		c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, _ = admin.Exec(c, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
		admin.Close()
	})

	if err := platform.Migrate(ctx, u.String()); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close) // dijalankan sebelum DROP (cleanup berjalan terbalik)
	return pool
}
