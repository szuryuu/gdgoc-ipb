// Package db menyimpan migrasi SQL (goose) yang ikut tertanam di binary supaya aplikasi bisa memigrasi dirinya sendiri.
package db

import "embed"

// Migrations berisi migrations/*.sql.
//
//go:embed migrations/*.sql
var Migrations embed.FS
