package model

// CardAccount represents a user's bank card or account in the 3D matrix.
type CardAccount struct {
	ID       string `json:"id"`
	Bank     string `json:"bank"`
	Region   string `json:"region"`
	Province string `json:"province"`
	Tier     string `json:"tier"`
	Note     string `json:"note"`
}

// NotifyConfig configures external push channels and Windows desktop toast.
type NotifyConfig struct {
	Language      string  `json:"language,omitempty"` // Empty keeps legacy Chinese notifications.
	Enabled       bool    `json:"enabled"`
	Channel       string  `json:"channel"`
	EndpointOrKey string  `json:"endpoint_or_key"`
	MinPushAmount float64 `json:"min_push_amount"`
	DesktopToast  bool    `json:"desktop_toast"`
}

// LlmConfig configures optional OpenAI-compatible refinement.
type LlmConfig struct {
	Enabled bool   `json:"enabled"`
	BaseURL string `json:"base_url"`
	APIKey  string `json:"api_key"`
	Model   string `json:"model"`
}

// WealthSyncConfig configures syncing claim records to Personal Wealth.
type WealthSyncConfig struct {
	Enabled  bool   `json:"enabled"`
	BaseURL  string `json:"base_url"`
	Username string `json:"username"`
	Password string `json:"password"`
	AutoSync bool   `json:"auto_sync"`
}

// UserProfile stores user device, regions, platforms, cards, and integrations.
type UserProfile struct {
	Device              string           `json:"device"`
	LivingRegions       []string         `json:"living_regions"`
	Platforms           []string         `json:"platforms"`
	Cards               []CardAccount    `json:"cards"`
	MinAmount           float64          `json:"min_amount"`
	BlockedKeywords     []string         `json:"blocked_keywords"`
	ScanIntervalMinutes int              `json:"scan_interval_minutes"`
	Notify              NotifyConfig     `json:"notify"`
	LLM                 LlmConfig        `json:"llm"`
	WealthSync          WealthSyncConfig `json:"wealth_sync"`
}

// Normalize ensures non-nil slices and Pydantic-compatible defaults.
func (p *UserProfile) Normalize() {
	if p.Device == "" {
		p.Device = "iPhone"
	}
	if p.LivingRegions == nil {
		p.LivingRegions = []string{}
	}
	if p.Platforms == nil {
		p.Platforms = []string{}
	}
	if p.Cards == nil {
		p.Cards = []CardAccount{}
	}
	if p.BlockedKeywords == nil {
		p.BlockedKeywords = []string{}
	}
	if p.Notify.Channel == "" {
		p.Notify.Channel = "none"
	}
	if p.LLM.BaseURL == "" {
		p.LLM.BaseURL = "https://api.openai.com/v1"
	}
	if p.LLM.Model == "" {
		p.LLM.Model = "gpt-4o-mini"
	}
}

// PromoItem represents a crawled or ingested promo post after 3D evaluation.
type PromoItem struct {
	ID                  string   `json:"id"`
	Source              string   `json:"source"`
	SourceLabel         string   `json:"source_label"`
	TID                 string   `json:"tid"`
	Title               string   `json:"title"`
	Body                string   `json:"body"`
	URL                 string   `json:"url"`
	Author              string   `json:"author"`
	PublishedAt         string   `json:"published_at"`
	FetchedAt           string   `json:"fetched_at"`
	Views               int      `json:"views"`
	Replies             int      `json:"replies"`
	Images              []string `json:"images"`
	Verdict             string   `json:"verdict"`
	Category            string   `json:"category"`
	UnheldReasonTag     string   `json:"unheld_reason_tag"`
	SubTags             []string `json:"sub_tags"`
	Score               int      `json:"score"`
	Reasons             []string `json:"reasons"`
	Warnings            []string `json:"warnings"`
	MatchedCards        []string `json:"matched_cards"`
	DetectedBanks       []string `json:"detected_banks"`
	DetectedPlatforms   []string `json:"detected_platforms"`
	DetectedRegions     []string `json:"detected_regions"`
	EstimatedAmount     *float64 `json:"estimated_amount"`
	Recurrence          string   `json:"recurrence"`
	SuggestedPath       string   `json:"suggested_path"`
	DedupKey            string   `json:"dedup_key"`
	PromotedToRecurring bool     `json:"promoted_to_recurring"`
	Pushed              bool     `json:"pushed"`
	ExpiresAt           string   `json:"expires_at,omitempty"`
	Read                bool     `json:"read,omitempty"`
	AlsoSeen            []string `json:"also_seen,omitempty"`
	AlsoSeenIDs         []string `json:"also_seen_ids,omitempty"`
}

