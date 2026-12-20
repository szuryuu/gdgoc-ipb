package httpapi

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"returjaga/internal/app/auth"
	"returjaga/internal/app/store"
)

const maxUploadBytes = 100 << 20

// createTestCase is intentionally demo-only: it writes evidence under MEDIA_DIR/uploads and
// inserts a normal checking case, so the queue/SSE/browser flow is identical after creation.
func (s *server) createTestCase(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	if !s.DemoMode || !sess.Shop.Demo {
		writeError(w, http.StatusNotFound, "not_found", "Alamat tidak dikenal.", false)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes*5)
	if err := r.ParseMultipartForm(maxUploadBytes * 5); err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "file_too_large", "Berkas terlalu besar.", false)
		return
	}
	item, order, reason, complaint := strings.TrimSpace(r.FormValue("item_name")), strings.TrimSpace(r.FormValue("order_sn")), strings.TrimSpace(r.FormValue("reason")), strings.TrimSpace(r.FormValue("complaint"))
	if item == "" || order == "" || complaint == "" || !validReason(reason) {
		writeInvalid(w, "form", "Lengkapi data kasus dengan alasan retur yang tersedia.")
		return
	}
	var price int64
	if _, err := fmt.Sscan(r.FormValue("price"), &price); err != nil || price < 1 {
		writeInvalid(w, "price", "Nilai pesanan harus lebih dari Rp0.")
		return
	}
	buyer, header, err := r.FormFile("buyer_video")
	if err != nil {
		writeInvalid(w, "buyer_video", "Video unboxing pembeli wajib diisi.")
		return
	}
	defer buyer.Close()
	q := store.New(s.Pool)
	seq, err := q.NextCaseSeq(r.Context(), sess.Shop.ID)
	if err != nil {
		s.serverError(w, "buat nomor kasus", err)
		return
	}
	caseID := fmt.Sprintf("R-%02d", seq)
	returnSN := "DEMO-" + randomHex(6)
	dir := filepath.Join(s.MediaDir, "uploads", caseID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		s.serverError(w, "siapkan unggahan", err)
		return
	}
	files := []evidenceFile{}
	if name, err := saveUpload(buyer, header, dir, "buyer"); err != nil {
		os.RemoveAll(dir)
		writeUploadError(w, err)
		return
	} else {
		files = append(files, evidenceFile{Name: name, Type: "video"})
	}
	if f, h, err := r.FormFile("packing_video"); err == nil {
		defer f.Close()
		name, err := saveUpload(f, h, dir, "packing")
		if err != nil {
			os.RemoveAll(dir)
			writeUploadError(w, err)
			return
		}
		files = append(files, evidenceFile{Name: name, Type: "video"})
	}
	for i, h := range r.MultipartForm.File["buyer_photos"] {
		f, err := h.Open()
		if err != nil {
			os.RemoveAll(dir)
			writeInvalid(w, "buyer_photos", "Foto tidak bisa dibaca.")
			return
		}
		name, serr := saveImage(f, h, dir, fmt.Sprintf("photo-%d", i+1))
		f.Close()
		if serr != nil {
			os.RemoveAll(dir)
			writeUploadError(w, serr)
			return
		}
		files = append(files, evidenceFile{Name: name, Type: "image"})
	}
	evidence, _ := json.Marshal(files)
	now := time.Now().UTC()
	deadline := now.Add(48 * time.Hour)
	if err := q.InsertCase(r.Context(), store.InsertCaseParams{ShopID: sess.Shop.ID, ID: caseID, Seq: seq, ReturnSn: returnSN, OrderSn: order, Title: "Pembeli bilang " + complaint, Reason: reasonLabel(reason), ReasonCode: reason, ItemName: item, ItemPrice: price, Status: "checking", MarketplaceStatus: "REQUESTED", DeadlineAt: &deadline, BuyerMasked: "u***i", History: json.RawMessage(`[]`), Evidence: evidence, CreatedAt: now, SyncedAt: now}); err != nil {
		os.RemoveAll(dir)
		s.serverError(w, "simpan kasus uji", err)
		return
	}
	if s.Analyzer != nil {
		s.Analyzer.Enqueue(r.Context(), sess.Shop.ID)
	}
	writeJSON(w, http.StatusCreated, map[string]string{"case_id": caseID})
}

func writeInvalid(w http.ResponseWriter, field, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": apiError{Code: "invalid_input", Message: msg, Field: field}})
}
func validReason(r string) bool {
	for _, x := range []string{"ITEM_DAMAGED", "MISSING_ITEM", "NONRECEIPT", "DIFFERENT_COLOR", "WRONG_SIZE"} {
		if r == x {
			return true
		}
	}
	return false
}
func reasonLabel(r string) string {
	return map[string]string{"ITEM_DAMAGED": "Barang rusak", "MISSING_ITEM": "Barang tidak lengkap", "NONRECEIPT": "Barang tidak diterima", "DIFFERENT_COLOR": "Warna tidak sesuai", "WRONG_SIZE": "Salah ukuran"}[r]
}
func randomHex(n int) string { b := make([]byte, n); _, _ = rand.Read(b); return hex.EncodeToString(b) }

type uploadProblem string

func (e uploadProblem) Error() string { return string(e) }
func writeUploadError(w http.ResponseWriter, err error) {
	if err == uploadProblem("large") {
		writeError(w, http.StatusRequestEntityTooLarge, "file_too_large", "Ukuran video maksimal 100 MB.", false)
	} else {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media", "Jenis berkas tidak didukung.", false)
	}
}
func saveUpload(f multipart.File, h *multipart.FileHeader, dir, base string) (string, error) {
	return savePart(f, h, dir, base, true)
}
func saveImage(f multipart.File, h *multipart.FileHeader, dir, base string) (string, error) {
	return savePart(f, h, dir, base, false)
}
func savePart(f multipart.File, h *multipart.FileHeader, dir, base string, video bool) (string, error) {
	if h.Size > maxUploadBytes {
		return "", uploadProblem("large")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxUploadBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxUploadBytes {
		return "", uploadProblem("large")
	}
	ext := ".jpg"
	ok := false
	if video {
		if len(data) >= 12 && bytes.Equal(data[4:8], []byte("ftyp")) {
			ext = ".mp4"
			if bytes.Equal(data[8:12], []byte("qt  ")) {
				ext = ".mov"
			}
			ok = true
		}
	} else {
		ct := http.DetectContentType(data)
		switch ct {
		case "image/jpeg":
			ext = ".jpg"
			ok = true
		case "image/png":
			ext = ".png"
			ok = true
		case "image/webp":
			ext = ".webp"
			ok = true
		}
	}
	if !ok {
		return "", uploadProblem("media")
	}
	name := base + ext
	if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
		return "", err
	}
	return name, nil
}
