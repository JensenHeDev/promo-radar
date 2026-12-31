package wealth

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"promo-radar/internal/model"
)

// SyncResult represents the outcome of a Personal Wealth API operation.
type SyncResult struct {
	OK       bool
	RemoteID *int
	Error    string
	Username string
	Message  string
}

// Client syncs ClaimRecord entries with a Personal Wealth server.
type Client struct {
	httpClient  *http.Client
	mu          sync.Mutex
	cookieCache map[string]string
}

// NewClient creates a WealthSync Client. If httpClient is nil, a 15s default client is used.
func NewClient(httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &Client{
		httpClient:  httpClient,
		cookieCache: make(map[string]string),
	}
}

func normalizeBaseURL(raw string) (string, error) {
	cleaned := strings.TrimRight(strings.TrimSpace(raw), "/")
	u, err := url.Parse(cleaned)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("云端地址需以 http:// 或 https:// 开头")
	}
	return cleaned, nil
}

func readReply(body io.Reader) ([]byte, error) {
	const maxReply = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(body, maxReply+1))
	if err != nil || len(raw) > maxReply {
		return nil, errors.New("读取同步响应失败")
	}
	return raw, nil
}

// Existing servers may acknowledge an update/delete with an empty 200.
// If a body is provided, reject corrupt responses and explicit failures.
func acknowledged(body []byte) bool {
	if len(bytes.TrimSpace(body)) == 0 {
		return true
	}
	var result struct {
		OK    *bool  `json:"ok"`
		Error string `json:"error"`
	}
	return json.Unmarshal(body, &result) == nil && (result.OK == nil || *result.OK) && result.Error == ""
}

func extractError(status int, body []byte) string {
	var data map[string]any
	if err := json.Unmarshal(body, &data); err == nil {
		if msg, ok := data["error"].(string); ok && msg != "" {
			return msg
		}
	}
	return fmt.Sprintf("HTTP %d", status)
}

func truncRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

// ClaimToWealthPayload converts a ClaimRecord into Personal Wealth's /api/wool-records payload.
func ClaimToWealthPayload(claim model.ClaimRecord) map[string]any {
	bank := strings.TrimSpace(claim.BankOrPlatform)
	title := strings.TrimSpace(claim.Title)
	var itemName string
	if bank != "" && bank != "通用" && !strings.Contains(title, bank) {
		itemName = truncRunes(bank+" · "+title, 80)
	} else {
		itemName = truncRunes(title, 80)
	}

	noteBase := strings.TrimSpace(claim.Note)
	note := noteBase
	if !strings.Contains(noteBase, "[线报雷达]") {
		if noteBase != "" {
			note = noteBase + " [线报雷达]"
		} else {
			note = "[线报雷达]"
		}
	}

	cost := model.Money(math.Max(0, claim.CostYuan))
	face := model.Money(math.Max(0, claim.FaceValueYuan))
	actual := 0.0
	if claim.Status == "sold" {
		actual = model.Money(math.Max(0, claim.ActualIncomeYuan))
	}

	return map[string]any{
		"record_date":        claim.RecordDate,
		"item_name":          itemName,
		"type":               claim.WoolType,
		"status":             claim.Status,
		"cost_yuan":          cost,
		"face_value_yuan":    face,
		"actual_income_yuan": actual,
		"note":               note,
	}
}

func cacheKey(base, username string) string {
	return base + "\x00" + strings.TrimSpace(username)
}

func (c *Client) login(base string, cfg model.WealthSyncConfig) (string, error) {
	user := strings.TrimSpace(cfg.Username)
	if user == "" || cfg.Password == "" {
		return "", errors.New("请先填写云端个人资产管理账号和密码")
	}
	payload, _ := json.Marshal(map[string]string{
		"username": user,
		"password": cfg.Password,
	})
	req, err := http.NewRequest(http.MethodPost, base+"/api/auth/login", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "PersonalWealth")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := readReply(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("登录失败: %s", extractError(resp.StatusCode, body))
	}

	token := ""
	for _, ck := range resp.Cookies() {
		if ck.Name == "pw_session" && ck.Value != "" {
			token = ck.Value
			break
		}
	}
	if token == "" {
		for _, sc := range resp.Header.Values("Set-Cookie") {
			if strings.HasPrefix(sc, "pw_session=") {
				part := strings.SplitN(sc, ";", 2)[0]
				token = strings.TrimPrefix(part, "pw_session=")
				break
			}
		}
	}
	if token == "" {
		return "", errors.New("登录成功但未收到 pw_session 会话 Cookie")
	}

	c.mu.Lock()
	c.cookieCache[cacheKey(base, user)] = token
	c.mu.Unlock()
	return token, nil
}

