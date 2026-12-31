package filter

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"promo-radar/internal/model"
)

type aliasEntry struct {
	Name    string
	Aliases []string
}

// BankAliases preserves exact deterministic order from app/filter_engine.py.
var BankAliases = []aliasEntry{
	{"工商银行", []string{"工商银行", "中国工商银行", "工行", "工银", "工银瑞信", "e生活", "工银e生活", "ICBC", "宇宙行"}},
	{"农业银行", []string{"农业银行", "中国农业银行", "农行", "农银", "掌银", "农行掌银", "ABC", "老农"}},
	{"建设银行", []string{"建设银行", "中国建设银行", "建行", "建信", "建信基金", "建行生活", "龙支付", "CCB", "小建"}},
	{"中信银行", []string{"中信银行", "中信", "动卡空间", "CITIC"}},
	{"招商银行", []string{"招商银行", "招行", "招银", "掌上生活", "小招", "CMB"}},
	{"邮储银行", []string{"邮储银行", "中国邮政储蓄银行", "邮政储蓄", "邮储", "PSBC"}},
	{"中国银行", []string{"中国银行", "中行", "缤纷生活", "BOC", "中银"}},
	{"交通银行", []string{"交通银行", "交行", "买单吧", "BOCOM"}},
	{"南京银行", []string{"南京银行", "鑫e伴"}},
	{"华夏银行", []string{"华夏银行", "H夏", "h夏", "华彩生活"}},
	{"浦发银行", []string{"浦发银行", "浦发", "浦大喜奔"}},
	{"兴业银行", []string{"兴业银行", "兴业", "兴业生活"}},
	{"光大银行", []string{"光大银行", "光大", "阳光惠生活"}},
	{"民生银行", []string{"民生银行", "民生", "全民生活"}},
	{"广发银行", []string{"广发银行", "广发", "发现精彩"}},
	{"平安银行", []string{"平安银行", "平安口袋银行", "平安"}},
	{"宁波银行", []string{"宁波银行", "宁行"}},
	{"江苏银行", []string{"江苏银行", "苏银"}},
	{"杭州银行", []string{"杭州银行", "杭银"}},
	{"北京银行", []string{"北京银行", "京彩生活"}},
	{"上海银行", []string{"上海银行", "上银"}},
	{"浙商银行", []string{"浙商银行", "浙商"}},
	{"恒丰银行", []string{"恒丰银行"}},
	{"渤海银行", []string{"渤海银行"}},
	{"微众银行", []string{"微众银行", "微众"}},
	{"网商银行", []string{"网商银行", "网商"}},
	{"百信银行", []string{"百信银行", "百信"}},
	{"新网银行", []string{"新网银行"}},
	{"苏商银行", []string{"苏商银行"}},
	{"众邦银行", []string{"众邦银行"}},
	{"农商银行", []string{"农商银行", "农商行", "农信社"}},
	{"城商银行", []string{"城商行"}},
	{"齐鲁银行", []string{"齐鲁银行"}},
	{"青岛银行", []string{"青岛银行"}},
	{"长沙银行", []string{"长沙银行"}},
	{"成都银行", []string{"成都银行"}},
	{"重庆银行", []string{"重庆银行"}},
	{"中原银行", []string{"中原银行"}},
	{"徽商银行", []string{"徽商银行"}},
	{"盛京银行", []string{"盛京银行"}},
	{"哈尔滨银行", []string{"哈尔滨银行"}},
	{"东莞银行", []string{"东莞银行"}},
	{"广州银行", []string{"广州银行"}},
}

// PlatformAliases preserves exact deterministic order from app/filter_engine.py.
var PlatformAliases = []aliasEntry{
	{"微信立减金", []string{"微信立减金", "立减金", "ljj", "LJJ", "v.x", "vx", "V.x", "V.x立减金", "微信支付有优惠", "微信支付", "微信摇一摇"}},
	{"云闪付", []string{"云闪付", "银联", "62会员"}},
	{"支付宝", []string{"支付宝", "zfb", "ZFB", "攴付宝", "攴付寶", "攴宝", "某攴", "小攴", "花呗", "余额宝", "碰一下"}},
	{"数字人民币", []string{"数字人民币", "数币", "数字RMB"}},
	{"中国移动", []string{"中国移动", "移动app", "移动App", "移动APP", "和包", "移动钱包", "移动话费", "移动 "}},
	{"中国联通", []string{"中国联通", "联通app", "沃钱包"}},
	{"中国电信", []string{"中国电信", "电信app", "翼支付"}},
	{"京东", []string{"京东", "京东金融", "京东支付", "白条"}},
	{"美团", []string{"美团", "美团支付", "美团外卖"}},
	{"抖音", []string{"抖音", "抖音支付", "抖音月付"}},
	{"拼多多", []string{"拼多多", "多多支付"}},
	{"淘宝", []string{"淘宝", "天猫"}},
	{"滴滴", []string{"滴滴"}},
}

var androidOnlyKeywords = []string{
	"vivo应用商店", "vivo游戏中心", "vivo手机", "vivo",
	"oppo应用商店", "oppo", "小米应用商店", "华为应用商店",
	"荣耀应用商店", "魅族", "安卓专享", "仅限安卓", "限安卓", "鸿蒙专享",
}

// CityToProvince maps city/province tokens to canonical province names.
var CityToProvince = map[string]string{
	"北京": "北京", "上海": "上海", "天津": "天津", "重庆": "重庆",
	"深圳": "广东", "广州": "广东", "佛山": "广东", "东莞": "广东",
	"珠海": "广东", "惠州": "广东", "中山": "广东", "汕头": "广东", "广东": "广东",
	"乌鲁木齐": "新疆", "新疆": "新疆",
	"石家庄": "河北", "保定": "河北", "唐山": "河北", "廊坊": "河北",
	"邯郸": "河北", "沧州": "河北", "秦皇岛": "河北", "邢台": "河北",
	"张家口": "河北", "承德": "河北", "衡水": "河北", "河北": "河北",
	"成都": "四川", "绵阳": "四川", "四川": "四川",
	"西安": "陕西", "陕西": "陕西",
	"杭州": "浙江", "宁波": "浙江", "温州": "浙江", "浙江": "浙江",
	"南京": "江苏", "苏州": "江苏", "无锡": "江苏", "江苏": "江苏",
	"济南": "山东", "青岛": "山东", "山东": "山东",
	"长沙": "湖南", "湖南": "湖南",
	"武汉": "湖北", "湖北": "湖北",
	"郑州": "河南", "河南": "河南",
	"合肥": "安徽", "安徽": "安徽",
	"福州": "福建", "厦门": "福建", "福建": "福建",
	"南昌": "江西", "江西": "江西",
	"沈阳": "辽宁", "大连": "辽宁", "辽宁": "辽宁",
	"长春": "吉林", "吉林": "吉林",
	"哈尔滨": "黑龙江", "黑龙江": "黑龙江",
	"太原": "山西", "山西": "山西",
	"呼和浩特": "内蒙古", "内蒙古": "内蒙古",
	"南宁": "广西", "广西": "广西",
	"海口": "海南", "三亚": "海南", "海南": "海南",
	"贵阳": "贵州", "贵州": "贵州",
	"昆明": "云南", "云南": "云南",
	"拉萨": "西藏", "西藏": "西藏",
	"兰州": "甘肃", "甘肃": "甘肃",
	"西宁": "青海", "青海": "青海",
	"银川": "宁夏", "宁夏": "宁夏",
}

