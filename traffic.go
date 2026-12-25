package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

const (
	unitKB = 1024.0
	unitMB = 1024.0 * 1024.0
	unitGB = 1024.0 * 1024.0 * 1024.0
	unitTB = 1024.0 * 1024.0 * 1024.0 * 1024.0
)

type CarrierPreset struct {
	ID           string   `json:"id"`
	CarrierName  string   `json:"carrier_name"`
	QueryNumber  string   `json:"query_number"`
	QueryCmd     string   `json:"query_cmd"`
	FallbackCmds []string `json:"fallback_cmds"`
	Note         string   `json:"note"`
}

type ParsedTrafficSMS struct {
	SMSID          int    `json:"sms_id"`
	Number         string `json:"number"`
	Date           string `json:"date"`
	Category       string `json:"category"` // "general" or "directional"
	CutoffTime     string `json:"cutoff_time"`
	TotalBytes     int64  `json:"total_bytes"`     // -1 if unknown
	UsedBytes      int64  `json:"used_bytes"`      // -1 if unknown
	RemainBytes    int64  `json:"remain_bytes"`    // -1 if unknown
	OverageBytes   int64  `json:"overage_bytes"`   // 0 if none
	CarryoverBytes int64  `json:"carryover_bytes"` // -1 if not mentioned
	DirTotalBytes  int64  `json:"dir_total_bytes"` // -1 if none (e.g. itemized 108 reply includes both general & directional)
	DirUsedBytes   int64  `json:"dir_used_bytes"`  // -1 if none
	DirRemainBytes int64  `json:"dir_remain_bytes"`
	PackCount      int    `json:"pack_count"` // number of summed general packs for itemized replies
	Exhausted      bool   `json:"exhausted"`
	Excerpt        string `json:"excerpt"`
	RawContent     string `json:"raw_content"`
}

type TrafficAnchor struct {
	Source              string `json:"source"` // "sms" or "manual"
	CalibratedAt        string `json:"calibrated_at"`
	SMSID               int    `json:"sms_id,omitempty"`
	SMSNumber           string `json:"sms_number,omitempty"`
	SMSCutoffTime       string `json:"sms_cutoff_time,omitempty"`
	SMSExcerpt          string `json:"sms_excerpt,omitempty"`
	OfficialTotalBytes  int64  `json:"official_total_bytes"`
	OfficialUsedBytes   int64  `json:"official_used_bytes"`
	OfficialRemainBytes int64  `json:"official_remain_bytes"`
	OfficialOverageB    int64  `json:"official_overage_bytes"`
	DirTotalBytes       int64  `json:"dir_total_bytes,omitempty"`
	DirUsedBytes        int64  `json:"dir_used_bytes,omitempty"`
	DirRemainBytes      int64  `json:"dir_remain_bytes,omitempty"`
	CounterAtCalib      int64  `json:"counter_at_calib"`
	BillingCycleKey     string `json:"billing_cycle_key"`
}

type SIMTrafficConfig struct {
	ICCID          string         `json:"iccid"`
	CarrierName    string         `json:"carrier_name"`
	QueryNumber    string         `json:"query_number"`
	QueryCmd       string         `json:"query_cmd"`
	BillingDay     int            `json:"billing_day"`      // 1..28
	PlanTotalBytes int64          `json:"plan_total_bytes"` // 0 = follow SMS official total
	Anchor         *TrafficAnchor `json:"anchor,omitempty"`
}

type TrafficStateFile struct {
	Version int                         `json:"version"`
	Cards   map[string]SIMTrafficConfig `json:"cards"`
}

type TrafficView struct {
	ICCID                string             `json:"iccid"`
	CarrierName          string             `json:"carrier_name"`
	QueryNumber          string             `json:"query_number"`
	QueryCmd             string             `json:"query_cmd"`
	BillingDay           int                `json:"billing_day"`
	PlanTotalBytes       int64              `json:"plan_total_bytes"`
	CycleKey             string             `json:"cycle_key"`
	CycleStart           string             `json:"cycle_start"`
	CycleEnd             string             `json:"cycle_end"`
	DaysElapsed          int                `json:"days_elapsed"`
	DaysRemaining        int                `json:"days_remaining"`
	Calibrated           bool               `json:"calibrated"`
	CycleExpired         bool               `json:"cycle_expired"`
	CounterResetDetected bool               `json:"counter_reset_detected"`
	StatusLabel          string             `json:"status_label"`
	Anchor               *TrafficAnchor     `json:"anchor,omitempty"`
	CounterNowBytes      int64              `json:"counter_now_bytes"`
	DeltaSinceCalibBytes int64              `json:"delta_since_calib_bytes"`
	EffectiveTotalBytes  int64              `json:"effective_total_bytes"`
	EffectiveUsedBytes   int64              `json:"effective_used_bytes"`
	EffectiveRemainBytes int64              `json:"effective_remain_bytes"`
	OverageBytes         int64              `json:"overage_bytes"`
	UsedPercent          float64            `json:"used_percent"`
	DailyAvgBytes        int64              `json:"daily_avg_bytes"`
	EstDaysLeft          float64            `json:"est_days_left"`
	LocalDayBytes        int64              `json:"local_day_bytes"`
	LocalMonthBytes      int64              `json:"local_month_bytes"`
	LocalSessionBytes    int64              `json:"local_session_bytes"`
	LocalTotalBytes      int64              `json:"local_total_bytes"`
	Preset               CarrierPreset      `json:"preset"`
	AllPresets           []CarrierPreset    `json:"all_presets"`
	StatePath            string             `json:"state_path"`
}

