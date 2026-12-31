package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"promo-radar/internal/model"
)

var errInvalidData = errors.New("数据文件损坏或缺失，请先检查备份")

// A caller may mutate any nested field without changing the cached snapshot.
func cloneItems(src []model.PromoItem) []model.PromoItem {
	dst := slices.Clone(src)
	for i := range dst {
		v := &dst[i]
		v.Images = slices.Clone(v.Images)
		v.AlsoSeen = slices.Clone(v.AlsoSeen)
		v.AlsoSeenIDs = slices.Clone(v.AlsoSeenIDs)
		v.Reasons = slices.Clone(v.Reasons)
		v.Warnings = slices.Clone(v.Warnings)
		v.MatchedCards = slices.Clone(v.MatchedCards)
		v.DetectedBanks = slices.Clone(v.DetectedBanks)
		v.DetectedPlatforms = slices.Clone(v.DetectedPlatforms)
		v.DetectedRegions = slices.Clone(v.DetectedRegions)
		v.SubTags = slices.Clone(v.SubTags)
		if v.EstimatedAmount != nil {
			n := *v.EstimatedAmount
			v.EstimatedAmount = &n
		}
	}
	return dst
}

// Use the same schema when loading and before rotating a backup. Syntactically
// valid JSON can still contain null rows, malformed fields or ambiguous IDs.
func decodeHistory[T any](raw []byte, dst *T) error {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, dst) != nil {
		return errInvalidData
	}
	return validateHistory(*dst)
}

func validateHistory(value any) error {
	switch rows := value.(type) {
	case []model.PromoItem:
		return validateIDs(rows, func(v *model.PromoItem) string { return v.ID })
	case []model.RecurringBenefit:
		return validateIDs(rows, func(v *model.RecurringBenefit) string { return v.ID })
	case []model.ClaimRecord:
		return validateIDs(rows, func(v *model.ClaimRecord) string { return v.ID })
	case model.UserProfile:
		return validateIDs(rows.Cards, cardKey)
	}
	return nil
}

func validateIDs[T any](rows []T, id func(*T) string) error {
	seen := make(map[string]bool, len(rows))
	for i := range rows {
		key := id(&rows[i])
		if strings.TrimSpace(key) == "" || seen[key] {
			return errInvalidData
		}
		seen[key] = true
	}
	return nil
}

// Match records by ID, never by array index. Fields unknown to this build (including
// nested profile settings) round trip without converting numbers to float64.
type object map[string]json.RawMessage

func retainFields(old, next []byte, kind any) ([]byte, error) {
	var result any
	if _, profile := kind.(model.UserProfile); profile {
		var a, b object
		if json.Unmarshal(old, &a) != nil || json.Unmarshal(next, &b) != nil || a == nil || b == nil {
			return nil, errInvalidData
		}
		for _, key := range []string{"llm", "notify", "wealth_sync"} {
			var from, to object
			if json.Unmarshal(a[key], &from) == nil && json.Unmarshal(b[key], &to) == nil && to != nil {
				preserve(from, to)
				b[key], _ = json.Marshal(to)
			}
		}
		if len(a["cards"]) > 0 && string(a["cards"]) != "null" {
			cards, err := retainFields(a["cards"], b["cards"], []model.CardAccount(nil))
			if err != nil {
				return nil, err
			}
			b["cards"] = cards
		}
		preserve(a, b)
		result = b
	} else {
		var before, after []object
		if json.Unmarshal(old, &before) != nil || json.Unmarshal(next, &after) != nil || before == nil || after == nil {
			return nil, errInvalidData
		}
		_, items := kind.([]model.PromoItem)
		index := make(map[string]object, len(before))
		for _, v := range before {
			if v == nil {
				return nil, errInvalidData
			}
			if items {
				// These omitempty keys may have been intentionally cleared.
				delete(v, "read")
				delete(v, "expires_at")
				delete(v, "also_seen")
				delete(v, "also_seen_ids")
			}
			key := recordKey(v)
			if _, ambiguous := index[key]; ambiguous {
				return nil, errInvalidData
			}
			index[key] = v
		}
		for _, v := range after {
			preserve(index[recordKey(v)], v)
		}
		result = after
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(result); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// IDs may use different JSON escapes on disk and in the new encoding.
// ID-less legacy cards are matched by their account attributes, never position.
func recordKey(row object) string {
	var id string
	if json.Unmarshal(row["id"], &id) == nil && id != "" {
		return "id:" + id
	}
	var c model.CardAccount
	for k, field := range map[string]*string{"bank": &c.Bank, "region": &c.Region, "province": &c.Province, "tier": &c.Tier} {
		_ = json.Unmarshal(row[k], field)
	}
	return cardKey(&c)
}

func cardKey(c *model.CardAccount) string {
	if c.ID != "" {
		return "id:" + c.ID
	}
	// A null entry also decodes to an empty card. No stable match is possible.
	if c.Bank == "" && c.Region == "" && c.Province == "" && c.Tier == "" {
		return ""
	}
	key, _ := json.Marshal([4]string{c.Bank, c.Region, c.Province, c.Tier})
	return "card:" + string(key)
}

func preserve(from, to object) {
	for k, v := range from {
		if _, ok := to[k]; !ok {
			to[k] = v
		}
	}
}
