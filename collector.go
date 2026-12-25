package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf16"
)

type Config struct {
	ListenAddr string
	Mode       string // "ssh" or "local"
	SSHHost    string
	SSHPort    string
	SSHUser    string
	SSHPass    string
	ReadOnly   bool
	PollEvery  time.Duration
}

type HistoryPoint struct {
	TS      int64   `json:"ts"`
	RxBps   float64 `json:"rx_bps"`
	TxBps   float64 `json:"tx_bps"`
	RSRP    float64 `json:"rsrp"`
	SINR    float64 `json:"sinr"`
	CPUTemp float64 `json:"cpu_temp"`
}

type NRCarrier struct {
	Role      string  `json:"role"` // PCC or SCC0..
	Band      string  `json:"band"`
	PCI       int     `json:"pci"`
	ARFCN     int     `json:"arfcn"`
	Bandwidth int     `json:"bandwidth_mhz"`
	ULEnabled bool    `json:"ul_enabled"`
	RSRP      float64 `json:"rsrp"`
	RSRQ      float64 `json:"rsrq"`
	SINR      float64 `json:"sinr"`
	RSSI      float64 `json:"rssi"`
}

type NeighborCell struct {
	PCI      int     `json:"pci"`
	ARFCN    int     `json:"arfcn"`
	Band     string  `json:"band"`
	RSRP     float64 `json:"rsrp"`
	RSRQ     float64 `json:"rsrq"`
	SINR     float64 `json:"sinr"`
	HasRSRP  bool    `json:"has_rsrp"`
	HasQual  bool    `json:"has_qual"`
	Role     string  `json:"role"`      // "PCC", "SCC0", ""
	Source   string  `json:"source"`    // "active", "rrc", "deep_scan", "history"
	LastSeen string  `json:"last_seen"` // HH:MM:SS
}

type SwitchPort struct {
	Port   int  `json:"port"`
	Link   bool `json:"link"`
	Duplex int  `json:"duplex"`
	Speed  int  `json:"speed"`
}

type DiskUsage struct {
	Mount     string `json:"mount"`
	TotalKB   int64  `json:"total_kb"`
	UsedKB    int64  `json:"used_kb"`
	AvailKB   int64  `json:"avail_kb"`
	UsePct    int    `json:"use_pct"`
}

type ClientInfo struct {
	IP           string `json:"ip_address"`
	IPv6         string `json:"ipv6_address"`
	MAC          string `json:"mac_address"`
	Hostname     string `json:"hostname"`
	Interface    string `json:"interface_type"`
	Source       string `json:"address_source"`
	AccessTime   string `json:"access_time"`
	DurationSec  int64  `json:"duration_time"`
	DHCPRemain   int64  `json:"dhcp_remain_time"`
	ConnectedDev string `json:"connected_dev"`
}

type SMSMessage struct {
	ID        int    `json:"id"`
	Number    string `json:"number"`
	Date      string `json:"date"`
	Content   string `json:"content"`
	Tag       string `json:"tag"`
	Direction string `json:"direction"` // "in", "out", "draft"
	Unread    bool   `json:"unread"`
	Store     string `json:"mem_store"`
	OTPCode   string `json:"otp_code,omitempty"`
}

