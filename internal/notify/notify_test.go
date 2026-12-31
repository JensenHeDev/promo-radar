package notify

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"promo-radar/internal/filter"
	"promo-radar/internal/model"
	"promo-radar/internal/storage"
)

func TestDeliveryResultChecksProviderCodes(t *testing.T) {
	for channel, success := range map[string]string{
		"wxpusher": `{"code":1000}`, "feishu": `{"StatusCode":0}`, "serverchan": `{"code":0}`,
		"pushplus": `{"code":200}`, "wecom": `{"errcode":0}`, "dingtalk": `{"errcode":0}`,
	} {
		if deliveryResult(channel, 200, []byte(success))["ok"] != true || deliveryResult(channel, 500, []byte(success))["ok"] != false {
			t.Errorf("incorrect acceptance for %s", channel)
		}
		for _, body := range []string{"", "{}", "invalid", `{"errcode":1,"code":1,"StatusCode":1}`} {
			if deliveryResult(channel, 200, []byte(body))["ok"] != false {
				t.Errorf("invalid response accepted for %s", channel)
			}
		}
	}
}

func TestNotificationLanguage(t *testing.T) {
	amount := 12.5
	items := []model.PromoItem{{Title: "活动原文", Category: "bank", EstimatedAmount: &amount, SuggestedPath: "首页"}}
	zh, _ := FormatPromoMarkdown(items)
	en, body := formatPromoMarkdown(items, "en")
	if !strings.Contains(zh, "本机自动推送") || !strings.Contains(en, "[Bank] 活动原文") ||
		!strings.Contains(body, "Estimate: CNY 12.5") || !strings.Contains(body, "How to claim: 首页") {
		t.Fatal("translated notification lost the original deal or value")
	}
	batch, _ := formatPromoMarkdown(append(items, items...), "en")
	if !strings.Contains(batch, "2 deals") {
		t.Fatal("expected an English batch heading")
	}
}

func TestNotifyOnlyAcknowledgedCurrentItems(t *testing.T) {
	var calls atomic.Int32
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			_, _ = w.Write([]byte(`{"errcode":12}`))
			return
		}
		_, _ = w.Write([]byte(`{"errcode":0}`))
	}))
	defer mock.Close()
	cfg := model.NotifyConfig{Enabled: true, Channel: "wecom", EndpointOrKey: mock.URL}
	rows := []model.PromoItem{
		{ID: "expired", Verdict: "matched", ExpiresAt: "2020-01-01T12:00:00Z"},
		{ID: "new", Verdict: "matched"},
	}
	if NotifyMatchedItems(cfg, rows) != 0 || rows[0].Pushed || rows[1].Pushed {
		t.Error("rejection counted as delivered")
	}
	if NotifyMatchedItems(cfg, rows) != 1 || rows[0].Pushed || !rows[1].Pushed {
		t.Error("expected only current item to be pushed")
	}
	if NotifyMatchedItems(cfg, rows) != 0 || calls.Load() != 2 {
		t.Error("expired or delivered item retried")
	}
}

func TestUnifiedPushTitleFormat(t *testing.T) {
	prof := storage.DefaultProfile()
	prof.Cards = []model.CardAccount{{Bank: "工商银行"}, {Bank: "招商银行"}}
	it1 := filter.EvaluatePromo(filter.EvalInput{Title: "工行1V.x立减 速", Profile: prof})
	it2 := filter.EvaluatePromo(filter.EvalInput{Title: "招行 体验金虹包", Profile: prof})

	tSingle, _ := FormatPromoMarkdown([]model.PromoItem{it1})
	tMulti, _ := FormatPromoMarkdown([]model.PromoItem{it1, it2})

	if !strings.HasPrefix(tSingle, "【本机自动推送】[银行] ") || strings.Contains(tSingle, "金额待确认") {
		t.Fatalf("unexpected single title: %s", tSingle)
	}
	if !strings.HasPrefix(tMulti, "【本机自动推送】[银行·2条] ") {
		t.Fatalf("unexpected multi title: %s", tMulti)
	}
}
