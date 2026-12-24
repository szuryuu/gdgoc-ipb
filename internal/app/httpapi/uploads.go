package httpapi

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"returjaga/internal/app/auth"
	"returjaga/internal/app/marketplace"
	"returjaga/internal/app/orders"
	"returjaga/internal/app/store"
)

var uploadOrderSN = regexp.MustCompile(`^[0-9A-Z]{10,20}$`)

const (
	packingFilename = "packing.mp4"
	maxUploadBody   = maxUploadBytes + 2<<20
)

func (s *server) uploadPacking(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBody)
	if err := r.ParseMultipartForm(maxUploadBody); err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "file_too_large", "Ukuran video maksimal 100 MB.", false)
		return
	}
	orderSN := strings.TrimSpace(r.FormValue("order_sn"))
	if !uploadOrderSN.MatchString(orderSN) {
		writeInvalid(w, "order_sn", "Nomor pesanan berisi 10–20 huruf besar dan angka, tanpa spasi.")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media", "Jenis berkas tidak didukung.", false)
		return
	}
	data, ext, duration, err := readPackingVideo(file, header)
	_ = file.Close()
	if err != nil {
		writeUploadError(w, err)
		return
	}

	q := store.New(s.Pool)
	shop, err := q.GetShop(r.Context(), sess.Shop.ID)
	if err != nil {
		s.serverError(w, "baca toko untuk unggah packing", err)
		return
	}
	if !shop.Connected || !shop.MarketplaceShopID.Valid || s.OrdersFor == nil {
		writeError(w, http.StatusForbidden, "shop_not_connected", "Tokomu belum terhubung.", false)
		return
	}
	orderClient := s.OrdersFor(shop.MarketplaceShopID.String)
	if orderClient == nil {
		s.serverError(w, "siapkan klien pesanan", errors.New("klien pesanan kosong"))
		return
	}
	if _, err := orderClient.GetOrderDetail(r.Context(), orderSN); err != nil {
		if errors.Is(err, orders.ErrNotFound) {
			writeError(w, http.StatusNotFound, "order_not_found", "Nomor pesanan tidak ditemukan di tokomu.", false)
			return
		}
		var marketplaceErr *marketplace.Error
		if errors.As(err, &marketplaceErr) {
			writeError(w, http.StatusBadGateway, "marketplace_error", "Nomor pesanan belum bisa diperiksa. Coba lagi sebentar lagi.", true)
			return
		}
		s.serverError(w, "validasi nomor pesanan", err)
		return
	}

	reservedDay, err := s.claimDemoPackingUpload(r.Context(), sess)
	if err != nil {
		if errors.Is(err, errDemoUploadLimit) {
			writeError(w, http.StatusTooManyRequests, "demo_upload_limit", demoUploadLimitMessage, false)
			return
		}
		s.serverError(w, "hitung batas unggah demo", err)
		return
	}
	releaseReservation := func() {
		if reservedDay == "" {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, releaseErr := store.ReleaseDemoUpload(ctx, s.Pool, sess.Shop.ID, reservedDay); releaseErr != nil {
			s.Log.Warn("kembalikan slot unggah packing demo", "err", releaseErr)
		}
		reservedDay = ""
	}

	if !safePackingSegment(shop.ID) {
		releaseReservation()
		s.serverError(w, "siapkan jalur video packing", errors.New("id toko tidak aman"))
		return
	}
	storagePath := path.Join("packing", shop.ID, orderSN, "packing"+ext)
	finalPath := filepath.Join(s.MediaDir, filepath.FromSlash(storagePath))
	if err := os.MkdirAll(filepath.Dir(finalPath), 0700); err != nil {
		releaseReservation()
		s.serverError(w, "siapkan folder video packing", err)
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(finalPath), ".packing-*")
	if err != nil {
		releaseReservation()
		s.serverError(w, "simpan video packing", err)
		return
	}
	tmpName := tmp.Name()
	cleanupTemp := func() {
		if tmpName != "" {
			_ = os.Remove(tmpName)
		}
	}
	if chmodErr := tmp.Chmod(0600); chmodErr != nil {
		err = chmodErr
	} else {
		_, err = tmp.Write(data)
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		cleanupTemp()
		releaseReservation()
		s.serverError(w, "simpan video packing", err)
		return
	}

	ctx := r.Context()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		cleanupTemp()
		releaseReservation()
		s.serverError(w, "simpan metadata video packing", err)
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()
	txq := store.New(tx)
	if err := txq.LockPackingVideo(ctx, shop.ID, orderSN); err != nil {
		cleanupTemp()
		releaseReservation()
		s.serverError(w, "kunci video packing", err)
		return
	}
	old, oldErr := txq.GetPackingVideo(ctx, shop.ID, orderSN)
	if oldErr != nil && !errors.Is(oldErr, pgx.ErrNoRows) {
		cleanupTemp()
		releaseReservation()
		s.serverError(w, "baca video packing lama", oldErr)
		return
	}
	locked, err := txq.HasSentDecisionForOrder(ctx, shop.ID, orderSN)
	if err != nil {
		cleanupTemp()
		releaseReservation()
		s.serverError(w, "periksa keputusan kasus", err)
		return
	}
	if locked {
		cleanupTemp()
		releaseReservation()
		writeError(w, http.StatusConflict, "packing_locked", "Video packing tidak bisa diganti karena keputusan kasus ini sudah dikirim ke marketplace.", false)
		return
	}
	if err := os.Rename(tmpName, finalPath); err != nil {
		cleanupTemp()
		releaseReservation()
		s.serverError(w, "pasang video packing", err)
		return
	}
	tmpName = ""
	createdAt := time.Now()
	if s.Now != nil {
		createdAt = s.Now()
	}
	if err := txq.UpsertPackingVideo(ctx, store.PackingVideo{
		ShopID: shop.ID, OrderSn: orderSN, Filename: packingFilename,
		SizeBytes: int64(len(data)), DurationS: duration, StoragePath: storagePath, CreatedAt: createdAt,
	}); err != nil {
		_ = os.Remove(finalPath)
		releaseReservation()
		s.serverError(w, "simpan metadata video packing", err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		_ = os.Remove(finalPath)
		releaseReservation()
		s.serverError(w, "simpan video packing", err)
		return
	}
	if oldErr == nil && old.StoragePath != storagePath {
		_ = os.Remove(filepath.Join(s.MediaDir, filepath.FromSlash(old.StoragePath)))
	}

	caseID, caseErr := q.FindCaseByOrderSN(ctx, shop.ID, orderSN)
	if errors.Is(caseErr, pgx.ErrNoRows) {
		caseID = ""
	} else if caseErr != nil {
		s.Log.Warn("cari kasus setelah unggah packing", "order_sn", orderSN, "err", caseErr)
		caseID = ""
	}
	if caseID != "" && s.Analyzer != nil {
		if err := s.Analyzer.RequeueCase(ctx, shop.ID, caseID); err != nil {
			s.Log.Warn("antrekan ulang kasus setelah unggah packing", "case", caseID, "err", err)
		}
	}
	var caseIDOut *string
	if caseID != "" {
		caseIDOut = &caseID
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"order_sn": orderSN, "matched": true, "case_id": caseIDOut, "duration_s": duration,
	})
}