type Snapshot struct {
	CollectedAt string         `json:"collected_at"`
	SourceMode  string         `json:"source_mode"`
	ReadOnly    bool           `json:"read_only"`
	PollError   string         `json:"poll_error,omitempty"`
	History     []HistoryPoint `json:"history"`

	Device struct {
		Manufacturer     string `json:"manufacturer"`
		Model            string `json:"model_name"`
		HardwareVersion  string `json:"hardware_version"`
		FirmwareVersion  string `json:"firmware_version"`
		IntegrateVersion string `json:"integrate_version"`
		BuildDate        string `json:"build_date"`
		KernelVersion    string `json:"kernel_version"`
		IMEI             string `json:"imei"`
		WLANMAC          string `json:"wlan_mac"`
		SoCID            string `json:"soc_id"`
		UptimeSec        int64       `json:"uptime_sec"`
		LoadAvg          string      `json:"load_avg"`
		CPUUsagePct      float64     `json:"cpu_usage_pct"`
		MemTotalKB       int64       `json:"mem_total_kb"`
		MemAvailKB       int64  `json:"mem_avail_kb"`
		MemFreeKB        int64  `json:"mem_free_kb"`
		BadBlocks        int    `json:"bad_blocks"`
		Disks            []DiskUsage `json:"disks"`
	} `json:"device"`

	Thermal struct {
		CPUTemp   int `json:"cpu_temp"`
		PMUADC    int `json:"pmu_adc"`
		RFMain    int `json:"rf_main"`
		RF1       int `json:"rf_1"`
		RF2       int `json:"rf_2"`
		RF3       int `json:"rf_3"`
		State     int `json:"state"`
	} `json:"thermal"`

	SIM struct {
		State       string `json:"sim_states"`
		Operator    string `json:"operator"`
		FullName    string `json:"operator_fullname"`
		MCC         string `json:"mcc"`
		MNC         string `json:"mnc"`
		ICCID       string `json:"iccid"`
		IMSI        string `json:"imsi"`
		MSISDN      string `json:"msisdn"`
		Slot        string `json:"current_sim_slot"`
		PinStatus   string `json:"pin_status"`
		Roam        string `json:"roam"`
	} `json:"sim"`

	Cellular struct {
		NetSelect       string         `json:"net_select"`
		NetSelectMode   string         `json:"net_select_mode"`
		NetworkType     string         `json:"network_type"`
		DomainStat      string         `json:"domain_stat"`
		SignalBar       int            `json:"signalbar"`
		CellID          int64          `json:"nr5g_cell_id"`
		TAC             int64          `json:"lac_code"`
		ActiveBand      string         `json:"wan_active_band"`
		BandwidthMHz    int            `json:"nr5g_bandwidth"`
		SABandLock      string         `json:"nr5g_sa_band_lock"`
		LTEBandLock     string         `json:"lte_band"`
		LockNRCell      string         `json:"lock_nr_cell"`
		LockLTECell     string         `json:"lock_lte_cell"`
		AntennaState    string         `json:"antenna_state"`
		Carriers        []NRCarrier    `json:"carriers"`
		Neighbors       []NeighborCell `json:"neighbors"`
	} `json:"cellular"`

	WAN struct {
		Status      string `json:"connect_status"`
		Mode        string `json:"opms_wan_mode"`
		Interface   string `json:"interface"`
		IPv4        string `json:"ipv4"`
		IPv4Gateway string `json:"ipv4_gateway"`
		IPv4DNS1    string `json:"ipv4_dns_prefer"`
		IPv4DNS2    string `json:"ipv4_dns_standby"`
		IPv6        string `json:"ipv6"`
		IPv6Gateway string `json:"ipv6_gateway"`
		IPv6DNS1    string `json:"ipv6_dns_prefer"`
		IPv6DNS2    string `json:"ipv6_dns_standby"`
		QCI         int    `json:"qci"`
		DLAMBRKbps  int64  `json:"dl_ambr_kbps"`
		ULAMBRKbps  int64  `json:"ul_ambr_kbps"`
		APNName     string `json:"apn_name"`
		APNProfile  string `json:"apn_profile"`
		DNSMode     string `json:"dns_mode"`
	} `json:"wan"`

	Traffic struct {
		SessionSec   int64 `json:"real_time"`
		SessionTxB   int64 `json:"real_tx_bytes"`
		SessionRxB   int64 `json:"real_rx_bytes"`
		TxSpeedBps   int64 `json:"real_tx_speed"`
		RxSpeedBps   int64 `json:"real_rx_speed"`
		DayTxB       int64 `json:"day_tx_bytes"`
		DayRxB       int64 `json:"day_rx_bytes"`
		MonthTxB     int64 `json:"month_tx_bytes"`
		MonthRxB     int64 `json:"month_rx_bytes"`
		TotalTxB     int64 `json:"total_tx_bytes"`
		TotalRxB     int64 `json:"total_rx_bytes"`
		TxErrPkts    int64 `json:"real_tx_error_packets"`
		RxErrPkts    int64 `json:"real_rx_error_packets"`
	} `json:"traffic"`

	LAN struct {
		Gateway      string       `json:"lan_addr"`
		Netmask      string       `json:"lan_netmask"`
		DHCPStart    string       `json:"dhcp_start"`
		DHCPEnd      string       `json:"dhcp_end"`
		LeaseTime    string       `json:"leasetime"`
		MTU          string       `json:"mtu"`
		DHCPv6Mode   string       `json:"dhcpv6_mode"`
		MACIPBond    bool         `json:"mac_ip_bond_enable"`
		TotalClients int          `json:"access_total_num"`
		WiredNum     int          `json:"lan_num"`
		WirelessNum  int          `json:"wireless_num"`
		OfflineNum   int          `json:"offline_num"`
		Clients      []ClientInfo `json:"clients"`
		SwitchPorts  []SwitchPort `json:"switch_ports"`
		WiFiEnabled  bool         `json:"wifi_enabled"`
		WiFiStatus   string       `json:"wifi_status"`
	} `json:"lan"`

	Security struct {
		FirewallEnable   bool   `json:"firewall_enable"`
		UPnPEnable       bool   `json:"upnp_enable"`
		DMZEnable        bool   `json:"dmz_enable"`
		DMZIP            string `json:"dmz_ip"`
		PortForwardOn    bool   `json:"portforward_enable"`
		PortMappingOn    bool   `json:"portmapping_enable"`
		RemoteWebAccess  bool   `json:"remote_web_access_enable"`
		WANPingEnable    bool   `json:"wan_ping_enable"`
		NATEnable        bool   `json:"nat_enable"`
	} `json:"security"`

	SMS struct {
		TotalCap  int `json:"sms_nv_total"`
		Received  int `json:"sms_nv_rev_total"`
		Unread    int `json:"sms_dev_unread_num"`
		SIMCap    int `json:"sms_sim_total"`
		SIMUnread int `json:"sms_sim_unread_num"`
	} `json:"sms"`

	Guard struct {
		FirewallHookOK bool     `json:"firewall_hook_ok"`
		ZtesshPID      string   `json:"ztessh_pid"`
		TtydPID        string   `json:"ttyd_pid"`
		BootLogLines   []string `json:"boot_log"`
		TR069Enabled   bool     `json:"tr069_enabled"`
		TR069URL       string   `json:"tr069_url"`
		FOTALastTime   string   `json:"fota_last_time"`
		FOTAState      string   `json:"fota_state"`
	} `json:"guard"`
}

type Collector struct {
	cfg         Config
	askpassPath string

	cmdMu       sync.Mutex
	mu          sync.RWMutex
	latest      Snapshot
	history     []HistoryPoint
	smsCache    []SMSMessage
	smsAt       time.Time
	smsMu       sync.RWMutex
	lastRxBytes int64
	lastTxBytes int64
	lastSampleT time.Time
	lastCPUTot  uint64
	lastCPUIdle uint64
	failStreak  int
	lastAccess  atomic.Int64
	idle        atomic.Bool
	wakeCh      chan struct{}
	smsFetchMu  sync.Mutex
	seenNbrs    map[string]NeighborCell
}

