package filter

import (
	"slices"
	"testing"
	"time"

	"promo-radar/internal/model"
)

func TestLegacyCityInProvinceAndTierExclusions(t *testing.T) {
	p := model.UserProfile{Cards: []model.CardAccount{{Bank: "招行", Region: "广州市", Province: "广州市", Tier: "二类"}}}
	for _, tc := range []struct{ title, verdict string }{
		{"广东省招行领红包", "matched"},
		{"深圳招行领红包", "unheld"},
		{"招行借记卡领红包，二类户除外", "maybe"},
		{"招行不支持二类户领红包", "maybe"},
		{"招行一、二类户可领，三类户除外", "matched"},
	} {
		got := EvaluatePromo(EvalInput{Profile: p, Title: tc.title})
		if got.Verdict != tc.verdict || (tc.verdict == "maybe" && len(got.MatchedCards) > 0) {
			t.Errorf("%s got %s want %s", tc.title, got.Verdict, tc.verdict)
		}
	}
}

func TestRefinementRespectsWalletAndMinimum(t *testing.T) {
	p := model.UserProfile{MinAmount: 2}
	unheld := EvaluatePromo(EvalInput{Title: "招行信用卡领5元", Profile: p})
	const accept = `{"verdict":"matched","score":5}`
	if got := applyRefinement(unheld, p, accept); got.Verdict != "unheld" || got.Category != "unheld_bank" || got.Score != 2 {
		t.Fatal("refinement supplied a missing bank card")
	}
	p.Cards = []model.CardAccount{{Bank: "招行", Tier: "二类"}}
	maybe := Reevaluate(unheld, p)
	if got := applyRefinement(maybe, p, accept); got.Verdict != "maybe" {
		t.Fatal("refinement bypassed card restriction")
	}
	item := EvaluatePromo(EvalInput{Title: "招行领5元", Profile: p})
	if got := applyRefinement(item, p, `{"estimated_amount":1,"verdict":"matched"}`); got.Verdict != "filtered" || got.Category != "filtered" || got.Score != 1 || len(got.MatchedCards) > 0 {
		t.Fatal("refinement ignored minimum or left inconsistent metadata")
	}
	if got := applyRefinement(item, p, `{"estimated_amount":-9}`); got.EstimatedAmount == nil || *got.EstimatedAmount != 5 {
		t.Fatal("accepted invalid amount")
	}
}

func TestDeadlineLineSurvivesPaste(t *testing.T) {
	for _, raw := range []string{"招行领红包，截止 18:00", "招行红包 明天 18:00截止", "示例 12:00\n招行红包\n截止 18:00", "招行领红包\n截止 18:00"} {
		blocks := SplitChatPaste(raw)
		if len(blocks) != 1 || ExtractDeadline(NormalizeText(blocks[0].Text), time.Now()) == "" {
			t.Errorf("deadline missing from %q", raw)
		}
	}
}

func TestCalendarDoesNotImplyMonthly(t *testing.T) {
	for title, want := range map[string]string{
		"12月31日截止": "flash", "1月1号开抢": "flash", "每日签到，21号截止": "daily",
		"每月1日领红包": "monthly", "每周一签到": "weekly",
	} {
		if got := DetectRecurrence(title); got != want {
			t.Errorf("%s got %s want %s", title, got, want)
		}
	}
}

