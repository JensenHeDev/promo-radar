package notify

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"promo-radar/internal/model"
)

var catShortLabels = map[string]string{
	"bank":        "银行",
	"vx":          "VX",
	"cash_alipay": "支付宝/现金",
	"other":       "其他",
	"unheld_bank": "未持卡",
}

func truncRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func fmtCompact(v float64) string {
	return strconv.FormatFloat(v, 'g', -1, 64)
}

// FormatPromoMarkdown formats matched promo items into a unified push title & markdown body.
func FormatPromoMarkdown(items []model.PromoItem) (string, string) {
	return formatPromoMarkdown(items, "")
}

func formatPromoMarkdown(items []model.PromoItem, language string) (string, string) {
	english := language == "en"
	labels, other, mixed := catShortLabels, "其他", "混合"
	heading, batch := "【本机自动推送】[%s] %s%s", "【本机自动推送】[%s·%d条] %s"
	valueLine, pathLabel, sourceLabel := "   - 预估：%s | 匹配：%s", "   - 路径：", "   - 原帖："
	unknown, generic, currency := "未知", "通用", "%s元"
	if english {
		labels = map[string]string{"bank": "Bank", "vx": "WeChat", "cash_alipay": "Alipay / cash", "other": "Other", "unheld_bank": "Card not held"}
		other, mixed = "Other", "Mixed"
		heading, batch = "Promo Radar [%s] %s%s", "Promo Radar [%s · %d deals] %s"
		valueLine, pathLabel, sourceLabel = "   - Estimate: %s | Match: %s", "   - How to claim: ", "   - Original post: "
		unknown, generic, currency = "Unknown", "General", "CNY %s"
	}
	cats := map[string]bool{}
	var singleCat string
	for _, it := range items {
		lbl, ok := labels[it.Category]
		if !ok {
			lbl = other
		}
		cats[lbl] = true
		singleCat = lbl
	}
	catLabel := mixed
	if len(cats) == 1 {
		catLabel = singleCat
	}

	var title string
	if len(items) == 1 {
		it := items[0]
		amtSuffix := ""
		if it.EstimatedAmount != nil {
			amtSuffix = fmt.Sprintf(" (¥%s)", fmtCompact(*it.EstimatedAmount))
		}
		title = fmt.Sprintf(heading, catLabel, truncRunes(it.Title, 34), amtSuffix)
	} else {
		var previews []string
		limit := 2
		if len(items) < limit {
			limit = len(items)
		}
		for i := 0; i < limit; i++ {
			previews = append(previews, strings.TrimSpace(truncRunes(items[i].Title, 16)))
		}
		preview := strings.Join(previews, " / ")
		title = fmt.Sprintf(batch, catLabel, len(items), truncRunes(preview, 45))
	}

	var lines []string
	limit := 8
	if len(items) < limit {
		limit = len(items)
	}
	for i := 0; i < limit; i++ {
		it := items[i]
		amt := unknown
		if it.EstimatedAmount != nil {
			amt = fmt.Sprintf(currency, fmtCompact(*it.EstimatedAmount))
		}
		cards := strings.Join(it.MatchedCards, " / ")
		if cards == "" {
			if len(it.DetectedPlatforms) > 0 {
				cards = strings.Join(it.DetectedPlatforms, ", ")
			} else {
				cards = generic
			}
		}
		lines = append(lines, fmt.Sprintf("%d. **%s**", i+1, it.Title))
		lines = append(lines, fmt.Sprintf(valueLine, amt, cards))
		if it.SuggestedPath != "" {
			lines = append(lines, pathLabel+it.SuggestedPath)
		}
		if it.URL != "" {
			lines = append(lines, sourceLabel+it.URL)
		}
	}
	return title, strings.Join(lines, "\n")
}