const pollScript = `
echo "@@NWINFO@@"
ubus call zte_nwinfo_api nwinfo_get_netinfo 2>/dev/null
echo "@@ANT@@"
ubus call zte_nwinfo_api nwinfo_get_ant_ext_state 2>/dev/null
echo "@@SIM@@"
ubus call zwrt_zte_mdm.api get_sim_info 2>/dev/null
echo "@@COMMON@@"
ubus call zwrt_zte_mdm.api get_zwrt_common_info 2>/dev/null
echo "@@WEB_DEV@@"
ubus call zwrt_web device_info 2>/dev/null
echo "@@WWAN_IFACE@@"
ubus call zwrt_data get_wwaniface '{"cid":1}' 2>/dev/null
echo "@@WWAN_DST@@"
ubus call zwrt_data get_wwandst '{"cid":1,"type":4}' 2>/dev/null
echo "@@APN@@"
ubus call zwrt_apn_object get_apn_at_cid '{"cid":1}' 2>/dev/null
echo "@@CPU_TEMP@@"
ubus call zwrt_bsp.thermal get_cpu_temp 2>/dev/null
echo "@@SENSORS@@"
for k in pmu_adc adc_rf adc1_rf adc2_rf adc3_rf mbb_thermal_state; do
  printf "%s=%s\n" "$k" "$(cat /sys/zx_tsc/$k 2>/dev/null | tr -d '\0\r\n ')"
done
printf "soc_id=%s\n" "$(cat /proc/zte_soc_id 2>/dev/null | tr -d '\0\r\n ')"
printf "kernel=%s\n" "$(uname -sr 2>/dev/null)"
printf "uptime=%s\n" "$(awk '{print int($1)}' /proc/uptime 2>/dev/null)"
printf "loadavg=%s\n" "$(awk '{print $1" "$2" "$3}' /proc/loadavg 2>/dev/null)"
printf "cpustat=%s\n" "$(awk '/^cpu /{print $2,$3,$4,$5,$6,$7,$8,$9}' /proc/stat 2>/dev/null)"
awk '/^MemTotal:|^MemFree:|^MemAvailable:/{gsub(":","",$1); print $1"="$2}' /proc/meminfo 2>/dev/null
printf "badblocks=%s\n" "$(awk '/total_badblocks/{print $2}' /sys/class/zte_flash/badblocks 2>/dev/null)"
echo "@@DISKS@@"
df -k /etc_rw /cache /overlay 2>/dev/null | tail -n +2
echo "@@SWITCH@@"
cat /sys/kernel/debug/zte_switch/link 2>/dev/null
echo "@@ROUTER@@"
ubus call zwrt_router.api router_get_status 2>/dev/null
echo "@@CLIENTS@@"
ubus call zwrt_router.api router_lan_access_list 2>/dev/null
echo "@@CLIENT_NUM@@"
ubus call zwrt_router.api router_get_user_list_num 2>/dev/null
echo "@@FW@@"
ubus call zwrt_router.api router_get_firewall_para 2>/dev/null
echo "@@UPNP@@"
ubus call zwrt_router.api router_get_upnp 2>/dev/null
echo "@@DNS@@"
ubus call zwrt_router.api router_get_dns_para 2>/dev/null
echo "@@DHCP@@"
ubus call zwrt_router.api router_get_dhcp_router 2>/dev/null
echo "@@WLAN@@"
ubus call zwrt_wlan status 2>/dev/null
echo "@@WLAN_UP@@"
ip link show 2>/dev/null | grep -E "wlan[01]:" | grep -q "state UP" && echo "1" || echo "0"
echo "@@SMS_CAP@@"
ubus call zwrt_wms zwrt_wms_get_wms_capacity 2>/dev/null
echo "@@DM@@"
ubus call zwrt_zte_dm get_update_info 2>/dev/null
echo "@@GUARD@@"
printf "hook=%s\n" "$(uci -q get firewall.zt_guard.path 2>/dev/null)"
printf "ztessh_pid=%s\n" "$(pidof ztessh 2>/dev/null)"
printf "ttyd_pid=%s\n" "$(pidof ttyd 2>/dev/null)"
printf "tr069_en=%s\n" "$(grep -m1 "option EnableCWMP" /etc/config/zwrt_tr069 2>/dev/null | awk -F"'" '{print $2}')"
printf "tr069_url=%s\n" "$(grep -m1 "option ServerURL" /etc/config/zwrt_tr069 2>/dev/null | awk -F"'" '{print $2}')"
echo "@@BOOTLOG@@"
tail -n 15 /tmp/z_boot.log 2>/dev/null
true
`

func NewCollector(cfg Config) (*Collector, error) {
	c := &Collector{
		cfg:      cfg,
		history:  make([]HistoryPoint, 0, 64),
		wakeCh:   make(chan struct{}, 1),
		seenNbrs: make(map[string]NeighborCell),
	}
	c.lastAccess.Store(time.Now().Unix())
	if cfg.Mode == "ssh" && cfg.SSHPass != "" {
		exe, err := os.Executable()
		if err != nil {
			return nil, err
		}
		c.askpassPath = exe
	}
	return c, nil
}

func (c *Collector) Close() {}

func (c *Collector) runCommand(ctx context.Context, remoteCmd string) (string, error) {
	c.cmdMu.Lock()
	defer c.cmdMu.Unlock()

	if c.cfg.Mode == "local" {
		cmd := exec.CommandContext(ctx, "/bin/sh", "-c", remoteCmd)
		out, err := cmd.Output()
		return string(out), err
	}

	knownHosts := "/dev/null"
	if runtime.GOOS == "windows" {
		knownHosts = "NUL"
	}
	args := []string{
		"-o", "StrictHostKeyChecking=no",
		"-o", "UserKnownHostsFile=" + knownHosts,
		"-o", "LogLevel=ERROR",
		"-o", "ConnectTimeout=6",
		"-o", "BatchMode=no",
		"-p", c.cfg.SSHPort,
	}
	if c.cfg.SSHPass != "" {
		args = append(args, "-o", "PreferredAuthentications=password", "-o", "PubkeyAuthentication=no")
	}
	args = append(args, fmt.Sprintf("%s@%s", c.cfg.SSHUser, c.cfg.SSHHost), remoteCmd)

	cmd := exec.CommandContext(ctx, "ssh", args...)
	env := os.Environ()
	if c.askpassPath != "" {
		env = append(env,
			"G5TS_ASKPASS_MODE=1",
			"G5TS_SSH_PASS="+c.cfg.SSHPass,
			"SSH_ASKPASS="+c.askpassPath,
			"SSH_ASKPASS_REQUIRE=force",
			"DISPLAY=1",
		)
	}
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("ssh error: %v (%s)", err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

func splitSections(raw string) map[string]string {
	sections := make(map[string]string)
	var cur string
	var buf strings.Builder
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "@@") && strings.HasSuffix(line, "@@") && len(line) > 4 {
			if cur != "" {
				sections[cur] = strings.TrimSpace(buf.String())
			}
			cur = strings.TrimSuffix(strings.TrimPrefix(line, "@@"), "@@")
			buf.Reset()
			continue
		}
		if cur != "" {
			buf.WriteString(line)
			buf.WriteByte('\n')
		}
	}
	if cur != "" {
		sections[cur] = strings.TrimSpace(buf.String())
	}
	return sections
}

func parseKV(s string) map[string]string {
	m := make(map[string]string)
	for _, line := range strings.Split(s, "\n") {
		if idx := strings.IndexByte(line, '='); idx > 0 {
			m[strings.TrimSpace(line[:idx])] = strings.TrimSpace(line[idx+1:])
		}
	}
	return m
}

