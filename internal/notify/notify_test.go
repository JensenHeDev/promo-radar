package notify

import (
	"strings"
	"testing"

	"promo-radar/internal/filter"
	"promo-radar/internal/model"
	"promo-radar/internal/storage"
)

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
