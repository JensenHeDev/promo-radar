package filter

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"promo-radar/internal/model"
)

const (
	deadlineDay   = `(今天|今日|今晚|明天|明日|后天|(?:(20\d\d)[年./-])?(\d{1,2})[月./-](\d{1,2})[日号]?)`
	deadlineClock = `(早上|上午|下午|中午|晚上|晚)?\s*(\d{1,2})(?:[:：](\d{2})(?:[:：](\d{2}))?|[点时](?:(\d{1,2})分?|半)?)`
)

var (
	discount        = regexp.MustCompile(`(?:满|消费|最低)\s*\d+(?:\.\d+)?\s*(?:元|块|亓)?\s*[,，]?\s*(?:可以|可)?\s*(?:最高|随机)?\s*立?(?:减|返|抵|赠送|送|赠)\s*(\d+(?:\.\d+)?)\s*(毛|角|%|％|折)?`)
	calendarNoise   = regexp.MustCompile(`20\d\d[年./-]\d{1,2}[月./-]\d{1,2}[日号]?|\d{1,2}[月/]\d{1,2}[日号]?|(?:截止|截至|到期|有效期至)\s*\d{1,2}[.-]\d{1,2}|\d{1,2}[.-]\d{1,2}\s*(?:截止|到期|结束)|` + deadlineClock)
	deadlineRe      = regexp.MustCompile(deadlineDay + `(?:\s*` + deadlineClock + `)?|` + deadlineClock)
	deadlineDayRe   = regexp.MustCompile("^" + deadlineDay)
	deadlineClockRe = regexp.MustCompile(deadlineClock + "$")
	deadlinePrefix  = regexp.MustCompile(`(?:截止|截至|到期|结束|失效|有效期至|有效至|限时至|仅限|最后一天)(?:时间)?(?:为|是|至|到)?\s*[:：]?\s*$`)
	deadlineSuffix  = regexp.MustCompile(`^\s*(?:前(?:领取|使用|兑换|有效)|(?:活动)?(?:截止|截至|结束|到期|失效)|(?:是|为)?最后一天)`)
	excludedTier    = regexp.MustCompile(`(?:不支持|不含|不包括|不适用于|排除|非)\s*[一二三]类(?:户|卡)?|[一二三]类(?:户|卡)?\s*(?:除外|不参与|不可用|不适用|不能参加)`)
	excludedCard    = regexp.MustCompile(`(?:不支持|不含|不包括|不适用于|排除|非)\s*(信用卡|借记卡)|(信用卡|借记卡)\s*(?:除外|不参与|不可用|不适用|不能参加)`)
	tierNames       = strings.NewReplacer("Ⅰ类", "一类", "Ⅱ类", "二类", "Ⅲ类", "三类", "1类", "一类", "2类", "二类", "3类", "三类", "贷记卡", "信用卡", "储蓄卡", "借记卡", "一二类", "一类二类", "一、二类", "一类二类", "一/二类", "一类二类")
)

// Only a cue attached to the date or time is relevant. A nearby launch date
// or price must not inherit the end cue of a different token.
func ExtractDeadline(text string, base time.Time) string {
	text = urlRe.ReplaceAllString(text, " ")
	for _, loc := range deadlineRe.FindAllStringIndex(text, -1) {
		start, end := loc[0], loc[1]
		// Bound the work per candidate even in a long page of numeric text.
		prefix, suffix := text[max(0, start-64):start], text[end:min(end+64, len(text))]
		if !deadlinePrefix.MatchString(prefix) && !deadlineSuffix.MatchString(suffix) {
			continue
		}
		if start > 0 && isDigit(text[start]) && isDigit(text[start-1]) {
			continue
		}
		if hasPrefixAny(strings.TrimSpace(suffix), []string{"开始", "开放", "起领", "开抢", "元", "块", "毛", "折", "%"}) {
			continue
		}
		if deadline, ok := parseDeadline(text[start:end], base); ok {
			return deadline.Format(time.RFC3339)
		}
	}
	return ""
}

func isDigit(b byte) bool { return '0' <= b && b <= '9' }

func parseDeadline(token string, base time.Time) (time.Time, bool) {
	// Captures come from bounded numeric patterns. An absent field is zero.
	number := func(s string) int { v, _ := strconv.Atoi(s); return v }
	d := base
	if day := deadlineDayRe.FindStringSubmatch(token); day != nil {
		switch day[1] {
		case "明天", "明日":
			d = base.AddDate(0, 0, 1)
		case "后天":
			d = base.AddDate(0, 0, 2)
		case "今天", "今日", "今晚":
		default:
			year, month, date := number(day[2]), time.Month(number(day[3])), number(day[4])
			if year == 0 {
				year = base.Year()
				if base.Month() == time.December && month == time.January {
					year++
				}
			}
			d = time.Date(year, month, date, 0, 0, 0, 0, base.Location())
			if d.Month() != month || d.Day() != date {
				return time.Time{}, false
			}
		}
	}

	// A date without a clock ends at day-end. A standalone clock refers to
	// the day of acquisition, including when reevaluating historical items.
	h, m, sec := 23, 59, 59
	if clock := deadlineClockRe.FindStringSubmatch(token); clock != nil {
		h, m, sec = number(clock[2]), number(clock[3]), number(clock[4])
		if clock[5] != "" {
			m = number(clock[5])
		}
		if strings.HasSuffix(token, "半") {
			m = 30
		}
		if h < 12 && (strings.HasPrefix(token, "今晚") || hasString([]string{"下午", "晚上", "晚", "中午"}, clock[1])) {
			h += 12
		}
	}
	if h > 23 || m > 59 || sec > 59 {
		return time.Time{}, false
	}
	return time.Date(d.Year(), d.Month(), d.Day(), h, m, sec, 0, d.Location()), true
}