func atoi(s string) int {
	v, _ := strconv.Atoi(strings.TrimSpace(s))
	return v
}

func atoi64(s string) int64 {
	v, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return v
}

func atof(s string) float64 {
	v, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return v
}

func (c *Collector) PollOnce(ctx context.Context) Snapshot {
	snap := Snapshot{
		CollectedAt: time.Now().Format("2006-01-02 15:04:05"),
		SourceMode:  c.cfg.Mode,
		ReadOnly:    c.cfg.ReadOnly,
	}

	raw, err := c.runCommand(ctx, pollScript)
	if err != nil {
		time.Sleep(300 * time.Millisecond)
		raw, err = c.runCommand(ctx, pollScript)
	}
	if err != nil {
		c.mu.Lock()
		c.failStreak++
		prev := c.latest
		if c.failStreak >= 2 {
			prev.PollError = err.Error()
		}
		prev.CollectedAt = snap.CollectedAt
		c.latest = prev
		c.mu.Unlock()
		return prev
	}
	c.mu.Lock()
	c.failStreak = 0
	c.mu.Unlock()

	sec := splitSections(raw)

	// 1. NWINFO
	var nw struct {
		NetSelect       string  `json:"net_select"`
		NetSelectMode   string  `json:"net_select_mode"`
		NetworkType     string  `json:"network_type"`
		DomainStat      string  `json:"domain_stat"`
		SignalBar       string  `json:"signalbar"`
		SimRoam         string  `json:"simcard_roam"`
		ActiveBand      string  `json:"wan_active_band"`
		NetProv         string  `json:"network_provider"`
		NetProvFull     string  `json:"network_provider_fullname"`
		CellID          int64   `json:"nr5g_cell_id"`
		PCI             int     `json:"nr5g_pci"`
		ARFCN           int     `json:"nr5g_action_channel"`
		LAC             int64   `json:"lac_code"`
		ActionBand      string  `json:"nr5g_action_band"`
		Bandwidth       string  `json:"nr5g_bandwidth"`
		NRCA            string  `json:"nrca"`
		NRNeighbor      string  `json:"nr_neighbor_cell"`
		LockLTECell     string  `json:"lock_lte_cell"`
		LockNRCell      string  `json:"lock_nr_cell"`
		LTEBand         string  `json:"lte_band"`
		SABandLock      string  `json:"nr5g_sa_band_lock"`
		RSRP            float64 `json:"nr5g_rsrp"`
		RSRQ            float64 `json:"nr5g_rsrq"`
		SNR             string  `json:"nr5g_snr"`
		RSSI            float64 `json:"nr5g_rssi"`
	}
	_ = json.Unmarshal([]byte(sec["NWINFO"]), &nw)
	snap.Cellular.NetSelect = nw.NetSelect
	snap.Cellular.NetSelectMode = nw.NetSelectMode
	snap.Cellular.NetworkType = nw.NetworkType
	snap.Cellular.DomainStat = nw.DomainStat
	snap.Cellular.SignalBar = atoi(nw.SignalBar)
	snap.Cellular.CellID = nw.CellID
	snap.Cellular.TAC = nw.LAC
	snap.Cellular.ActiveBand = nw.ActiveBand
	snap.Cellular.BandwidthMHz = atoi(nw.Bandwidth)
	snap.Cellular.SABandLock = nw.SABandLock
	snap.Cellular.LTEBandLock = nw.LTEBand
	snap.Cellular.LockNRCell = nw.LockNRCell
	snap.Cellular.LockLTECell = nw.LockLTECell
	snap.SIM.Roam = nw.SimRoam
	snap.SIM.FullName = nw.NetProvFull

	if nw.ActionBand != "" || nw.PCI != 0 {
		snap.Cellular.Carriers = append(snap.Cellular.Carriers, NRCarrier{
			Role:      "PCC",
			Band:      nw.ActionBand,
			PCI:       nw.PCI,
			ARFCN:     nw.ARFCN,
			Bandwidth: atoi(nw.Bandwidth),
			ULEnabled: true,
			RSRP:      nw.RSRP,
			RSRQ:      nw.RSRQ,
			SINR:      atof(nw.SNR),
			RSSI:      nw.RSSI,
		})
	}
	// Parse nrca: "1, 938,2,78,620640,100,0,-68.0,-11.0,25.5,-69.0;"
	sccIdx := 0
	for _, entry := range strings.Split(nw.NRCA, ";") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		parts := strings.Split(entry, ",")
		if len(parts) >= 11 {
			snap.Cellular.Carriers = append(snap.Cellular.Carriers, NRCarrier{
				Role:      fmt.Sprintf("SCC%d", sccIdx),
				Band:      "n" + strings.TrimSpace(parts[3]),
				PCI:       atoi(parts[1]),
				ARFCN:     atoi(parts[4]),
				Bandwidth: atoi(parts[5]),
				ULEnabled: atoi(parts[6]) != 0,
				RSRP:      atof(parts[7]),
				RSRQ:      atof(parts[8]),
				SINR:      atof(parts[9]),
				RSSI:      atof(parts[10]),
			})
			sccIdx++
		}
	}
	// Parse nr_neighbor_cell: "481,627264;85,627264;"
	rrcNbrs := make([]NeighborCell, 0)
	for _, entry := range strings.Split(nw.NRNeighbor, ";") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		parts := strings.Split(entry, ",")
		if len(parts) >= 2 {
			pci := atoi(parts[0])
			arfcn := atoi(parts[1])
			if pci > 0 || arfcn > 0 {
				rrcNbrs = append(rrcNbrs, NeighborCell{
					PCI:    pci,
					ARFCN:  arfcn,
					Band:   inferNRBandFromARFCN(arfcn, nw.ActiveBand),
					Source: "rrc",
				})
			}
		}
	}
	snap.Cellular.Neighbors = c.mergeNeighbors(snap.Cellular.Carriers, rrcNbrs, time.Now().Format("15:04:05"))

	// 2. ANT
	var ant struct {
		State string `json:"ant_ext_inter_state_ant_state"`
	}
	_ = json.Unmarshal([]byte(sec["ANT"]), &ant)
	snap.Cellular.AntennaState = ant.State

	// 3. SIM & Device Common
	var sim struct {
		PinStatus string `json:"pin_status"`
		SimStates string `json:"sim_states"`
		ICCID     string `json:"sim_iccid"`
		IMSI      string `json:"sim_imsi"`
		MSISDN    string `json:"msisdn"`
		MCC       string `json:"mdm_mcc"`
		MNC       string `json:"mdm_mnc"`
		WLANMAC   string `json:"wlan_mac_address"`
		Operator  string `json:"Operator"`
		Slot      string `json:"current_sim_slot"`
	}
	_ = json.Unmarshal([]byte(sec["SIM"]), &sim)
	snap.SIM.State = sim.SimStates
	snap.SIM.Operator = sim.Operator
	snap.SIM.MCC = sim.MCC
	snap.SIM.MNC = sim.MNC
	snap.SIM.ICCID = sim.ICCID
	snap.SIM.IMSI = sim.IMSI
	snap.SIM.MSISDN = sim.MSISDN
	snap.SIM.Slot = sim.Slot
	snap.SIM.PinStatus = sim.PinStatus
	snap.Device.WLANMAC = sim.WLANMAC

	var common struct {
		Manufacturer     string `json:"manufacturer"`
		HardwareVersion  string `json:"hardware_version"`
		ModelName        string `json:"model_name"`
		WAModuleVersion  string `json:"wa_module_version"`
		IntegrateVersion string `json:"integrate_version"`
		BuildDate        string `json:"build_date"`
	}
	_ = json.Unmarshal([]byte(sec["COMMON"]), &common)
	snap.Device.Manufacturer = common.Manufacturer
	snap.Device.Model = common.ModelName
	snap.Device.HardwareVersion = common.HardwareVersion
	snap.Device.FirmwareVersion = common.WAModuleVersion
	snap.Device.IntegrateVersion = common.IntegrateVersion
	snap.Device.BuildDate = common.BuildDate

	var webDev struct {
		IMEI string `json:"imei"`
	}
	_ = json.Unmarshal([]byte(sec["WEB_DEV"]), &webDev)
	snap.Device.IMEI = webDev.IMEI

	// 4. WWAN & Traffic & APN
	var wwan struct {
		Status   string `json:"connect_status"`
		Dev      string `json:"ipv4_dev_name"`
		IPv4     string `json:"ipv4_address"`
		IPv4GW   string `json:"ipv4_gateway"`
		IPv4DNS1 string `json:"ipv4_dns_prefer"`
		IPv4DNS2 string `json:"ipv4_dns_standby"`
		IPv6     string `json:"ipv6_address"`
		IPv6GW   string `json:"ipv6_gateway"`
		IPv6DNS1 string `json:"ipv6_dns_prefer"`
		IPv6DNS2 string `json:"ipv6_dns_standby"`
		QCI      int    `json:"qci"`
		DLAMBR   int64  `json:"dl_ambr"`
		ULAMBR   int64  `json:"ul_ambr"`
	}
	_ = json.Unmarshal([]byte(sec["WWAN_IFACE"]), &wwan)
	snap.WAN.Status = wwan.Status
	snap.WAN.Interface = wwan.Dev
	snap.WAN.IPv4 = wwan.IPv4
	snap.WAN.IPv4Gateway = wwan.IPv4GW
	snap.WAN.IPv4DNS1 = wwan.IPv4DNS1
	snap.WAN.IPv4DNS2 = wwan.IPv4DNS2
	snap.WAN.IPv6 = wwan.IPv6
	snap.WAN.IPv6Gateway = wwan.IPv6GW
	snap.WAN.IPv6DNS1 = wwan.IPv6DNS1
	snap.WAN.IPv6DNS2 = wwan.IPv6DNS2
	snap.WAN.QCI = wwan.QCI
	snap.WAN.DLAMBRKbps = wwan.DLAMBR
	snap.WAN.ULAMBRKbps = wwan.ULAMBR

	_ = json.Unmarshal([]byte(sec["WWAN_DST"]), &snap.Traffic)

	var apn struct {
		Profile string `json:"profilename"`
		APN     string `json:"wanapn"`
	}
	_ = json.Unmarshal([]byte(sec["APN"]), &apn)
	snap.WAN.APNName = apn.APN
	snap.WAN.APNProfile = apn.Profile

	// 5. Thermal & Sensors & Disks & Switch
	var cpuT struct {
		Temp int `json:"cpuss_temp"`
	}
	_ = json.Unmarshal([]byte(sec["CPU_TEMP"]), &cpuT)
	snap.Thermal.CPUTemp = cpuT.Temp

	sens := parseKV(sec["SENSORS"])
	snap.Thermal.PMUADC = atoi(sens["pmu_adc"])
	snap.Thermal.RFMain = atoi(sens["adc_rf"])
	snap.Thermal.RF1 = atoi(sens["adc1_rf"])
	snap.Thermal.RF2 = atoi(sens["adc2_rf"])
	snap.Thermal.RF3 = atoi(sens["adc3_rf"])
	snap.Thermal.State = atoi(sens["mbb_thermal_state"])
	snap.Device.SoCID = sens["soc_id"]
	snap.Device.KernelVersion = sens["kernel"]
	snap.Device.UptimeSec = atoi64(sens["uptime"])
	snap.Device.LoadAvg = sens["loadavg"]
	snap.Device.CPUUsagePct = c.calcCPUUsage(sens["cpustat"])
	snap.Device.MemTotalKB = atoi64(sens["MemTotal"])
	snap.Device.MemFreeKB = atoi64(sens["MemFree"])
	snap.Device.MemAvailKB = atoi64(sens["MemAvailable"])
	snap.Device.BadBlocks = atoi(sens["badblocks"])

	for _, line := range strings.Split(sec["DISKS"], "\n") {
		f := strings.Fields(line)
		if len(f) >= 6 {
			pct := strings.TrimSuffix(f[4], "%")
			snap.Device.Disks = append(snap.Device.Disks, DiskUsage{
				Mount:   f[5],
				TotalKB: atoi64(f[1]),
				UsedKB:  atoi64(f[2]),
				AvailKB: atoi64(f[3]),
				UsePct:  atoi(pct),
			})
		}
	}

	rePort := regexp.MustCompile(`port\s+(\d+):\s+link\s+(\d+)\s+duplex\s+(\d+)\s+speed\s+(\d+)`)
	for _, m := range rePort.FindAllStringSubmatch(sec["SWITCH"], -1) {
		snap.LAN.SwitchPorts = append(snap.LAN.SwitchPorts, SwitchPort{
			Port:   atoi(m[1]),
			Link:   m[2] == "1",
			Duplex: atoi(m[3]),
			Speed:  atoi(m[4]),
		})
	}

	// 6. Router / LAN / Clients / FW / UPNP / DNS / DHCP / WLAN
	var rstat struct {
		WANMode string `json:"opms_wan_mode"`
	}
	_ = json.Unmarshal([]byte(sec["ROUTER"]), &rstat)
	snap.WAN.Mode = rstat.WANMode

	var clientsWrap struct {
		List []ClientInfo `json:"lan_access_list_info"`
	}
	_ = json.Unmarshal([]byte(sec["CLIENTS"]), &clientsWrap)
	snap.LAN.Clients = clientsWrap.List

	var cnum struct {
		Total    int `json:"access_total_num"`
		LAN      int `json:"lan_num"`
		Wireless int `json:"wireless_num"`
		Offline  int `json:"offline_num"`
	}
	_ = json.Unmarshal([]byte(sec["CLIENT_NUM"]), &cnum)
	snap.LAN.TotalClients = cnum.Total
	snap.LAN.WiredNum = cnum.LAN
	snap.LAN.WirelessNum = cnum.Wireless
	snap.LAN.OfflineNum = cnum.Offline

	var fw struct {
		FWEnable     string `json:"firewall_enable"`
		DMZEnable    string `json:"dmz_enable"`
		DMZIP        string `json:"dmz_ip"`
		PFEnable     string `json:"portforward_enable"`
		PMEnable     string `json:"portmapping_enable"`
		RemoteAccess string `json:"remote_web_access_enable"`
		WANPing      string `json:"wan_ping_enable"`
		NAT          string `json:"nat_enable"`
	}
	_ = json.Unmarshal([]byte(sec["FW"]), &fw)
	snap.Security.FirewallEnable = fw.FWEnable == "1"
	snap.Security.DMZEnable = fw.DMZEnable == "1"
	snap.Security.DMZIP = fw.DMZIP
	snap.Security.PortForwardOn = fw.PFEnable == "1"
	snap.Security.PortMappingOn = fw.PMEnable == "1"
	snap.Security.RemoteWebAccess = fw.RemoteAccess == "1"
	snap.Security.WANPingEnable = fw.WANPing == "1"
	snap.Security.NATEnable = fw.NAT == "1"

	var upnp struct {
		Enabled string `json:"enable_upnp"`
	}
	_ = json.Unmarshal([]byte(sec["UPNP"]), &upnp)
	snap.Security.UPnPEnable = upnp.Enabled == "1"

	var dns struct {
		Mode string `json:"wan_dns_mode"`
	}
	_ = json.Unmarshal([]byte(sec["DNS"]), &dns)
	snap.WAN.DNSMode = dns.Mode

	var dhcp struct {
		LanAddr    string `json:"lan_addr"`
		Netmask    string `json:"lan_netmask"`
		Start      string `json:"zte_start"`
		End        string `json:"zte_end"`
		LeaseTime  string `json:"leasetime"`
		MTU        string `json:"mtu"`
		Bond       string `json:"mac_ip_bond_enable"`
		DHCPv6Mode string `json:"dhcpv6_mode"`
	}
	_ = json.Unmarshal([]byte(sec["DHCP"]), &dhcp)
	snap.LAN.Gateway = dhcp.LanAddr
	snap.LAN.Netmask = dhcp.Netmask
	snap.LAN.DHCPStart = dhcp.Start
	snap.LAN.DHCPEnd = dhcp.End
	snap.LAN.LeaseTime = dhcp.LeaseTime
	snap.LAN.MTU = dhcp.MTU
	snap.LAN.MACIPBond = dhcp.Bond == "1"
	snap.LAN.DHCPv6Mode = dhcp.DHCPv6Mode

	var wlan struct {
		AppStatus string `json:"app_status"`
	}
	_ = json.Unmarshal([]byte(sec["WLAN"]), &wlan)
	snap.LAN.WiFiStatus = wlan.AppStatus
	snap.LAN.WiFiEnabled = strings.TrimSpace(sec["WLAN_UP"]) == "1"

	// 7. SMS Capacity & DM & Guard
	_ = json.Unmarshal([]byte(sec["SMS_CAP"]), &snap.SMS)

	var dm struct {
		State    string `json:"current_upgrade_state"`
		LastTime string `json:"dm_update_successful_time"`
	}
	_ = json.Unmarshal([]byte(sec["DM"]), &dm)
	snap.Guard.FOTAState = dm.State
	snap.Guard.FOTALastTime = dm.LastTime

	gkv := parseKV(sec["GUARD"])
	snap.Guard.FirewallHookOK = gkv["hook"] == "/etc_rw/zt_boot.sh"
	snap.Guard.ZtesshPID = gkv["ztessh_pid"]
	snap.Guard.TtydPID = gkv["ttyd_pid"]
	snap.Guard.TR069Enabled = gkv["tr069_en"] == "1"
	snap.Guard.TR069URL = gkv["tr069_url"]
	if bl := strings.TrimSpace(sec["BOOTLOG"]); bl != "" {
		snap.Guard.BootLogLines = strings.Split(bl, "\n")
	}

	// Compute live throughput (prefer byte delta if smooth, else reported speed)
	now := time.Now()
	rxRate := float64(snap.Traffic.RxSpeedBps)
	txRate := float64(snap.Traffic.TxSpeedBps)

	c.mu.Lock()
	if !c.lastSampleT.IsZero() && snap.Traffic.SessionRxB >= c.lastRxBytes && snap.Traffic.SessionTxB >= c.lastTxBytes {
		dt := now.Sub(c.lastSampleT).Seconds()
		if dt >= 1.0 && dt <= 30.0 {
			dRx := float64(snap.Traffic.SessionRxB-c.lastRxBytes) / dt
			dTx := float64(snap.Traffic.SessionTxB-c.lastTxBytes) / dt
			if rxRate == 0 || dRx > 0 {
				rxRate = dRx
			}
			if txRate == 0 || dTx > 0 {
				txRate = dTx
			}
		}
	}
	c.lastRxBytes = snap.Traffic.SessionRxB
	c.lastTxBytes = snap.Traffic.SessionTxB
	c.lastSampleT = now
	snap.Traffic.RxSpeedBps = int64(rxRate)
	snap.Traffic.TxSpeedBps = int64(txRate)

	pt := HistoryPoint{
		TS:      now.Unix(),
		RxBps:   rxRate,
		TxBps:   txRate,
		RSRP:    nw.RSRP,
		SINR:    atof(nw.SNR),
		CPUTemp: float64(snap.Thermal.CPUTemp),
	}
	c.history = append(c.history, pt)
	if len(c.history) > 60 {
		c.history = c.history[len(c.history)-60:]
	}
	snap.History = append([]HistoryPoint(nil), c.history...)
	c.latest = snap
	c.mu.Unlock()

	return snap
}

