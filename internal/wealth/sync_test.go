package wealth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"promo-radar/internal/model"
)

func TestSyncFailureInSuccessfulHTTPResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":false,"error":"模拟失败"}`))
	}))
	defer srv.Close()
	c := NewClient(srv.Client())
	cfg := model.WealthSyncConfig{BaseURL: srv.URL, Username: "fixture"}
	c.SetCachedCookie(srv.URL, cfg.Username, "mock")
	id := 17
	if c.SyncClaimUpdate(cfg, model.ClaimRecord{WealthSyncID: &id}).OK || c.SyncClaimDelete(cfg, id).OK {
		t.Fatal("explicit rejection acknowledged")
	}
}

func TestCreateRequiresValidRemoteID(t *testing.T) {
	for _, body := range []string{"", "invalid", `{"id":0}`, `{"id":-1}`, `{"id":2.5}`, `{"ok":false,"id":31}`, `{"ok":true}`} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(body))
		}))
		c := NewClient(srv.Client())
		c.SetCachedCookie(srv.URL, "fixture", "mock")
		got := c.SyncClaimCreate(model.WealthSyncConfig{BaseURL: srv.URL, Username: "fixture"}, model.ClaimRecord{})
		srv.Close()
		if got.OK || got.RemoteID != nil || got.Error == "" {
			t.Error("missing or invalid remote ID acknowledged")
		}
	}
}

func TestSyncMatchesLedgerRounding(t *testing.T) {
	got := ClaimToWealthPayload(model.ClaimRecord{Status: "sold", CostYuan: 1.005, FaceValueYuan: 10.075, ActualIncomeYuan: 10.075})
	if got["cost_yuan"] != 1.01 || got["face_value_yuan"] != 10.08 || got["actual_income_yuan"] != 10.08 {
		t.Error("synced amounts differ from displayed amounts")
	}
}

func TestWealthSyncLoginCacheReauth(t *testing.T) {
	c := model.ClaimRecord{
		ID:               "clm_test1",
		RecordDate:       "2026-12-22",
		Title:            "建行惠省钱立减金",
		BankOrPlatform:   "建设银行",
		WoolType:         "instant_discount",
		Status:           "sold",
		CostYuan:         1.0,
		FaceValueYuan:    5.0,
		ActualIncomeYuan: 5.0,
		Note:             "河北一类",
	}
	payload := ClaimToWealthPayload(c)
	if payload["item_name"] != "建设银行 · 建行惠省钱立减金" {
		t.Fatalf("unexpected item_name: %v", payload["item_name"])
	}
	if note, _ := payload["note"].(string); !strings.Contains(note, "[线报雷达]") {
		t.Fatalf("unexpected note: %v", payload["note"])
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/auth/login":
			http.SetCookie(w, &http.Cookie{Name: "pw_session", Value: "tok_new"})
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
		case "/api/wool-records":
			if r.Header.Get("Cookie") == "pw_session=stale_tok" {
				w.WriteHeader(http.StatusUnauthorized)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "expired"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "id": 77})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	cli := NewClient(ts.Client())
	cli.SetCachedCookie(ts.URL, "jensen", "stale_tok")
	cfg := model.WealthSyncConfig{
		Enabled:  true,
		BaseURL:  ts.URL,
		Username: "jensen",
		Password: "secret123",
		AutoSync: true,
	}

	res := cli.SyncClaimCreate(cfg, c)
	if !res.OK || res.RemoteID == nil || *res.RemoteID != 77 {
		t.Fatalf("unexpected sync result: %+v", res)
	}
	if got := cli.GetCachedCookie(ts.URL, "jensen"); got != "tok_new" {
		t.Fatalf("expected tok_new cached, got %q", got)
	}
}