var sortedCityKeys []string

func init() {
	sortedCityKeys = make([]string, 0, len(CityToProvince))
	for k := range CityToProvince {
		sortedCityKeys = append(sortedCityKeys, k)
	}
	sort.Slice(sortedCityKeys, func(i, j int) bool {
		li := utf8.RuneCountInString(sortedCityKeys[i])
		lj := utf8.RuneCountInString(sortedCityKeys[j])
		if li != lj {
			return li > lj
		}
		return sortedCityKeys[i] < sortedCityKeys[j]
	})
}

var (
	clientNoiseRe    = regexp.MustCompile(`(?i)来自(?:安卓|iPhone|苹果|iOS|手机|电脑|掌上)?(?:APP)?客户端`)
	kanongRecNoiseRe = regexp.MustCompile(`(?s)更多帖子推荐.*$`)
	multiSpaceRe     = regexp.MustCompile(`\s+`)
	urlRe            = regexp.MustCompile(`(?i)https?://\S+`)
	dateRe           = regexp.MustCompile(`\b20\d{2}[-/]\d{1,2}[-/]\d{1,2}(?:\s+\d{1,2}:\d{2}(?::\d{2})?)?\b`)
	tierRe           = regexp.MustCompile(`[一二三123]类户?`)

	beijingAfterCtxRe  = regexp.MustCompile(`(?:招行|招商|工行|农行|建行|中行|交行|中信|邮储|数币|立减|银行|地区|用户|分行|微信|云闪付|红包|http)`)
	beijingBeforeCtxRe = regexp.MustCompile(`(?:工行|农行|建行|招行|中行|交行|中信|邮储|数币|立减|地区|限)\s*$`)

	hardNoise1Re = regexp.MustCompile(`拉.{0,2}人头`)
	hardNoise2Re = regexp.MustCompile(`(?:怎么出|有人收|老哥收|低价出|走闲鱼|出不出去|收不收|出吗|收吗|有人要不|有人要吗|还能出[吗？?]?)`)
	hardNoise3Re = regexp.MustCompile(`\d+(?:\.\d+)?\s*出(?:[!！\s,，。]|美团|话费|券|劵|卡|立减|红包|京东|$)`)
	hardNoise4Re = regexp.MustCompile(`(?:如何看|什么鬼|完犊子|催债|开不出来|关不了|伪装成|能搞出来不|怎么[Tt](?:\b|$)|还有别的渠道)`)

	questionNoise1Re = regexp.MustCompile(`(?:请问|问一下|求助|求问|有人知道|怎么办|为什么|啥情况|怎么解决|为啥|求教|是不是这个|咋玩|怎么不抵扣|有[支攴]持的门店吗)`)
	questionNoise2Re = regexp.MustCompile(`(?:怎么一点消息都没有|怎么还没)`)
	questionNoise3Re = regexp.MustCompile(`(?:注销|换预留|改手机号|挂失|解锁|限额了|风控了).*?(?:怎么办|行吗|可以吗|吗[？?]?$)`)

	shoppingSpecRe  = regexp.MustCompile(`\d+(?:\.\d+)?\s*(?:g|kg|ml|mL|L|片|粒|袋|盒|瓶|罐|桶|包|抽|卷|支|攴)\s*[*×xX]\s*\d+`)
	shoppingPriceRe = regexp.MustCompile(`到手\s*\d|折\s*\d+(?:\.\d+)?\s*/`)

	amt2Re          = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*[-－—]\s*(\d+(?:\.\d+)?)`)
	amt3Re          = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*[毛角]`)
	amt4Re          = regexp.MustCompile(`(?:立减金|立减|红包|虹包|红苞|送了|送|直接提现|提现|给|返|抵|减|大水|水|数币)\D{0,4}(\d+(?:\.\d+)?)`)
	amt5Re          = regexp.MustCompile(`(\d+(?:\.\d+)?)`)
	amt5TailRe      = regexp.MustCompile(`^\s*(?:元|块|亓)\s*(?:立减金|红包|虹包|券|劵|数币|话费)?`)
	amt6Re          = regexp.MustCompile(`(?i)(?:H夏|华夏|工行|农行|建行|招行|中行|交行|中信|邮储)\s*(0\.\d+)`)
	nonYuanSuffixRe = regexp.MustCompile(`^\s*[毛角%％折]`)
	spendThreshold  = regexp.MustCompile(`(?:满|最低消费|单笔消费)\s*\d+(?:\.\d+)?\s*(?:元|块|亓)`)

	coreTokenRe = regexp.MustCompile(`[\p{Han}a-zA-Z0-9]+`)

	wechatHeaderRe   = regexp.MustCompile(`^([^\n:：]{1,30}?)\s+((?:20\d{2}[-/]\d{1,2}[-/]\d{1,2}\s+)?\d{1,2}:\d{2}(?::\d{2})?)\s*$`)
	retractOrEmojiRe = regexp.MustCompile(`^(?:\[?(?:动画表情|表情|图片|语音|视频|撤回了一条消息|系统消息)\]?|.+撤回了一条消息)$`)
	blankLinesRe     = regexp.MustCompile(`\n\s*\n+`)
	jsonObjectRe     = regexp.MustCompile(`(?s)\{.*\}`)
)

var promoActionCues = []string{
	"立减", "立减金", "ljj", "LJJ", "红包", "虹包", "红苞", "数币", "大水", "羊毛", "满减", "提现",
	"现jin", "现金", "话费", "话费券", "话费劵",
	"签", "领", "抽", "返", "送", "抵", "券", "优惠", "0元", "五折", "5折", "半价",
}

var platformPromoCues = append(append([]string{}, promoActionCues...),
	"京豆", "积分", "免单", "立反", "赠金", "打卡", "摇一摇", "有礼", "口令",
	"入会", "奍", "劵", "蜷", "补贴", "抢", "兑", "换", "福利", "活动", "秒杀", "抽奖", "无门槛",
)

var pureMoneyCues = []string{
	"立减金", "ljj", "LJJ", "数币", "数字人民币", "云闪付",
	"微信立减金", "V.x立减金", "微信支付有优惠", "微信摇一摇",
	"话费", "话费券", "话费劵", "虹包", "红包", "现jin", "现金", "直接提现", "提现",
	"京豆", "猫超卡", "赠金",
}