func (c *Collector) Touch() {
	c.lastAccess.Store(time.Now().Unix())
	if c.idle.Swap(false) {
		select {
		case c.wakeCh <- struct{}{}:
		default:
		}
	}
}

func (c *Collector) calcCPUUsage(line string) float64 {
	fields := strings.Fields(line)
	if len(fields) < 4 {
		return 0
	}
	var vals [8]uint64
	for i := 0; i < len(fields) && i < 8; i++ {
		vals[i], _ = strconv.ParseUint(fields[i], 10, 64)
	}
	var tot uint64
	for _, v := range vals {
		tot += v
	}
	idle := vals[3] + vals[4] // idle + iowait
	c.mu.Lock()
	prevTot := c.lastCPUTot
	prevIdle := c.lastCPUIdle
	c.lastCPUTot = tot
	c.lastCPUIdle = idle
	c.mu.Unlock()

	if prevTot > 0 && tot > prevTot {
		dTot := float64(tot - prevTot)
		dIdle := float64(idle - prevIdle)
		if dIdle < 0 {
			dIdle = 0
		}
		pct := (1.0 - dIdle/dTot) * 100.0
		if pct < 0 {
			return 0
		}
		if pct > 100 {
			return 100
		}
		return pct
	}
	if tot > 0 {
		pct := (1.0 - float64(idle)/float64(tot)) * 100.0
		if pct < 0 {
			return 0
		}
		if pct > 100 {
			return 100
		}
		return pct
	}
	return 0
}

