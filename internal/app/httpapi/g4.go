package httpapi

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"saksiretur/internal/app/auth"
	"saksiretur/internal/app/marketplace"
	"saksiretur/internal/app/returns"
	"saksiretur/internal/app/store"
)

const maxBuyerQuestionChars = 500

type buyerThreadMessage struct {
	Direction string `json:"direction"`
	Body      string `json:"body"`
	At        string `json:"at"`
}

func (s *server) askBuyer(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	var body struct {
		Question string `json:"question"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Body tidak valid.", false)
		return
	}
	question := strings.TrimSpace(body.Question)
	if question == "" {
		writeInvalid(w, "question", "Pertanyaan wajib diisi.")
		return
	}
	if len([]rune(question)) > maxBuyerQuestionChars {
		writeInvalid(w, "question", "Pertanyaan maksimal 500 karakter.")
		return
	}

	ctx := r.Context()
	q := store.New(s.Pool)
	c, err := q.GetCase(ctx, store.GetCaseParams{ShopID: sess.Shop.ID, ID: r.PathValue("id")})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not_found", "Kasus tidak ditemukan.", false)
		return
	}
	if err != nil {
		s.serverError(w, "baca kasus", err)
		return
	}
	var analysis struct {
		Ask *struct {
			DraftQuestion string `json:"draft_question"`
		} `json:"ask"`
		ModelObservation struct {
			ClaimStatus       string `json:"claim_status"`
			MissingEvidence   string `json:"missing_evidence"`
			SuggestedQuestion string `json:"suggested_question"`
		} `json:"model_observation"`
	}
	if json.Unmarshal(c.Analysis, &analysis) != nil || analysis.Ask == nil || strings.TrimSpace(analysis.Ask.DraftQuestion) == "" ||
		analysis.ModelObservation.ClaimStatus != "unverifiable_from_video" || strings.TrimSpace(analysis.ModelObservation.MissingEvidence) == "" ||
		strings.TrimSpace(analysis.ModelObservation.SuggestedQuestion) == "" || c.Status != "needs_decision" ||
		c.BuyerReplyStatus != "none" || (len(c.BuyerThread) > 0 && string(c.BuyerThread) != "[]") {
		writeError(w, http.StatusConflict, "buyer_question_unavailable", "Pertanyaan pembeli tidak tersedia pada tahap ini.", false)
		return
	}
	shop, err := q.GetShop(ctx, sess.Shop.ID)
	if err != nil {
		s.serverError(w, "baca toko", err)
		return
	}
	if s.ReturnsFor == nil {
		writeError(w, http.StatusNotImplemented, "not_implemented", "Tanya pembeli belum tersedia.", false)
		return
	}
	questioner, ok := s.ReturnsFor(shop.MarketplaceShopID.String).(returns.BuyerQuestioner)
	if !ok {
		writeError(w, http.StatusNotImplemented, "not_implemented", "Tanya pembeli belum tersedia.", false)
		return
	}
	if err := questioner.AskBuyer(ctx, sess.Shop.ID, c.ReturnSn, question); err != nil {
		var marketplaceErr *marketplace.Error
		if errors.As(err, &marketplaceErr) {
			writeError(w, http.StatusBadGateway, "marketplace_error", "Pertanyaan belum terkirim. Coba lagi.", true)
			return
		}
		s.serverError(w, "kirim pertanyaan pembeli", err)
		return
	}

	at := s.nowUTC()
	message, _ := json.Marshal(buyerThreadMessage{Direction: "to_buyer", Body: question, At: at.Format(time.RFC3339)})
	updated, err := q.MarkBuyerQuestionSent(ctx, sess.Shop.ID, c.ID, message, question, at)
	if err != nil {
		s.serverError(w, "simpan pertanyaan pembeli", err)
		return
	}
	if !updated {
		writeError(w, http.StatusConflict, "buyer_question_unavailable", "Pertanyaan pembeli sudah dikirim atau tidak tersedia.", false)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "awaiting_buyer", "buyer_reply_status": "waiting"})
}

// receiveBuyerReply accepts only authenticated server-to-server marketplace callbacks.
func (s *server) cancelBuyerAsk(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	updated, err := store.New(s.Pool).CancelBuyerQuestion(r.Context(), sess.Shop.ID, r.PathValue("id"))
	if err != nil {
		s.serverError(w, "batalkan pertanyaan pembeli", err)
		return
	}
	if !updated {
		writeError(w, http.StatusConflict, "buyer_question_unavailable", "Kasus tidak sedang menunggu balasan pembeli.", false)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "needs_decision", "buyer_reply_status": "cancelled"})
}

func (s *server) receiveBuyerReply(w http.ResponseWriter, r *http.Request) {
	const prefix = "Bearer "
	token := strings.TrimPrefix(r.Header.Get("Authorization"), prefix)
	if s.InternalIngressToken == "" || !strings.HasPrefix(r.Header.Get("Authorization"), prefix) ||
		subtle.ConstantTimeCompare([]byte(token), []byte(s.InternalIngressToken)) != 1 {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "Akses internal tidak sah.", false)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var body struct {
		ShopID     string `json:"shop_id"`
		ReturnSN   string `json:"return_sn"`
		Body       string `json:"body"`
		Source     string `json:"source"`
		ExternalID string `json:"external_id"`
		At         string `json:"at"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Body tidak valid.", false)
		return
	}
	body.ShopID, body.ReturnSN, body.ExternalID = strings.TrimSpace(body.ShopID), strings.TrimSpace(body.ReturnSN), strings.TrimSpace(body.ExternalID)
	if body.ShopID == "" || body.ReturnSN == "" || strings.TrimSpace(body.Body) == "" {
		writeError(w, http.StatusBadRequest, "invalid_input", "shop_id, return_sn, dan body wajib diisi.", false)
		return
	}
	switch body.Source {
	case "mock", "webhook", "manual":
	default:
		writeError(w, http.StatusUnprocessableEntity, "invalid_input", "source tidak dikenal.", false)
		return
	}
	at := s.nowUTC()
	if body.At != "" {
		parsed, err := time.Parse(time.RFC3339, body.At)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, "invalid_input", "at harus berupa waktu RFC3339.", false)
			return
		}
		at = parsed.UTC()
	}
	entry, _ := json.Marshal(buyerThreadMessage{Direction: "from_buyer", Body: body.Body, At: at.Format(time.RFC3339)})
	dedupeKey := "external:" + body.ExternalID
	if body.ExternalID == "" {
		sum := sha256.Sum256([]byte(body.Body))
		dedupeKey = "body:" + hex.EncodeToString(sum[:])
	}
	found, duplicate, updated, err := store.IngestBuyerReply(r.Context(), s.Pool, body.ShopID, body.ReturnSN, dedupeKey, body.Source, entry)
	if err != nil {
		if errors.Is(err, store.ErrBuyerReplyUnavailable) {
			writeError(w, http.StatusConflict, "buyer_reply_unavailable", "Kasus tidak sedang menunggu balasan pembeli.", false)
			return
		}
		s.serverError(w, "simpan balasan pembeli", err)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "not_found", "Kasus tidak ditemukan.", false)
		return
	}
	if updated && s.Analyzer != nil {
		s.Analyzer.Wake()
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"accepted": true, "duplicate": duplicate})
}