func TestCardEligibilityRequiresOneAccount(t *testing.T) {
	profile := model.UserProfile{Cards: []model.CardAccount{
		{Bank: "招行", Region: "广州市", Province: "广东省", Tier: "Ⅱ类户"},
		{Bank: "招商银行", Region: "深圳", Tier: "贷记卡"},
		{Bank: "工行", Region: "广州市", Tier: "信用卡"},
		{Bank: "工商银行", Region: "深圳市", Tier: "二类"},
		{Bank: "农行", Region: "南京市", Tier: "一类"},
	}}
	for _, tc := range []struct {
		name, title, verdict, card, warning string
	}{
		{"sameCard", "广东省广州市招行限二类户", "matched", "招商银行(广州市·Ⅱ类户)", ""},
		{"sameProvinceDifferentCity", "广东省 广州市招行限信用卡", "maybe", "", "信用卡"},
		{"sameCityOtherBank", "广州招行限贷记卡", "maybe", "", "信用卡"},
		{"province", "广东省招行仅限信用卡", "matched", "招商银行(深圳·贷记卡)", ""},
		{"debit", "招行仅限储蓄卡", "matched", "招商银行(广州市·Ⅱ类户)", ""},
		{"excludeCredit", "招行仅限储蓄卡，信用卡不参与", "matched", "招商银行(广州市·Ⅱ类户)", ""},
		{"excludeDebit", "招行不支持借记卡，仅限信用卡", "matched", "招商银行(深圳·贷记卡)", ""},
		{"multipleTiers", "广州招行限一、二类户", "matched", "招商银行(广州市·Ⅱ类户)", ""},
		{"differentTier", "广州招行仅限三类户", "maybe", "", "三类户"},
		{"branchAfterTier", "广东工行限二类户", "maybe", "工商银行(深圳市·二类)", "深圳工行"},
		{"cityNotAbbreviation", "仅限苏州市农行", "unheld", "", ""},
		{"unheld", "珠海招行限二类户", "unheld", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := EvaluatePromo(EvalInput{Profile: profile, Title: tc.title + "领5元红包"})
			var want []string
			if tc.card != "" {
				want = []string{tc.card}
			}
			if got.Verdict != tc.verdict || !slices.Equal(got.MatchedCards, want) || len(got.Reasons) == 0 {
				t.Errorf("verdict=%s, matched count=%d", got.Verdict, len(got.MatchedCards))
			}
			if tc.warning != "" && !hasSub(got.Warnings, tc.warning) {
				t.Error("missing eligibility warning")
			}
		})
	}
}

func TestPlatformRegionAndMinimumBenefit(t *testing.T) {
	p := model.UserProfile{LivingRegions: []string{"深圳市"}, Platforms: []string{"支付宝"}, MinAmount: 5}
	for _, tc := range []struct{ title, verdict, reason string }{
		{"广东省支付宝满100元减5元", "matched", "地区匹配"},
		{"广东省广州市支付宝领8元红包", "filtered", "地区不符"},
		{"深圳支付宝满100元可立减3元", "filtered", "金额过小"},
	} {
		got := EvaluatePromo(EvalInput{Profile: p, Title: tc.title})
		if got.Verdict != tc.verdict || !hasSub(got.Reasons, tc.reason) {
			t.Errorf("expected %s with %s", tc.verdict, tc.reason)
		}
	}
}

func TestExtractAmountBenefitsAndCalendarNoise(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		want       float64 // negative denotes no cash amount
	}{
		{"gift", "满100元送5元券", 5},
		{"thresholdAfter", "10元券，满100元可用", 10},
		{"percentOnly", "消费返5%", -1},
		{"discountOnly", "满100元打8折", -1},
		{"jiao", "立减5角", 0.5},
		{"multiple", "满100元减8元，满200元减12.5元", 12.5},
		{"combined", "消费100元可以立减3.2元", 3.2},
		{"maximum", "满200元最高减15元", 15},
		{"punctuation", "满50元，立减5元", 5},
		{"mao", "满10元减5毛", 0.5},
		{"percentage", "满200元减10%", -1},
		{"fullWidth", "满１００元返８．５元", 8.5},
		{"moneyDate", "红包5.5元，明天截止", 5.5},
		{"coupon", "云闪付60-40", 40},
		{"clock", "红包今晚8点截止", -1},
		{"endDate", "红包12-08截止", -1},
		{"cnDate", "红包截止2026年12月31日 18:30", -1},
		{"encoded", "二类户 https://mock.invalid/5元 09:45", -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := ExtractAmount(NormalizeText(tc.text))
			if tc.want < 0 {
				if got != nil {
					t.Errorf("unexpected amount %g", *got)
				}
				return
			}
			if got == nil {
				t.Fatal("missing benefit")
			}
			if *got != tc.want {
				t.Errorf("amount=%g want %g", *got, tc.want)
			}
		})
	}
}