func (c *Collector) Latest() Snapshot {
	c.Touch()
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.latest
}

func inferNRBandFromARFCN(arfcn int, fallback string) string {
	switch {
	case arfcn >= 620000 && arfcn <= 653333:
		return "n78"
	case arfcn > 653333 && arfcn <= 680000:
		return "n77"
	case arfcn >= 499200 && arfcn <= 537999:
		return "n41"
	case arfcn >= 422000 && arfcn <= 434000:
		return "n1"
	case arfcn >= 361000 && arfcn <= 376000:
		return "n3"
	case arfcn >= 173800 && arfcn <= 178800:
		return "n5"
	case arfcn >= 185000 && arfcn <= 192000:
		return "n8"
	case arfcn >= 151600 && arfcn <= 160600:
		return "n28"
	default:
		if fallback != "" {
			if strings.HasPrefix(strings.ToLower(fallback), "n") {
				return fallback
			}
			return "n" + fallback
		}
		return ""
	}
}

func formatNRBand(raw string, arfcn int) string {
	b := strings.TrimSpace(raw)
	if b == "" {
		return inferNRBandFromARFCN(arfcn, "")
	}
	if strings.HasPrefix(strings.ToLower(b), "n") {
		return "n" + b[1:]
	}
	return "n" + b
}