var affiliateShoppingDomains = []string{"u.jd.com", "m.tb.cn", "s.click.taobao.com", "p.pinduoduo.com"}

var shoppingCues = []string{
	"加购", "点黄色立减标签", "才折", "手漫无", "手慢无",
	"拍2件", "拍3件", "拍4件", "拍5件", "凑单",
	"体脂秤", "钢丝球", "清洁球", "护手霜", "四件套", "牙签线", "冲牙器", "精华液", "唇膏", "文胸",
}

var strongPromoCues = []string{
	"立减金", "ljj", "LJJ", "数币", "数字人民币", "满减", "大水", "立减",
	"直接提现", "提现", "现jin", "现金", "话费", "话费券", "话费劵",
	"红包", "虹包", "红苞", "微信支付有优惠",
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func truncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max])
}

func containsAny(s string, subs []string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func appendUnique(slice []string, val string) []string {
	for _, item := range slice {
		if item == val {
			return slice
		}
	}
	return append(slice, val)
}

func isASCIIWordChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func lowerASCIIByte(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + ('a' - 'A')
	}
	return b
}

func indexFoldASCII(s, sub string, start int) int {
	n := len(sub)
	if n == 0 {
		return start
	}
	limit := len(s) - n
	first := lowerASCIIByte(sub[0])
	for i := start; i <= limit; i++ {
		if lowerASCIIByte(s[i]) != first {
			continue
		}
		matched := true
		for j := 1; j < n; j++ {
			if lowerASCIIByte(s[i+j]) != lowerASCIIByte(sub[j]) {
				matched = false
				break
			}
		}
		if matched {
			return i
		}
	}
	return -1
}

func hasASCIIWord(text, alias string) bool {
	start := 0
	for {
		pos := indexFoldASCII(text, alias, start)
		if pos < 0 {
			return false
		}
		end := pos + len(alias)
		leftOK := pos == 0 || !isASCIIWordChar(text[pos-1])
		rightOK := end == len(text) || !isASCIIWordChar(text[end])
		if leftOK && rightOK {
			return true
		}
		start = pos + 1
	}
}

func hasASCIIAlphaBoundary(text, alias string) bool {
	start := 0
	for {
		pos := indexFoldASCII(text, alias, start)
		if pos < 0 {
			return false
		}
		end := pos + len(alias)
		leftOK := pos == 0 || !isASCIIAlpha(text[pos-1])
		rightOK := end == len(text) || !isASCIIAlpha(text[end])
		if leftOK && rightOK {
			return true
		}
		start = pos + 1
	}
}

// NormalizeText strips client noise and collapses whitespace.
func NormalizeText(text string) string {
	text = strings.Map(func(r rune) rune {
		switch r {
		case '\u200b', '\ufeff', '\u200d', '\u2060':
			return -1
		}
		if r == '．' {
			return '.'
		}
		if unicode.IsSpace(r) {
			return ' '
		}
		if r >= '０' && r <= '９' {
			return '0' + (r - '０')
		}
		return r
	}, text)
	cleaned := clientNoiseRe.ReplaceAllString(text, "")
	cleaned = kanongRecNoiseRe.ReplaceAllString(cleaned, "")
	cleaned = multiSpaceRe.ReplaceAllString(cleaned, " ")
	return strings.TrimSpace(cleaned)
}

// DetectBanks extracts canonical bank names in deterministic order.
func DetectBanks(text string) []string {
	found := []string{}
	for _, entry := range BankAliases {
		for _, alias := range entry.Aliases {
			if isASCII(alias) {
				if hasASCIIWord(text, alias) {
					found = appendUnique(found, entry.Name)
					break
				}
			} else if strings.Contains(text, alias) {
				found = appendUnique(found, entry.Name)
				break
			}
		}
	}
	return found
}

// DetectPlatforms extracts canonical platform names in deterministic order.
func DetectPlatforms(text string) []string {
	found := []string{}
	for _, entry := range PlatformAliases {
		for _, alias := range entry.Aliases {
			if isASCII(alias) {
				if hasASCIIAlphaBoundary(text, alias) {
					found = appendUnique(found, entry.Name)
					break
				}
			} else if strings.Contains(text, alias) {
				found = appendUnique(found, entry.Name)
				break
			}
		}
	}
	return found
}

func matchBeijingSlang(text string) bool {
	badAfter := []rune{'图', '音', '乐', '墙', '板', '色', '下'}
	start := 0
	for {
		idx := strings.Index(text[start:], "背景")
		if idx < 0 {
			return false
		}
		pos := start + idx
		after := text[pos+len("背景"):]
		nextOK := true
		if len(after) > 0 {
			r, _ := utf8.DecodeRuneInString(after)
			for _, b := range badAfter {
				if r == b {
					nextOK = false
					break
				}
			}
		}
		if nextOK {
			if beijingAfterCtxRe.MatchString(after) {
				return true
			}
			before := text[:pos]
			if beijingBeforeCtxRe.MatchString(before) {
				return true
			}
		}
		start = pos + len("背景")
	}
}

