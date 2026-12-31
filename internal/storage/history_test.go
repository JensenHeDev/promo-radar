package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"promo-radar/internal/model"
)

func tempStore(t *testing.T) *Store {
	t.Helper()
	s := New(t.TempDir())
	if err := s.EnsureDirs(); err != nil {
		t.Fatal("temporary store initialization failed")
	}
	return s
}

func putJSON(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal("fixture write failed")
	}
}

func fileText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal("fixture read failed")
	}
	return string(b)
}

func decodeFixture[T any](t *testing.T, raw string) T {
	t.Helper()
	var dst T
	if json.Unmarshal([]byte(raw), &dst) != nil {
		t.Fatal("unexpected JSON shape")
	}
	return dst
}

func TestFreshInstall(t *testing.T) {
	s := tempStore(t)
	for range 2 { // Initialization and subsequent reads must agree.
		p, err := s.LoadProfile()
		if err != nil || len(p.Cards) != 0 || len(p.LivingRegions) != 0 || p.ScanIntervalMinutes != 0 ||
			p.Notify.Enabled || p.Notify.DesktopToast || p.LLM.Enabled || p.WealthSync.Enabled {
			t.Fatal("fresh installation must start empty with integrations and scheduling disabled")
		}
		benefits, err := s.LoadRecurring()
		if err != nil || benefits == nil || len(benefits) != 0 {
			t.Fatal("fresh installation must have an empty activity list")
		}
	}
}

func TestLegacyProfileExtensions(t *testing.T) {
	s := tempStore(t)
	const old = `{"v2":{"counter":9007199254740993},"read":42,"notify":{"extra":true},
        "wealth_sync":{"extra":false},"llm":{"extra":[1,2]},
        "cards":[{"id":"a\u0026b","bank":"甲","ext":"a"},{"id":"b","bank":"乙","ext":"b"}]}`
	putJSON(t, s.ProfileFile, old)
	p, err := s.LoadProfile()
	if err != nil || len(p.Cards) != 2 || p.Device != "iPhone" || p.ScanIntervalMinutes != 5 {
		t.Fatal("profile defaults or shape")
	}
	slices.Reverse(p.Cards)
	p.Cards[1].Note = "updated"
	p.Cards = append(p.Cards, model.CardAccount{ID: "new"})
	if _, err = s.SaveProfile(p); err != nil {
		t.Fatal("profile save")
	}
	raw := decodeFixture[object](t, fileText(t, s.ProfileFile))
	if string(raw["read"]) != "42" || string(decodeFixture[object](t, string(raw["v2"]))["counter"]) != "9007199254740993" {
		t.Error("lost top-level extension or integer precision")
	}
	for k, want := range map[string]string{"notify": "true", "wealth_sync": "false", "llm": "[1,2]"} {
		if got := decodeFixture[object](t, string(raw[k])); string(got["extra"]) != want {
			t.Errorf("%s extension changed", k)
		}
	}
	cards := decodeFixture[[]object](t, string(raw["cards"]))
	if len(cards) != 3 || string(cards[0]["ext"]) != `"b"` || string(cards[1]["ext"]) != `"a"` || string(cards[1]["note"]) != `"updated"` || cards[2]["ext"] != nil {
		t.Error("card extension did not follow decoded ID")
	}
	if fileText(t, s.ProfileFile+".bak") != old {
		t.Error("previous profile not backed up exactly")
	}
}

func TestLegacyCardsWithoutIDs(t *testing.T) {
	s := tempStore(t)
	putJSON(t, s.ProfileFile, `{"cards":[{"bank":"甲","region":"南京","tier":"一类","ext":1},{"bank":"甲","region":"苏州","tier":"一类","ext":2}]}`)
	p, err := s.LoadProfile()
	if err != nil || len(p.Cards) != 2 {
		t.Fatal("legacy cards")
	}
	slices.Reverse(p.Cards)
	p.Cards[0].Note = "edited"
	if _, err = s.SaveProfile(p); err != nil {
		t.Fatal("saving legacy cards")
	}
	raw := decodeFixture[object](t, fileText(t, s.ProfileFile))
	cards := decodeFixture[[]object](t, string(raw["cards"]))
	if len(cards) != 2 || string(cards[0]["ext"]) != "2" || string(cards[1]["ext"]) != "1" {
		t.Fatal("legacy card extensions misplaced")
	}
	p.Cards = append(p.Cards, p.Cards[0])
	if _, err = s.SaveProfile(p); err == nil {
		t.Error("ambiguous identity would copy extensions twice")
	}
}