func BuiltinCarrierPresets() []CarrierPreset {
	return []CarrierPreset{
		{
			ID:           "ctcc",
			CarrierName:  "中国电信",
			QueryNumber:  "10001",
			QueryCmd:     "108",
			FallbackCmds: []string{"108", "CXLL", "1081"},
			Note:         "首选 108（返回各流量包明细，已自动汇总通用包并分离定向包）",
		},
		{
			ID:           "cucc",
			CarrierName:  "中国联通",
			QueryNumber:  "10010",
			QueryCmd:     "CXLL",
			FallbackCmds: []string{"CXLL", "1071", "107"},
			Note:         "首选 CXLL（总余量摘要），部分省分可用 1071 查明细",
		},
		{
			ID:           "cmcc",
			CarrierName:  "中国移动",
			QueryNumber:  "10086",
			QueryCmd:     "CXLL",
			FallbackCmds: []string{"CXLL", "18", "CXGPRS", "101"},
			Note:         "首选 CXLL，部分省分可用 18 或 CXGPRS",
		},
		{
			ID:           "cbn",
			CarrierName:  "中国广电",
			QueryNumber:  "10099",
			QueryCmd:     "CXLL",
			FallbackCmds: []string{"CXLL", "CXYL", "CXTCYL"},
			Note:         "首选 CXLL（部分省分可用 CXYL 或 CXTCYL）",
		},
	}
}

func DefaultCarrierPreset(mcc, mnc, operatorName string) CarrierPreset {
	presets := BuiltinCarrierPresets()
	op := strings.ToLower(operatorName)
	code := mcc + "-" + mnc
	switch {
	case code == "460-03" || code == "460-05" || code == "460-11" || strings.Contains(op, "telecom") || strings.Contains(op, "电信"):
		return presets[0]
	case code == "460-01" || code == "460-06" || code == "460-09" || code == "460-30" || strings.Contains(op, "unicom") || strings.Contains(op, "联通"):
		return presets[1]
	case code == "460-00" || code == "460-02" || code == "460-04" || code == "460-07" || code == "460-08" || strings.Contains(op, "mobile") || strings.Contains(op, "移动"):
		return presets[2]
	case code == "460-15" || strings.Contains(op, "broadnet") || strings.Contains(op, "cbn") || strings.Contains(op, "广电"):
		return presets[3]
	default:
		p := presets[0]
		if strings.TrimSpace(operatorName) != "" {
			p.CarrierName = strings.TrimSpace(operatorName)
		}
		return p
	}
}

// ZTE stock WebUI SMS encoding helpers (verified from /www/js/service_rpc.js)
func encodeZTESMSHex(s string) string {
	u16 := utf16.Encode([]rune(s))
	buf := make([]byte, len(u16)*2)
	for i, v := range u16 {
		buf[2*i] = byte(v >> 8)
		buf[2*i+1] = byte(v)
	}
	return strings.ToUpper(hex.EncodeToString(buf))
}

func detectZTESMSEncodeType(s string) string {
	for _, r := range s {
		if r > 0x7F {
			return "UNICODE"
		}
	}
	return "GSM7_default"
}

func formatZTESMSTime(t time.Time) string {
	_, offsetSec := t.Zone()
	offsetHr := offsetSec / 3600
	tzStr := fmt.Sprintf("+%d", offsetHr)
	if offsetHr < 0 {
		tzStr = fmt.Sprintf("%d", offsetHr)
	}
	return fmt.Sprintf("%02d;%02d;%02d;%02d;%02d;%02d;%s",
		t.Year()%100, int(t.Month()), t.Day(), t.Hour(), t.Minute(), t.Second(), tzStr)
}