// ParseDeepScanNRNeighbors parses ZTE nwinfo_get_nr5g_nbr_contents: "pci,arfcn,band,rsrp;..." (verified from /www/js/util.js)
func ParseDeepScanNRNeighbors(raw string, seenAt string) []NeighborCell {
	var out []NeighborCell
	for _, entry := range strings.Split(raw, ";") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		parts := strings.Split(entry, ",")
		if len(parts) < 4 {
			continue
		}
		pci := atoi(parts[0])
		arfcn := atoi(parts[1])
		if pci == 0 && arfcn == 0 {
			continue
		}
		rsrp := atof(parts[3])
		cell := NeighborCell{
			PCI:      pci,
			ARFCN:    arfcn,
			Band:     formatNRBand(parts[2], arfcn),
			RSRP:     rsrp,
			HasRSRP:  rsrp != 0,
			Source:   "deep_scan",
			LastSeen: seenAt,
		}
		if len(parts) >= 6 {
			rsrq := atof(parts[4])
			sinr := atof(parts[5])
			if rsrq != 0 || sinr != 0 {
				cell.RSRQ = rsrq
				cell.SINR = sinr
				cell.HasQual = true
			}
		}
		out = append(out, cell)
	}
	return out
}

func (c *Collector) mergeNeighbors(carriers []NRCarrier, rrcNbrs []NeighborCell, seenAt string) []NeighborCell {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.seenNbrs == nil {
		c.seenNbrs = make(map[string]NeighborCell)
	}
	// Demote previously active roles to history before applying current carriers
	for k, v := range c.seenNbrs {
		if v.Role != "" {
			v.Role = ""
			if v.Source == "active" {
				v.Source = "history"
			}
			c.seenNbrs[k] = v
		}
	}
	for _, cr := range carriers {
		if cr.PCI == 0 && cr.ARFCN == 0 {
			continue
		}
		key := fmt.Sprintf("%d:%d", cr.PCI, cr.ARFCN)
		c.seenNbrs[key] = NeighborCell{
			PCI:      cr.PCI,
			ARFCN:    cr.ARFCN,
			Band:     formatNRBand(cr.Band, cr.ARFCN),
			RSRP:     cr.RSRP,
			RSRQ:     cr.RSRQ,
			SINR:     cr.SINR,
			HasRSRP:  cr.RSRP != 0,
			HasQual:  cr.RSRQ != 0 || cr.SINR != 0,
			Role:     cr.Role,
			Source:   "active",
			LastSeen: seenAt,
		}
	}
	for _, n := range rrcNbrs {
		key := fmt.Sprintf("%d:%d", n.PCI, n.ARFCN)
		if prev, ok := c.seenNbrs[key]; ok {
			if prev.Band == "" {
				prev.Band = n.Band
			}
			prev.LastSeen = seenAt
			c.seenNbrs[key] = prev
		} else {
			n.LastSeen = seenAt
			c.seenNbrs[key] = n
		}
	}
	return c.sortedNeighborsLocked()
}