// SendWindowsToast sends a non-blocking Windows Toast notification with no console window.
func SendWindowsToast(title, message string) {
	if runtime.GOOS != "windows" {
		return
	}
	safeTitle := truncRunes(strings.NewReplacer("'", " ", `"`, " ").Replace(title), 80)
	safeMsg := truncRunes(strings.NewReplacer("'", " ", `"`, " ", "\n", " ", "\r", " ").Replace(message), 180)
	psScript := fmt.Sprintf(
		"[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] > $null;"+
			"$template = [Windows.UI.Notifications.ToastNotificationManager]::GetTemplateContent("+
			"[Windows.UI.Notifications.ToastTemplateType]::ToastText02);"+
			"$textNodes = $template.GetElementsByTagName('text');"+
			"$textNodes.Item(0).AppendChild($template.CreateTextNode('%s')) > $null;"+
			"$textNodes.Item(1).AppendChild($template.CreateTextNode('%s')) > $null;"+
			"$toast = [Windows.UI.Notifications.ToastNotification]::new($template);"+
			"[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('PromoRadar').Show($toast);",
		safeTitle, safeMsg,
	)
	cmd := exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", psScript)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if cmd.Start() == nil {
		go func() { _ = cmd.Wait() }()
	}
}

func postJSON(cli *http.Client, endpoint string, payload any) (int, []byte, error) {
	b, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, err
	}
	resp, err := cli.Post(endpoint, "application/json", bytes.NewReader(b))
	if err != nil {
		return 0, nil, err
	}
	return readResponse(resp)
}

func readResponse(resp *http.Response) (int, []byte, error) {
	defer resp.Body.Close()
	const maxResponse = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil || len(raw) > maxResponse {
		return 0, nil, fmt.Errorf("读取推送响应失败")
	}
	return resp.StatusCode, raw, nil
}

// Providers report application failures in successful HTTP responses.
// Pointers distinguish a zero success code from a missing field.
func deliveryResult(channel string, status int, body []byte) map[string]any {
	var result struct {
		Code       *int `json:"code"`
		ErrCode    *int `json:"errcode"`
		StatusCode *int `json:"StatusCode"`
	}
	ok := false
	if status == http.StatusOK && json.Unmarshal(body, &result) == nil {
		switch channel {
		case "wxpusher":
			ok = result.Code != nil && *result.Code == 1000
		case "pushplus":
			ok = result.Code != nil && *result.Code == 200
		case "serverchan":
			ok = result.Code != nil && *result.Code == 0
		case "wecom", "dingtalk":
			ok = result.ErrCode != nil && *result.ErrCode == 0
		case "feishu":
			code := result.Code
			if code == nil {
				code = result.StatusCode
			}
			ok = code != nil && *code == 0
		}
	}
	return map[string]any{"ok": ok, "channel": channel, "status": status}
}

