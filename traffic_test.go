package main

import (
	"math"
	"path/filepath"
	"testing"
	"time"
)

func almostGB(got int64, wantGB float64) bool {
	gotGB := float64(got) / unitGB
	return math.Abs(gotGB-wantGB) < 0.01
}

func TestParseRealCarrierTrafficSMS(t *testing.T) {
	// 1. Real China Telecom (10001) general traffic with carryover + promo tail
	m1 := SMSMessage{
		ID:      150,
		Number:  "10001",
		Date:    "2026-11-29 20:28:50",
		Content: "【流量使用提醒】尊敬的客户：截至2026年11月29日 20时22分，您的国内手机上网流量总量80.00GB （上月结转0MB），已使用48.07GB，剩余31.93GB。仅供参考，实际以每月出账为准，套餐超出部分使用量按标准资费进行收取。更多流量使用详情，进入中国电信APP：https://a.189.cn/JRIeFY 查询。#温馨提醒#回复【519】了解9.9元5GB流量包详情。【中国电信】",
	}
	p1, ok := ParseCarrierTrafficSMS(m1)
	if !ok {
		t.Fatalf("expected China Telecom general SMS to parse")
	}
	if p1.Category != "general" || !almostGB(p1.TotalBytes, 80.0) || !almostGB(p1.UsedBytes, 48.07) || !almostGB(p1.RemainBytes, 31.93) {
		t.Fatalf("unexpected Telecom parse: %+v", p1)
	}
	if p1.CutoffTime != "2026年11月29日 20时22分" {
		t.Fatalf("unexpected cutoff: %q", p1.CutoffTime)
	}

	// 2. Real China Telecom (10001) 250GB reminder
	m2 := SMSMessage{
		ID:      125,
		Number:  "10001",
		Content: "【流量提醒】尊敬的客户，截至13日14时16分您本月可用国内上网流量250GB，已使用200.05GB，剩余49.94GB，详情查询：...",
	}
	p2, ok := ParseCarrierTrafficSMS(m2)
	if !ok || p2.Category != "general" || !almostGB(p2.TotalBytes, 250.0) || !almostGB(p2.UsedBytes, 200.05) || !almostGB(p2.RemainBytes, 49.94) {
		t.Fatalf("unexpected Telecom 250GB parse: %+v", p2)
	}

	// 3. Real China Telecom (10001) exhausted + overage
	m3 := SMSMessage{
		ID:      126,
		Number:  "10001",
		Content: "【流量提醒】尊敬的客户，截至13日20时40分您本月可用国内上网流量250GB，已使用250GB，历史超出2.84MB，超出套餐的流量前167MB按0.03元/MB收费...",
	}
	p3, ok := ParseCarrierTrafficSMS(m3)
	if !ok || p3.RemainBytes != 0 || p3.OverageBytes <= 0 {
		t.Fatalf("unexpected Telecom overage parse: %+v", p3)
	}

	// 4. Real China Telecom (10001) directional traffic (MUST NOT be tagged as general!)
	m4 := SMSMessage{
		ID:      120,
		Number:  "10001",
		Content: "【流量提醒】尊敬的客户，截至06日19时28分您订购的星卡29元（2022版）套餐含国内定向上网流量30.00GB，已使用30.00GB。详情查询：...",
	}
	p4, ok := ParseCarrierTrafficSMS(m4)
	if !ok || p4.Category != "directional" || !almostGB(p4.TotalBytes, 30.0) || !almostGB(p4.UsedBytes, 30.0) || p4.RemainBytes != 0 {
		t.Fatalf("expected directional classification, got: %+v", p4)
	}

	// 5. Real China Unicom (10010) general traffic (only used + remain -> infers total!)
	m5 := SMSMessage{
		ID:      160,
		Number:  "10010",
		Content: "【中国联通】流量提醒：截至12月15日01时50分，您当月套餐内的国内通用流量已用254.230GB，剩余61.539GB；（以上信息可能存在延时，供您参考）。",
	}
	p5, ok := ParseCarrierTrafficSMS(m5)
	if !ok || p5.Category != "general" || !almostGB(p5.UsedBytes, 254.230) || !almostGB(p5.RemainBytes, 61.539) || !almostGB(p5.TotalBytes, 315.769) {
		t.Fatalf("unexpected Unicom parse: %+v", p5)
	}

	// 6. Typical China Mobile (10086) reply
	m6 := SMSMessage{
		ID:      200,
		Number:  "10086",
		Content: "尊敬的客户，截至12月24日23时10分，您本月国内通用流量共100.00GB，已使用35.50GB，剩余64.50GB。",
	}
	p6, ok := ParseCarrierTrafficSMS(m6)
	if !ok || p6.Category != "general" || !almostGB(p6.TotalBytes, 100.0) || !almostGB(p6.UsedBytes, 35.5) || !almostGB(p6.RemainBytes, 64.5) {
		t.Fatalf("unexpected Mobile parse: %+v", p6)
	}

	// 7. Real China Telecom (10001 -> "108") multi-pack itemized reply (1 directional + 9 general packs)
	m7 := SMSMessage{
		ID:     165,
		Number: "10001",
		Date:   "2026-12-25 00:52:56",
		Tag:    "1",
		Content: "尊敬的客户, 您好！ 您使用的套餐是\n" +
			"1、星卡29元（2022版）,包含国内定向流量30GB流量，已使用16.41GB流量。\n" +
			"2、25G流量24个月(2027年03月31日失效),包含国内上网流量25GB流量，已使用0MB流量。\n" +
			"3、25G流量24个月(2027年03月31日失效),包含国内上网流量25GB流量，已使用0MB流量。\n" +
			"4、25G流量24个月(2027年03月31日失效),包含国内上网流量25GB流量，已使用0MB流量。\n" +
			"5、25G流量24个月(2027年03月31日失效),包含国内上网流量25GB流量，已使用0MB流量。\n" +
			"6、30G流量24个月(2027年03月31日失效),包含国内上网流量30GB流量，已使用0MB流量。\n" +
			"7、30G流量24个月(2027年03月31日失效),包含国内上网流量30GB流量，已使用30GB流量。\n" +
			"8、30G流量24个月(2027年03月31日失效),包含国内上网流量30GB流量，已使用4.32GB流量。\n" +
			"9、30G流量24个月(2027年03月31日失效),包含国内上网流量30GB流量，已使用0MB流量。\n" +
			"10、30G流量24个月(2027年03月31日失效),包含国内上网流量30GB流量，已使用30GB流量。\n" +
			"如需办理流量包业务，请回复“412”至“10001”查询办理。",
	}
	p7, ok := ParseCarrierTrafficSMS(m7)
	if !ok || p7.Category != "general" || p7.PackCount != 9 {
		t.Fatalf("expected 9 general packs from 108 reply, got: %+v", p7)
	}
	if !almostGB(p7.TotalBytes, 250.0) || !almostGB(p7.UsedBytes, 64.32) || !almostGB(p7.RemainBytes, 185.68) {
		t.Fatalf("unexpected 108 general sum: %+v", p7)
	}
	if !almostGB(p7.DirTotalBytes, 30.0) || !almostGB(p7.DirUsedBytes, 16.41) || !almostGB(p7.DirRemainBytes, 13.59) {
		t.Fatalf("unexpected 108 directional sum: %+v", p7)
	}

	// 8. China Unicom (10010 -> CXLL & 1071) templates
	m8 := SMSMessage{
		ID:      201,
		Number:  "10010",
		Content: "【中国联通】尊敬的客户：截至2026年12月24日23时，您本月总流量120.00GB，已使用45.50GB，剩余流量74.50GB。其中：国内通用流量剩余60.00GB；其他定向流量剩余14.50GB。",
	}
	p8, ok := ParseCarrierTrafficSMS(m8)
	if !ok || p8.Category != "general" || !almostGB(p8.TotalBytes, 120.0) || !almostGB(p8.UsedBytes, 45.5) || !almostGB(p8.RemainBytes, 74.5) {
		t.Fatalf("unexpected Unicom CXLL parse: %+v", p8)
	}

	m9 := SMSMessage{
		ID:     202,
		Number: "10010",
		Content: "【中国联通】尊敬的客户：您好！截至12月24日23时，您本机当月各项上网流量使用情况如下：\n" +
			"1. 套餐内/国内通用流量：总量100GB，已用42.5GB，剩余57.50GB；\n" +
			"2. 省内/闲时流量：剩余10.00GB；\n" +
			"3. 定向免流包：剩余30.00GB。",
	}
	p9, ok := ParseCarrierTrafficSMS(m9)
	if !ok || p9.Category != "general" || !almostGB(p9.TotalBytes, 100.0) || !almostGB(p9.UsedBytes, 42.5) || !almostGB(p9.RemainBytes, 57.5) {
		t.Fatalf("unexpected Unicom 1071 itemized parse: %+v", p9)
	}

	// 9. China Mobile (10086 -> CXLL / 18 / CXGPRS) including composite GB+MB and itemized list
	m10 := SMSMessage{
		ID:      203,
		Number:  "10086",
		Content: "【中国移动】尊敬的客户：截至2026年12月24日 23:10:00，您本月套餐内通用流量已使用12GB512MB，剩余87GB512MB。感谢您的使用！",
	}
	p10, ok := ParseCarrierTrafficSMS(m10)
	if !ok || p10.Category != "general" || !almostGB(p10.UsedBytes, 12.5) || !almostGB(p10.RemainBytes, 87.5) || !almostGB(p10.TotalBytes, 100.0) {
		t.Fatalf("unexpected Mobile composite GB+MB parse: %+v", p10)
	}

	m11 := SMSMessage{
		ID:     204,
		Number: "10086",
		Content: "【中国移动】尊敬的客户，您好！截止到2026-12-24 23:10:00，您本月的流量使用情况如下：\n" +
			"1. 主套餐（国内通用流量）：总量80GB，已用30.00GB，剩余50.00GB；\n" +
			"2. 闲时流量/定向流量：已用5.00GB，剩余25.00GB；\n" +
			"3. 结转流量：剩余2.00GB。",
	}
	p11, ok := ParseCarrierTrafficSMS(m11)
	if !ok || p11.Category != "general" || !almostGB(p11.RemainBytes, 52.0) || !almostGB(p11.UsedBytes, 30.0) {
		t.Fatalf("unexpected Mobile itemized + carryover parse: %+v", p11)
	}

	// 10. China Broadnet (10099 -> CXLL / CXYL)
	m12 := SMSMessage{
		ID:      205,
		Number:  "10099",
		Content: "【中国广电】尊敬的客户：截至2026年12月24日22时30分，您本月国内通用流量总额192.00GB（上月结转12.00GB），已使用62.00GB，剩余130.00GB。",
	}
	p12, ok := ParseCarrierTrafficSMS(m12)
	if !ok || p12.Category != "general" || !almostGB(p12.TotalBytes, 192.0) || !almostGB(p12.UsedBytes, 62.0) || !almostGB(p12.RemainBytes, 130.0) || !almostGB(p12.CarryoverBytes, 12.0) {
		t.Fatalf("unexpected Broadnet 10099 parse: %+v", p12)
	}

	// 11. Builtin carrier preset auto-matching
	if p := DefaultCarrierPreset("460", "11", "China Telecom"); p.QueryNumber != "10001" || p.QueryCmd != "108" {
		t.Fatalf("unexpected ctcc preset: %+v", p)
	}
	if p := DefaultCarrierPreset("460", "01", "China Unicom"); p.QueryNumber != "10010" || p.QueryCmd != "CXLL" {
		t.Fatalf("unexpected cucc preset: %+v", p)
	}
	if p := DefaultCarrierPreset("460", "00", "China Mobile"); p.QueryNumber != "10086" || p.QueryCmd != "CXLL" {
		t.Fatalf("unexpected cmcc preset: %+v", p)
	}
	if p := DefaultCarrierPreset("460", "15", "China Broadnet"); p.QueryNumber != "10099" || p.QueryCmd != "CXLL" {
		t.Fatalf("unexpected cbn preset: %+v", p)
	}

	// 12. Non-traffic promo / billing / balance SMS MUST be rejected
	nonTraffic := []string{
		"【积分提醒】截至本月08日，您有1164积分。",
		"【中国联通】话费余额不足提醒：您的话费余额为4.24元。",
		"【中国联通】短期出行，更有尊享1-7天流量包（流量+语音+短信一价全含）",
	}
	for _, txt := range nonTraffic {
		if p, ok := ParseCarrierTrafficSMS(SMSMessage{ID: 1, Number: "10010", Content: txt}); ok {
			t.Fatalf("expected non-traffic SMS to be ignored, but parsed: %+v", p)
		}
	}
}

