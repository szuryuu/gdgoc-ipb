// Package marketplace berisi klien HTTP bertanda tangan HMAC-SHA256 gaya Shopee Open Platform v2,
// dipakai bersama oleh adapter returns dan orders (mock maupun marketplace asli).
//
// Sengaja tidak memakai internal/mock/sign: mock berperan sebagai pihak luar, jadi kecocokan keduanya adalah ujinya.
package marketplace

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Credentials: AccessToken boleh kosong (mock).
type Credentials struct {
	PartnerID, PartnerKey, ShopID, AccessToken string
}

// Sign: HMAC-SHA256(key, partner_id+api_path+timestamp+access_token+shop_id), hex.
func Sign(key, partnerID, path, timestamp, accessToken, shopID string) string {
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte(partnerID + path + timestamp + accessToken + shopID))
	return hex.EncodeToString(m.Sum(nil))
}

// SignedURL menyusun URL lengkap dengan partner_id, timestamp, sign, dan (bila ada) shop_id/access_token.
func SignedURL(base, path string, cr Credentials, now time.Time, q url.Values) string {
	if q == nil {
		q = url.Values{}
	}
	ts := strconv.FormatInt(now.Unix(), 10)
	q.Set("partner_id", cr.PartnerID)
	q.Set("timestamp", ts)
	if cr.ShopID != "" {
		q.Set("shop_id", cr.ShopID)
	}
	if cr.AccessToken != "" {
		q.Set("access_token", cr.AccessToken)
	}
	q.Set("sign", Sign(cr.PartnerKey, cr.PartnerID, path, ts, cr.AccessToken, cr.ShopID))
	return strings.TrimRight(base, "/") + path + "?" + q.Encode()
}

// Error adalah kegagalan dari marketplace: HTTP bukan 200, atau field error pada pembungkus terisi.
// Status 0 berarti tidak ada jawaban (jaringan putus, timeout).
type Error struct {
	Path    string
	Status  int
	Code    string
	Message string
	Header  http.Header
	Err     error
}

func (e *Error) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Path, e.Err)
	}
	return fmt.Sprintf("%s: status %d %s %s", e.Path, e.Status, e.Code, e.Message)
}

func (e *Error) Unwrap() error { return e.Err }

type Client struct {
	BaseURL string
	Creds   Credentials
	HTTP    *http.Client
	Now     func() time.Time // default time.Now
}

func NewClient(baseURL string, cr Credentials) *Client {
	return &Client{BaseURL: baseURL, Creds: cr, HTTP: &http.Client{Timeout: 10 * time.Second}}
}

type envelope struct {
	Error    string          `json:"error"`
	Message  string          `json:"message"`
	Response json.RawMessage `json:"response"`
}

// File adalah isi respons media dari GetFile/GetFileRange. Size -1 bila marketplace tidak memberi
// Content-Length; pemanggil wajib menutup Body.
type File struct {
	Body       io.ReadCloser
	Size       int64
	StatusCode int
	Header     http.Header
}

// MultipartFile is a bounded, caller-validated upload sent to a marketplace endpoint.
type MultipartFile struct {
	Field, Name string
	Data        []byte
}

func contentLength(resp *http.Response) int64 {
	if v := resp.Header.Get("Content-Length"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 {
			return n
		}
	}
	return -1
}

// GetFile memanggil path dengan tanda tangan dan mengembalikan isi respons 200 sebagai berkas (bukan JSON).
// Pemanggil wajib menutup Body; kegagalan dijadikan *Error seperti Get.
func (c *Client) GetFile(ctx context.Context, path string, q url.Values) (*File, error) {
	return c.getFile(ctx, path, q, "", false)
}

// GetFileRange meneruskan header Range ke marketplace dan menerima respons 200 atau 206.
func (c *Client) GetFileRange(ctx context.Context, path string, q url.Values, rangeHeader string) (*File, error) {
	return c.getFile(ctx, path, q, rangeHeader, true)
}

func (c *Client) getFile(ctx context.Context, path string, q url.Values, rangeHeader string, allowPartial bool) (*File, error) {
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, SignedURL(c.BaseURL, path, c.Creds, now(), q), nil)
	if err != nil {
		return nil, &Error{Path: path, Err: err}
	}
	if rangeHeader != "" {
		req.Header.Set("Range", rangeHeader)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, &Error{Path: path, Err: err}
	}
	if resp.StatusCode != http.StatusOK && !(allowPartial && resp.StatusCode == http.StatusPartialContent) {
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		var env envelope
		_ = json.Unmarshal(body, &env)
		return nil, &Error{Path: path, Status: resp.StatusCode, Code: env.Error, Message: env.Message, Header: resp.Header.Clone()}
	}
	header := resp.Header.Clone()
	size := contentLength(resp)
	if resp.ContentLength >= 0 {
		if header.Get("Content-Length") == "" {
			header.Set("Content-Length", strconv.FormatInt(resp.ContentLength, 10))
		}
		if size < 0 {
			size = resp.ContentLength
		}
	}
	return &File{Body: resp.Body, Size: size, StatusCode: resp.StatusCode, Header: header}, nil
}

