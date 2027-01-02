package api

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"saksiretur/internal/mock/state"
)

const maxDemoUpload = 100 << 20

// openEvidence reads seeded media or a demo upload. The handler has already checked the evidence
// name against the return, so no user-controlled path can select another file.
func (c Config) openEvidence(shopID, returnSN, name string) (fs.File, error) {
	if (shopID != "" && !safeEvidencePathPart(shopID)) || !safeEvidencePathPart(returnSN) || !safeEvidenceName(name) {
		return nil, os.ErrNotExist
	}
	if strings.HasPrefix(returnSN, "DEMO-MOCK-") {
		if c.MediaDir == "" {
			return nil, os.ErrNotExist
		}
		return os.Open(filepath.Join(c.MediaDir, "mock", shopID, returnSN, name))
	}
	if c.Media == nil {
		return nil, os.ErrNotExist
	}
	return c.Media.Open(name)
}

// createDemoReturn is a mock-only ingress for the browser test-case form. It is signed exactly
// like other mock APIs and disabled unless the mock itself received DEMO_MODE=true.
func (c Config) createDemoReturn(w http.ResponseWriter, r *http.Request) {
	if !c.DemoMode {
		fail(w, http.StatusNotFound, "error_not_found", "alamat tidak dikenal")
		return
	}
	shopID := r.URL.Query().Get("shop_id")
	if shopID == "" || strings.ContainsAny(shopID, `/\\`) || strings.Contains(shopID, "..") || c.MediaDir == "" {
		fail(w, http.StatusBadRequest, "error_param", "shop_id dan media demo wajib ada")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxDemoUpload*5)
	if err := r.ParseMultipartForm(maxDemoUpload * 5); err != nil {
		fail(w, http.StatusRequestEntityTooLarge, "error_param", "berkas terlalu besar")
		return
	}
	item, order, reason, complaint := strings.TrimSpace(r.FormValue("item_name")), strings.TrimSpace(r.FormValue("order_sn")), strings.TrimSpace(r.FormValue("reason")), strings.TrimSpace(r.FormValue("complaint"))
	price, err := strconv.ParseInt(r.FormValue("price"), 10, 64)
	if item == "" || order == "" || complaint == "" || price < 1 || !validDemoReason(reason) || err != nil {
		fail(w, http.StatusBadRequest, "error_param", "data retur demo tidak lengkap")
		return
	}
	buyer, err := readDemoFile(r, "buyer_video", "buyer", true)
	if err != nil {
		fail(w, http.StatusBadRequest, "error_param", err.Error())
		return
	}
	files := []demoFile{buyer}
	if opened, header, err := r.FormFile("packing_video"); err == nil {
		_ = opened.Close()
		f, err := readDemoOpenFile(header, "packing", true)
		if err != nil {
			fail(w, http.StatusBadRequest, "error_param", err.Error())
			return
		}
		files = append(files, f)
	}
	for i, header := range r.MultipartForm.File["buyer_photos"] {
		if i >= 3 {
			fail(w, http.StatusBadRequest, "error_param", "foto maksimal tiga")
			return
		}
		f, err := readDemoOpenFile(header, fmt.Sprintf("photo-%d", i+1), false)
		if err != nil {
			fail(w, http.StatusBadRequest, "error_param", err.Error())
			return
		}
		files = append(files, f)
	}

	returnSN := "DEMO-MOCK-" + strings.ToUpper(requestID())
	dir := filepath.Join(c.MediaDir, "mock", shopID, returnSN)
	if err := os.MkdirAll(dir, 0700); err != nil {
		fail(w, http.StatusInternalServerError, "error_internal", "media demo tidak bisa disiapkan")
		return
	}
	for _, file := range files {
		if err := os.WriteFile(filepath.Join(dir, file.name), file.data, 0600); err != nil {
			_ = os.RemoveAll(dir)
			fail(w, http.StatusInternalServerError, "error_internal", "media demo tidak bisa disimpan")
			return
		}
	}
	now := c.Now()
	evidence := make([]state.Evidence, 0, len(files))
	for _, file := range files {
		evidence = append(evidence, state.Evidence{Name: file.name, Type: file.kind})
	}
	ret := state.Return{
		ReturnSN: returnSN, OrderSN: order, Reason: reason, TextReason: complaint, RefundAmount: price,
		Currency: "IDR", CreateTime: now.Unix(), UpdateTime: now.Unix(), DueDate: now.Add(48 * time.Hour).Unix(),
		Status: "REQUESTED", User: state.User{Username: "uji"}, Item: []state.Item{{Name: item, ItemPrice: price, Amount: 1}},
	}
	ord := state.Order{OrderSN: order, OrderStatus: "COMPLETED", CreateTime: now.Add(-48 * time.Hour).Unix(), ShipTime: now.Add(-24 * time.Hour).Unix(), TotalAmount: price, ItemList: []state.OrderItem{{ItemName: item, ModelQuantityPurchased: 1, ModelOriginalPrice: price}}}
	if err := c.registerDemo(shopID, ret, ord, evidence); err != nil {
		_ = os.RemoveAll(dir)
		fail(w, http.StatusConflict, "error_param", err.Error())
		return
	}
	ok(w, map[string]string{"return_sn": returnSN})
}

