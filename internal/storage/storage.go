package storage

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"promo-radar/internal/model"
)

const maxCronLogLines = 300

// Store manages thread-safe atomic JSON persistence in data/ and inbox/.
type Store struct {
	BaseDir        string
	DataDir        string
	InboxDir       string
	ProfileFile    string
	ItemsFile      string
	RecurringFile  string
	ClaimsFile     string
	CronStatusFile string
	CronLogFile    string
	mu             sync.Mutex
	dirsReady      bool
	itemCache      []model.PromoItem
	itemStat       os.FileInfo
}

// New constructs a Store rooted at baseDir.
func New(baseDir string) *Store {
	dataDir := filepath.Join(baseDir, "data")
	inboxDir := filepath.Join(baseDir, "inbox")
	return &Store{
		BaseDir:        baseDir,
		DataDir:        dataDir,
		InboxDir:       inboxDir,
		ProfileFile:    filepath.Join(dataDir, "profile.json"),
		ItemsFile:      filepath.Join(dataDir, "items.json"),
		RecurringFile:  filepath.Join(dataDir, "recurring.json"),
		ClaimsFile:     filepath.Join(dataDir, "claims.json"),
		CronStatusFile: filepath.Join(dataDir, "cron_status.json"),
		CronLogFile:    filepath.Join(dataDir, "cron.log"),
	}
}

