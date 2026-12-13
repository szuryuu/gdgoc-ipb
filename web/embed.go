// Package web menyimpan antarmuka (HTML/CSS/JS) yang disajikan cmd/app.
package web

import "embed"

// FS berisi isi web/ dengan index.html di akarnya. Berkas atau folder baru di web/ harus ditambah ke daftar ini.
//
//go:embed index.html icon.svg manifest.webmanifest sw.js css fonts js assets
var FS embed.FS