type demoFile struct {
	name, kind string
	data       []byte
}

func readDemoFile(r *http.Request, field, base string, video bool) (demoFile, error) {
	f, header, err := r.FormFile(field)
	if err != nil {
		return demoFile{}, fmt.Errorf("%s wajib ada", field)
	}
	defer f.Close()
	return readDemoReader(f, header.Size, base, video)
}

func readDemoOpenFile(header *multipart.FileHeader, base string, video bool) (demoFile, error) {
	f, err := header.Open()
	if err != nil {
		return demoFile{}, fmt.Errorf("berkas tidak bisa dibaca")
	}
	defer f.Close()
	return readDemoReader(f, header.Size, base, video)
}

func readDemoReader(r io.Reader, size int64, base string, video bool) (demoFile, error) {
	if size > maxDemoUpload {
		return demoFile{}, fmt.Errorf("berkas terlalu besar")
	}
	data, err := io.ReadAll(io.LimitReader(r, maxDemoUpload+1))
	if err != nil || len(data) > maxDemoUpload {
		return demoFile{}, fmt.Errorf("berkas terlalu besar")
	}
	if video {
		if len(data) < 12 || !bytes.Equal(data[4:8], []byte("ftyp")) {
			return demoFile{}, fmt.Errorf("video harus MP4 atau MOV")
		}
		ext := ".mp4"
		if bytes.Equal(data[8:12], []byte("qt  ")) {
			ext = ".mov"
		}
		return demoFile{name: base + ext, kind: "video", data: data}, nil
	}
	switch http.DetectContentType(data) {
	case "image/jpeg":
		return demoFile{name: base + ".jpg", kind: "image", data: data}, nil
	case "image/png":
		return demoFile{name: base + ".png", kind: "image", data: data}, nil
	case "image/webp":
		return demoFile{name: base + ".webp", kind: "image", data: data}, nil
	default:
		return demoFile{}, fmt.Errorf("foto harus JPEG, PNG, atau WebP")
	}
}

func safeEvidencePathPart(value string) bool {
	return value != "" && !filepath.IsAbs(value) && filepath.Base(value) == value && !strings.HasPrefix(value, ".") && !strings.Contains(value, "..")
}

func safeEvidenceName(name string) bool {
	return safeEvidencePathPart(name)
}

func validDemoReason(reason string) bool {
	for _, valid := range []string{"ITEM_DAMAGED", "MISSING_ITEM", "NONRECEIPT", "DIFFERENT_COLOR", "WRONG_SIZE", "WRONG_ITEM", "OTHER"} {
		if reason == valid {
			return true
		}
	}
	return false
}