// Normalize ensures non-nil slices and default strings on PromoItem.
func (it *PromoItem) Normalize() {
	if it.Source == "" {
		it.Source = "manual"
	}
	if it.SourceLabel == "" {
		it.SourceLabel = "手动投喂"
	}
	if it.Images == nil {
		it.Images = []string{}
	}
	if it.Verdict == "" {
		it.Verdict = "maybe"
	}
	if it.Category == "" {
		it.Category = "other"
	}
	if it.SubTags == nil {
		it.SubTags = []string{}
	}
	if it.Score == 0 {
		it.Score = 3
	}
	if it.Reasons == nil {
		it.Reasons = []string{}
	}
	if it.Warnings == nil {
		it.Warnings = []string{}
	}
	if it.MatchedCards == nil {
		it.MatchedCards = []string{}
	}
	if it.DetectedBanks == nil {
		it.DetectedBanks = []string{}
	}
	if it.DetectedPlatforms == nil {
		it.DetectedPlatforms = []string{}
	}
	if it.DetectedRegions == nil {
		it.DetectedRegions = []string{}
	}
	if it.Recurrence == "" {
		it.Recurrence = "flash"
	}
}

// RecurringBenefit represents a monthly/weekly/daily recurring benefit ledger item.
type RecurringBenefit struct {
	ID                 string   `json:"id"`
	Title              string   `json:"title"`
	BankOrPlatform     string   `json:"bank_or_platform"`
	Region             string   `json:"region"`
	RequiredTier       string   `json:"required_tier"`
	Cycle              string   `json:"cycle"`
	RefreshDay         string   `json:"refresh_day"`
	ReminderDayOfMonth *int     `json:"reminder_day_of_month"`
	ReminderWeekday    *string  `json:"reminder_weekday"`
	EstimatedValue     float64  `json:"estimated_value"`
	ThresholdDesc      string   `json:"threshold_desc"`
	ClaimPath          string   `json:"claim_path"`
	Notes              string   `json:"notes"`
	Status             string   `json:"status"`
	LastVerified       string   `json:"last_verified"`
	ClaimedPeriods     []string `json:"claimed_periods"`
	SourceURL          string   `json:"source_url"`
	SourceItemID       string   `json:"source_item_id,omitempty"`
}

// Normalize ensures non-nil slices and default values on RecurringBenefit.
func (b *RecurringBenefit) Normalize() {
	if b.Region == "" {
		b.Region = "全国"
	}
	if b.RequiredTier == "" {
		b.RequiredTier = "不限"
	}
	if b.Cycle == "" {
		b.Cycle = "monthly"
	}
	if b.RefreshDay == "" {
		b.RefreshDay = "每月1日"
	}
	if b.Status == "" {
		b.Status = "active"
	}
	if b.ClaimedPeriods == nil {
		b.ClaimedPeriods = []string{}
	}
}

// IngestTextRequest is the payload for POST /api/ingest.
type IngestTextRequest struct {
	Text          string `json:"text"`
	Source        string `json:"source"`
	SourceLabel   string `json:"source_label"`
	Author        string `json:"author"`
	SplitMessages *bool  `json:"split_messages"`
}

// PromoteRequest is the optional payload for POST /api/items/{id}/promote.
type PromoteRequest struct {
	Cycle              string   `json:"cycle"`
	RefreshDay         string   `json:"refresh_day"`
	ReminderDayOfMonth *int     `json:"reminder_day_of_month"`
	ReminderWeekday    *string  `json:"reminder_weekday"`
	EstimatedValue     *float64 `json:"estimated_value"`
	ClaimPath          *string  `json:"claim_path"`
	Notes              string   `json:"notes"`
}