func hasPrefixAny(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

func prevRune(s string, byteIdx int) (rune, bool) {
	if byteIdx <= 0 {
		return 0, false
	}
	r, _ := utf8.DecodeLastRuneInString(s[:byteIdx])
	return r, true
}

func hasLimitPrefix(s string, byteIdx int) bool {
	before := s[:byteIdx]
	return strings.HasSuffix(before, "仅限") || strings.HasSuffix(before, "限")
}

func matchShortRegions(regionText string) []string {
	var found []string

	// 京
	start := 0
	for {
		idx := strings.Index(regionText[start:], "京")
		if idx < 0 {
			break
		}
		pos := start + idx
		after := regionText[pos+len("京"):]
		pr, hasPrev := prevRune(regionText, pos)

		prevNotDir := !hasPrev || (pr != '南' && pr != '北' && pr != '京' && pr != '东')
		nextOK1 := !hasPrefixAny(after, []string{"东", "城", "剧", "津冀", "沪"}) &&
			hasPrefixAny(after, []string{"地区", "分行", "户", "专享", "卡", "工行", "农行", "建行", "招行", "中行", "交行", "中信", "邮储"})
		if prevNotDir && nextOK1 {
			found = appendUnique(found, "北京")
		} else if hasLimitPrefix(regionText, pos) && !hasPrefixAny(after, []string{"东", "剧", "津"}) {
			found = appendUnique(found, "北京")
		}
		start = pos + len("京")
	}

	// 沪
	start = 0
	for {
		idx := strings.Index(regionText[start:], "沪")
		if idx < 0 {
			break
		}
		pos := start + idx
		after := regionText[pos+len("沪"):]
		pr, hasPrev := prevRune(regionText, pos)
		if (!hasPrev || pr != '上') && hasPrefixAny(after, []string{"地区", "分行", "户", "专享", "卡"}) {
			found = appendUnique(found, "上海")
		} else if hasLimitPrefix(regionText, pos) {
			found = appendUnique(found, "上海")
		}
		start = pos + len("沪")
	}

	type shortSpec struct {
		char      string
		canonical string
		suffixes  []string
	}
	specs := []shortSpec{
		{"粤", "广东", []string{"地区", "分行", "户", "专享", "卡", "工行", "农行", "建行", "招行"}},
		{"冀", "河北", []string{"地区", "分行", "户", "专享", "卡", "工行", "农行", "建行", "中行"}},
		{"疆", "新疆", []string{"地区", "分行", "户", "专享", "卡"}},
		{"川", "四川", []string{"地区", "分行", "户", "专享", "卡", "交行"}},
		{"陕", "陕西", []string{"地区", "分行", "户", "专享", "卡", "西"}},
	}
	for _, sp := range specs {
		s := 0
		for {
			idx := strings.Index(regionText[s:], sp.char)
			if idx < 0 {
				break
			}
			pos := s + idx
			after := regionText[pos+len(sp.char):]
			if hasPrefixAny(after, sp.suffixes) || (sp.char != "陕" && hasLimitPrefix(regionText, pos)) {
				found = appendUnique(found, sp.canonical)
			}
			s = pos + len(sp.char)
		}
	}

	limitOnly := [][2]string{
		{"浙", "浙江"}, {"苏", "江苏"}, {"鲁", "山东"}, {"湘", "湖南"}, {"鄂", "湖北"},
	}
	// Only expand standalone shorthand. 限苏州 is a city restriction.
	shortText := strings.ReplaceAll(regionText, "苏州", " ")
	for _, pair := range limitOnly {
		if strings.Contains(shortText, "限"+pair[0]) {
			found = appendUnique(found, pair[1])
		}
	}

	return found
}

// DetectRegions extracts canonical region names while avoiding false positives in bank names.
func DetectRegions(text string) []string {
	regionText := text
	for _, bankName := range []string{
		"南京银行", "北京银行", "上海银行", "杭州银行", "宁波银行", "江苏银行",
		"成都银行", "重庆银行", "青岛银行", "长沙银行", "哈尔滨银行", "东莞银行", "广州银行",
	} {
		regionText = strings.ReplaceAll(regionText, bankName, " ")
	}
	regionText = strings.ReplaceAll(regionText, "京东", " ")

	found := []string{}
	for _, cityOrProv := range sortedCityKeys {
		if strings.Contains(regionText, cityOrProv) {
			found = appendUnique(found, cityOrProv)
		}
	}

	slangs := [][2]string{
		{"帝都", "北京"}, {"魔都", "上海"}, {"鹏城", "深圳"}, {"羊城", "广州"}, {"蓉城", "成都"},
	}
	for _, sl := range slangs {
		if strings.Contains(text, sl[0]) {
			found = appendUnique(found, sl[1])
		}
	}
	if matchBeijingSlang(text) {
		found = appendUnique(found, "北京")
	}

	for _, r := range matchShortRegions(regionText) {
		found = appendUnique(found, r)
	}
	return found
}

// DetectAndroidOnly returns the matched Android-exclusive keyword if any.
func DetectAndroidOnly(text string) string {
	lower := strings.ToLower(text)
	for _, kw := range androidOnlyKeywords {
		if strings.Contains(lower, strings.ToLower(kw)) {
			return kw
		}
	}
	return ""
}

func matchResellPrice(text string) bool {
	locs := hardNoise3Re.FindAllStringIndex(text, -1)
	for _, loc := range locs {
		if loc[0] == 0 {
			return true
		}
		pr, _ := utf8.DecodeLastRuneInString(text[:loc[0]])
		if pr < '0' || pr > '9' {
			return true
		}
	}
	return false
}

// IsQuestionOrNoise detects chatter, questions, resell spam, and referral spam.
func IsQuestionOrNoise(text string) bool {
	if hardNoise1Re.MatchString(text) || hardNoise2Re.MatchString(text) || matchResellPrice(text) || hardNoise4Re.MatchString(text) {
		return true
	}
	if questionNoise1Re.MatchString(text) || questionNoise2Re.MatchString(text) || questionNoise3Re.MatchString(text) {
		hasAmount := ExtractAmount(text) != nil
		hasPath := containsAny(text, []string{"app", "App", "APP", "我的-", "首页", "活动中心", "http"})
		if !(hasAmount && hasPath) {
			return true
		}
	}
	if strings.Contains(text, "换预留") && strings.Contains(text, "注销") && ExtractAmount(text) == nil {
		return true
	}
	return false
}

// IsEcommerceShoppingItem detects pure shopping deals with no bank or money cues.
func IsEcommerceShoppingItem(fullText string, detectedBanks []string) string {
	if len(detectedBanks) > 0 {
		return ""
	}
	if containsAny(fullText, pureMoneyCues) {
		return ""
	}
	if strings.Contains(fullText, "亓") {
		return "纯电商购物好价(含「亓」)，非领钱活动"
	}
	lower := strings.ToLower(fullText)
	if containsAny(lower, affiliateShoppingDomains) {
		return "电商返利带货链接，非领钱活动"
	}
	if shoppingSpecRe.MatchString(fullText) {
		return "电商实物商品规格，非领钱活动"
	}
	if containsAny(fullText, shoppingCues) || shoppingPriceRe.MatchString(fullText) {
		return "纯电商实物好价，非领钱活动"
	}
	return ""
}

// ExtractAmount extracts the highest plausible promo yuan amount.
func ExtractAmount(text string) *float64 {
	if text == "" {
		return nil
	}
	clean := urlRe.ReplaceAllString(text, " ")
	clean = dateRe.ReplaceAllString(clean, " ")
	clean = tierRe.ReplaceAllString(clean, " ")
	clean = calendarNoise.ReplaceAllString(clean, " ")
	// Prefer the benefit over its spending threshold, even when both carry units.
	if hits := discount.FindAllStringSubmatch(clean, -1); len(hits) > 0 {
		best := 0.0
		for _, hit := range hits {
			v, err := strconv.ParseFloat(hit[1], 64)
			if err != nil {
				continue
			}
			switch hit[2] {
			case "毛", "角":
				v = math.Round(v*10) / 100
			case "%", "％", "折":
				continue
			}
			if v > best && v <= 1000000 {
				best = v
			}
		}
		if best > 0 {
			return &best
		}
		// A percentage is not a cash benefit, nor is its spending threshold.
		clean = discount.ReplaceAllString(clean, " ")
	}

	// Do not treat a coupon's minimum spend as its face value.
	clean = spendThreshold.ReplaceAllString(clean, " ")
	var candidates []float64
	for _, m := range amt2Re.FindAllStringSubmatch(clean, -1) {
		a, err1 := strconv.ParseFloat(m[1], 64)
		b, err2 := strconv.ParseFloat(m[2], 64)
		if err1 == nil && err2 == nil && a > b && b > 0 && b <= 500 {
			candidates = append(candidates, b)
		}
	}
	for _, m := range amt3Re.FindAllStringSubmatch(clean, -1) {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil && v > 0 && v <= 1e7 {
			candidates = append(candidates, math.Round(v*10)/100)
		}
	}
	for _, idx := range amt4Re.FindAllStringSubmatchIndex(clean, -1) {
		numStr := clean[idx[2]:idx[3]]
		tail := clean[idx[3]:]
		if nonYuanSuffixRe.MatchString(tail) {
			continue
		}
		if v, err := strconv.ParseFloat(numStr, 64); err == nil && v > 0 && v <= 1000 {
			candidates = append(candidates, v)
		}
	}
	for _, idx := range amt5Re.FindAllStringSubmatchIndex(clean, -1) {
		numStr := clean[idx[2]:idx[3]]
		tail := clean[idx[3]:]
		if nonYuanSuffixRe.MatchString(tail) {
			continue
		}
		if !amt5TailRe.MatchString(tail) {
			continue
		}
		// Ensure it actually has 元|块|亓 (amt5TailRe matches empty too if optional, check non-empty match)
		loc := amt5TailRe.FindStringIndex(tail)
		if loc == nil || strings.TrimSpace(tail[loc[0]:loc[1]]) == "" {
			continue
		}
		if v, err := strconv.ParseFloat(numStr, 64); err == nil && v > 0 && v <= 1000 {
			candidates = append(candidates, v)
		}
	}
	for _, m := range amt6Re.FindAllStringSubmatch(clean, -1) {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			candidates = append(candidates, v)
		}
	}

	if len(candidates) == 0 {
		return nil
	}
	best := candidates[0]
	for _, c := range candidates[1:] {
		if c > best {
			best = c
		}
	}
	return &best
}

