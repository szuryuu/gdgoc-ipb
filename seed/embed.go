// Package seed menyimpan data awal demo: retur contoh untuk marketplace tiruan dan gambar pendampingnya.
package seed

import "embed"

// FS berisi cases.json dan media/*.svg.
//
//go:embed cases.json media
var FS embed.FS
