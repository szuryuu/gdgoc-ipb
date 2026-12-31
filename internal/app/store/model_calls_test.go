package store_test

import (
	"context"
	"testing"

	"saksiretur/internal/app/store"
	"saksiretur/internal/testdb"
)

func TestInsertVideoModelCall(t *testing.T) {
	pool := testdb.New(t)
	if err := store.New(pool).InsertModelCall(context.Background(), store.InsertModelCallParams{
		ShopID: "shop-test", CaseID: "R-09", Model: "video-model", Kind: "observe_video", Status: "ok",
	}); err != nil {
		t.Fatalf("rekam observe_video: %v", err)
	}
}