// ClaimRecord tracks a claimed wool/promo record and its Personal Wealth sync status.
type ClaimRecord struct {
	ID               string  `json:"id"`
	RecordDate       string  `json:"record_date"`
	Title            string  `json:"title"`
	BankOrPlatform   string  `json:"bank_or_platform"`
	Category         string  `json:"category"`
	WoolType         string  `json:"wool_type"`
	Status           string  `json:"status"`
	CostYuan         float64 `json:"cost_yuan"`
	FaceValueYuan    float64 `json:"face_value_yuan"`
	ActualIncomeYuan float64 `json:"actual_income_yuan"`
	Note             string  `json:"note"`
	SourceItemID     string  `json:"source_item_id"`
	SourceURL        string  `json:"source_url"`
	CreatedAt        string  `json:"created_at"`
	WealthSyncID     *int    `json:"wealth_sync_id"`
	WealthSyncStatus string  `json:"wealth_sync_status"`
	WealthSyncError  string  `json:"wealth_sync_error"`
}

// Normalize ensures Pydantic-compatible defaults on ClaimRecord.
func (c *ClaimRecord) Normalize() {
	if c.BankOrPlatform == "" {
		c.BankOrPlatform = "通用"
	}
	if c.Category == "" {
		c.Category = "bank"
	}
	if c.WoolType == "" {
		c.WoolType = "instant_discount"
	}
	if c.Status == "" {
		c.Status = "sold"
	}
	if c.WealthSyncStatus == "" {
		c.WealthSyncStatus = "unsynced"
	}
}

// WealthSyncTestRequest is the optional payload for POST /api/wealth-sync/test.
type WealthSyncTestRequest struct {
	BaseURL  *string `json:"base_url"`
	Username *string `json:"username"`
	Password *string `json:"password"`
}

// ClaimSettleRequest is the optional payload for POST /api/claims/{id}/settle.
type ClaimSettleRequest struct {
	ActualIncomeYuan *float64 `json:"actual_income_yuan"`
}

// ScheduleRequest is the payload for POST /api/schedule.
type ScheduleRequest struct {
	IntervalMinutes int `json:"interval_minutes"`
}

// ScanInfo describes background auto-scan scheduler status.
type ScanInfo struct {
	Stage           string   `json:"stage"`
	Owner           string   `json:"owner,omitempty"`
	LastScanAt      *string  `json:"last_scan_at"`
	NextScanAt      *string  `json:"next_scan_at"`
	IntervalMinutes int      `json:"interval_minutes"`
	IsNightMode     bool     `json:"is_night_mode"`
	Running         bool     `json:"running"`
	FetchedThreads  int      `json:"fetched_threads"`
	NewCount        int      `json:"new_count"`
	Errors          []string `json:"errors"`
}

// BankBreakdown aggregates realized and pending wool income per bank/platform.
type BankBreakdown struct {
	Bank            string  `json:"bank"`
	Count           int     `json:"count"`
	RealizedYuan    float64 `json:"realized_yuan"`
	PendingFaceYuan float64 `json:"pending_face_yuan"`
}

// ClaimsSummary aggregates monthly and total wool claims.
type ClaimsSummary struct {
	Month                string          `json:"month"`
	MonthRealizedYuan    float64         `json:"month_realized_yuan"`
	MonthPendingFaceYuan float64         `json:"month_pending_face_yuan"`
	MonthCount           int             `json:"month_count"`
	TotalRealizedYuan    float64         `json:"total_realized_yuan"`
	TotalPendingFaceYuan float64         `json:"total_pending_face_yuan"`
	TotalCount           int             `json:"total_count"`
	UnsyncedCount        int             `json:"unsynced_count"`
	AvailableMonths      []string        `json:"available_months"`
	BankBreakdown        []BankBreakdown `json:"bank_breakdown"`
}

// UnheldBankStat aggregates unheld bank opportunities for card-application reference.
type UnheldBankStat struct {
	Bank        string   `json:"bank"`
	Count       int      `json:"count"`
	TotalAmount float64  `json:"total_amount"`
	Regions     []string `json:"regions"`
	Tag         string   `json:"tag"`
}
