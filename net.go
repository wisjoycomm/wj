package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

const netScriptPath = "toolkit/windows/network-optimizer.ps1"

const netHelp = `TỐI ƯU & CHẨN ĐOÁN MẠNG WINDOWS (wj net)

Ưu tiên độ ổn định (giảm jitter/ping spike, sửa DNS chậm), luôn đo trước - sửa sau -
tạo bản sao lưu tại ~/.wj/network-backup.json để khôi phục được. Chỉ hỗ trợ Windows.

  wj net                     mở menu tương tác (chẩn đoán, tối ưu, kiểm chứng, khôi phục)
  wj net diagnose            chẩn đoán chỉ đọc: DNS, ping/jitter gateway & internet, Wi-Fi, điểm nghẽn
  wj net optimize            tối ưu độ ổn định mặc định an toàn (tự sao lưu + xin quyền Admin nếu cần)
  wj net optimize -dry-run   xem trước những gì sẽ đổi, không sửa máy
  wj net verify              đo lại sau khi tối ưu để so sánh Trước vs Sau
  wj net revert              khôi phục về trạng thái trước khi tối ưu từ bản sao lưu

Tùy chọn cho optimize (chỉ bật khi có nhu cầu thực tế):
  -dns 1.1.1.1,8.8.8.8       IPv4 DNS muốn đặt (mặc định: 1.1.1.1,8.8.8.8)
  -doh                       bật DNS-over-HTTPS (AutoUpgrade + tự lùi UDP khi gặp Wi-Fi công cộng)
  -clean-temp                dọn file tạm không bị khóa trong %TEMP%
  -disable-rsc               tắt Wi-Fi RSC (chỉ dùng khi ping giật/tụt tốc độ dù sóng khỏe)
  -disable-fast-startup      tắt Fast Startup (HiberbootEnabled=0, khi driver hay đơ sau tắt máy)
  -disable-startup A,B       tắt app khởi động cùng Windows (HKCU StartupApproved\Run)

Tùy chọn chung:
  -adapter TÊN               chọn card mạng cụ thể (mặc định tự chọn card đang dùng chính)
  -ping-count N              số gói ping mỗi đích, 2-20 (mặc định 5)
  -backup ĐƯỜNG_DẪN          file sao lưu (mặc định ~/.wj/network-backup.json)
  -dry-run                   chỉ xem trước (dùng với optimize / revert)
  -json                      xuất JSON có cấu trúc (cho script / AI agent)`

type netOptions struct {
	Action             string
	AdapterName        string
	DNSServers         []string
	EnableDoH          bool
	DisableRSC         bool
	DisableFastStartup bool
	CleanTemp          bool
	DisableStartupApps []string
	DryRun             bool
	PingCount          int
	BackupPath         string
	JSON               bool
}

func defaultNetBackupPath(home string) string {
	return filepath.Join(stateDir(home), "network-backup.json")
}

