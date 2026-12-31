package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"saksiretur/internal/app/marketplace"
)

func TestWriteDemoDisputeResultClientErrorPreservesMarketplace4xx(t *testing.T) {
	rec := httptest.NewRecorder()
	handled := writeDemoDisputeResultClientError(rec, &marketplace.Error{
		Status:  http.StatusUnprocessableEntity,
		Code:    "error_param",
		Message: "hasil banding tidak valid",
	})
	if !handled {
		t.Fatal("client 422 must be handled")
	}
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	var body struct {
		Error apiError `json:"error"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Error.Code != "marketplace_error" || body.Error.Message != "hasil banding tidak valid" || body.Error.Retryable {
		t.Errorf("error = %+v, want mapped non-retryable marketplace 422", body.Error)
	}
}
