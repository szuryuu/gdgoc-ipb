package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"returjaga/internal/app/auth"
	"returjaga/internal/app/returns"
	"returjaga/internal/app/store"
)

const maxUploadBytes = 100 << 20

const demoUploadLimitMessage = "Batas unggah hari ini sudah tercapai. Coba kasus contoh di toko ini, atau kembali besok."

// createTestCase is intentionally demo-only. It validates the browser upload, registers the return
// with the signed marketplace mock, then obtains the case through the normal casesync read path.
func (s *server) createTestCase(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	if !s.DemoMode || !sess.Shop.Demo || s.ReturnsFor == nil {
		writeError(w, http.StatusNotFound, "not_found", "Alamat tidak dikenal.", false)
		return
	}
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	allowed, err := store.TryClaimDemoUpload(r.Context(), s.Pool, sess.Shop.ID, now, s.DemoUploadDailyCap)
	if err != nil {
		s.serverError(w, "hitung batas unggah demo", err)
		return
	}
	if !allowed {
		writeError(w, http.StatusTooManyRequests, "demo_upload_limit", demoUploadLimitMessage, false)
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
	buyer, err := readUpload(r, "buyer_video", "buyer", true)
	if err != nil {
		writeUploadError(w, err)
		return
	}
	input := returns.DemoReturn{ItemName: item, OrderSN: order, Reason: reason, Complaint: complaint, Price: price, BuyerVideo: buyer}
	if opened, header, err := r.FormFile("packing_video"); err == nil {
		_ = opened.Close()
		packing, err := readFile(header, "packing", true)
		if err != nil {
			writeUploadError(w, err)
			return
		}
		input.PackingVideo = &packing
	}
	if len(r.MultipartForm.File["buyer_photos"]) > 3 {
		writeInvalid(w, "buyer_photos", "Foto maksimal tiga.")
		return
	}
	for i, header := range r.MultipartForm.File["buyer_photos"] {
		photo, err := readFile(header, fmt.Sprintf("photo-%d", i+1), false)
		if err != nil {
			writeUploadError(w, err)
			return
		}
		input.BuyerPhotos = append(input.BuyerPhotos, photo)
	}

	shop, err := store.New(s.Pool).GetShop(r.Context(), sess.Shop.ID)
	if err != nil {
		s.serverError(w, "baca toko", err)
		return
	}
	creator, ok := s.ReturnsFor(shop.MarketplaceShopID.String).(returns.DemoCreator)
	if !ok {
		writeError(w, http.StatusNotImplemented, "not_implemented", "Fitur ini belum tersedia.", false)
		return
	}
	returnSN, err := creator.CreateDemoReturn(r.Context(), input)
	if err != nil {
		writeError(w, http.StatusBadGateway, "marketplace_error", "Marketplace tidak bisa membuat kasus uji. Coba lagi sebentar lagi.", true)
		return
	}
	if err := s.syncer.Sync(r.Context(), sess.Shop.ID); err != nil {
		writeError(w, http.StatusBadGateway, "marketplace_error", "Kasus uji belum bisa diambil dari marketplace. Coba lagi sebentar lagi.", true)
		return
	}
	rows, err := store.New(s.Pool).ListCases(r.Context(), sess.Shop.ID)
	if err != nil {
		s.serverError(w, "cari kasus uji", err)
		return
	}
	caseID := ""
	for _, c := range rows {
		if c.ReturnSn == returnSN {
			caseID = c.ID
			break
		}
	}
	if caseID == "" {
		s.serverError(w, "cari kasus uji", fmt.Errorf("retur %s tidak muncul setelah sinkron", returnSN))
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

type uploadProblem string

func (e uploadProblem) Error() string { return string(e) }

func writeUploadError(w http.ResponseWriter, err error) {
	if err == uploadProblem("large") {
		writeError(w, http.StatusRequestEntityTooLarge, "file_too_large", "Ukuran video maksimal 100 MB.", false)
		return
	}
	writeError(w, http.StatusUnsupportedMediaType, "unsupported_media", "Jenis berkas tidak didukung.", false)
}

func readUpload(r *http.Request, field, base string, video bool) (returns.DemoFile, error) {
	file, header, err := r.FormFile(field)
	if err != nil {
		return returns.DemoFile{}, uploadProblem("media")
	}
	defer file.Close()
	return readPart(file, header, base, video)
}

func readFile(header *multipart.FileHeader, base string, video bool) (returns.DemoFile, error) {
	file, err := header.Open()
	if err != nil {
		return returns.DemoFile{}, uploadProblem("media")
	}
	defer file.Close()
	return readPart(file, header, base, video)
}

func readPart(file io.Reader, header *multipart.FileHeader, base string, video bool) (returns.DemoFile, error) {
	if header.Size > maxUploadBytes {
		return returns.DemoFile{}, uploadProblem("large")
	}
	data, err := io.ReadAll(io.LimitReader(file, maxUploadBytes+1))
	if err != nil || len(data) > maxUploadBytes {
		return returns.DemoFile{}, uploadProblem("large")
	}
	if video {
		if len(data) < 12 || !bytes.Equal(data[4:8], []byte("ftyp")) {
			return returns.DemoFile{}, uploadProblem("media")
		}
		ext := ".mp4"
		if bytes.Equal(data[8:12], []byte("qt  ")) {
			ext = ".mov"
		}
		return returns.DemoFile{Name: base + ext, Data: data}, nil
	}
	switch http.DetectContentType(data) {
	case "image/jpeg":
		return returns.DemoFile{Name: base + ".jpg", Data: data}, nil
	case "image/png":
		return returns.DemoFile{Name: base + ".png", Data: data}, nil
	case "image/webp":
		return returns.DemoFile{Name: base + ".webp", Data: data}, nil
	default:
		return returns.DemoFile{}, uploadProblem("media")
	}
}
