#!/usr/bin/env bash
# Memindai isi INDEX git (yang di-stage dan yang sudah ter-track), bukan working tree.
# Jalankan setelah `git add` dan sebelum `git commit`: make secrets
#
# Exit 1 bila pemeriksaan 1-4 menemukan sesuatu. Pemeriksaan 5 hanya daftar untuk ditinjau manusia.
# Berkas biner (gambar, font, .figcraft) tidak dipindai.
set -u
cd "$(git rev-parse --show-toplevel)" || exit 2
mkdir -p var
tmp=$(mktemp -d var/.secret-scan.XXXXXX)
trap 'rm -rf "$tmp"' EXIT
found=0
excl=(':!var' ':!design/assets' ':!design/references')

echo "berkas di-stage: $(git diff --cached --name-only | wc -l); berkas di index: $(git ls-files | wc -l)"

# 1) pola kredensial yang dikenal
PAT='AIza[0-9A-Za-z_-]{35}|gh[pousr]_[A-Za-z0-9]{36,}|github_pat_[A-Za-z0-9_]{22,}|-----BEGIN [A-Z ]*PRIVATE KEY-----|[0-9]{8,10}:[A-Za-z0-9_-]{35}|AKIA[0-9A-Z]{16}|xox[baprs]-[A-Za-z0-9-]{10,}'
if git grep --cached -I -n -E "$PAT" -- . ':!var' >"$tmp/1" 2>/dev/null; then
  echo "[1] POLA KREDENSIAL: TEMUAN (isi baris tidak dicetak)"; cut -d: -f1,2 "$tmp/1"; found=1
else
  echo "[1] pola kredensial (AIza, ghp_/github_pat_, PRIVATE KEY, token Telegram, AKIA, xox*): 0 temuan"
fi

# 2) nama berkas berbahaya
if git ls-files | grep -E '(^|/)\.env$|(^|/)\.env\.[^e]|\.(pem|p12|pfx|key)$|id_(rsa|ed25519)|credentials\.json|service-account.*\.json'; then
  echo "[2] NAMA BERKAS BERBAHAYA: TEMUAN"; found=1
else
  echo "[2] nama berkas berbahaya (.env, *.pem, *.key, id_rsa, ...): 0 temuan"
fi

# 3) unggahan privat tidak boleh pernah masuk index (video/foto kasus uji).
if git ls-files 'var/uploads/**' 'var/uploads/*' | grep -q .; then
  echo "[3] UNGGAHAN PRIVAT TER-TRACK: TEMUAN"; found=1
else
  echo "[3] unggahan privat var/uploads: 0 temuan"
fi

# 4) nilai asli dari .env (hanya nama variabel yang dicetak, tidak pernah nilainya)
n=0; : >"$tmp/vals"
if [ -f .env ]; then
  while IFS='=' read -r k v; do
    case "$k" in ''|\#*) continue;; esac
    case "$k" in *SECRET*|*KEY*|*PASSWORD*|*TOKEN*|DATABASE_URL) ;; *) continue;; esac
    [ ${#v} -ge 8 ] || continue
    n=$((n+1)); printf '%s\n' "$v" >>"$tmp/vals"
    if [ "$k" = DATABASE_URL ]; then   # di URL, yang rahasia hanya password-nya
      pw=$(printf '%s' "$v" | sed -E 's#^[a-z]+://[^:]+:([^@]*)@.*#\1#')
      [ ${#pw} -ge 8 ] && printf '%s\n' "$pw" >>"$tmp/vals"
    fi
  done <.env
  if [ -s "$tmp/vals" ] && git grep --cached -I -n -F -f "$tmp/vals" -- . ':!var' >"$tmp/3" 2>/dev/null; then
    echo "[4] NILAI ASLI .env: TEMUAN di:"; cut -d: -f1,2 "$tmp/3" | sort -u; found=1
  else
    echo "[4] nilai asli dari .env ($n variabel rahasia diperiksa, nilai tidak dicetak): 0 temuan"
  fi
else
  echo "[3] .env tidak ada; dilewati"
fi

# 5) penugasan literal ke *_SECRET / *_KEY / PASSWORD / TOKEN: untuk ditinjau
A='(secret|_key|password|passwd|token)[A-Za-z_]*["'"'"']?[[:space:]]*[:=][[:space:]]*["'"'"']?[A-Za-z0-9+/_.-]{8,}|(key|secret|password|passwd|token)[A-Za-z_]*[[:space:]]*(:=|=|:)[[:space:]]*"[^"$]{4,}"'
if git grep --cached -I -n -i -E "$A" -- . "${excl[@]}" >"$tmp/4" 2>/dev/null; then
  if [ "$found" -ne 0 ]; then
    # sudah ada temuan: isi baris bisa memuat rahasia asli, jadi hanya lokasinya
    echo "[5] penugasan literal: $(wc -l <"$tmp/4") baris (isi tidak dicetak karena ada temuan di atas):"; cut -d: -f1,2 "$tmp/4"
  else
    echo "[5] penugasan literal (untuk ditinjau; $(wc -l <"$tmp/4") baris):"; cut -c1-170 "$tmp/4"
  fi
else
  echo "[5] penugasan literal ke *_SECRET/*_KEY/PASSWORD/TOKEN: 0 temuan"
fi

[ "$found" -eq 0 ] && echo "HASIL: bersih (pemeriksaan 1-3)" || echo "HASIL: ADA TEMUAN, jangan commit"
exit "$found"
