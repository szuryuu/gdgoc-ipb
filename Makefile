# Variabel dari .env (bila ada) tersedia untuk semua target.
-include .env
export

.PHONY: env dev down build test test-web lint tokens secrets sqlc migrate seed reset-demo demo-reset demo-warm gemini-usage facts

env: ## buat .env dengan rahasia lokal acak (tidak menimpa)
	./scripts/init-env.sh

dev: env ## jalankan app, mock, dan postgres lewat docker compose
	docker compose up --build

down:
	docker compose down

build:
	mkdir -p bin
	go build -o bin/ ./cmd/app ./cmd/mock

# Tes DB wajib jalan di sini (REQUIRE_DB): tanpa Postgres, tes gagal, bukan dilewati diam-diam.
test: env
	docker compose up -d --wait postgres
	REQUIRE_DB=1 go test ./...

test-web: ## uji logika linimasa Proses dan bahasa seller (tanpa server)
	node --test web/test

lint:
	go vet ./...
	python3 design/tools/tokens_to_css.py --check
	@test -z "$$(gofmt -l .)" || { echo "belum gofmt:"; gofmt -l .; exit 1; }

tokens: ## hasilkan web/css/tokens.css dari design/tokens.json
	python3 design/tools/tokens_to_css.py

secrets: ## pindai rahasia di isi index git; jalankan setelah git add, sebelum commit
	./scripts/secret-scan.sh

gemini-usage: env ## panggilan dan token model hari ini, plus perkiraan biaya
	./scripts/gemini-usage.sh

facts: ## hasilkan docs/FACTS.md untuk proposal lomba
	python3 scripts/generate-facts.py

sqlc:
	go tool sqlc generate

# App memigrasi dirinya sendiri saat start; target ini untuk menjalankan migrasi tanpa app.
migrate: env
	docker compose up -d --wait postgres
	@GOOSE_DRIVER=postgres GOOSE_DBSTRING="$$DATABASE_URL" go tool goose -dir db/migrations up

# Mock memuat seed/cases.json saat start dan menghitung semua waktu dari sekarang, jadi seed ulang = mulai ulang mock.
seed:
	docker compose restart mock

# Menghapus semua data lokal (volume database, var/, dan state mock), lalu menyiapkan ulang dari awal.
reset-demo: env
	docker compose down -v
	docker compose up -d --build --wait

# demo-warm: buat satu toko demo dan isi cache analisis (jalankan sebelum demo juri).
# Membutuhkan app + mock + postgres sudah berjalan (docker compose up).
demo-warm: env ## isi cache analisis lewat satu toko demo (jalankan sebelum demo juri)
	ANALYZE_ONLY= docker compose up -d --wait
	./scripts/demo-warm.sh

# demo-reset: hapus semua toko demo, bersihkan mock, lalu isi cache analisis.
# analysis_cache TIDAK dihapus; Gemini hanya dipanggil bila cache belum hangat.
demo-reset: env ## hapus semua toko demo lalu panaskan cache
	docker compose restart mock
	docker compose exec -T postgres psql -U returjaga returjaga < scripts/demo-reset.sql
	$(MAKE) demo-warm