// DetectRecurrence classifies promo frequency.
func DetectRecurrence(text string) string {
	if containsAny(text, []string{"每月", "月月", "月度", "月初", "月末", "月享"}) {
		return "monthly"
	}
	if containsAny(text, []string{"每周", "周周", "周一", "周二", "周三", "周四", "周五", "周六", "周日", "星期"}) {
		return "weekly"
	}
	if containsAny(text, []string{"每日", "每天", "天天", "签到"}) {
		return "daily"
	}
	return "flash"
}

// ExtractSuggestedPath extracts a concise claim path string.
func ExtractSuggestedPath(title, body string) string {
	nt := NormalizeText(title)
	nb := NormalizeText(body)
	combined := nt
	if nb != "" && nb != nt {
		combined = nb
	}
	if utf8.RuneCountInString(combined) > 140 {
		return truncateRunes(combined, 137) + "..."
	}
	return combined
}

// BuildDedupKey computes a 16-char MD5 deduplication key.
func BuildDedupKey(banks, platforms, regions []string, amount *float64, title string) string {
	entity := "general"
	if len(banks) > 0 {
		entity = banks[0]
	} else if len(platforms) > 0 {
		entity = platforms[0]
	}
	reg := "all"
	if len(regions) > 0 {
		reg = regions[0]
	}
	amt := "na"
	if amount != nil {
		amt = fmt.Sprintf("%.1f", *amount)
	}
	coreAll := strings.Join(coreTokenRe.FindAllString(title, -1), "")
	core := truncateRunes(coreAll, 18)
	raw := fmt.Sprintf("%s|%s|%s|%s", entity, reg, amt, core)
	sum := md5.Sum([]byte(raw))
	return hex.EncodeToString(sum[:])[:16]
}

func cardLabel(c model.CardAccount) string {
	return fmt.Sprintf("%s(%s·%s)", c.Bank, c.Region, c.Tier)
}

func regionMatchesCard(regions []string, c model.CardAccount) bool {
	city := canonicalRegion(c.Region)
	province := canonicalRegion(c.Province)
	if province == "" || province == city && CityToProvince[city] != "" {
		// Older forms copied the city into an empty province field.
		province = CityToProvince[city]
	}
	for _, r := range regions {
		if r == city || (CityToProvince[r] == r && r == province) {
			return true
		}
	}
	return false
}

func hasString(slice []string, target string) bool {
	for _, s := range slice {
		if s == target {
			return true
		}
	}
	return false
}

// ClassifyCategory computes business category and sub-tags.
func ClassifyCategory(fullText, verdict string, detectedBanks, detectedPlatforms []string) (string, []string) {
	if verdict == "filtered" {
		return "filtered", []string{}
	}
	if verdict == "unheld" {
		tags := []string{}
		if hasString(detectedPlatforms, "微信立减金") {
			tags = append(tags, "VX立减金")
		}
		if hasString(detectedPlatforms, "数字人民币") {
			tags = append(tags, "数币")
		}
		return "unheld_bank", tags
	}

	subTags := []string{}
	if hasString(detectedPlatforms, "微信立减金") {
		subTags = append(subTags, "VX立减金")
	}
	if hasString(detectedPlatforms, "支付宝") {
		subTags = append(subTags, "支付宝")
	}
	if hasString(detectedPlatforms, "数字人民币") {
		subTags = append(subTags, "数币")
	}
	if containsAny(fullText, []string{"现jin", "现金", "直接提现", "提现"}) {
		subTags = append(subTags, "现金提现")
	}
	if containsAny(fullText, []string{"话费", "话费券", "话费劵", "中国移动", "中国联通", "中国电信"}) {
		subTags = append(subTags, "话费/运营商")
	}

	if len(detectedBanks) > 0 {
		return "bank", subTags
	}

	cashOrAlipayCues := []string{"现jin", "现金", "直接提现", "提现", "话费", "话费券", "话费劵", "电费", "水费"}
	if hasString(detectedPlatforms, "支付宝") ||
		hasString(detectedPlatforms, "数字人民币") ||
		hasString(detectedPlatforms, "中国移动") ||
		hasString(detectedPlatforms, "中国联通") ||
		hasString(detectedPlatforms, "中国电信") ||
		containsAny(fullText, cashOrAlipayCues) {
		return "cash_alipay", subTags
	}

	if hasString(detectedPlatforms, "微信立减金") || containsAny(fullText, []string{"微信", "摇一摇", "小程序"}) {
		if !hasString(subTags, "VX活动") && !hasString(subTags, "VX立减金") {
			subTags = append(subTags, "VX活动")
		}
		return "vx", subTags
	}

	return "other", subTags
}

// EvalInput holds inputs for EvaluatePromo.
type EvalInput struct {
	FetchedAt   string
	Title       string
	Body        string
	Profile     model.UserProfile
	Source      string
	SourceLabel string
	TID         string
	URL         string
	Author      string
	PublishedAt string
	Views       int
	Replies     int
	Images      []string
	ItemID      string
}

