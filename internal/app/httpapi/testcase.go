package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"saksiretur/internal/app/auth"
	"saksiretur/internal/app/returns"
	"saksiretur/internal/app/store"
)

const maxUploadBytes = 100 << 20

const (
	maxTestCasePrice   = 999_999_999
	maxOtherReasonRune = 40
)

// writeDemoUploadLimit menolak unggahan demo yang melewati batas harian dan menyebut kapan dibuka lagi.
func (s *server) writeDemoUploadLimit(w http.ResponseWriter, denied store.DemoUploadDenied) {
	now := s.nowUTC()
	untilReset := store.DemoUploadResetAt(now).Sub(now)
	var msg string
	switch {
	case s.DemoUploadDailyCap < 1 || s.DemoUploadSessionDailyCap < 1:
		writeLimit(w, "demo_upload_limit", "Unggahan kasus uji sedang ditutup.", 0)
		return
	case denied == store.DemoUploadGlobalFull:
		msg = fmt.Sprintf("Batas unggah harian untuk semua toko sudah tercapai (%d per hari).", s.DemoUploadDailyCap)
	default:
		msg = fmt.Sprintf("Tokomu sudah memakai %d dari %d unggahan hari ini.", s.DemoUploadSessionDailyCap, s.DemoUploadSessionDailyCap)
	}
	writeLimit(w, "demo_upload_limit", fmt.Sprintf("%s Coba lagi %s. Kasus yang sudah ada di toko ini tetap bisa dibuka.", msg, retryIn(untilReset, now)), untilReset)
}

// createTestCase is intentionally demo-only. It validates the browser upload, registers the return
// with the signed marketplace mock, then obtains the case through the normal casesync read path.
func (s *server) createTestCase(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	if !s.DemoMode || !sess.Shop.Connected || s.ReturnsFor == nil {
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
	if reason == "OTHER" {
		other := strings.Join(strings.Fields(r.FormValue("reason_other")), " ")
		if other == "" || utf8.RuneCountInString(other) > maxOtherReasonRune {
			writeInvalid(w, "reason_other", fmt.Sprintf("Tulis alasan retur, maksimal %d karakter.", maxOtherReasonRune))
			return
		}
		complaint = other + "\n" + complaint
	}
	var price int64
	if _, err := fmt.Sscan(r.FormValue("price"), &price); err != nil || price < 1 || price > maxTestCasePrice {
		writeInvalid(w, "price", "Nilai pesanan harus antara Rp1 dan Rp999.999.999.")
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
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	reservedDay, denied, err := store.TryClaimDemoUpload(r.Context(), s.Pool, sess.Shop.ID, now, s.DemoUploadDailyCap, s.DemoUploadSessionDailyCap)
	if err != nil {
		s.serverError(w, "hitung batas unggah demo", err)
		return
	}
	if denied != store.DemoUploadOK {
		s.writeDemoUploadLimit(w, denied)
		return
	}
	releaseReservation := func() {
		if reservedDay == "" {
			return
		}
		refundCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, releaseErr := store.ReleaseDemoUpload(refundCtx, s.Pool, sess.Shop.ID, reservedDay); releaseErr != nil {
			s.Log.Warn("kembalikan slot unggah demo", "err", releaseErr)
		}
		reservedDay = ""
	}
	returnSN, err := creator.CreateDemoReturn(r.Context(), input)
	if err != nil {
		releaseReservation()
		writeError(w, http.StatusBadGateway, "marketplace_error", "Marketplace tidak bisa membuat kasus uji. Coba lagi sebentar lagi.", true)
		return
	}
	if err := s.syncer.SyncReturn(r.Context(), sess.Shop.ID, returnSN); err != nil {
		releaseReservation()
		writeError(w, http.StatusBadGateway, "marketplace_error", "Kasus uji belum bisa diambil dari marketplace. Coba lagi sebentar lagi.", true)
		return
	}
	rows, err := store.New(s.Pool).ListCases(r.Context(), sess.Shop.ID)
	if err != nil {
		releaseReservation()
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
		releaseReservation()
		s.serverError(w, "cari kasus uji", fmt.Errorf("retur %s tidak muncul setelah sinkron", returnSN))
		return
	}
	if err := store.AttachDemoUpload(r.Context(), s.Pool, sess.Shop.ID, caseID, reservedDay); err != nil {
		releaseReservation()
		s.serverError(w, "simpan reservasi unggah demo", err)
		return
	}
	reservedDay = ""
	if s.Analyzer != nil {
		if err := s.Analyzer.EnqueueCase(r.Context(), sess.Shop.ID, caseID); err != nil {
			s.serverError(w, "antrekan kasus uji", err)
			return
		}
	}
	writeJSON(w, http.StatusCreated, map[string]string{"case_id": caseID})
}

func writeInvalid(w http.ResponseWriter, field, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": apiError{Code: "invalid_input", Message: msg, Field: field}})
}

func validReason(r string) bool {
	for _, x := range []string{"ITEM_DAMAGED", "MISSING_ITEM", "NONRECEIPT", "DIFFERENT_COLOR", "WRONG_SIZE", "WRONG_ITEM", "OTHER"} {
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
	if video {
		ext := strings.ToLower(path.Ext(header.Filename))
		if ext != ".mp4" && ext != ".mov" {
			return returns.DemoFile{}, uploadProblem("media")
		}
	}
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