// EnsureDirs creates data/ and inbox/ if missing.
func (s *Store) EnsureDirs() error {
	if s.dirsReady {
		return nil
	}
	if err := os.MkdirAll(s.DataDir, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(s.InboxDir, 0o755); err != nil {
		return err
	}
	s.dirsReady = true
	return nil
}

func atomicWriteJSON[T any](s *Store, path string, v T) error {
	if err := validateHistory(v); err != nil {
		return err
	}
	if err := s.EnsureDirs(); err != nil {
		return err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}

	if path != s.CronStatusFile {
		previous, err := os.ReadFile(path)
		if err == nil {
			var prior T
			if err := decodeHistory(previous, &prior); err != nil {
				return err
			}
			next, err := retainFields(previous, buf.Bytes(), v)
			if err != nil {
				return err
			}
			if bytes.Equal(previous, next) {
				return nil
			}
			if err := replaceFile(path+".bak", previous); err != nil {
				return err
			}
			return replaceFile(path, next)
		}
		if !os.IsNotExist(err) {
			return err
		}
		if _, err := os.Stat(path + ".bak"); !os.IsNotExist(err) {
			return errInvalidData
		}
	}
	return replaceFile(path, buf.Bytes())
}

func replaceFile(path string, raw []byte) error {
	stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	tmp, err := os.CreateTemp(filepath.Dir(path), stem+"_*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// DefaultProfile starts a new installation without a preconfigured wallet or scheduler.
func DefaultProfile() model.UserProfile {
	prof := model.UserProfile{
		Device:        "iPhone",
		LivingRegions: []string{},
		Platforms: []string{
			"微信立减金", "云闪付", "支付宝", "数字人民币", "中国移动", "京东", "美团",
		},
		Cards:               []model.CardAccount{},
		MinAmount:           0.0,
		BlockedKeywords:     []string{"出券", "收券", "收货", "求购", "代抢", "拉人头", "助农"},
		ScanIntervalMinutes: 0,
		Notify: model.NotifyConfig{
			Enabled:       false,
			Channel:       "none",
			EndpointOrKey: "",
			MinPushAmount: 5.0,
			DesktopToast:  true,
		},
		LLM: model.LlmConfig{
			Enabled: false,
			BaseURL: "https://api.openai.com/v1",
			APIKey:  "",
			Model:   "gpt-4o-mini",
		},
		WealthSync: model.WealthSyncConfig{
			Enabled:  false,
			BaseURL:  "",
			Username: "",
			Password: "",
			AutoSync: true,
		},
	}
	prof.Normalize()
	return prof
}

// DefaultRecurring starts with no activities. Existing files are loaded unchanged.
func DefaultRecurring() []model.RecurringBenefit {
	return []model.RecurringBenefit{}
}

// LoadProfile reads profile.json or initializes it with defaults.
func (s *Store) LoadProfile() (model.UserProfile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.EnsureDirs(); err != nil {
		return model.UserProfile{}, err
	}
	raw, err := os.ReadFile(s.ProfileFile)
	if os.IsNotExist(err) {
		prof := DefaultProfile()
		if werr := atomicWriteJSON(s, s.ProfileFile, prof); werr != nil {
			return prof, werr
		}
		return prof, nil
	}
	if err != nil {
		return model.UserProfile{}, err
	}
	// Start with defaults so omitted fields keep Pydantic defaults
	prof := model.UserProfile{
		Device:              "iPhone",
		LivingRegions:       []string{},
		Platforms:           []string{"微信立减金", "云闪付", "支付宝", "数字人民币", "中国移动", "京东", "美团"},
		Cards:               []model.CardAccount{},
		BlockedKeywords:     []string{"出券", "收券", "收货", "求购", "代抢", "拉人头", "助农"},
		ScanIntervalMinutes: 5,
		Notify: model.NotifyConfig{
			Channel:       "none",
			MinPushAmount: 5.0,
			DesktopToast:  true,
		},
		LLM: model.LlmConfig{
			BaseURL: "https://api.openai.com/v1",
			Model:   "gpt-4o-mini",
		},
		WealthSync: model.WealthSyncConfig{
			AutoSync: true,
		},
	}
	if err := decodeHistory(raw, &prof); err != nil {
		return model.UserProfile{}, err
	}
	prof.Normalize()
	return prof, nil
}

// SaveProfile atomically writes profile.json.
func (s *Store) SaveProfile(profile model.UserProfile) (model.UserProfile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	profile.Normalize()
	if err := atomicWriteJSON(s, s.ProfileFile, profile); err != nil {
		return profile, err
	}
	return profile, nil
}

// LoadItems reads items.json or initializes an empty slice.
func (s *Store) loadItemsLocked() ([]model.PromoItem, error) {
	if err := s.EnsureDirs(); err != nil {
		return nil, err
	}
	// Stat the open handle, not the path. On Windows a path-based FileInfo
	// can defer looking up the file identity until after it has been replaced.
	file, err := os.Open(s.ItemsFile)
	if os.IsNotExist(err) {
		empty := []model.PromoItem{}
		if werr := atomicWriteJSON(s, s.ItemsFile, empty); werr != nil {
			return empty, werr
		}
		s.itemCache = empty
		s.itemStat, _ = os.Stat(s.ItemsFile)
		return empty, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if s.itemStat != nil && os.SameFile(info, s.itemStat) && info.Size() == s.itemStat.Size() && info.ModTime().Equal(s.itemStat.ModTime()) {
		return s.itemCache, nil
	}
	raw, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}
	var items []model.PromoItem
	if err := decodeHistory(raw, &items); err != nil {
		return nil, err
	}
	for i := range items {
		items[i].Normalize()
	}
	s.itemStat, s.itemCache = info, items
	return items, nil
}

func (s *Store) LoadItems() ([]model.PromoItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.loadItemsLocked()
	if err != nil {
		return nil, err
	}
	return cloneItems(items), nil
}

// LoadItemsReadOnly returns a read-only view of cached items for hot read paths like dashboard serialization.
// Callers must not mutate the returned slice or its elements.
func (s *Store) LoadItemsReadOnly() ([]model.PromoItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadItemsLocked()
}

// SaveItems keeps the entire history. The old limit argument is accepted for compatibility.
func (s *Store) SaveItems(items []model.PromoItem, _ int) ([]model.PromoItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if items == nil {
		items = []model.PromoItem{}
	}
	for i := range items {
		items[i].Normalize()
	}
	if err := atomicWriteJSON(s, s.ItemsFile, items); err != nil {
		return nil, err
	}
	s.itemCache = cloneItems(items)
	s.itemStat, _ = os.Stat(s.ItemsFile)
	return items, nil
}

// LoadRecurring reads recurring.json or initializes defaults.
func (s *Store) LoadRecurring() ([]model.RecurringBenefit, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.EnsureDirs(); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(s.RecurringFile)
	if os.IsNotExist(err) {
		items := DefaultRecurring()
		if werr := atomicWriteJSON(s, s.RecurringFile, items); werr != nil {
			return items, werr
		}
		return items, nil
	}
	if err != nil {
		return nil, err
	}
	var items []model.RecurringBenefit
	if err := decodeHistory(raw, &items); err != nil {
		return nil, err
	}
	for i := range items {
		items[i].Normalize()
	}
	return items, nil
}

// SaveRecurring atomically writes recurring.json.
func (s *Store) SaveRecurring(benefits []model.RecurringBenefit) ([]model.RecurringBenefit, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if benefits == nil {
		benefits = []model.RecurringBenefit{}
	}
	for i := range benefits {
		benefits[i].Normalize()
	}
	if err := atomicWriteJSON(s, s.RecurringFile, benefits); err != nil {
		return benefits, err
	}
	return benefits, nil
}

// LoadClaims reads claims.json or initializes an empty slice.
func (s *Store) LoadClaims() ([]model.ClaimRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.EnsureDirs(); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(s.ClaimsFile)
	if os.IsNotExist(err) {
		empty := []model.ClaimRecord{}
		if werr := atomicWriteJSON(s, s.ClaimsFile, empty); werr != nil {
			return empty, werr
		}
		return empty, nil
	}
	if err != nil {
		return nil, err
	}
	var claims []model.ClaimRecord
	if err := decodeHistory(raw, &claims); err != nil {
		return nil, err
	}
	for i := range claims {
		claims[i].Normalize()
	}
	return claims, nil
}

// SaveClaims atomically writes claims.json.
func (s *Store) SaveClaims(claims []model.ClaimRecord) ([]model.ClaimRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if claims == nil {
		claims = []model.ClaimRecord{}
	}
	for i := range claims {
		claims[i].Normalize()
	}
	if err := atomicWriteJSON(s, s.ClaimsFile, claims); err != nil {
		return claims, err
	}
	return claims, nil
}

// WriteCronStatus atomically writes data/cron_status.json.
func (s *Store) WriteCronStatus(payload any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return atomicWriteJSON(s, s.CronStatusFile, payload)
}

// AppendCronLog appends a timestamped line to data/cron.log, keeping the last 300 lines.
func (s *Store) AppendCronLog(line string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.EnsureDirs(); err != nil {
		return err
	}
	ts := time.Now().Format("2006-01-02 15:04:05")
	entry := "[" + ts + "] " + line

	var lines []string
	if raw, err := os.ReadFile(s.CronLogFile); err == nil {
		for _, l := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
			if l != "" {
				lines = append(lines, l)
			}
		}
	}
	lines = append(lines, entry)
	if len(lines) > maxCronLogLines {
		lines = lines[len(lines)-maxCronLogLines:]
	}
	content := strings.Join(lines, "\n") + "\n"
	return os.WriteFile(s.CronLogFile, []byte(content), 0o644)
}