func parseNetOptions(args []string, home string, out io.Writer) (netOptions, bool, error) {
	if len(args) == 0 {
		return netOptions{}, false, errors.New("thiếu lệnh con: diagnose | optimize | verify | revert")
	}
	action := strings.ToLower(strings.TrimSpace(args[0]))
	switch action {
	case "help", "-h", "--help", "-help":
		return netOptions{Action: "help"}, true, nil
	case "status":
		action = "diagnose"
	case "diagnose", "optimize", "verify", "revert":
	default:
		return netOptions{}, false, fmt.Errorf("không có lệnh wj net %q; dùng: diagnose | optimize | verify | revert (xem: wj help net)", args[0])
	}

	flags := flag.NewFlagSet("net "+action, flag.ContinueOnError)
	flags.SetOutput(out)
	adapter := flags.String("adapter", "", "tên card mạng (vd: Wi-Fi, Ethernet); bỏ trống = tự chọn card chính")
	dns := flags.String("dns", "1.1.1.1,8.8.8.8", "IPv4 DNS servers, cách nhau dấu phẩy")
	doh := flags.Bool("doh", false, "bật DNS-over-HTTPS kèm UDP fallback (chỉ optimize)")
	disableRSC := flags.Bool("disable-rsc", false, "tắt Wi-Fi RSC (chỉ optimize)")
	disableFast := flags.Bool("disable-fast-startup", false, "tắt Windows Fast Startup (chỉ optimize)")
	cleanTemp := flags.Bool("clean-temp", false, "dọn file rác trong %TEMP% (chỉ optimize)")
	disableStartup := flags.String("disable-startup", "", "tên app HKCU startup cần tắt, cách nhau dấu phẩy (chỉ optimize)")
	dryRun := flags.Bool("dry-run", false, "xem trước, không sửa hệ thống (optimize / revert)")
	pingCount := flags.Int("ping-count", 5, "số gói ping mỗi đích (2-20)")
	backup := flags.String("backup", "", "file lưu trạng thái gốc để khôi phục")
	jsonOut := flags.Bool("json", false, "xuất JSON cho script / AI agent")

	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return netOptions{Action: "help"}, true, nil
		}
		return netOptions{}, false, err
	}
	if flags.NArg() != 0 {
		return netOptions{}, false, errors.New("có tham số không hiểu; xem: wj help net")
	}
	if *pingCount < 2 || *pingCount > 20 {
		return netOptions{}, false, errors.New("-ping-count phải từ 2 đến 20")
	}

	dnsList := splitList(*dns)
	for _, ip := range dnsList {
		parsed := net.ParseIP(ip)
		if parsed == nil || parsed.To4() == nil {
			return netOptions{}, false, fmt.Errorf("địa chỉ DNS IPv4 không hợp lệ: %q", ip)
		}
	}
	startupList := splitList(*disableStartup)
	if action != "optimize" && (*doh || *disableRSC || *disableFast || *cleanTemp || len(startupList) > 0) {
		return netOptions{}, false, errors.New("-doh, -disable-rsc, -disable-fast-startup, -clean-temp, -disable-startup chỉ dùng với wj net optimize")
	}
	if (action == "diagnose" || action == "verify") && *dryRun {
		return netOptions{}, false, errors.New("-dry-run chỉ dùng với optimize hoặc revert (diagnose/verify vốn chỉ đọc)")
	}
	backupPath := strings.TrimSpace(*backup)
	if backupPath == "" {
		backupPath = defaultNetBackupPath(home)
	}

	return netOptions{
		Action:             action,
		AdapterName:        strings.TrimSpace(*adapter),
		DNSServers:         dnsList,
		EnableDoH:          *doh,
		DisableRSC:         *disableRSC,
		DisableFastStartup: *disableFast,
		CleanTemp:          *cleanTemp,
		DisableStartupApps: startupList,
		DryRun:             *dryRun,
		PingCount:          *pingCount,
		BackupPath:         backupPath,
		JSON:               *jsonOut,
	}, false, nil
}

func buildNetScriptArgs(scriptFile string, opts netOptions) []string {
	args := []string{
		"-NoProfile",
		"-ExecutionPolicy", "Bypass",
		"-File", scriptFile,
		"-Action", opts.Action,
		"-PingCount", strconv.Itoa(opts.PingCount),
		"-BackupPath", opts.BackupPath,
		"-NoPause",
	}
	if opts.AdapterName != "" {
		args = append(args, "-AdapterName", opts.AdapterName)
	}
	if len(opts.DNSServers) > 0 {
		args = append(args, "-DnsServers", strings.Join(opts.DNSServers, ","))
	}
	if opts.EnableDoH {
		args = append(args, "-EnableDoH")
	}
	if opts.DisableRSC {
		args = append(args, "-DisableRsc")
	}
	if opts.DisableFastStartup {
		args = append(args, "-DisableFastStartup")
	}
	if opts.CleanTemp {
		args = append(args, "-CleanTemp")
	}
	if len(opts.DisableStartupApps) > 0 {
		args = append(args, "-DisableStartupApps", strings.Join(opts.DisableStartupApps, ","))
	}
	if opts.DryRun {
		args = append(args, "-DryRun")
	}
	if opts.JSON {
		args = append(args, "-Json")
	}
	return args
}

