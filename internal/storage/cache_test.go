package storage

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"

	"promo-radar/internal/model"
)

func TestItemCacheIsolatedAndInvalidated(t *testing.T) {
	s := tempStore(t)
	const first = `[{"id":"a","images":["a"],"also_seen":["b"],"also_seen_ids":["j"],"reasons":["c"],"warnings":["d"],"matched_cards":["e"],"detected_banks":["f"],"detected_platforms":["g"],"detected_regions":["h"],"sub_tags":["i"],"estimated_amount":5}]`
	putJSON(t, s.ItemsFile, first)
	want := decodeFixture[[]model.PromoItem](t, first)
	want[0].Normalize()
	for range 3 {
		got, err := s.LoadItems()
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatal("cached data shares mutable fields with a caller")
		}
		it := &got[0]
		it.ID = "mutated"
		*it.EstimatedAmount = 99
		for _, field := range [][]string{it.Images, it.AlsoSeen, it.AlsoSeenIDs, it.Reasons, it.Warnings, it.MatchedCards, it.DetectedBanks, it.DetectedPlatforms, it.DetectedRegions, it.SubTags} {
			field[0] = "mutated"
		}
	}
	info, err := os.Stat(s.ItemsFile)
	if err != nil {
		t.Fatal("stat")
	}
	next := []byte(strings.Replace(first, `"id":"a"`, `"id":"b"`, 1))
	if err = replaceFile(s.ItemsFile, next); err != nil {
		t.Fatal("external replacement")
	}
	if err = os.Chtimes(s.ItemsFile, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal("restore timestamp")
	}
	got, err := s.LoadItems()
	if err != nil || len(got) != 1 || got[0].ID != "b" {
		t.Fatal("same size and timestamp replacement reused old snapshot")
	}
	putJSON(t, s.ItemsFile, "[")
	if _, err = s.LoadItems(); err == nil {
		t.Error("corruption hidden by cached snapshot")
	}
}

func TestColdCacheDetectsReplacement(t *testing.T) {
	s := tempStore(t)
	putJSON(t, s.ItemsFile, `[{"id":"a"}]`)
	if _, err := s.LoadItems(); err != nil {
		t.Fatal("cold read")
	}
	stamp := s.itemStat.ModTime()
	if err := replaceFile(s.ItemsFile, []byte(`[{"id":"b"}]`)); err != nil {
		t.Fatal("replace")
	}
	if os.Chtimes(s.ItemsFile, stamp, stamp) != nil {
		t.Fatal("restore timestamp")
	}
	rows, err := s.LoadItems()
	if err != nil || len(rows) != 1 || rows[0].ID != "b" {
		t.Fatal("first cache hit accepted a different file")
	}
}

func TestCacheDetectsReplacementImmediatelyAfterSave(t *testing.T) {
	s := tempStore(t)
	if _, err := s.SaveItems([]model.PromoItem{{ID: "old"}}, 0); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(s.ItemsFile)
	if err != nil {
		t.Fatal(err)
	}
	next := strings.Replace(fileText(t, s.ItemsFile), `"old"`, `"new"`, 1)
	if err := replaceFile(s.ItemsFile, []byte(next)); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(s.ItemsFile, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	rows, err := s.LoadItemsReadOnly()
	if err != nil || len(rows) != 1 || rows[0].ID != "new" {
		t.Fatal("first read after save returned the replaced file")
	}
}

func TestItemsRetainFullHistoryAndPreviousVersion(t *testing.T) {
	s := tempStore(t)
	rows := make([]model.PromoItem, 2017)
	for i := range rows {
		rows[i].ID = fmt.Sprintf("row-%04d", i)
	}
	if saved, err := s.SaveItems(rows, 2000); err != nil || len(saved) != len(rows) {
		t.Fatal("save truncated history")
	}
	before := fileText(t, s.ItemsFile)
	loaded, err := s.LoadItems()
	if err != nil || !reflect.DeepEqual(rows, loaded) {
		t.Fatal("history changed on reload")
	}
	loaded[2000].Read = true
	if _, err = s.SaveItems(loaded, 1); err != nil {
		t.Fatal("update failed")
	}
	if fileText(t, s.ItemsFile+".bak") != before {
		t.Fatal("backup mismatch")
	}
	loaded[2000].Read = false
	fresh, err := s.LoadItems()
	if err != nil || len(fresh) != len(rows) || !fresh[2000].Read || fresh[2016].ID != rows[2016].ID {
		t.Fatal("history truncated or stale after save")
	}
	if _, err = s.SaveItems(fresh, 0); err != nil || fileText(t, s.ItemsFile+".bak") != before {
		t.Error("identical save displaced last distinct backup")
	}
}

func TestDashboardReadsOneCommit(t *testing.T) {
	s := tempStore(t)
	if _, err := s.LoadDashboard(); err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	group.Go(func() {
		p := DefaultProfile()
		for i := 1; i <= 15; i++ {
			p.MinAmount = float64(i)
			if err := s.SaveProfileAndItems(p, []model.PromoItem{{ID: "sample", Score: i}}); err != nil {
				t.Error(err)
				return
			}
		}
	})
	for range 30 {
		snap, err := s.LoadDashboard()
		if err != nil {
			t.Error(err)
			break
		}
		if len(snap.Items) == 0 && snap.Profile.MinAmount == 0 {
			continue
		}
		if len(snap.Items) != 1 || float64(snap.Items[0].Score) != snap.Profile.MinAmount {
			t.Error("read across two commits")
			break
		}
	}
	group.Wait()
}

func TestConcurrentStoreSnapshots(t *testing.T) {
	s := tempStore(t)
	if _, err := s.SaveItems([]model.PromoItem{{ID: "initial", Images: []string{"initial"}}}, 0); err != nil {
		t.Fatal("initial snapshot")
	}
	var group sync.WaitGroup
	start := make(chan struct{})
	for n := range 8 {
		group.Go(func() {
			<-start
			for i := range 6 {
				if n%2 == 0 {
					id := fmt.Sprintf("%d-%d", n, i)
					if _, err := s.SaveItems([]model.PromoItem{{ID: id, Images: []string{id}}}, 0); err != nil {
						t.Error("save failed")
						return
					}
				} else {
					got, err := s.LoadItems()
					if err != nil || len(got) != 1 || len(got[0].Images) != 1 || got[0].ID != got[0].Images[0] {
						t.Error("partial or shared snapshot")
						return
					}
					got[0].Images[0] = "mutated"
				}
			}
		})
	}
	close(start)
	group.Wait()
	for _, path := range []string{s.ItemsFile, s.ItemsFile + ".bak"} {
		rows := decodeFixture[[]model.PromoItem](t, fileText(t, path))
		if len(rows) != 1 || len(rows[0].Images) != 1 || rows[0].ID != rows[0].Images[0] {
			t.Error("inconsistent persisted version")
		}
	}
}