func (c *Client) requestAuthed(cfg model.WealthSyncConfig, method, path string, jsonBody map[string]any) (int, []byte, error) {
	base, err := normalizeBaseURL(cfg.BaseURL)
	if err != nil {
		return 0, nil, err
	}
	key := cacheKey(base, cfg.Username)

	c.mu.Lock()
	token := c.cookieCache[key]
	c.mu.Unlock()

	if token == "" {
		token, err = c.login(base, cfg)
		if err != nil {
			return 0, nil, err
		}
	}

	doReq := func(tok string) (int, []byte, error) {
		var bodyReader io.Reader
		if jsonBody != nil {
			b, _ := json.Marshal(jsonBody)
			bodyReader = bytes.NewReader(b)
		}
		req, rerr := http.NewRequest(method, base+path, bodyReader)
		if rerr != nil {
			return 0, nil, rerr
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Requested-With", "PersonalWealth")
		req.Header.Set("Cookie", "pw_session="+tok)
		resp, derr := c.httpClient.Do(req)
		if derr != nil {
			return 0, nil, derr
		}
		defer resp.Body.Close()
		rb, err := readReply(resp.Body)
		return resp.StatusCode, rb, err
	}

	status, rb, err := doReq(token)
	if err != nil {
		return 0, nil, err
	}
	if status == http.StatusUnauthorized {
		c.mu.Lock()
		delete(c.cookieCache, key)
		c.mu.Unlock()
		token, err = c.login(base, cfg)
		if err != nil {
			return 0, nil, err
		}
		return doReq(token)
	}
	return status, rb, nil
}

// ClearCache clears cached session cookies (primarily for testing).
func (c *Client) ClearCache() {
	c.mu.Lock()
	c.cookieCache = make(map[string]string)
	c.mu.Unlock()
}

// SetCachedCookie injects a cached cookie (primarily for testing).
func (c *Client) SetCachedCookie(baseURL, username, token string) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	c.mu.Lock()
	c.cookieCache[cacheKey(base, username)] = token
	c.mu.Unlock()
}

// GetCachedCookie reads a cached cookie (primarily for testing).
func (c *Client) GetCachedCookie(baseURL, username string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cookieCache[cacheKey(base, username)]
}

// TestConnection verifies login credentials against Personal Wealth.
func (c *Client) TestConnection(cfg model.WealthSyncConfig) SyncResult {
	user := strings.TrimSpace(cfg.Username)
	base, err := normalizeBaseURL(cfg.BaseURL)
	if err != nil {
		return SyncResult{OK: false, Username: user, Message: err.Error()}
	}
	c.mu.Lock()
	delete(c.cookieCache, cacheKey(base, user))
	c.mu.Unlock()

	if _, err := c.login(base, cfg); err != nil {
		return SyncResult{OK: false, Username: user, Message: err.Error()}
	}
	return SyncResult{OK: true, Username: user, Message: "云端个人资产管理登录验证成功"}
}

// SyncClaimCreate creates a wool record in Personal Wealth.
func (c *Client) SyncClaimCreate(cfg model.WealthSyncConfig, claim model.ClaimRecord) SyncResult {
	status, rb, err := c.requestAuthed(cfg, http.MethodPost, "/api/wool-records", ClaimToWealthPayload(claim))
	if err != nil {
		return SyncResult{OK: false, Error: err.Error()}
	}
	if status != http.StatusOK {
		return SyncResult{OK: false, Error: extractError(status, rb)}
	}
	var data struct {
		ID int   `json:"id"`
		OK *bool `json:"ok"`
	}
	if json.Unmarshal(rb, &data) != nil || data.ID <= 0 || data.OK != nil && !*data.OK {
		return SyncResult{Error: "未收到有效的云端记录标识"}
	}
	return SyncResult{OK: true, RemoteID: &data.ID}
}

// SyncClaimUpdate updates an existing wool record in Personal Wealth (falling back to create on 404).
func (c *Client) SyncClaimUpdate(cfg model.WealthSyncConfig, claim model.ClaimRecord) SyncResult {
	if claim.WealthSyncID == nil || *claim.WealthSyncID == 0 {
		return c.SyncClaimCreate(cfg, claim)
	}
	payload := ClaimToWealthPayload(claim)
	payload["id"] = *claim.WealthSyncID
	status, rb, err := c.requestAuthed(cfg, http.MethodPut, "/api/wool-records", payload)
	if err != nil {
		return SyncResult{OK: false, Error: err.Error()}
	}
	if status == http.StatusNotFound {
		return c.SyncClaimCreate(cfg, claim)
	}
	if status != http.StatusOK || !acknowledged(rb) {
		return SyncResult{OK: false, Error: extractError(status, rb)}
	}
	v := *claim.WealthSyncID
	return SyncResult{OK: true, RemoteID: &v}
}

// SyncClaimDelete deletes a synced wool record from Personal Wealth.
func (c *Client) SyncClaimDelete(cfg model.WealthSyncConfig, remoteID int) SyncResult {
	status, rb, err := c.requestAuthed(cfg, http.MethodDelete, fmt.Sprintf("/api/wool-records?id=%d", remoteID), nil)
	if err != nil {
		return SyncResult{OK: false, Error: err.Error()}
	}
	if status == http.StatusNotFound || status == http.StatusOK && acknowledged(rb) {
		return SyncResult{OK: true}
	}
	return SyncResult{OK: false, Error: extractError(status, rb)}
}