func (c *Collector) MergeDeepScanNeighbors(scanned []NeighborCell) []NeighborCell {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.seenNbrs == nil {
		c.seenNbrs = make(map[string]NeighborCell)
	}
	for _, n := range scanned {
		key := fmt.Sprintf("%d:%d", n.PCI, n.ARFCN)
		if prev, ok := c.seenNbrs[key]; ok {
			if n.Band != "" {
				prev.Band = n.Band
			}
			if n.HasRSRP {
				prev.RSRP = n.RSRP
				prev.HasRSRP = true
			}
			if n.HasQual {
				prev.RSRQ = n.RSRQ
				prev.SINR = n.SINR
				prev.HasQual = true
			}
			if prev.Role == "" {
				prev.Source = "deep_scan"
			}
			prev.LastSeen = n.LastSeen
			c.seenNbrs[key] = prev
		} else {
			c.seenNbrs[key] = n
		}
	}
	list := c.sortedNeighborsLocked()
	c.latest.Cellular.Neighbors = list
	return list
}

func (c *Collector) sortedNeighborsLocked() []NeighborCell {
	out := make([]NeighborCell, 0, len(c.seenNbrs))
	for _, v := range c.seenNbrs {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if (a.Role != "") != (b.Role != "") {
			return a.Role != ""
		}
		if a.Role != b.Role {
			return a.Role < b.Role
		}
		if a.HasRSRP != b.HasRSRP {
			return a.HasRSRP
		}
		if a.HasRSRP && a.RSRP != b.RSRP {
			return a.RSRP > b.RSRP
		}
		if a.LastSeen != b.LastSeen {
			return a.LastSeen > b.LastSeen
		}
		return a.PCI < b.PCI
	})
	if len(out) > 40 {
		out = out[:40]
	}
	return out
}

func (c *Collector) Start(ctx context.Context) {
	c.PollOnce(ctx)
	go func() {
		ticker := time.NewTicker(c.cfg.PollEvery)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-c.wakeCh:
				pctx, cancel := context.WithTimeout(ctx, 15*time.Second)
				c.PollOnce(pctx)
				cancel()
			case <-ticker.C:
				if time.Now().Unix()-c.lastAccess.Load() > 30 {
					if !c.idle.Swap(true) {
						c.smsMu.Lock()
						c.smsCache = nil
						c.smsAt = time.Time{}
						c.smsMu.Unlock()
						runtime.GC()
						debug.FreeOSMemory()
					}
					continue
				}
				pctx, cancel := context.WithTimeout(ctx, 15*time.Second)
				c.PollOnce(pctx)
				cancel()
			}
		}
	}()
}

var otpRe = regexp.MustCompile(`(?:验证码|校验码|动态码|确认码|code|Code|CODE)[^0-9]{0,12}(\d{4,8})`)

func decodeUCS2Hex(h string) string {
	h = strings.TrimSpace(h)
	if len(h) < 4 || len(h)%4 != 0 {
		return h
	}
	b, err := hex.DecodeString(h)
	if err != nil {
		return h
	}
	u16 := make([]uint16, len(b)/2)
	for i := 0; i < len(u16); i++ {
		u16[i] = uint16(b[2*i])<<8 | uint16(b[2*i+1])
	}
	if len(u16) > 0 && u16[0] == 0xFEFF {
		u16 = u16[1:]
	}
	return string(utf16.Decode(u16))
}

func formatSMSDate(raw string) string {
	parts := strings.Split(raw, ",")
	if len(parts) < 6 {
		return raw
	}
	return fmt.Sprintf("20%s-%s-%s %s:%s:%s", parts[0], parts[1], parts[2], parts[3], parts[4], parts[5])
}

func (c *Collector) FetchSMS(ctx context.Context, force bool) ([]SMSMessage, error) {
	c.smsFetchMu.Lock()
	defer c.smsFetchMu.Unlock()

	c.smsMu.RLock()
	if !force && time.Since(c.smsAt) < 15*time.Second && len(c.smsCache) > 0 {
		out := append([]SMSMessage(nil), c.smsCache...)
		c.smsMu.RUnlock()
		return out, nil
	}
	c.smsMu.RUnlock()

	cmd := `ubus call zwrt_wms zte_libwms_get_sms_data '{"page":0,"data_per_page":50,"mem_store":1,"tags":10,"order_by":"order by id desc"}' 2>/dev/null`
	raw, err := c.runCommand(ctx, cmd)
	if err != nil {
		time.Sleep(300 * time.Millisecond)
		raw, err = c.runCommand(ctx, cmd)
	}
	if err != nil {
		return nil, err
	}
	var resp struct {
		Messages []struct {
			ID      int    `json:"id"`
			Number  string `json:"number"`
			Date    string `json:"date"`
			Content string `json:"content"`
			Tag     string `json:"tag"`
			Store   string `json:"mem_store"`
		} `json:"messages"`
	}
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		return nil, err
	}
	msgs := make([]SMSMessage, 0, len(resp.Messages))
	for _, m := range resp.Messages {
		text := decodeUCS2Hex(m.Content)
		dir := "in"
		switch m.Tag {
		case "2", "3":
			dir = "out"
		case "4":
			dir = "draft"
		}
		otp := ""
		if dir == "in" {
			if sub := otpRe.FindStringSubmatch(text); len(sub) > 1 {
				otp = sub[1]
			}
		}
		msgs = append(msgs, SMSMessage{
			ID:        m.ID,
			Number:    m.Number,
			Date:      formatSMSDate(m.Date),
			Content:   text,
			Tag:       m.Tag,
			Direction: dir,
			Unread:    m.Tag == "1",
			Store:     m.Store,
			OTPCode:   otp,
		})
	}
	c.smsMu.Lock()
	c.smsCache = msgs
	c.smsAt = time.Now()
	c.smsMu.Unlock()
	return msgs, nil
}