var errDemoUploadLimit = errors.New("batas unggah demo tercapai")

func (s *server) claimDemoPackingUpload(ctx context.Context, sess auth.Session) (string, error) {
	if !s.DemoMode || !sess.Shop.Demo {
		return "", nil
	}
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	day, allowed, err := store.TryClaimDemoUpload(ctx, s.Pool, sess.Shop.ID, now, s.DemoUploadDailyCap)
	if err != nil {
		return "", err
	}
	if !allowed {
		return "", errDemoUploadLimit
	}
	return day, nil
}

func readPackingVideo(file io.Reader, header *multipart.FileHeader) ([]byte, string, int32, error) {
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if ext != ".mp4" && ext != ".mov" {
		return nil, "", 0, uploadProblem("media")
	}
	data, err := io.ReadAll(io.LimitReader(file, maxUploadBytes+1))
	if err != nil || len(data) > maxUploadBytes {
		return nil, "", 0, uploadProblem("large")
	}
	duration, err := probePackingDuration(data)
	if err != nil {
		return nil, "", 0, uploadProblem("media")
	}
	seconds := int32(math.Round(duration))
	if seconds < 1 {
		seconds = 1
	}
	return data, ext, seconds, nil
}

func probePackingDuration(data []byte) (float64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "default=noprint_wrappers=1:nokey=1", "-i", "pipe:0")
	cmd.Stdin = bytes.NewReader(data)
	out, err := cmd.Output()
	if err != nil {
		return 0, err
	}
	duration, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil || duration <= 0 || math.IsNaN(duration) || math.IsInf(duration, 0) {
		return 0, errors.New("durasi video tidak valid")
	}
	return duration, nil
}

func safePackingSegment(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			continue
		}
		return false
	}
	return true
}