func TestAnchorCalibrationZeroDoubleCount(t *testing.T) {
	dir := t.TempDir()
	store := NewTrafficStore(filepath.Join(dir, "traffic.json"))
	now := time.Date(2026, 12, 25, 1, 0, 0, 0, time.Local)

	var snap Snapshot
	snap.SIM.ICCID = "89861124000000000001"
	snap.SIM.MCC = "460"
	snap.SIM.MNC = "11"
	snap.SIM.Operator = "China Telecom"
	// Router total counter at calibration moment = 1000 GB
	snap.Traffic.TotalRxB = int64(800 * unitGB)
	snap.Traffic.TotalTxB = int64(200 * unitGB)

	// First calibration: carrier reports 250 GB total, 200 GB used, 50 GB remaining
	err := store.SetAnchor(snap, TrafficAnchor{
		Source:              "sms",
		OfficialTotalBytes:  int64(250 * unitGB),
		OfficialUsedBytes:   int64(200 * unitGB),
		OfficialRemainBytes: int64(50 * unitGB),
		CounterAtCalib:      snap.Traffic.TotalRxB + snap.Traffic.TotalTxB,
	}, now)
	if err != nil {
		t.Fatal(err)
	}

	// Immediately after calibration: delta MUST be 0 (no double-counting!)
	v0 := store.ComputeView(snap, now)
	if v0.DeltaSinceCalibBytes != 0 || !almostGB(v0.EffectiveUsedBytes, 200) || !almostGB(v0.EffectiveRemainBytes, 50) {
		t.Fatalf("expected exact anchor alignment, got delta=%d used=%d remain=%d", v0.DeltaSinceCalibBytes, v0.EffectiveUsedBytes, v0.EffectiveRemainBytes)
	}

	// Simulate consuming 3.5 GB on the router after calibration
	snap.Traffic.TotalRxB += int64(3.0 * unitGB)
	snap.Traffic.TotalTxB += int64(0.5 * unitGB)
	v1 := store.ComputeView(snap, now.Add(2*time.Hour))
	if !almostGB(v1.DeltaSinceCalibBytes, 3.5) || !almostGB(v1.EffectiveUsedBytes, 203.5) || !almostGB(v1.EffectiveRemainBytes, 46.5) {
		t.Fatalf("expected +3.5GB delta, got delta=%d used=%d remain=%d", v1.DeltaSinceCalibBytes, v1.EffectiveUsedBytes, v1.EffectiveRemainBytes)
	}

	// Second calibration: carrier reports 203.2 GB used, 46.8 GB remain (e.g. 0.3 GB was free/directional)
	// Re-anchoring MUST reset delta to 0 and align strictly to 203.2 / 46.8!
	err = store.SetAnchor(snap, TrafficAnchor{
		Source:              "sms",
		OfficialTotalBytes:  int64(250 * unitGB),
		OfficialUsedBytes:   int64(math.Round(203.2 * unitGB)),
		OfficialRemainBytes: int64(math.Round(46.8 * unitGB)),
		CounterAtCalib:      snap.Traffic.TotalRxB + snap.Traffic.TotalTxB,
	}, now.Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	v2 := store.ComputeView(snap, now.Add(2*time.Hour))
	if v2.DeltaSinceCalibBytes != 0 || !almostGB(v2.EffectiveUsedBytes, 203.2) || !almostGB(v2.EffectiveRemainBytes, 46.8) {
		t.Fatalf("expected clean reset on re-calibration, got delta=%d used=%d remain=%d", v2.DeltaSinceCalibBytes, v2.EffectiveUsedBytes, v2.EffectiveRemainBytes)
	}

	// Next month billing cycle rollover MUST mark anchor as expired!
	nextMonth := time.Date(2027, 1, 2, 10, 0, 0, 0, time.Local)
	v3 := store.ComputeView(snap, nextMonth)
	if !v3.CycleExpired || v3.Calibrated {
		t.Fatalf("expected cycle rollover expiry, got calibrated=%v expired=%v", v3.Calibrated, v3.CycleExpired)
	}
}

func TestParseDeepScanNRNeighbors(t *testing.T) {
	raw := "481,627264,78,-68.5;938,620640,78,-71.0;102,427920,1,-86.0;"
	cells := ParseDeepScanNRNeighbors(raw, "01:20:00")
	if len(cells) != 3 {
		t.Fatalf("expected 3 scanned cells, got %d", len(cells))
	}
	if cells[0].PCI != 481 || cells[0].ARFCN != 627264 || cells[0].Band != "n78" || !cells[0].HasRSRP || cells[0].RSRP != -68.5 {
		t.Fatalf("unexpected cell[0]: %+v", cells[0])
	}
	if cells[2].Band != "n1" || cells[2].RSRP != -86.0 {
		t.Fatalf("unexpected cell[2]: %+v", cells[2])
	}
}

func TestAuthPersistenceAndPasswordChange(t *testing.T) {
	dir := t.TempDir()
	authPath := filepath.Join(dir, "auth.json")
	a1 := NewAuthManager(authPath, "root", "114514")
	if !a1.Verify("root", "114514") {
		t.Fatal("initial credentials should verify")
	}
	if err := a1.ChangePassword("wrong", "root", "newpass", ""); err == nil {
		t.Fatal("expected error for wrong current password")
	}
	if err := a1.ChangePassword("114514", "root", "newpass123", ""); err != nil {
		t.Fatalf("ChangePassword failed: %v", err)
	}
	// Reload from disk with different init defaults: persisted hash MUST win!
	a2 := NewAuthManager(authPath, "root", "114514")
	if a2.Verify("root", "114514") {
		t.Fatal("old credentials should fail after reload")
	}
	if !a2.Verify("root", "newpass123") {
		t.Fatal("new persisted credentials should succeed after reload")
	}
}

func TestZTESMSHexEncode(t *testing.T) {
	if got := encodeZTESMSHex("108"); got != "003100300038" {
		t.Fatalf("expected 003100300038, got %s", got)
	}
	if got := encodeZTESMSHex("CXLL"); got != "00430058004C004C" {
		t.Fatalf("expected 00430058004C004C, got %s", got)
	}
	if got := detectZTESMSEncodeType("108"); got != "GSM7_default" {
		t.Fatalf("expected GSM7_default, got %s", got)
	}
	if got := detectZTESMSEncodeType("查流量"); got != "UNICODE" {
		t.Fatalf("expected UNICODE, got %s", got)
	}
}