func buildZTESendSMSCommand(number, body string, now time.Time) (cmd string, encodeType string, hexBody string) {
	encodeType = detectZTESMSEncodeType(body)
	hexBody = encodeZTESMSHex(body)
	payload, _ := json.Marshal(map[string]string{
		"number":       number,
		"sms_time":     formatZTESMSTime(now),
		"message_body": hexBody,
		"id":           "-1",
		"encode_type":  encodeType,
	})
	safeJSON := strings.ReplaceAll(string(payload), "'", `'\''`)
	return fmt.Sprintf(`ubus call zwrt_wms zte_libwms_send_sms '%s'`, safeJSON), encodeType, hexBody
}

// ---------- Carrier Traffic SMS Parser ----------

var (
	reCutoff = regexp.MustCompile(`(?:截至|截止到|截止至|截止)\s*((?:20\d{2}年)?(?:\d{1,2}月)?\d{1,2}日\s*\d{1,2}(?:时\d{1,2}分|时|:\d{2}(?::\d{2})?)|(?:20\d{2}[-/])?\d{1,2}[-/]\d{1,2}\s+\d{1,2}:\d{2}(?::\d{2})?)`)

	// Quantity pattern supporting both single ("49.94GB", "500MB") and composite ("12GB345MB", "12G 345M")
	qtyPat = `(\d+(?:\.\d+)?\s*(?:TB|GB|MB|KB|T|G|M)(?:\s*\d+(?:\.\d+)?\s*(?:GB|MB|KB|G|M|K))?)`
	reAtom = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(TB|GB|MB|KB|T|G|M|K)`)

	// Explicit traffic quantity patterns (telecom unit: 1 GB = 1024 MB)
	reTotalList = []*regexp.Regexp{
		regexp.MustCompile(`(?:国内(?:手机)?上网流量总量|国内通用流量(?:总量|总额|共)|可用国内上网流量|含国内定向上网流量|套餐内(?:国内)?(?:通用)?流量(?:总量|总额|共)?|本月(?:国内)?(?:通用)?(?:总)?流量(?:总量|总额|共)?|总流量|流量总量|总额)\s*[:：为]?\s*` + qtyPat),
	}
	reUsedList = []*regexp.Regexp{
		regexp.MustCompile(`(?:国内(?:通用|上网)?流量已用|通用流量已使用|已使用(?:国内)?(?:通用|上网)?流量|已使用|已用|累计已用|累计使用)\s*[:：为]?\s*` + qtyPat),
	}
	reRemainList = []*regexp.Regexp{
		regexp.MustCompile(`(?:国内(?:通用|上网)?流量剩余|通用流量剩余|剩余(?:国内)?(?:通用|上网)?流量|当前计费月剩余流量|可用流量剩余|剩余流量|剩余|还剩)\s*[:：为]?\s*` + qtyPat),
	}
	reOverage   = regexp.MustCompile(`(?:历史超出|超出套餐(?:外)?(?:流量)?|套外(?:已用)?流量|超出)\s*[:：为]?\s*` + qtyPat)
	reCarryover = regexp.MustCompile(`上月结转\s*[:：为]?\s*` + qtyPat)
	reExhausted = regexp.MustCompile(`已使用完|已用完|流量已耗尽|余量为0`)

	// Itemized pack line (Telecom "108", Unicom "1071", Mobile/Broadnet multi-line replies)
	rePackLine  = regexp.MustCompile(`^\s*\d+[、.．)]\s*(.+)$`)
	rePackTotal = regexp.MustCompile(`(?:包含|含|总量|总额|共)[^0-9\r\n]{0,16}` + qtyPat)
	rePackUsed  = regexp.MustCompile(`(?:已使用|已用)[^0-9\r\n]{0,8}` + qtyPat)
	rePackRem   = regexp.MustCompile(`(?:剩余|还剩)[^0-9\r\n]{0,8}` + qtyPat)
)

func parseQuantityBytes(raw string) int64 {
	matches := reAtom.FindAllStringSubmatch(raw, -1)
	if len(matches) == 0 {
		return -1
	}
	var sum int64
	for _, m := range matches {
		b := parseUnitBytes(m[1], m[2])
		if b < 0 {
			return -1
		}
		sum += b
	}
	return sum
}

func parseUnitBytes(valStr, unitStr string) int64 {
	v, err := strconv.ParseFloat(valStr, 64)
	if err != nil || v < 0 {
		return -1
	}
	switch strings.ToUpper(strings.TrimSpace(unitStr)) {
	case "TB", "T":
		return int64(math.Round(v * unitTB))
	case "GB", "G":
		return int64(math.Round(v * unitGB))
	case "MB", "M":
		return int64(math.Round(v * unitMB))
	case "KB", "K":
		return int64(math.Round(v * unitKB))
	default:
		return -1
	}
}

func firstMatchBytes(text string, list []*regexp.Regexp) int64 {
	for _, re := range list {
		if m := re.FindStringSubmatch(text); len(m) >= 2 {
			return parseQuantityBytes(m[1])
		}
	}
	return -1
}

// parseItemizedTrafficSMS parses numbered multi-pack carrier replies (Telecom 108, Unicom 1071, Mobile/Broadnet lists).
func parseItemizedTrafficSMS(msg SMSMessage, raw string) (ParsedTrafficSMS, bool) {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	var genTotal, genUsed, genRem int64
	var dirTotal, dirUsed, dirRem int64
	hasGenTotal, hasGenUsed, hasGenRem := false, false, false
	hasDirTotal, hasDirUsed, hasDirRem := false, false, false
	genCount, dirCount := 0, 0

	for _, line := range lines {
		lm := rePackLine.FindStringSubmatch(line)
		if len(lm) < 2 {
			continue
		}
		item := lm[1]
		if !strings.Contains(item, "流量") && !strings.Contains(item, "套餐") && !strings.Contains(item, "结转") {
			continue
		}
		tm := rePackTotal.FindStringSubmatch(item)
		um := rePackUsed.FindStringSubmatch(item)
		rm := rePackRem.FindStringSubmatch(item)
		if len(tm) < 2 && len(um) < 2 && len(rm) < 2 {
			continue
		}
		var pt, pu, pr int64 = -1, -1, -1
		if len(tm) >= 2 {
			pt = parseQuantityBytes(tm[1])
		}
		if len(um) >= 2 {
			pu = parseQuantityBytes(um[1])
		}
		if len(rm) >= 2 {
			pr = parseQuantityBytes(rm[1])
		}
		if pt < 0 && pu >= 0 && pr >= 0 {
			pt = pu + pr
		}
		if pr < 0 && pt >= 0 && pu >= 0 {
			if pt >= pu {
				pr = pt - pu
			} else {
				pr = 0
			}
		}
		if pu < 0 && pt >= 0 && pr >= 0 {
			if pt >= pr {
				pu = pt - pr
			} else {
				pu = 0
			}
		}
		if pt < 0 && pu < 0 && pr < 0 {
			continue
		}

		isDir := strings.Contains(item, "定向") || strings.Contains(item, "专属") || strings.Contains(item, "免流") || strings.Contains(item, "闲时") || strings.Contains(item, "省内")
		if isDir {
			if pt >= 0 {
				dirTotal += pt
				hasDirTotal = true
			}
			if pu >= 0 {
				dirUsed += pu
				hasDirUsed = true
			}
			if pr >= 0 {
				dirRem += pr
				hasDirRem = true
			}
			dirCount++
		} else {
			if pt >= 0 {
				genTotal += pt
				hasGenTotal = true
			}
			if pu >= 0 {
				genUsed += pu
				hasGenUsed = true
			}
			if pr >= 0 {
				genRem += pr
				hasGenRem = true
			}
			genCount++
		}
	}

	if genCount+dirCount < 2 {
		return ParsedTrafficSMS{}, false
	}

	out := ParsedTrafficSMS{
		SMSID:          msg.ID,
		Number:         msg.Number,
		Date:           msg.Date,
		Category:       "general",
		CutoffTime:     msg.Date,
		TotalBytes:     -1,
		UsedBytes:      -1,
		RemainBytes:    -1,
		CarryoverBytes: -1,
		DirTotalBytes:  -1,
		DirUsedBytes:   -1,
		DirRemainBytes: -1,
		RawContent:     raw,
	}
	if m := reCutoff.FindStringSubmatch(raw); len(m) >= 2 {
		out.CutoffTime = strings.TrimSpace(m[1])
	}
	if genCount > 0 {
		if hasGenTotal {
			out.TotalBytes = genTotal
		}
		if hasGenUsed {
			out.UsedBytes = genUsed
		}
		if hasGenRem {
			out.RemainBytes = genRem
		}
		if out.TotalBytes < 0 && out.UsedBytes >= 0 && out.RemainBytes >= 0 {
			out.TotalBytes = out.UsedBytes + out.RemainBytes
		}
		out.PackCount = genCount
		out.Exhausted = out.RemainBytes == 0 && out.TotalBytes > 0
		if dirCount > 0 {
			if hasDirTotal {
				out.DirTotalBytes = dirTotal
			} else if hasDirRem {
				out.DirTotalBytes = dirRem
			}
			if hasDirUsed {
				out.DirUsedBytes = dirUsed
			} else {
				out.DirUsedBytes = 0
			}
			if hasDirRem {
				out.DirRemainBytes = dirRem
			}
		}
		out.Excerpt = fmt.Sprintf("套餐明细汇总：%d 个通用项（共 %.2f GB，已用 %.2f GB，剩余 %.2f GB）",
			genCount, math.Max(0, float64(out.TotalBytes))/unitGB, math.Max(0, float64(out.UsedBytes))/unitGB, math.Max(0, float64(out.RemainBytes))/unitGB)
		if dirCount > 0 {
			out.Excerpt += fmt.Sprintf("；另有 %d 个定向/限域项", dirCount)
		}
	} else {
		out.Category = "directional"
		if hasDirTotal {
			out.TotalBytes = dirTotal
		}
		if hasDirUsed {
			out.UsedBytes = dirUsed
		}
		if hasDirRem {
			out.RemainBytes = dirRem
		}
		out.PackCount = dirCount
		out.Exhausted = out.RemainBytes == 0 && out.TotalBytes > 0
		out.Excerpt = fmt.Sprintf("定向包汇总：%d 个定向项（共 %.2f GB，剩余 %.2f GB）",
			dirCount, math.Max(0, float64(out.TotalBytes))/unitGB, math.Max(0, float64(out.RemainBytes))/unitGB)
	}
	return out, true
}

// ParseCarrierTrafficSMS extracts structured traffic data from China Telecom/Unicom/Mobile/Broadnet SMS.
func ParseCarrierTrafficSMS(msg SMSMessage) (ParsedTrafficSMS, bool) {
	if msg.Tag == "2" {
		return ParsedTrafficSMS{}, false
	}
	raw := strings.TrimSpace(msg.Content)
	if raw == "" || !strings.Contains(raw, "流量") {
		return ParsedTrafficSMS{}, false
	}
	if itemized, ok := parseItemizedTrafficSMS(msg, raw); ok {
		return itemized, true
	}
	// Strip promotional tails ("回复1039开通39元20GB...", "#温馨提醒#回复【519】了解9.9元5GB...")
	// so promo pack sizes never get confused with actual usage.
	clean := raw
	for _, cut := range []string{"#温馨提醒#", "回复", "超出套餐的流量", "详情查询", "更多流量使用详情"} {
		if idx := strings.Index(clean, cut); idx > 12 {
			clean = clean[:idx]
		}
	}

	out := ParsedTrafficSMS{
		SMSID:          msg.ID,
		Number:         msg.Number,
		Date:           msg.Date,
		Category:       "general",
		TotalBytes:     -1,
		UsedBytes:      -1,
		RemainBytes:    -1,
		CarryoverBytes: -1,
		DirTotalBytes:  -1,
		DirUsedBytes:   -1,
		DirRemainBytes: -1,
		RawContent:     raw,
	}

	if m := reCutoff.FindStringSubmatch(clean); len(m) >= 2 {
		out.CutoffTime = strings.TrimSpace(m[1])
	}

	// Distinguish directional/exclusive traffic alerts (e.g. 星卡 30GB 定向上网流量)
	hasDir := strings.Contains(clean, "定向") || strings.Contains(clean, "专属流量") || strings.Contains(clean, "免流")
	hasGen := strings.Contains(clean, "通用") || strings.Contains(clean, "国内手机上网流量") || strings.Contains(clean, "可用国内上网流量")
	if hasDir && !hasGen {
		out.Category = "directional"
	}

	if m := reCarryover.FindStringSubmatch(clean); len(m) >= 2 {
		out.CarryoverBytes = parseQuantityBytes(m[1])
	}

	// Remove parenthetical carryover clause before matching total/used/remain
	cleanNoParen := reCarryover.ReplaceAllString(clean, "")

	// If summary explicitly has a "其中：..." breakdown clause, prefer the headline summary before "其中"
	// so secondary directional/add-on clauses don't shadow the main remaining figure.
	headline := cleanNoParen
	if idx := strings.Index(headline, "其中"); idx > 15 {
		headline = headline[:idx]
	}

	out.TotalBytes = firstMatchBytes(headline, reTotalList)
	out.UsedBytes = firstMatchBytes(headline, reUsedList)
	out.RemainBytes = firstMatchBytes(headline, reRemainList)
	if out.TotalBytes < 0 {
		out.TotalBytes = firstMatchBytes(cleanNoParen, reTotalList)
	}
	if out.UsedBytes < 0 {
		out.UsedBytes = firstMatchBytes(cleanNoParen, reUsedList)
	}
	if out.RemainBytes < 0 {
		out.RemainBytes = firstMatchBytes(cleanNoParen, reRemainList)
	}
	out.Exhausted = reExhausted.MatchString(cleanNoParen)

	if m := reOverage.FindStringSubmatch(cleanNoParen); len(m) >= 2 {
		if b := parseQuantityBytes(m[1]); b >= 0 {
			out.OverageBytes = b
		}
	}

	// Must have at least one actual usage/remaining/exhausted signal (not just a promo mentioning a pack size)
	if out.UsedBytes < 0 && out.RemainBytes < 0 && !out.Exhausted {
		return ParsedTrafficSMS{}, false
	}

	// Reconcile 3rd quantity cleanly
	if out.Exhausted {
		if out.RemainBytes < 0 {
			out.RemainBytes = 0
		}
		if out.UsedBytes < 0 && out.TotalBytes >= 0 {
			out.UsedBytes = out.TotalBytes
		}
	}
	if out.TotalBytes < 0 && out.UsedBytes >= 0 && out.RemainBytes >= 0 {
		out.TotalBytes = out.UsedBytes + out.RemainBytes
	}
	if out.RemainBytes < 0 && out.TotalBytes >= 0 && out.UsedBytes >= 0 {
		if out.TotalBytes >= out.UsedBytes {
			out.RemainBytes = out.TotalBytes - out.UsedBytes
		} else {
			out.RemainBytes = 0
		}
	}
	if out.UsedBytes < 0 && out.TotalBytes >= 0 && out.RemainBytes >= 0 {
		if out.TotalBytes >= out.RemainBytes {
			out.UsedBytes = out.TotalBytes - out.RemainBytes
		} else {
			out.UsedBytes = 0
		}
	}

	r := []rune(strings.TrimSpace(clean))
	if len(r) > 90 {
		out.Excerpt = string(r[:90]) + "..."
	} else {
		out.Excerpt = string(r)
	}
	return out, true
}

// ScanTrafficSMS parses and deduplicates carrier traffic messages (newest first).
func ScanTrafficSMS(msgs []SMSMessage) []ParsedTrafficSMS {
	seen := make(map[string]bool)
	var out []ParsedTrafficSMS
	// Sort descending by SMS ID so newest copy wins deduplication
	sorted := append([]SMSMessage(nil), msgs...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ID > sorted[j].ID })

	for _, m := range sorted {
		parsed, ok := ParseCarrierTrafficSMS(m)
		if !ok {
			continue
		}
		dedupKey := fmt.Sprintf("%s|%s|%s|%d|%d|%d",
			parsed.Number, parsed.Category, parsed.CutoffTime, parsed.TotalBytes, parsed.UsedBytes, parsed.RemainBytes)
		if seen[dedupKey] {
			continue
		}
		seen[dedupKey] = true
		out = append(out, parsed)
	}
	return out
}

// ---------- Billing Cycle & Persistent Anchor Store ----------

func computeBillingCycle(now time.Time, billingDay int) (key, startStr, endStr string, daysElapsed, daysRemaining int) {
	if billingDay < 1 || billingDay > 28 {
		billingDay = 1
	}
	y, m, d := now.Year(), now.Month(), now.Day()
	var start time.Time
	if d >= billingDay {
		start = time.Date(y, m, billingDay, 0, 0, 0, 0, now.Location())
	} else {
		start = time.Date(y, m-1, billingDay, 0, 0, 0, 0, now.Location())
	}
	nextStart := time.Date(start.Year(), start.Month()+1, billingDay, 0, 0, 0, 0, now.Location())
	end := nextStart.AddDate(0, 0, -1)

	todayStart := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	daysElapsed = int(todayStart.Sub(start).Hours()/24) + 1
	if daysElapsed < 1 {
		daysElapsed = 1
	}
	daysRemaining = int(nextStart.Sub(todayStart).Hours() / 24)
	if daysRemaining < 0 {
		daysRemaining = 0
	}
	return start.Format("2006-01"), start.Format("2006-01-02"), end.Format("2006-01-02"), daysElapsed, daysRemaining
}

type TrafficStore struct {
	path string
	mu   sync.RWMutex
	data TrafficStateFile
}

func NewTrafficStore(path string) *TrafficStore {
	ts := &TrafficStore{
		path: path,
		data: TrafficStateFile{
			Version: 1,
			Cards:   make(map[string]SIMTrafficConfig),
		},
	}
	ts.load()
	return ts
}

func (ts *TrafficStore) load() {
	b, err := os.ReadFile(ts.path)
	if err != nil {
		return
	}
	var loaded TrafficStateFile
	if err := json.Unmarshal(b, &loaded); err == nil && loaded.Cards != nil {
		ts.data = loaded
	}
}

func (ts *TrafficStore) saveLocked() error {
	if ts.path == "" {
		return nil
	}
	if dir := filepath.Dir(ts.path); dir != "" && dir != "." {
		_ = os.MkdirAll(dir, 0755)
	}
	b, err := json.MarshalIndent(ts.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := ts.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0600); err == nil {
		if err := os.Rename(tmp, ts.path); err == nil {
			return nil
		}
		_ = os.Remove(tmp)
	}
	// Fallback direct write (avoids temp-file rename blocks on Windows);
	// if OS security policy still blocks unsigned `go run` disk writes in local preview, keep in-memory state working.
	if err := os.WriteFile(ts.path, b, 0600); err != nil {
		if !strings.HasPrefix(ts.path, "/cache/") {
			return nil
		}
		return err
	}
	return nil
}

func cardKeyFromSnap(snap Snapshot) string {
	if id := strings.TrimSpace(snap.SIM.ICCID); id != "" {
		return id
	}
	return "default"
}

func (ts *TrafficStore) getOrInitLocked(snap Snapshot) SIMTrafficConfig {
	key := cardKeyFromSnap(snap)
	preset := DefaultCarrierPreset(snap.SIM.MCC, snap.SIM.MNC, snap.SIM.FullName+" "+snap.SIM.Operator)
	cfg, ok := ts.data.Cards[key]
	if !ok {
		cfg = SIMTrafficConfig{
			ICCID:       key,
			CarrierName: preset.CarrierName,
			QueryNumber: preset.QueryNumber,
			QueryCmd:    preset.QueryCmd,
			BillingDay:  1,
		}
		return cfg
	}
	if cfg.BillingDay < 1 || cfg.BillingDay > 28 {
		cfg.BillingDay = 1
	}
	if cfg.QueryNumber == "" {
		cfg.QueryNumber = preset.QueryNumber
	}
	if cfg.QueryCmd == "" {
		cfg.QueryCmd = preset.QueryCmd
	}
	if cfg.CarrierName == "" {
		cfg.CarrierName = preset.CarrierName
	}
	return cfg
}

func (ts *TrafficStore) UpdateSettings(snap Snapshot, queryNum, queryCmd string, billingDay int, planTotalBytes int64) error {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	cfg := ts.getOrInitLocked(snap)
	if queryNum != "" {
		cfg.QueryNumber = queryNum
	}
	if queryCmd != "" {
		cfg.QueryCmd = queryCmd
	}
	if billingDay >= 1 && billingDay <= 28 {
		cfg.BillingDay = billingDay
	}
	if planTotalBytes >= 0 {
		cfg.PlanTotalBytes = planTotalBytes
	}
	ts.data.Cards[cardKeyFromSnap(snap)] = cfg
	return ts.saveLocked()
}

func (ts *TrafficStore) SetAnchor(snap Snapshot, anchor TrafficAnchor, now time.Time) error {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	cfg := ts.getOrInitLocked(snap)
	cycleKey, _, _, _, _ := computeBillingCycle(now, cfg.BillingDay)
	anchor.BillingCycleKey = cycleKey
	anchor.CalibratedAt = now.Format("2006-01-02 15:04:05")
	aCopy := anchor
	cfg.Anchor = &aCopy
	if cfg.PlanTotalBytes == 0 && anchor.OfficialTotalBytes > 0 {
		cfg.PlanTotalBytes = anchor.OfficialTotalBytes
	}
	ts.data.Cards[cardKeyFromSnap(snap)] = cfg
	return ts.saveLocked()
}

func (ts *TrafficStore) ClearAnchor(snap Snapshot) error {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	cfg := ts.getOrInitLocked(snap)
	cfg.Anchor = nil
	ts.data.Cards[cardKeyFromSnap(snap)] = cfg
	return ts.saveLocked()
}

// ComputeView calculates real-time remaining/used traffic by anchoring carrier ground truth to zwrt_data total counter.
func (ts *TrafficStore) ComputeView(snap Snapshot, now time.Time) TrafficView {
	ts.mu.RLock()
	cfg := ts.getOrInitLocked(snap)
	ts.mu.RUnlock()

	preset := DefaultCarrierPreset(snap.SIM.MCC, snap.SIM.MNC, snap.SIM.FullName+" "+snap.SIM.Operator)
	cycleKey, cycleStart, cycleEnd, daysElapsed, daysRemaining := computeBillingCycle(now, cfg.BillingDay)

	counterNow := snap.Traffic.TotalRxB + snap.Traffic.TotalTxB
	localDay := snap.Traffic.DayRxB + snap.Traffic.DayTxB
	localMonth := snap.Traffic.MonthRxB + snap.Traffic.MonthTxB
	localSession := snap.Traffic.SessionRxB + snap.Traffic.SessionTxB

	v := TrafficView{
		ICCID:             cfg.ICCID,
		CarrierName:       cfg.CarrierName,
		QueryNumber:       cfg.QueryNumber,
		QueryCmd:          cfg.QueryCmd,
		BillingDay:        cfg.BillingDay,
		PlanTotalBytes:    cfg.PlanTotalBytes,
		CycleKey:          cycleKey,
		CycleStart:        cycleStart,
		CycleEnd:          cycleEnd,
		DaysElapsed:       daysElapsed,
		DaysRemaining:     daysRemaining,
		Anchor:            cfg.Anchor,
		CounterNowBytes:   counterNow,
		LocalDayBytes:     localDay,
		LocalMonthBytes:   localMonth,
		LocalSessionBytes: localSession,
		LocalTotalBytes:   counterNow,
		Preset:            preset,
		AllPresets:        BuiltinCarrierPresets(),
		StatePath:         ts.path,
	}

	if cfg.Anchor != nil {
		if cfg.Anchor.BillingCycleKey != "" && cfg.Anchor.BillingCycleKey != cycleKey {
			v.CycleExpired = true
			v.StatusLabel = "已进入新账期，请重新校准"
		} else {
			v.Calibrated = true
			v.StatusLabel = "已校准"
			if cfg.Anchor.Source == "manual" {
				v.StatusLabel = "已手动校准"
			} else if cfg.Anchor.Source == "sms" {
				v.StatusLabel = "已通过运营商短信校准"
			}

			delta := counterNow - cfg.Anchor.CounterAtCalib
			if delta < 0 {
				v.CounterResetDetected = true
				delta = counterNow
			}
			v.DeltaSinceCalibBytes = delta

			total := cfg.PlanTotalBytes
			if total <= 0 {
				total = cfg.Anchor.OfficialTotalBytes
			}
			v.EffectiveTotalBytes = total

			if cfg.Anchor.OfficialUsedBytes >= 0 {
				v.EffectiveUsedBytes = cfg.Anchor.OfficialUsedBytes + delta
			} else if total > 0 && cfg.Anchor.OfficialRemainBytes >= 0 {
				v.EffectiveUsedBytes = (total - cfg.Anchor.OfficialRemainBytes) + delta
			}

			if cfg.Anchor.OfficialRemainBytes >= 0 {
				if cfg.Anchor.OfficialRemainBytes >= delta {
					v.EffectiveRemainBytes = cfg.Anchor.OfficialRemainBytes - delta
					v.OverageBytes = cfg.Anchor.OfficialOverageB
				} else {
					v.EffectiveRemainBytes = 0
					v.OverageBytes = cfg.Anchor.OfficialOverageB + (delta - cfg.Anchor.OfficialRemainBytes)
				}
			} else if total > 0 {
				if total >= v.EffectiveUsedBytes {
					v.EffectiveRemainBytes = total - v.EffectiveUsedBytes
				} else {
					v.EffectiveRemainBytes = 0
					v.OverageBytes = v.EffectiveUsedBytes - total
				}
			}
		}
	}

	if !v.Calibrated {
		if !v.CycleExpired {
			v.StatusLabel = "未校准（显示本机月统计）"
		}
		v.EffectiveTotalBytes = cfg.PlanTotalBytes
		v.EffectiveUsedBytes = localMonth
		if v.EffectiveTotalBytes > 0 {
			if v.EffectiveTotalBytes >= localMonth {
				v.EffectiveRemainBytes = v.EffectiveTotalBytes - localMonth
			} else {
				v.EffectiveRemainBytes = 0
				v.OverageBytes = localMonth - v.EffectiveTotalBytes
			}
		} else {
			v.EffectiveRemainBytes = -1
		}
	}

	if v.EffectiveTotalBytes > 0 {
		v.UsedPercent = math.Min(100, (float64(v.EffectiveUsedBytes)/float64(v.EffectiveTotalBytes))*100)
	}
	if daysElapsed > 0 && v.EffectiveUsedBytes > 0 {
		v.DailyAvgBytes = v.EffectiveUsedBytes / int64(daysElapsed)
		if v.EffectiveRemainBytes > 0 && v.DailyAvgBytes > 0 {
			v.EstDaysLeft = float64(v.EffectiveRemainBytes) / float64(v.DailyAvgBytes)
		}
	}
	return v
}
