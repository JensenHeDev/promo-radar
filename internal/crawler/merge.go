package crawler

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"promo-radar/internal/filter"
	"promo-radar/internal/model"
)

var noise = regexp.MustCompile(`(?i)https?://\S+|[\s\p{P}\p{S}]|速度冲|速冲|快冲|手慢无|实测|转发|线报|分享`)
var digits = regexp.MustCompile(`\d+(?:\.\d+)?`)
var offerTerms = regexp.MustCompile(`(?:满|消费|最低)\s*\d+(?:\.\d+)?|[新老]用?户|信用卡|借记卡|储蓄卡|[一二三]类`)
var shortBank = strings.NewReplacer("中国工商银行", "工行", "工商银行", "工行", "建设银行", "建行", "招商银行", "招行", "农业银行", "农行", "中国银行", "中行", "交通银行", "交行", "微信立减金", "立减金", "ljj", "立减金")

func core(title string) string {
	return shortBank.Replace(noise.ReplaceAllString(strings.ToLower(title), ""))
}

// Avoid merging different campaigns with the same amount. The first ten
// characters of the local acquisition timestamp partition recurring offers by day.
func bucket(it model.PromoItem) string {
	day := it.FetchedAt[:min(len(it.FetchedAt), 10)]
	amount := ""
	if it.EstimatedAmount != nil {
		amount = strconv.FormatFloat(*it.EstimatedAmount, 'f', 2, 64)
	}
	return strings.Join([]string{day, strings.Join(it.DetectedBanks, ","), strings.Join(it.DetectedRegions, ","),
		strings.Join(it.DetectedPlatforms, ","), amount, it.ExpiresAt, strings.Join(digits.FindAllString(it.Title, -1), ",")}, "|")
}

func similar(a, b model.PromoItem) bool {
	if a.Title == b.Title && a.Body == b.Body {
		return true
	}
	if a.Source == b.Source {
		return false
	}
	x, y := core(a.Title), core(b.Title)
	// Even a two-character suffix can change eligibility (新户, 学生).
	// Only discard the known noise removed by core.
	if x != y || utf8.RuneCountInString(x) < 7 || len(a.DetectedBanks)+len(a.DetectedPlatforms) == 0 {
		return false
	}
	// Generic headlines can hide different thresholds or customer restrictions.
	// A source with no detail can still be enriched by the other one.
	left, right := offerTerms.FindAllString(a.Body, -1), offerTerms.FindAllString(b.Body, -1)
	return len(left) == 0 || len(right) == 0 || slices.Equal(left, right)
}

func appendImages(existing, extra []string) []string {
	for _, url := range extra {
		if len(existing) >= 6 {
			break
		}
		if url != "" && !slices.Contains(existing, url) {
			existing = append(existing, url)
		}
	}
	return existing
}

// Merge never coalesces existing rows with each other. It retains stable IDs,
// local markers and claim references, enriching the existing row on a duplicate.
func Merge(history, incoming []model.PromoItem) (merged, added []model.PromoItem, changed bool) {
	return merge(history, incoming, nil)
}

// MergeWithProfile applies the current wallet when a duplicate supplies
// missing detail. Plain Merge preserves classifications supplied by callers.
func MergeWithProfile(history, incoming []model.PromoItem, profile model.UserProfile) (merged, added []model.PromoItem, changed bool) {
	return merge(history, incoming, &profile)
}

func merge(history, incoming []model.PromoItem, profile *model.UserProfile) (merged, added []model.PromoItem, changed bool) {
	ids := make(map[string]*model.PromoItem, len(history))
	groups := map[string][]*model.PromoItem{}
	added = make([]model.PromoItem, 0, len(incoming))
	keys := map[string]bool{}
	for _, it := range incoming {
		keys[bucket(it)] = true
	}
	for i := range history {
		it := &history[i]
		ids[it.ID] = it
		for _, id := range it.AlsoSeenIDs {
			if ids[id] == nil {
				ids[id] = it
			}
		}
		k := bucket(*it)
		if keys[k] {
			groups[k] = append(groups[k], it)
		}
	}
	for _, it := range incoming {
		if it.ID == "" {
			continue
		}
		match := ids[it.ID]
		if match == nil {
			k := bucket(it)
			for _, old := range groups[k] {
				if similar(*old, it) {
					match = old
					break
				}
			}
			if match == nil {
				// added has capacity for the entire batch, so these addresses stay stable.
				added = append(added, it)
				match = &added[len(added)-1]
				groups[k] = append(groups[k], match)
				ids[it.ID] = match
				changed = true
				continue
			}
			ids[it.ID] = match
		}
		// Only persist stable source thread IDs. Each manual import has a
		// random ID and should not grow an unbounded alias list on replay.
		if it.TID != "" && it.ID == it.Source+"_"+it.TID && it.ID != match.ID && !slices.Contains(match.AlsoSeenIDs, it.ID) {
			match.AlsoSeenIDs = append(match.AlsoSeenIDs, it.ID)
			changed = true
		}
		for _, label := range slices.Concat([]string{it.SourceLabel}, it.AlsoSeen) {
			if label != "" && label != match.SourceLabel && !slices.Contains(match.AlsoSeen, label) {
				match.AlsoSeen = append(match.AlsoSeen, label)
				changed = true
			}
		}
		if images := appendImages(match.Images, it.Images); len(images) != len(match.Images) {
			match.Images = images
			changed = true
		}
		if (match.Body == "" || match.Body == match.Title) && it.Body != "" && it.Body != it.Title && it.Body != match.Body {
			match.Body = it.Body
			// New details can add restrictions missing from the headline.
			if profile != nil {
				*match = filter.Reevaluate(*match, *profile)
				if it.SuggestedPath != "" {
					match.SuggestedPath = it.SuggestedPath
				}
			}
			changed = true
		}
		if match.SuggestedPath == "" && it.SuggestedPath != "" {
			match.SuggestedPath = it.SuggestedPath
			changed = true
		}
	}
	if len(added) == 0 {
		return history, added, changed
	}
	return append(slices.Clone(added), history...), added, changed
}