func formatFloatCompact(v float64) string {
	return strconv.FormatFloat(v, 'g', -1, 64)
}

// EvaluatePromo applies 3D Bank x Region x Tier filtering and scoring.
func EvaluatePromo(in EvalInput) model.PromoItem {
	if in.Source == "" {
		in.Source = "manual"
	}
	if in.SourceLabel == "" {
		in.SourceLabel = "手动投喂"
	}
	cleanTitle := NormalizeText(in.Title)
	cleanBody := NormalizeText(in.Body)
	fullText := strings.TrimSpace(cleanTitle + " " + cleanBody)
	now := time.Now()
	if in.FetchedAt != "" {
		for _, layout := range []string{time.DateTime, time.RFC3339, "2006-01-02T15:04:05"} {
			if original, err := time.ParseInLocation(layout, in.FetchedAt, time.Local); err == nil {
				now = original
				break
			}
		}
	}
	nowStr := now.Format(time.DateTime)
	if in.FetchedAt != "" {
		nowStr = in.FetchedAt
	}

	detectedBanks := DetectBanks(fullText)
	detectedPlatforms := DetectPlatforms(fullText)
	detectedRegions := DetectRegions(locationText(fullText))
	estimatedAmount := ExtractAmount(fullText)
	recurrence := DetectRecurrence(fullText)
	suggestedPath := ExtractSuggestedPath(cleanTitle, cleanBody)
	dedupKey := BuildDedupKey(detectedBanks, detectedPlatforms, detectedRegions, estimatedAmount, cleanTitle)

	reasons := []string{}
	warnings := []string{}
	matchedCards := []string{}
	verdict := "maybe"
	score := 3

	// 1. Blocked keywords
	for _, kw := range in.Profile.BlockedKeywords {
		if kw != "" && strings.Contains(fullText, kw) {
			verdict = "filtered"
			score = 1
			reasons = append(reasons, "命中屏蔽词: "+kw)
			break
		}
	}

	// 2. Device check
	if verdict != "filtered" && strings.EqualFold(in.Profile.Device, "iphone") {
		if androidHit := DetectAndroidOnly(fullText); androidHit != "" {
			verdict = "filtered"
			score = 1
			reasons = append(reasons, fmt.Sprintf("设备不符: 限安卓/特定机型 (%s)，当前设备为 %s", androidHit, in.Profile.Device))
		}
	}

	// 3. Question / non-promo chatter
	if verdict != "filtered" && IsQuestionOrNoise(fullText) {
		verdict = "filtered"
		score = 1
		reasons = append(reasons, "疑似求助/水贴，非明确可领活动")
	}

	// 3b. E-commerce good-price
	if verdict != "filtered" {
		if ecomReason := IsEcommerceShoppingItem(fullText, detectedBanks); ecomReason != "" {
			verdict = "filtered"
			score = 1
			reasons = append(reasons, ecomReason)
		}
	}

	// 4. Minimum amount
	if verdict != "filtered" && in.Profile.MinAmount > 0 && estimatedAmount != nil && *estimatedAmount < in.Profile.MinAmount {
		verdict = "filtered"
		score = 1
		reasons = append(reasons, fmt.Sprintf("金额过小: 预估 %s 元 < 门槛 %s 元", formatFloatCompact(*estimatedAmount), formatFloatCompact(in.Profile.MinAmount)))
	}

	unheldReasonTag := ""

	// 5. 3D Bank x Region x Tier matching
	if verdict != "filtered" {
		if len(detectedBanks) > 0 {
			var heldBankCards []model.CardAccount
			for _, c := range in.Profile.Cards {
				if aliases := DetectBanks(c.Bank); len(aliases) == 1 {
					c.Bank = aliases[0]
				}
				if hasString(detectedBanks, c.Bank) {
					heldBankCards = append(heldBankCards, c)
				}
			}
			if len(heldBankCards) == 0 {
				verdict = "unheld"
				unheldReasonTag = "未持卡"
				score = 2
				reasons = append(reasons, "未持卡银行（办卡参考）: "+strings.Join(detectedBanks, ", "))
			} else {
				var candidateCards []model.CardAccount
				if len(detectedRegions) > 0 {
					var regionMatched []model.CardAccount
					for _, c := range heldBankCards {
						if regionMatchesCard(detectedRegions, c) {
							regionMatched = append(regionMatched, c)
						}
					}
					if len(regionMatched) == 0 {
						verdict = "unheld"
						unheldReasonTag = "异地可补办"
						score = 2
						var heldDescs []string
						for _, c := range heldBankCards {
							heldDescs = append(heldDescs, cardLabel(c))
						}
						reasons = append(reasons, fmt.Sprintf("异地银行活动（补卡参考）: 活动限「%s」，你当前持有 %s", strings.Join(detectedRegions, "/"), strings.Join(heldDescs, ", ")))
					} else {
						candidateCards = regionMatched
						reasons = append(reasons, "地区匹配: "+strings.Join(detectedRegions, "/"))
						verdict = "matched"
					}
				} else {
					candidateCards = heldBankCards
					verdict = "matched"
					reasons = append(reasons, "未限定地区（默认全国通用）")
				}

				if verdict == "matched" || verdict == "maybe" {
					eligible, warning := eligibleCards(fullText, candidateCards)
					if warning != "" {
						verdict = "maybe"
						warnings = append(warnings, warning)
					}
					onlyShenzhenICBC := len(eligible) > 0
					for _, c := range eligible {
						matchedCards = append(matchedCards, cardLabel(c))
						if c.Bank != "工商银行" || canonicalRegion(c.Region) != "深圳" {
							onlyShenzhenICBC = false
						}
					}
					if onlyShenzhenICBC && hasString(detectedRegions, "广东") && !hasString(detectedRegions, "深圳") {
						verdict = "maybe"
						warnings = append(warnings, "深圳工行常为独立分行，请确认「广东」活动是否包含深圳")
					}
					if len(matchedCards) > 0 {
						reasons = append(reasons, "持卡命中："+strings.Join(matchedCards, "、"))
					}
				}
			}
		} else if len(detectedPlatforms) > 0 {
			var heldPlats []string
			for _, p := range detectedPlatforms {
				if hasString(in.Profile.Platforms, p) {
					heldPlats = append(heldPlats, p)
				}
			}
			if len(heldPlats) == 0 {
				verdict = "filtered"
				score = 1
				reasons = append(reasons, "未开启平台: "+strings.Join(detectedPlatforms, ", "))
			} else if !containsAny(fullText, platformPromoCues) && estimatedAmount == nil {
				verdict = "filtered"
				score = 1
				reasons = append(reasons, "仅提及平台但无明确领钱/优惠活动线索")
			} else {
				if len(detectedRegions) > 0 {
					userRegions := map[string]bool{}
					for _, r := range in.Profile.LivingRegions {
						addRegion(userRegions, r)
					}
					for _, c := range in.Profile.Cards {
						addRegion(userRegions, c.Region)
						if c.Region == "" {
							addRegion(userRegions, c.Province)
						}
					}
					var matchedReg []string
					for _, r := range detectedRegions {
						if userRegions[r] {
							matchedReg = append(matchedReg, r)
						}
					}
					if len(matchedReg) == 0 {
						verdict = "filtered"
						score = 1
						reasons = append(reasons, fmt.Sprintf("平台地区不符: 限「%s」", strings.Join(detectedRegions, "/")))
					} else {
						verdict = "matched"
						reasons = append(reasons, fmt.Sprintf("平台与地区匹配: %s (%s)", strings.Join(heldPlats, ", "), strings.Join(matchedReg, "/")))
					}
				} else {
					verdict = "matched"
					reasons = append(reasons, "常用平台匹配: "+strings.Join(heldPlats, ", "))
				}
			}
		} else {
			if containsAny(fullText, strongPromoCues) {
				isUniversalCash := containsAny(fullText, []string{"现jin", "现金", "直接提现", "话费", "话费券", "话费劵"})
				if len(detectedRegions) > 0 {
					userRegions := map[string]bool{}
					for _, r := range in.Profile.LivingRegions {
						addRegion(userRegions, r)
					}
					for _, c := range in.Profile.Cards {
						addRegion(userRegions, c.Region)
						if c.Region == "" {
							addRegion(userRegions, c.Province)
						}
					}
					regOK := false
					for _, r := range detectedRegions {
						if userRegions[r] {
							regOK = true
							break
						}
					}
					if !regOK {
						verdict = "filtered"
						score = 1
						reasons = append(reasons, fmt.Sprintf("地区不符: 限「%s」", strings.Join(detectedRegions, "/")))
					} else if isUniversalCash {
						verdict = "matched"
						reasons = append(reasons, "现金/话费通用活动")
					} else {
						verdict = "maybe"
						reasons = append(reasons, "含线报关键词，未识别出具体银行/平台，建议人工扫一眼")
					}
				} else if isUniversalCash {
					verdict = "matched"
					reasons = append(reasons, "现金/话费通用活动")
				} else {
					verdict = "maybe"
					reasons = append(reasons, "含线报关键词，未识别出具体银行/平台，建议人工扫一眼")
				}
			} else {
				verdict = "filtered"
				score = 1
				reasons = append(reasons, "未识别到你持有的银行、常用平台或明确优惠线索")
			}
		}
	}

	// 6. Score & category
	if verdict == "matched" || verdict == "maybe" {
		if verdict == "matched" {
			score = 3
		} else {
			score = 2
		}
		if estimatedAmount != nil {
			if *estimatedAmount >= 10 {
				if verdict == "matched" {
					score = 5
				} else {
					score = 4
				}
			} else if *estimatedAmount >= 5 {
				if verdict == "matched" {
					score = 4
				} else {
					score = 3
				}
			} else if *estimatedAmount >= 2 && score < 3 {
				score = 3
			}
		}
		if (recurrence == "monthly" || recurrence == "weekly") && verdict == "matched" && score < 5 {
			score++
		}
	}

	category, subTags := ClassifyCategory(fullText, verdict, detectedBanks, detectedPlatforms)

	generatedID := in.ItemID
	if generatedID == "" {
		if in.TID != "" {
			generatedID = in.Source + "_" + in.TID
		} else {
			sum := md5.Sum([]byte(fmt.Sprintf("%s|%s|%s", in.Source, cleanTitle, nowStr)))
			generatedID = hex.EncodeToString(sum[:])[:14]
		}
	}

	titleOut := truncateRunes(cleanTitle, 120)
	if titleOut == "" {
		titleOut = truncateRunes(cleanBody, 60)
	}
	pubAt := in.PublishedAt
	if pubAt == "" {
		pubAt = nowStr
	}
	imgs := in.Images
	if imgs == nil {
		imgs = []string{}
	}

	item := model.PromoItem{
		ID:                generatedID,
		Source:            in.Source,
		SourceLabel:       in.SourceLabel,
		TID:               in.TID,
		Title:             titleOut,
		Body:              cleanBody,
		URL:               in.URL,
		Author:            in.Author,
		PublishedAt:       pubAt,
		FetchedAt:         nowStr,
		ExpiresAt:         ExtractDeadline(fullText, now),
		Views:             in.Views,
		Replies:           in.Replies,
		Images:            imgs,
		Verdict:           verdict,
		Category:          category,
		UnheldReasonTag:   unheldReasonTag,
		SubTags:           subTags,
		Score:             score,
		Reasons:           reasons,
		Warnings:          warnings,
		MatchedCards:      matchedCards,
		DetectedBanks:     detectedBanks,
		DetectedPlatforms: detectedPlatforms,
		DetectedRegions:   detectedRegions,
		EstimatedAmount:   estimatedAmount,
		Recurrence:        recurrence,
		SuggestedPath:     suggestedPath,
		DedupKey:          dedupKey,
	}
	item.Normalize()
	return item
}