func canonicalRegion(r string) string {
	r = strings.TrimSpace(r)
	if _, city, ok := strings.Cut(r, "省"); ok && strings.TrimSpace(city) != "" {
		r = strings.TrimSpace(city)
	}
	return strings.TrimSuffix(strings.TrimSuffix(r, "省"), "市")
}

func addRegion(set map[string]bool, r string) {
	r = canonicalRegion(r)
	set[r] = true
	if p := CityToProvince[r]; p != "" {
		set[p] = true
	}
}

func locationText(text string) string {
	// 广东省广州市 is a city restriction, not two interchangeable alternatives.
	for city, province := range CityToProvince {
		if city != province && strings.Contains(text, city) {
			text = strings.ReplaceAll(text, province+"省 "+city, city)
			text = strings.ReplaceAll(text, province+"省"+city, city)
			text = strings.ReplaceAll(text, province+city, city)
		}
	}
	return text
}

func eligibleCards(text string, cards []model.CardAccount) ([]model.CardAccount, string) {
	text = tierNames.Replace(text)
	credit, debit := strings.Contains(text, "信用卡"), strings.Contains(text, "借记卡")
	noCredit, noDebit := false, false
	for _, match := range excludedCard.FindAllStringSubmatch(text, -1) {
		switch match[1] + match[2] {
		case "信用卡":
			noCredit = true
		case "借记卡":
			noDebit = true
		}
	}
	if noCredit && noDebit {
		return nil, "活动卡种限制冲突，请核实"
	}
	if noCredit {
		credit, debit = false, true
	}
	if noDebit {
		credit, debit = true, false
	}
	// Strip explicit exclusions before collecting positive requirements.
	var forbidden, tiers []string
	text = excludedTier.ReplaceAllStringFunc(text, func(s string) string {
		for _, tier := range []string{"一类", "二类", "三类"} {
			if strings.Contains(s, tier) {
				forbidden = appendUnique(forbidden, tier)
			}
		}
		return " "
	})
	for _, v := range []string{"一类", "二类", "三类"} {
		if strings.Contains(text, v) {
			tiers = append(tiers, v)
		}
	}
	var hits []model.CardAccount
	for _, c := range cards {
		t := tierNames.Replace(c.Tier)
		if containsAny(t, forbidden) {
			continue
		}
		ok := len(tiers) == 0 || containsAny(t, tiers)
		if credit && !debit && len(tiers) == 0 {
			ok = strings.Contains(t, "信用卡")
		}
		if credit && len(tiers) > 0 && strings.Contains(t, "信用卡") {
			ok = true
		}
		if debit && !credit {
			ok = ok && !strings.Contains(t, "信用卡") && containsAny(t, []string{"借记卡", "一类", "二类", "三类"})
		}
		if noDebit && !strings.Contains(t, "信用卡") {
			ok = false
		}
		if ok {
			hits = append(hits, c)
		}
	}
	if len(hits) == 0 {
		if len(forbidden) > 0 && len(tiers) == 0 {
			return nil, "活动排除" + strings.Join(forbidden, "/") + "户，请核实"
		}
		need := "借记卡"
		if credit {
			need = "信用卡"
		}
		if len(tiers) > 0 {
			need = strings.Join(tiers, "/") + "户"
		}
		return nil, "活动可能限" + need + "，该地区持卡类型不符，请核实"
	}
	if len(hits) == 1 && strings.Contains(tierNames.Replace(hits[0].Tier), "三类") && containsAny(text, []string{"转入", "资产", "达标", "大额"}) {
		return hits, "请确认三类户交易限额"
	}
	return hits, ""
}

// Reevaluate keeps user actions and the original time anchor across profile changes.
func Reevaluate(it model.PromoItem, p model.UserProfile) model.PromoItem {
	next := EvaluatePromo(EvalInput{Title: it.Title, Body: it.Body, Profile: p, Source: it.Source, SourceLabel: it.SourceLabel,
		TID: it.TID, URL: it.URL, Author: it.Author, PublishedAt: it.PublishedAt, FetchedAt: it.FetchedAt,
		Views: it.Views, Replies: it.Replies, Images: it.Images, ItemID: it.ID})
	next.AlsoSeenIDs = it.AlsoSeenIDs
	next.Read, next.AlsoSeen, next.PromotedToRecurring, next.Pushed = it.Read, it.AlsoSeen, it.PromotedToRecurring, it.Pushed
	if it.ExpiresAt != "" {
		next.ExpiresAt = it.ExpiresAt
	}
	return next
}
