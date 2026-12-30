package filter

import (
	"strings"
	"testing"

	"promo-radar/internal/model"
	"promo-radar/internal/storage"
)

func hasStr(slice []string, target string) bool {
	for _, s := range slice {
		if s == target {
			return true
		}
	}
	return false
}

func hasSub(slice []string, sub string) bool {
	for _, s := range slice {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func TestPromoFilterEngine(t *testing.T) {
	prof := storage.DefaultProfile()
	// Minimal synthetic accounts for the eligibility branches exercised below.
	prof.Cards = []model.CardAccount{
		{Bank: "招商银行", Region: "北京", Tier: "二类"},
		{Bank: "工商银行", Region: "深圳", Province: "广东", Tier: "二类"},
		{Bank: "邮储银行", Region: "上海", Tier: "二类"},
		{Bank: "交通银行", Region: "四川", Tier: "二类"},
		{Bank: "农业银行", Region: "北京", Tier: "二类"},
		{Bank: "建设银行", Region: "乌鲁木齐", Tier: "信用卡"},
		{Bank: "中信银行", Region: "上海", Tier: "一类"},
	}

	t.Run("slang_beijing_cmb_matched", func(t *testing.T) {
		it := EvaluatePromo(EvalInput{Title: "背景招行 https://example.invalid/coupon", Body: "数币5元消费红包", Profile: prof})
		if it.Verdict != "matched" || it.Category != "bank" {
			t.Fatalf("got verdict=%s category=%s", it.Verdict, it.Category)
		}
		if !hasStr(it.DetectedBanks, "招商银行") || !hasStr(it.DetectedRegions, "北京") {
			t.Fatalf("banks=%v regions=%v", it.DetectedBanks, it.DetectedRegions)
		}
		if it.EstimatedAmount == nil || *it.EstimatedAmount != 5.0 {
			t.Fatalf("amount=%v", it.EstimatedAmount)
		}
	})

	t.Run("shaanxi_icbc_6_mao_kept_as_unheld_bank", func(t *testing.T) {
		it := EvaluatePromo(EvalInput{Title: "摇一摇工行6毛，但是要陕西二类", Profile: prof})
		if it.Verdict != "unheld" || it.Category != "unheld_bank" || it.UnheldReasonTag != "异地可补办" {
			t.Fatalf("got verdict=%s cat=%s tag=%s", it.Verdict, it.Category, it.UnheldReasonTag)
		}
		if it.EstimatedAmount == nil || *it.EstimatedAmount != 0.6 {
			t.Fatalf("amount=%v", it.EstimatedAmount)
		}
	})

	t.Run("shaanxi_icbc_5_yuan_unheld_bank", func(t *testing.T) {
		it := EvaluatePromo(EvalInput{Title: "陕西工行二类送5元立减金", Profile: prof})
		if it.Verdict != "unheld" || it.Category != "unheld_bank" || it.UnheldReasonTag != "异地可补办" {
			t.Fatalf("got verdict=%s cat=%s tag=%s", it.Verdict, it.Category, it.UnheldReasonTag)
		}
	})

	t.Run("shenzhen_icbc_matched", func(t *testing.T) {
		it := EvaluatePromo(EvalInput{Title: "深圳工行二类满20减5微信立减金", Profile: prof})
		if it.Verdict != "matched" || it.Category != "bank" {
			t.Fatalf("got verdict=%s cat=%s", it.Verdict, it.Category)
		}
		if !hasStr(it.MatchedCards, "工商银行(深圳·二类)") || !hasStr(it.SubTags, "VX立减金") {
			t.Fatalf("cards=%v subTags=%v", it.MatchedCards, it.SubTags)
		}
		if it.EstimatedAmount == nil || *it.EstimatedAmount != 5.0 {
			t.Fatalf("amount=%v", it.EstimatedAmount)
		}
	})

	t.Run("guangdong_icbc_maybe_warning", func(t *testing.T) {
		it := EvaluatePromo(EvalInput{Title: "广东工行立减5元", Profile: prof})
		if it.Verdict != "maybe" || it.Category != "bank" || !hasSub(it.Warnings, "深圳工行常为独立分行") {
			t.Fatalf("got verdict=%s cat=%s warnings=%v", it.Verdict, it.Category, it.Warnings)
		}
	})

	t.Run("shanghai_psbc_matched", func(t *testing.T) {
		it := EvaluatePromo(EvalInput{Title: "上海邮储立减10元", Profile: prof})
		if it.Verdict != "matched" || it.Category != "bank" || !hasStr(it.MatchedCards, "邮储银行(上海·二类)") {
			t.Fatalf("got verdict=%s cat=%s cards=%v", it.Verdict, it.Category, it.MatchedCards)
		}
	})

	t.Run("sichuan_bocom_matched", func(t *testing.T) {
		it := EvaluatePromo(EvalInput{Title: "四川交行满30减5", Profile: prof})
		if it.Verdict != "matched" || it.Category != "bank" || !hasStr(it.MatchedCards, "交通银行(四川·二类)") {
			t.Fatalf("got verdict=%s cat=%s cards=%v", it.Verdict, it.Category, it.MatchedCards)
		}
	})

	t.Run("beijing_abc_tier_warning", func(t *testing.T) {
		it := EvaluatePromo(EvalInput{Title: "北京农行限一类户领10元", Profile: prof})
		if it.Verdict != "maybe" || it.Category != "bank" || !hasSub(it.Warnings, "一类户") {
			t.Fatalf("got verdict=%s cat=%s warnings=%v", it.Verdict, it.Category, it.Warnings)
		}
	})

	t.Run("wulumuqi_ccb_credit_card_matched", func(t *testing.T) {
		it := EvaluatePromo(EvalInput{Title: "乌鲁木齐建行信用卡满50减10", Profile: prof})
		if it.Verdict != "matched" || it.Category != "bank" || !hasStr(it.MatchedCards, "建设银行(乌鲁木齐·信用卡)") {
			t.Fatalf("got verdict=%s cat=%s cards=%v", it.Verdict, it.Category, it.MatchedCards)
		}
	})

	t.Run("unheld_bank_nanjing_kept_for_reference", func(t *testing.T) {
		it := EvaluatePromo(EvalInput{Title: "南京银行首页回归抽", Profile: prof})
		if it.Verdict != "unheld" || it.Category != "unheld_bank" || it.UnheldReasonTag != "未持卡" || hasStr(it.DetectedRegions, "北京") {
			t.Fatalf("got verdict=%s cat=%s tag=%s reg=%v", it.Verdict, it.Category, it.UnheldReasonTag, it.DetectedRegions)
		}
	})

	t.Run("unheld_bank_xingye_ljj_kept_for_reference", func(t *testing.T) {
		it := EvaluatePromo(EvalInput{Title: "限成都兴业 可抽最高100ljj", Profile: prof})
		if it.Verdict != "unheld" || it.Category != "unheld_bank" || !hasStr(it.DetectedBanks, "兴业银行") || !hasStr(it.DetectedPlatforms, "微信立减金") {
			t.Fatalf("got verdict=%s cat=%s banks=%v plats=%v", it.Verdict, it.Category, it.DetectedBanks, it.DetectedPlatforms)
		}
	})

	t.Run("small_money_kept", func(t *testing.T) {
		it := EvaluatePromo(EvalInput{Title: "中信一键绑卡抖音5毛立减", Profile: prof})
		if it.Verdict != "matched" || it.Category != "bank" || it.EstimatedAmount == nil || *it.EstimatedAmount != 0.5 {
			t.Fatalf("got verdict=%s cat=%s amt=%v", it.Verdict, it.Category, it.EstimatedAmount)
		}
	})

	t.Run("android_vivo_filtered_for_iphone", func(t *testing.T) {
		it := EvaluatePromo(EvalInput{Title: "vivo应用商店大水", Profile: prof})
		if it.Verdict != "filtered" || it.Category != "filtered" {
			t.Fatalf("got verdict=%s cat=%s", it.Verdict, it.Category)
		}
	})

	t.Run("jd_does_not_trigger_beijing_other_category", func(t *testing.T) {
		it := EvaluatePromo(EvalInput{Title: "京东满50减10支付券", Profile: prof})
		if it.Verdict != "matched" || it.Category != "other" || hasStr(it.DetectedRegions, "北京") || it.EstimatedAmount == nil || *it.EstimatedAmount != 10.0 {
			t.Fatalf("got verdict=%s cat=%s reg=%v amt=%v", it.Verdict, it.Category, it.DetectedRegions, it.EstimatedAmount)
		}
	})

	t.Run("china_mobile_cash_alipay_category", func(t *testing.T) {
		it := EvaluatePromo(EvalInput{Title: "中国移动app，我的-我的钱包，下拉有个签约代扣，最低30可以减10", Profile: prof})
		if it.Verdict != "matched" || it.Category != "cash_alipay" || it.EstimatedAmount == nil || *it.EstimatedAmount != 10.0 {
			t.Fatalf("got verdict=%s cat=%s amt=%v", it.Verdict, it.Category, it.EstimatedAmount)
		}
	})

	t.Run("kuaishou_xianjin_cash_alipay_category", func(t *testing.T) {
		it := EvaluatePromo(EvalInput{Title: "快手搜 快手跨年派对 试抽0.6/6.6现jin等", Profile: prof})
		if it.Verdict != "matched" || it.Category != "cash_alipay" {
			t.Fatalf("got verdict=%s cat=%s", it.Verdict, it.Category)
		}
	})

	t.Run("mobile_5_mao_huafei_qi", func(t *testing.T) {
		it := EvaluatePromo(EvalInput{Title: "移动 5毛话费，5亓话费劵", Profile: prof})
		if it.Verdict != "matched" || it.Category != "cash_alipay" || it.EstimatedAmount == nil || *it.EstimatedAmount != 5.0 {
			t.Fatalf("got verdict=%s cat=%s amt=%v", it.Verdict, it.Category, it.EstimatedAmount)
		}
	})

	t.Run("vx_shake_category", func(t *testing.T) {
		it := EvaluatePromo(EvalInput{Title: "V.x摇一摇出来一个10块无门槛", Profile: prof})
		if it.Verdict != "matched" || it.Category != "vx" || it.EstimatedAmount == nil || *it.EstimatedAmount != 10.0 {
			t.Fatalf("got verdict=%s cat=%s amt=%v", it.Verdict, it.Category, it.EstimatedAmount)
		}
	})

	t.Run("alipay_and_slang_category", func(t *testing.T) {
		it1 := EvaluatePromo(EvalInput{Title: "支付宝碰一下领2元红包", Profile: prof})
		it2 := EvaluatePromo(EvalInput{Title: "攴付宝领3元红包", Profile: prof})
		if it1.Category != "cash_alipay" || it2.Category != "cash_alipay" {
			t.Fatalf("got cat1=%s cat2=%s", it1.Category, it2.Category)
		}
	})

	t.Run("yunshanfu_other_category", func(t *testing.T) {
		it := EvaluatePromo(EvalInput{Title: "云闪付搜唯品会 60-40", Profile: prof})
		if it.Verdict != "matched" || it.Category != "other" {
			t.Fatalf("got verdict=%s cat=%s", it.Verdict, it.Category)
		}
	})

	t.Run("qf_shopping_qi_filtered", func(t *testing.T) {
		it := EvaluatePromo(EvalInput{Title: "丸美四抗面霜3.0 50g 34亓", Profile: prof})
		if it.Verdict != "filtered" || it.Category != "filtered" {
			t.Fatalf("got verdict=%s cat=%s", it.Verdict, it.Category)
		}
	})

	t.Run("question_noise_filtered", func(t *testing.T) {
		it := EvaluatePromo(EvalInput{Title: "建设银行之前的号码不用了然后去银行换预留登录注销重新注册行吗", Profile: prof})
		if it.Verdict != "filtered" {
			t.Fatalf("got verdict=%s", it.Verdict)
		}
	})

	t.Run("la_ren_tou_noise_filtered", func(t *testing.T) {
		it := EvaluatePromo(EvalInput{Title: "建行基金公众号拉啥人头", Profile: prof})
		if it.Verdict != "filtered" {
			t.Fatalf("got verdict=%s", it.Verdict)
		}
	})

	t.Run("resell_trade_spam_filtered", func(t *testing.T) {
		it := EvaluatePromo(EvalInput{Title: "2个20支付宝生活缴费怎么出，有老哥收么", Profile: prof})
		if it.Verdict != "filtered" {
			t.Fatalf("got verdict=%s", it.Verdict)
		}
	})

	t.Run("qingfeng_obfuscated_zhi_shopping_filtered", func(t *testing.T) {
		samples := [][2]string{
			{"隆力奇蛇油护手霜70g*4攴 16.9亓，洪湖香莲泡小藕400g*2袋 9亓", "1.隆力奇 蛇油护手霜 70g*4支： https://u.jd.com/example 领5劵，到手16.9"},
			{"水星家纺全棉四件套60攴长绒棉1.5米 229亓", "家纺5折券： https://u.jd.com/example 水星家纺 全棉四件套 60支长绒棉"},
			{"小竹 牙签线剔牙线50攴*2盒 1.98亓才折0.019/攴 速.冲 清", "——牙签线shen車—— https://u.jd.com/example 1.98亓才折0.019/攴 速.冲"},
			{"佳帮手钢丝球不锈钢钢丝刷共8个球 弹2立减 后0.55", "佳帮手钢丝球 https://u.jd.com/example"},
			{"香山 京东健康体脂秤智能体重秤 Type-C充电，掉10-4奍，jd首页搜", ""},
		}
		for _, sp := range samples {
			it := EvaluatePromo(EvalInput{Title: sp[0], Body: sp[1], Profile: prof})
			if it.Verdict != "filtered" || hasStr(it.DetectedPlatforms, "支付宝") {
				t.Fatalf("Should filter %q: verdict=%s plats=%v", sp[0], it.Verdict, it.DetectedPlatforms)
			}
		}
	})

	t.Run("chatter_and_resell_filtered_but_real_jd_money_kept", func(t *testing.T) {
		for _, title := range []string{
			"京东注资“追觅”大家如何看",
			"抖子10话费，电信，8.5出！",
			"长见识了花呗伪装成快递公司来催债",
		} {
			it := EvaluatePromo(EvalInput{Title: title, Profile: prof})
			if it.Verdict != "filtered" {
				t.Fatalf("Should filter noise %q: verdict=%s", title, it.Verdict)
			}
		}

		jdBeans := EvaluatePromo(EvalInput{
			Title:   "京东 从店铺首页悬浮窗入会 有100京豆奖励",
			Body:    "【京东】从店铺首页悬浮窗入会 有100京豆奖励 https://u.jd.com/example",
			Profile: prof,
		})
		if jdBeans.Verdict != "matched" || jdBeans.Category != "other" {
			t.Fatalf("jdBeans got verdict=%s cat=%s", jdBeans.Verdict, jdBeans.Category)
		}

		jdHB := EvaluatePromo(EvalInput{
			Title:   "京东 试试超级明星页面弹虹包",
			Body:    "【京东】 https://u.jd.com/example 试试超级明星页面弹红包",
			Profile: prof,
		})
		if jdHB.Verdict != "matched" || jdHB.Category != "other" {
			t.Fatalf("jdHB got verdict=%s cat=%s", jdHB.Verdict, jdHB.Category)
		}
	})

	t.Run("split_chat_paste", func(t *testing.T) {
		raw := "模拟甲 10:00\n示例餐饮满50减5\n模拟乙 10:05\n示例出行满30减3"
		blocks := SplitChatPaste(raw)
		if len(blocks) != 2 {
			t.Fatalf("expected 2 blocks, got %d: %+v", len(blocks), blocks)
		}
	})
}