// ChatBlock represents a parsed message block from pasted WeChat/Qinfeng text.
type ChatBlock struct {
	Sender string
	Time   string
	Text   string
}

var deadlineLinePrefix = regexp.MustCompile("^" + deadlinePrefix.String())

func chatHeader(line string) []string {
	m := wechatHeaderRe.FindStringSubmatch(line)
	if m != nil && deadlinePrefix.MatchString(m[1]) {
		// A line such as “截止 18:00” is message content.
		return nil
	}
	return m
}

// SplitChatPaste splits pasted WeChat / Qinfeng chat records into candidate blocks.
func SplitChatPaste(rawText string) []ChatBlock {
	text := strings.TrimSpace(strings.ReplaceAll(rawText, "\r\n", "\n"))
	if text == "" {
		return []ChatBlock{}
	}
	lines := strings.Split(text, "\n")
	hasWechatHeaders := false
	for _, line := range lines {
		if chatHeader(strings.TrimSpace(line)) != nil {
			hasWechatHeaders = true
			break
		}
	}

	var blocks []ChatBlock
	if hasWechatHeaders {
		currentSender := "群主"
		currentTime := ""
		var buf []string
		for _, line := range lines {
			stripped := strings.TrimSpace(line)
			if m := chatHeader(stripped); m != nil {
				if len(buf) > 0 {
					msg := strings.TrimSpace(strings.Join(buf, "\n"))
					if msg != "" && !retractOrEmojiRe.MatchString(msg) {
						blocks = append(blocks, ChatBlock{Sender: currentSender, Time: currentTime, Text: msg})
					}
					buf = nil
				}
				currentSender = strings.TrimRight(strings.TrimSpace(m[1]), ":")
				currentTime = strings.TrimSpace(m[2])
			} else if stripped != "" && !retractOrEmojiRe.MatchString(stripped) {
				buf = append(buf, stripped)
			}
		}
		if len(buf) > 0 {
			msg := strings.TrimSpace(strings.Join(buf, "\n"))
			if msg != "" && !retractOrEmojiRe.MatchString(msg) {
				blocks = append(blocks, ChatBlock{Sender: currentSender, Time: currentTime, Text: msg})
			}
		}
		return blocks
	}

	rawParas := blankLinesRe.Split(text, -1)
	var paragraphs []string
	for _, p := range rawParas {
		if tp := strings.TrimSpace(p); tp != "" {
			paragraphs = append(paragraphs, tp)
		}
	}
	if len(paragraphs) > 1 {
		for _, p := range paragraphs {
			if !retractOrEmojiRe.MatchString(p) {
				blocks = append(blocks, ChatBlock{Sender: "群主", Time: "", Text: p})
			}
		}
		return blocks
	}

	var nonEmpty []string
	allShort := true
	for _, ln := range lines {
		tl := strings.TrimSpace(ln)
		if tl != "" && !retractOrEmojiRe.MatchString(tl) {
			nonEmpty = append(nonEmpty, tl)
			if utf8.RuneCountInString(tl) > 120 {
				allShort = false
			}
		}
	}
	if len(nonEmpty) > 1 && allShort {
		for _, ln := range nonEmpty {
			clock := deadlineClockRe.FindString(ln)
			if len(blocks) > 0 && clock != "" && deadlineLinePrefix.MatchString(strings.TrimSpace(strings.TrimSuffix(ln, clock))) {
				blocks[len(blocks)-1].Text += "\n" + ln
				continue
			}
			blocks = append(blocks, ChatBlock{Sender: "群主", Time: "", Text: ln})
		}
	} else if len(nonEmpty) > 0 {
		blocks = append(blocks, ChatBlock{Sender: "群主", Time: "", Text: strings.Join(nonEmpty, "\n")})
	}
	return blocks
}