func TestHistoryRoundTrip(t *testing.T) {
	s := tempStore(t)
	putJSON(t, s.ItemsFile, `[{"id":"drop","ext":0},{"id":"a","read":true,"also_seen":["x"],"expires_at":"old","ext":{"large":9007199254740993}},{"id":"b","ext":false}]`)
	items, err := s.LoadItems()
	if err != nil || len(items) != 3 {
		t.Fatal("item load")
	}
	items[1].Read, items[1].ExpiresAt, items[1].AlsoSeen = false, "", nil
	if _, err = s.SaveItems([]model.PromoItem{items[2], {ID: "new"}, items[1]}, 1); err != nil {
		t.Fatal("item save")
	}
	rows := decodeFixture[[]object](t, fileText(t, s.ItemsFile))
	if len(rows) != 3 || string(rows[0]["ext"]) != "false" || rows[1]["ext"] != nil || string(rows[2]["ext"]) != `{"large":9007199254740993}` {
		t.Fatal("item extensions moved, dropped or resurrected")
	}
	for _, key := range []string{"read", "also_seen", "expires_at"} {
		if rows[2][key] != nil {
			t.Errorf("cleared %s restored from history", key)
		}
	}
	putJSON(t, s.RecurringFile, `[{"id":"r","claimed_periods":["2025-11","2025-12"],"read":"legacy","extra":[null]}]`)
	rec, err := s.LoadRecurring()
	if err != nil || len(rec) != 1 {
		t.Fatal("recurring load")
	}
	rec[0].ClaimedPeriods = append(rec[0].ClaimedPeriods, "2026-01")
	if _, err = s.SaveRecurring(rec); err != nil {
		t.Fatal("recurring save")
	}
	rows = decodeFixture[[]object](t, fileText(t, s.RecurringFile))
	if len(rows) != 1 || string(rows[0]["claimed_periods"]) != `["2025-11","2025-12","2026-01"]` || string(rows[0]["read"]) != `"legacy"` || string(rows[0]["extra"]) != `[null]` {
		t.Error("recurring history or extension lost")
	}
	putJSON(t, s.ClaimsFile, `[{"id":"c","source_item_id":"a","status":"pending","also_seen":1,"meta":null}]`)
	claims, err := s.LoadClaims()
	if err != nil || len(claims) != 1 {
		t.Fatal("claim load")
	}
	claims[0].Status = "sold"
	if _, err = s.SaveClaims(claims); err != nil {
		t.Fatal("claim save")
	}
	rows = decodeFixture[[]object](t, fileText(t, s.ClaimsFile))
	if len(rows) != 1 || string(rows[0]["source_item_id"]) != `"a"` || string(rows[0]["status"]) != `"sold"` || string(rows[0]["also_seen"]) != "1" || string(rows[0]["meta"]) != "null" {
		t.Error("claim reference, update or extension lost")
	}
}

func TestInvalidHistoryStopsLoadAndSave(t *testing.T) {
	s := tempStore(t)
	cases := []struct {
		name, path string
		invalid    []string
		load, save func() error
	}{
		{"profile", s.ProfileFile, []string{`[]`, `{"notify":{"enabled":[]}}`, `{"cards":[null]}`}, func() error { _, e := s.LoadProfile(); return e }, func() error { _, e := s.SaveProfile(model.UserProfile{}); return e }},
		{"items", s.ItemsFile, []string{`{}`, `[null]`, `[{"id":"a","read":"yes"}]`, `[{"id":"a"},{"id":"a"}]`}, func() error { _, e := s.LoadItems(); return e }, func() error { _, e := s.SaveItems(nil, 0); return e }},
		{"recurring", s.RecurringFile, []string{`{}`, `[null]`, `[{"id":"r","claimed_periods":{}}]`}, func() error { _, e := s.LoadRecurring(); return e }, func() error { _, e := s.SaveRecurring(nil); return e }},
		{"claims", s.ClaimsFile, []string{`{}`, `[null]`, `[{"id":"c","cost_yuan":[] }]`}, func() error { _, e := s.LoadClaims(); return e }, func() error { _, e := s.SaveClaims(nil); return e }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			backup := "[]"
			if tc.name == "profile" {
				backup = "{}"
			}
			for i, broken := range append(tc.invalid, "null", "[", "") {
				putJSON(t, tc.path, broken)
				putJSON(t, tc.path+".bak", backup)
				if tc.load() == nil {
					t.Errorf("case %d: invalid file loaded", i)
				}
				if tc.save() == nil || fileText(t, tc.path) != broken || fileText(t, tc.path+".bak") != backup {
					t.Errorf("case %d: invalid file or backup overwritten", i)
				}
			}
			if os.Remove(tc.path) != nil {
				t.Fatal("fixture removal")
			}
			if tc.load() == nil || tc.save() == nil || fileText(t, tc.path+".bak") != backup {
				t.Error("missing primary with valid backup silently reinitialized")
			}
			if _, err := os.Stat(tc.path); !os.IsNotExist(err) {
				t.Error("primary recreated")
			}
		})
	}
}

func TestBackupFailureLeavesPrimaryAndCacheUntouched(t *testing.T) {
	s := tempStore(t)
	const old = `[{"id":"old"}]`
	putJSON(t, s.ItemsFile, old)
	if _, err := s.LoadItems(); err != nil {
		t.Fatal("prime cache")
	}
	if os.Mkdir(s.ItemsFile+".bak", 0700) != nil {
		t.Fatal("create backup conflict")
	}
	if _, err := s.SaveItems([]model.PromoItem{{ID: "new"}}, 0); err == nil {
		t.Error("backup failure reported as success")
	}
	items, err := s.LoadItems()
	if err != nil || len(items) != 1 || items[0].ID != "old" || fileText(t, s.ItemsFile) != old {
		t.Error("failed write changed history")
	}
	if temp, err := filepath.Glob(filepath.Join(s.DataDir, "*.tmp")); err != nil || len(temp) > 0 {
		t.Error("temporary files leaked")
	}
}