// PushNotification dispatches a notification through the configured external channel or desktop toast.
func PushNotification(cfg model.NotifyConfig, title, body string) map[string]any {
	if !cfg.Enabled || cfg.Channel == "none" || strings.TrimSpace(cfg.EndpointOrKey) == "" {
		if cfg.DesktopToast {
			SendWindowsToast(title, body)
			return map[string]any{"ok": true, "channel": "desktop_toast"}
		}
		return map[string]any{"ok": false, "reason": "推送未开启或未填写 Key/Webhook"}
	}

	key := strings.TrimSpace(cfg.EndpointOrKey)
	cli := &http.Client{Timeout: 10 * time.Second}

	switch cfg.Channel {
	case "wxpusher":
		var status int
		var respBytes []byte
		var err error
		if strings.HasPrefix(key, "AT_") {
			replaced := strings.ReplaceAll(key, ",", "|")
			var parts []string
			for _, p := range strings.Split(replaced, "|") {
				if tp := strings.TrimSpace(p); tp != "" {
					parts = append(parts, tp)
				}
			}
			if len(parts) < 2 {
				return map[string]any{
					"ok":      false,
					"channel": "wxpusher",
					"reason":  "使用 appToken 时请按 AT_xxx|UID_xxx 格式填写",
				}
			}
			status, respBytes, err = postJSON(cli, "https://wxpusher.zjiecode.com/api/send/message", map[string]any{
				"appToken":    parts[0],
				"content":     body,
				"summary":     truncRunes(title, 100),
				"contentType": 3,
				"uids":        []string{parts[1]},
			})
		} else {
			status, respBytes, err = postJSON(cli, "https://wxpusher.zjiecode.com/api/send/message/simple-push", map[string]any{
				"content":     body,
				"summary":     truncRunes(title, 100),
				"contentType": 3,
				"spt":         key,
			})
		}
		if err != nil {
			return map[string]any{"ok": false, "reason": "推送请求失败，请检查配置"}
		}
		return deliveryResult(cfg.Channel, status, respBytes)

	case "serverchan":
		target := key
		if !strings.HasPrefix(key, "http") {
			target = fmt.Sprintf("https://sctapi.ftqq.com/%s.send", key)
		}
		resp, err := cli.PostForm(target, url.Values{"title": {title}, "desp": {body}})
		if err != nil {
			return map[string]any{"ok": false, "reason": "推送请求失败，请检查配置"}
		}
		status, raw, err := readResponse(resp)
		if err != nil {
			return map[string]any{"ok": false, "reason": "读取推送响应失败"}
		}
		return deliveryResult(cfg.Channel, status, raw)

	case "pushplus":
		status, raw, err := postJSON(cli, "https://www.pushplus.plus/send", map[string]any{
			"token":    key,
			"title":    title,
			"content":  body,
			"template": "markdown",
		})
		if err != nil {
			return map[string]any{"ok": false, "reason": "推送请求失败，请检查配置"}
		}
		return deliveryResult(cfg.Channel, status, raw)

	case "feishu":
		status, raw, err := postJSON(cli, key, map[string]any{
			"msg_type": "text",
			"content":  map[string]string{"text": title + "\n\n" + body},
		})
		if err != nil {
			return map[string]any{"ok": false, "reason": "推送请求失败，请检查配置"}
		}
		return deliveryResult(cfg.Channel, status, raw)

	case "dingtalk":
		status, raw, err := postJSON(cli, key, map[string]any{
			"msgtype": "markdown",
			"markdown": map[string]string{
				"title": title,
				"text":  fmt.Sprintf("### %s\n\n%s", title, body),
			},
		})
		if err != nil {
			return map[string]any{"ok": false, "reason": "推送请求失败，请检查配置"}
		}
		return deliveryResult(cfg.Channel, status, raw)

	case "wecom":
		status, raw, err := postJSON(cli, key, map[string]any{
			"msgtype": "markdown",
			"markdown": map[string]string{
				"content": fmt.Sprintf("### %s\n%s", title, body),
			},
		})
		if err != nil {
			return map[string]any{"ok": false, "reason": "推送请求失败，请检查配置"}
		}
		return deliveryResult(cfg.Channel, status, raw)
	}

	return map[string]any{"ok": false, "reason": "未知推送通道: " + cfg.Channel}
}

// NotifyMatchedItems filters eligible newly matched items, pushes once, and marks them pushed.
func NotifyMatchedItems(cfg model.NotifyConfig, items []model.PromoItem) int {
	var eligibleIdxs []int
	var eligible []model.PromoItem
	now := time.Now()
	for i, it := range items {
		if deadline, err := time.Parse(time.RFC3339, it.ExpiresAt); err == nil && !deadline.After(now) {
			continue
		}
		if !it.Pushed && it.Verdict == "matched" &&
			(it.EstimatedAmount == nil || *it.EstimatedAmount >= cfg.MinPushAmount) {
			eligibleIdxs = append(eligibleIdxs, i)
			eligible = append(eligible, it)
		}
	}
	if len(eligible) == 0 {
		return 0
	}
	title, body := formatPromoMarkdown(eligible, cfg.Language)
	res := PushNotification(cfg, title, body)
	if cfg.DesktopToast && cfg.Channel != "none" && cfg.Enabled && strings.TrimSpace(cfg.EndpointOrKey) != "" {
		SendWindowsToast(title, body)
	}
	if ok, _ := res["ok"].(bool); ok {
		for _, idx := range eligibleIdxs {
			items[idx].Pushed = true
		}
		return len(eligible)
	}
	return 0
}