// Post memanggil path dengan tanda tangan, mengirim body sebagai JSON, dan mengisi out dari field "response".
// Kalau out nil, respons tidak di-decode (mis. untuk panggilan tanpa payload balik).
func (c *Client) Post(ctx context.Context, path string, q url.Values, body, out any) error {
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	buf := &strings.Builder{}
	if err := json.NewEncoder(buf).Encode(body); err != nil {
		return &Error{Path: path, Err: err}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, SignedURL(c.BaseURL, path, c.Creds, now(), q), strings.NewReader(buf.String()))
	if err != nil {
		return &Error{Path: path, Err: err}
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return &Error{Path: path, Err: err}
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return &Error{Path: path, Err: err}
	}
	var env envelope
	if jerr := json.Unmarshal(respBody, &env); jerr != nil && resp.StatusCode == http.StatusOK {
		return &Error{Path: path, Status: resp.StatusCode, Err: fmt.Errorf("respons bukan JSON: %w", jerr)}
	}
	if resp.StatusCode != http.StatusOK || env.Error != "" {
		return &Error{Path: path, Status: resp.StatusCode, Code: env.Error, Message: env.Message}
	}
	if out != nil && len(env.Response) > 0 {
		if err := json.Unmarshal(env.Response, out); err != nil {
			return &Error{Path: path, Status: resp.StatusCode, Err: fmt.Errorf("field response tidak sesuai: %w", err)}
		}
	}
	return nil
}

// PostMultipart memanggil endpoint bertanda tangan dengan multipart/form-data. Validasi ukuran dan
// jenis berkas tetap tanggung jawab pemanggil, karena marketplace tidak mengenal batas aplikasi.
func (c *Client) PostMultipart(ctx context.Context, path string, q url.Values, fields map[string]string, files []MultipartFile, out any) error {
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for key, value := range fields {
		if err := w.WriteField(key, value); err != nil {
			return &Error{Path: path, Err: err}
		}
	}
	for _, file := range files {
		part, err := w.CreateFormFile(file.Field, file.Name)
		if err != nil {
			return &Error{Path: path, Err: err}
		}
		if _, err := part.Write(file.Data); err != nil {
			return &Error{Path: path, Err: err}
		}
	}
	if err := w.Close(); err != nil {
		return &Error{Path: path, Err: err}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, SignedURL(c.BaseURL, path, c.Creds, now(), q), &body)
	if err != nil {
		return &Error{Path: path, Err: err}
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return &Error{Path: path, Err: err}
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return &Error{Path: path, Err: err}
	}
	var env envelope
	if jerr := json.Unmarshal(respBody, &env); jerr != nil && resp.StatusCode == http.StatusOK {
		return &Error{Path: path, Status: resp.StatusCode, Err: fmt.Errorf("respons bukan JSON: %w", jerr)}
	}
	if resp.StatusCode != http.StatusOK || env.Error != "" {
		return &Error{Path: path, Status: resp.StatusCode, Code: env.Error, Message: env.Message}
	}
	if out != nil && len(env.Response) > 0 {
		if err := json.Unmarshal(env.Response, out); err != nil {
			return &Error{Path: path, Status: resp.StatusCode, Err: fmt.Errorf("field response tidak sesuai: %w", err)}
		}
	}
	return nil
}

// Get memanggil path dengan tanda tangan dan mengisi out dari field "response".
func (c *Client) Get(ctx context.Context, path string, q url.Values, out any) error {
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, SignedURL(c.BaseURL, path, c.Creds, now(), q), nil)
	if err != nil {
		return &Error{Path: path, Err: err}
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return &Error{Path: path, Err: err}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return &Error{Path: path, Err: err}
	}
	var env envelope
	if jerr := json.Unmarshal(body, &env); jerr != nil && resp.StatusCode == http.StatusOK {
		return &Error{Path: path, Status: resp.StatusCode, Err: fmt.Errorf("respons bukan JSON: %w", jerr)}
	}
	if resp.StatusCode != http.StatusOK || env.Error != "" {
		return &Error{Path: path, Status: resp.StatusCode, Code: env.Error, Message: env.Message}
	}
	if err := json.Unmarshal(env.Response, out); err != nil {
		return &Error{Path: path, Status: resp.StatusCode, Err: fmt.Errorf("field response tidak sesuai: %w", err)}
	}
	return nil
}