// EnhanceWithLLM optionally refines verdict/path/recurrence via an OpenAI-compatible API.
func EnhanceWithLLM(item model.PromoItem, profile model.UserProfile) model.PromoItem {
	return EnhanceWithContext(context.Background(), item, profile)
}
func EnhanceWithContext(ctx context.Context, item model.PromoItem, profile model.UserProfile) model.PromoItem {
	if !profile.LLM.Enabled || profile.LLM.APIKey == "" || profile.LLM.BaseURL == "" {
		return item
	}
	if item.Verdict == "filtered" {
		return item
	}

	var cardParts []string
	for _, c := range profile.Cards {
		cardParts = append(cardParts, fmt.Sprintf("%s-%s-%s", c.Bank, c.Region, c.Tier))
	}
	prompt := fmt.Sprintf(
		"你是个人信用卡与银行立减金线报助手。请根据用户持卡画像判断这条线报是否值得领，并提炼抗失效的App领取路径。只输出JSON，字段："+
			`{"verdict":"matched|maybe|filtered","score":1-5,"recurrence":"monthly|weekly|daily|flash","estimated_amount":数字或null,"suggested_path":"简明路径","reason":"一句话原因"}。`+"\n"+
			"用户设备：%s；常驻地区：%s；持卡：%s；最低金额：%s元。\n线报标题：%s\n线报正文：%s",
		profile.Device,
		strings.Join(profile.LivingRegions, ","),
		strings.Join(cardParts, "; "),
		formatFloatCompact(profile.MinAmount),
		item.Title,
		truncateRunes(item.Body, 500),
	)

	reqBody, _ := json.Marshal(map[string]any{
		"model":       profile.LLM.Model,
		"messages":    []map[string]string{{"role": "user", "content": prompt}},
		"temperature": 0.1,
		"max_tokens":  250,
	})
	endpoint := strings.TrimRight(profile.LLM.BaseURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return item
	}
	req.Header.Set("Authorization", "Bearer "+profile.LLM.APIKey)
	req.Header.Set("Content-Type", "application/json")

	cli := &http.Client{Timeout: 12 * time.Second}
	resp, err := cli.Do(req)
	if err != nil {
		return item
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return item
	}

	var apiResp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&apiResp); err != nil || len(apiResp.Choices) == 0 {
		return item
	}
	return applyRefinement(item, profile, apiResp.Choices[0].Message.Content)
}

// An optional refinement cannot supply a missing card or bypass local rules.
func applyRefinement(item model.PromoItem, profile model.UserProfile, content string) model.PromoItem {
	m := jsonObjectRe.FindString(content)
	if m == "" {
		return item
	}
	var parsed struct {
		Verdict         string   `json:"verdict"`
		Score           int      `json:"score"`
		Recurrence      string   `json:"recurrence"`
		EstimatedAmount *float64 `json:"estimated_amount"`
		SuggestedPath   string   `json:"suggested_path"`
		Reason          string   `json:"reason"`
	}
	if err := json.Unmarshal([]byte(m), &parsed); err != nil {
		return item
	}
	if item.Verdict != "unheld" && item.Verdict != "filtered" {
		switch parsed.Verdict {
		case "matched":
			if len(item.Warnings) == 0 {
				item.Verdict = "matched"
			}
		case "maybe", "filtered":
			item.Verdict = parsed.Verdict
		}
	}
	if parsed.Score >= 1 && parsed.Score <= 5 {
		item.Score = parsed.Score
	}
	if parsed.Recurrence == "monthly" || parsed.Recurrence == "weekly" || parsed.Recurrence == "daily" || parsed.Recurrence == "flash" {
		item.Recurrence = parsed.Recurrence
	}
	if parsed.EstimatedAmount != nil && *parsed.EstimatedAmount >= 0 && *parsed.EstimatedAmount <= 1e6 {
		v := *parsed.EstimatedAmount
		item.EstimatedAmount = &v
	}
	if parsed.SuggestedPath != "" {
		item.SuggestedPath = truncateRunes(parsed.SuggestedPath, 160)
	}
	if parsed.Reason != "" {
		item.Reasons = append(item.Reasons, "AI精筛: "+parsed.Reason)
	}
	if item.EstimatedAmount != nil && *item.EstimatedAmount < profile.MinAmount {
		item.Verdict = "filtered"
		item.Reasons = append(item.Reasons, "精筛金额低于最低金额")
	}
	switch item.Verdict {
	case "filtered":
		item.Score = 1
		item.UnheldReasonTag = ""
		item.MatchedCards = []string{}
	case "unheld":
		item.Score = 2
	}
	item.Category, item.SubTags = ClassifyCategory(item.Title+" "+item.Body, item.Verdict, item.DetectedBanks, item.DetectedPlatforms)
	item.DedupKey = BuildDedupKey(item.DetectedBanks, item.DetectedPlatforms, item.DetectedRegions, item.EstimatedAmount, item.Title)
	return item
}