func TestExtractDeadlineCalendar(t *testing.T) {
	base := time.Date(2026, 12, 31, 10, 0, 0, 0, time.FixedZone("mock", 8*3600))
	for _, tc := range []struct{ name, text, want string }{
		{"date", "有效期至2027年1月3日", "2027-01-03T23:59:59+08:00"},
		{"numeric", "截至2027-01-03 09:15", "2027-01-03T09:15:00+08:00"},
		{"newYear", "1月2号18：05截止", "2027-01-02T18:05:00+08:00"},
		{"tonight", "今晚8点截止", "2026-12-31T20:00:00+08:00"},
		{"relative", "明天下午3点30分结束", "2027-01-01T15:30:00+08:00"},
		{"clockOnly", "有效至18:30", "2026-12-31T18:30:00+08:00"},
		{"adjacent", "满50减5今天截止", "2026-12-31T23:59:59+08:00"},
		{"clockSeconds", "12月31日 19:30:45截止", "2026-12-31T19:30:45+08:00"},
		{"halfHour", "今晚八点开抢，明天晚上8点半截止", "2027-01-01T20:30:00+08:00"},
		{"invalidClock", "截止明天18:70", ""},
		{"today", "仅限今天", "2026-12-31T23:59:59+08:00"},
		{"range", "今天开抢，明天截止", "2027-01-01T23:59:59+08:00"},
		{"decimal", "立减5.5元，明天截止", "2027-01-01T23:59:59+08:00"},
		{"noCue", "明天10点开抢", ""},
		{"invalidDate", "截止2026年2月29日", ""},
		{"invalidTime", "明天25:80截止", ""},
		{"moneyOnly", "立减5.5元，名额用完即结束", ""},
		{"url", "截止 https://mock.invalid/2026-12-31", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ExtractDeadline(tc.text, base); got != tc.want {
				t.Errorf("deadline=%q want %q", got, tc.want)
			}
		})
	}
}

func TestLegacyLocalTimestamp(t *testing.T) {
	// Legacy ISO timestamps may have no offset. Interpret them in server local time.
	for _, stamp := range []string{"2024-02-28 22:35:00", "2024-02-28T22:35:00.123"} {
		got := Reevaluate(model.PromoItem{ID: "old", Title: "明天18点截止", FetchedAt: stamp}, model.UserProfile{})
		want := time.Date(2024, 2, 29, 18, 0, 0, 0, time.Local).Format(time.RFC3339)
		if got.FetchedAt != stamp || got.ExpiresAt != want {
			t.Error("historical local date drifted during reevaluation")
		}
	}
}

func TestReevaluateOriginalAnchorAndActions(t *testing.T) {
	old := model.PromoItem{ID: "legacy", Source: "fake", FetchedAt: "2024-02-28T22:35:00+08:00", Title: "招行明天9点截止", Read: true, Pushed: true, PromotedToRecurring: true, AlsoSeen: []string{"乙"}, Images: []string{"img"}}
	got := Reevaluate(old, model.UserProfile{})
	if got.ExpiresAt != "2024-02-29T09:00:00+08:00" || got.ID != old.ID || got.FetchedAt != old.FetchedAt || !got.Read || !got.Pushed || !got.PromotedToRecurring || !slices.Equal(got.AlsoSeen, old.AlsoSeen) || !slices.Equal(got.Images, old.Images) {
		t.Fatal("reevaluation lost time anchor or user state")
	}
	got.ExpiresAt = "2024-03-01T12:00:00+08:00"
	if Reevaluate(got, model.UserProfile{}).ExpiresAt != got.ExpiresAt {
		t.Error("stored deadline changed")
	}
}
