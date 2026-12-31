package platform

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"

	_ "github.com/jackc/pgx/v5/stdlib" // mendaftarkan driver "pgx" untuk goose
	"github.com/pressly/goose/v3"

	"saksiretur/db"
)

// Migrate menjalankan migrasi yang tertanam di db/migrations sampai versi terbaru.
// shortcut: tanpa kunci antar-proses; aman untuk satu instance, tambahkan advisory lock bila app diskalakan.
func Migrate(ctx context.Context, databaseURL string) error {
	sub, err := fs.Sub(db.Migrations, "migrations")
	if err != nil {
		return err
	}
	conn, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return fmt.Errorf("buka koneksi migrasi: %w", err)
	}
	defer conn.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, conn, sub)
	if err != nil {
		return fmt.Errorf("goose: %w", err)
	}
	if _, err := p.Up(ctx); err != nil {
		return fmt.Errorf("migrasi: %w", err)
	}
	return nil
}