func runNet(args []string, input io.Reader, out io.Writer) error {
	if len(args) == 0 {
		return netMenu(input, out)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	opts, showHelp, err := parseNetOptions(args, home, out)
	if err != nil {
		return err
	}
	if showHelp {
		_, err := io.WriteString(out, netHelp+"\n")
		return err
	}
	return executeNet(opts, input, out)
}

func executeNet(opts netOptions, input io.Reader, out io.Writer) error {
	if runtime.GOOS != "windows" {
		return errors.New("tối ưu mạng (wj net) chỉ hỗ trợ Windows")
	}
	data, err := bundledToolkit.ReadFile(netScriptPath)
	if err != nil {
		return fmt.Errorf("đọc script tối ưu mạng: %w", err)
	}
	dir, err := os.MkdirTemp("", "wisjoy-net-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	scriptFile := filepath.Join(dir, filepath.Base(netScriptPath))
	// UTF-8 BOM so Windows PowerShell 5.1 always parses cleanly.
	if err := os.WriteFile(scriptFile, append([]byte{0xef, 0xbb, 0xbf}, data...), 0o600); err != nil {
		return err
	}
	cmd := exec.Command("powershell.exe", buildNetScriptArgs(scriptFile, opts)...)
	cmd.Env = cleanClaudeEnvironment(os.Environ())
	cmd.Stdin, cmd.Stdout, cmd.Stderr = input, out, out
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && opts.JSON {
			return exitError(ee.ExitCode())
		}
		return fmt.Errorf("wj net %s không hoàn tất: %w", opts.Action, err)
	}
	return nil
}

func netMenu(input io.Reader, out io.Writer) error {
	if runtime.GOOS != "windows" {
		return errors.New("tối ưu mạng (wj net) chỉ hỗ trợ Windows")
	}
	return subMenu("Tối ưu & chẩn đoán mạng Windows (wj net)", []menuItem{
		{"Chẩn đoán mạng (chỉ đọc: DNS, ping/jitter, Wi-Fi, tìm điểm nghẽn)", func() error {
			return runNet([]string{"diagnose"}, input, out)
		}},
		{"Tối ưu độ ổn định mạng (mặc định an toàn + sao lưu khôi phục)", func() error {
			if !yes(menuAnswer(input, out, "Áp dụng gói tối ưu ổn định mặc định (có sao lưu, sẽ xin quyền Admin nếu cần)? [y/N, Enter = huỷ]")) {
				return errCancelled
			}
			return runNet([]string{"optimize"}, input, out)
		}},
		{"Tối ưu mạng có chọn tùy chọn nâng cao (tick chọn DoH, dọn TEMP, RSC, Fast Startup)", func() error {
			return netOptimizeWithPicker(input, out)
		}},
		{"Xem trước thay đổi (-dry-run, không sửa máy)", func() error {
			return runNet([]string{"optimize", "-dry-run"}, input, out)
		}},
		{"Kiểm chứng lại sau khi tối ưu (đo lại ping/DNS/thông số)", func() error {
			return runNet([]string{"verify"}, input, out)
		}},
		{"Khôi phục về mặc định (từ bản sao lưu ~/.wj/network-backup.json)", func() error {
			if !yes(menuAnswer(input, out, "Khôi phục cấu hình mạng về trước khi tối ưu? [y/N, Enter = huỷ]")) {
				return errCancelled
			}
			return runNet([]string{"revert"}, input, out)
		}},
	}, input, out)
}

func netOptimizeWithPicker(input io.Reader, out io.Writer) error {
	items := []checkItem{
		{
			ID:      "base",
			Label:   "Gói ổn định mặc định (DNS 1.1.1.1/8.8.8.8, Wi-Fi Power/Roaming, AC Power, bỏ bóp mạng, tắt P2P Update)",
			Note:    "luôn đi kèm · an toàn, tự sao lưu",
			Group:   "Khuyến nghị mặc định",
			Checked: true,
		},
		{
			ID:    "doh",
			Label: "Bật DNS-over-HTTPS (DoH + tự lùi UDP khi gặp Wi-Fi công cộng)",
			Note:  "tránh ISP can thiệp DNS, không giảm ping game",
			Group: "Tùy chọn nâng cao (có đánh đổi)",
		},
		{
			ID:    "clean-temp",
			Label: "Dọn file rác %TEMP% (chỉ xóa file không bị khóa)",
			Note:  "giải phóng ổ đĩa",
			Group: "Tùy chọn nâng cao (có đánh đổi)",
		},
		{
			ID:    "disable-rsc",
			Label: "Tắt Wi-Fi RSC (Receive Segment Coalescing)",
			Note:  "chỉ bật khi ping giật/tụt tốc độ dù sóng khỏe",
			Group: "Tùy chọn nâng cao (có đánh đổi)",
		},
		{
			ID:    "disable-fast-startup",
			Label: "Tắt Fast Startup (HiberbootEnabled=0)",
			Note:  "chỉ bật khi driver Wi-Fi đơ sau tắt máy; bật máy chậm thêm 3-5s",
			Group: "Tùy chọn nâng cao (có đánh đổi)",
		},
	}
	picked, err := pickChecklist(input, out, items, checklistOptions{
		Title:       "Tối ưu mạng Windows (tick chọn mục muốn bật rồi bấm Enter)",
		ActionLabel: "áp dụng",
	})
	if err != nil || len(picked) == 0 {
		return err
	}
	args, ok := netOptimizeArgs(picked)
	if !ok {
		fmt.Fprintln(out, "Các tuỳ chọn nâng cao chỉ chạy kèm gói ổn định mặc định. Chưa đổi gì; tick thêm gói mặc định nếu muốn chạy.")
		return nil
	}
	return runNet(args, input, out)
}

func netOptimizeArgs(picked []string) ([]string, bool) {
	if !contains(picked, "base") {
		return nil, false
	}
	args := []string{"optimize"}
	if contains(picked, "doh") {
		args = append(args, "-doh")
	}
	if contains(picked, "clean-temp") {
		args = append(args, "-clean-temp")
	}
	if contains(picked, "disable-rsc") {
		args = append(args, "-disable-rsc")
	}
	if contains(picked, "disable-fast-startup") {
		args = append(args, "-disable-fast-startup")
	}
	return args, true
}
