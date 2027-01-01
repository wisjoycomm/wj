package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

//go:embed toolkit/windows/*.ps1 toolkit/unix/*.sh
var bundledToolkit embed.FS

// appCommand is one top-level wj command. runApp, the "did you mean" of a
// typo and the help parity test all read this one table.
type appCommand struct {
	names []string
	run   func(args []string, in io.Reader, out io.Writer) error
}

func homeRun(f func([]string, io.Writer, string) error) func([]string, io.Reader, io.Writer) error {
	return func(a []string, _ io.Reader, out io.Writer) error {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		return f(a, out, home)
	}
}

func outRun(f func([]string, io.Writer) error) func([]string, io.Reader, io.Writer) error {
	return func(a []string, _ io.Reader, out io.Writer) error { return f(a, out) }
}

var appCommandTable = []appCommand{
	{[]string{"apps", "status"}, func(a []string, in io.Reader, out io.Writer) error { return newAppManager().run(a, in, out) }},
	{[]string{"configure"}, configureClient},
	{[]string{"update"}, outRun(updateSelf)},
	{[]string{"version", "--version", "-version"}, func(_ []string, _ io.Reader, out io.Writer) error {
		fmt.Fprintln(out, "wj", strings.TrimSpace(buildVersion))
		return nil
	}},
	{[]string{"auth"}, runCLI},
	{[]string{"tools"}, runToolkit},
	{[]string{"net", "network"}, runNet},
	{[]string{"proxy"}, runProxy},
	{[]string{"direct"}, outRun(runDirectCommand)},
	{[]string{"check"}, outRun(runCheck)},
	{[]string{"trash"}, outRun(runTrash)},
	{[]string{"usage"}, runUsage},
	{[]string{"overlay"}, homeRun(runOverlay)},
	{[]string{"fetch"}, func(a []string, in io.Reader, out io.Writer) error {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		return runFetch(a, in, out, home)
	}},
	{[]string{"models"}, func(a []string, in io.Reader, out io.Writer) error {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		return runModels(a, in, out, home)
	}},
	{[]string{"onboard"}, func(a []string, in io.Reader, out io.Writer) error {
		if len(a) != 0 {
			return errors.New("onboard chỉ chạy dạng hỏi-đáp, không nhận tham số; dùng tools hoặc auth nếu muốn chạy bằng lệnh")
		}
		return onboard(in, out)
	}},
	{[]string{"help", "-h", "--help", "-help", "/?"}, printHelp},
}

func runApp(args []string, input io.Reader, out io.Writer) error {
	if len(args) == 0 {
		return mainMenu(input, out)
	}
	for _, c := range appCommandTable {
		for _, n := range c.names {
			if n == args[0] {
				return c.run(args[1:], input, out)
			}
		}
	}
	// A word that is not a command is a typo, not connection flags.
	if !strings.HasPrefix(args[0], "-") {
		return unknownCommand(args[0])
	}
	return runCLI(args, input, out)
}

func unknownCommand(word string) error {
	best, bestDistance := "", 3
	lower := strings.ToLower(word)
	for _, name := range appCommandNames() {
		if d := editDistance(lower, name); d < bestDistance {
			best, bestDistance = name, d
		}
	}
	if best != "" {
		return fmt.Errorf("không có lệnh %q. Ý bạn là: wj %s ? Xem mọi lệnh: wj help", word, best)
	}
	return fmt.Errorf("không có lệnh %q. Xem mọi lệnh: wj help", word)
}

// editDistance is the number of single-letter changes between two words.
func editDistance(a, b string) int {
	x, y := []rune(a), []rune(b)
	row := make([]int, len(y)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(x); i++ {
		previous := row[0]
		row[0] = i
		for j := 1; j <= len(y); j++ {
			cost := 1
			if x[i-1] == y[j-1] {
				cost = 0
			}
			current := min(row[j]+1, row[j-1]+1, previous+cost)
			previous, row[j] = row[j], current
		}
	}
	return row[len(y)]
}

// Do not buffer ahead across menu/child-process boundaries: the child owns stdin.
func menuAnswer(input io.Reader, out io.Writer, label string) string {
	fmt.Fprint(out, label+": ")
	var line []byte
	var b [1]byte
	for {
		n, err := input.Read(b[:])
		if n > 0 {
			if b[0] == '\n' {
				break
			}
			line = append(line, b[0])
		}
		if err != nil {
			break
		}
	}
	return strings.TrimSpace(string(line))
}

const mainMenuText = `
Wisjoy wj %s

   1. Ứng dụng & môi trường (cài đặt, gỡ cài đặt, setup hệ thống)
   2. Kết nối và cấu hình agent (gateway, model, kiểm tra cấu hình)
   3. Cập nhật wj

   h. Hướng dẫn nhanh      0. Thoát
`

const menuPrompt = "Chọn [0-3, h]"

type menuItem struct {
	label string
	run   func() error
}

// errCancelled means the user backed out of a question with 0. Nothing has changed.
// A menu shows itself again; a command run directly ends with it and a failing exit
// code, so a script never mistakes a cancelled step for a finished one.
var errCancelled = errors.New("đã huỷ")

func reportMenuResult(out io.Writer, err error) {
	switch {
	case errors.Is(err, errCancelled):
		fmt.Fprintln(out, "Đã huỷ.")
	case err != nil:
		fmt.Fprintln(out, "Lỗi:", err)
	}
}

// subMenu stays open after each choice; 0 or Enter goes back exactly one level.
func subMenu(title string, items []menuItem, input io.Reader, out io.Writer) error {
	for {
		fmt.Fprintln(out, "\n"+title)
		for i, item := range items {
			fmt.Fprintf(out, "  %d. %s\n", i+1, item.label)
		}
		fmt.Fprintln(out, "  0. Quay lại")
		answer := menuAnswer(input, out, fmt.Sprintf("Chọn [0-%d]", len(items)))
		if answer == "" || answer == "0" {
			return nil
		}
		found := false
		for i, item := range items {
			if answer == fmt.Sprint(i+1) {
				found = true
				reportMenuResult(out, item.run())
			}
		}
		if !found {
			fmt.Fprintln(out, "Không có mục này.")
		}
	}
}

func agentConfigMenu(input io.Reader, out io.Writer) error {
	return subMenu("Kết nối và cấu hình agent", []menuItem{
		{"Kết nối một agent (gateway, API key, đăng nhập)", func() error { return configureClient(nil, input, out) }},
		{"Đổi sang kết nối Claude đã lưu", func() error { return pickProfile(input, out) }},
		{"Cập nhật model mới nhất từ gateway và áp dụng vào tool (wj fetch)", func() error { return runApp([]string{"fetch"}, input, out) }},
		{"Tự thêm / xoá model tay cho gateway (wj fetch add)", func() error {
			home, err := os.UserHomeDir()
			if err != nil {
				return err
			}
			projectDir := ""
			if cwd, err := os.Getwd(); err == nil {
				projectDir = detectGatewayProjectRoot(cwd, home)
			}
			return manageCustomModelsMenu(input, out, home, projectDir)
		}},
		{"Thử model nào dùng được, tốn vài token (wj models test)", func() error { return runApp([]string{"models", "test"}, input, out) }},
		{"Kiểm tra cấu hình các agent có khớp không (wj check)", func() error { return runCheck(nil, out) }},
		{"Đo token qua mitmproxy, cho app khác Claude/Codex", func() error { return proxyMenu(input, out) }},
	}, input, out)
}

func appsMenu(input io.Reader, out io.Writer) error {
	title := "Ứng dụng & môi trường"
	if runtime.GOOS == "windows" {
		home, _ := os.UserHomeDir()
		title = fmt.Sprintf("Ứng dụng & môi trường (shell mặc định: %s)", defaultShellLabel(loadDefaultShell(home)))
	}
	return subMenu(title, []menuItem{
		{"Cài đặt (tick chọn ứng dụng, công cụ, setup & đổi shell mặc định)", func() error { return unifiedInstallMenu(input, out) }},
		{"Gỡ cài đặt (tick chọn gỡ công cụ, cấu hình shell, quản lý cửa sổ, khôi phục mạng)", func() error { return unifiedUninstallMenu(input, out) }},
	}, input, out)
}

func mainMenu(input io.Reader, out io.Writer) error {
	for {
		fmt.Fprintf(out, mainMenuText, strings.TrimSpace(buildVersion))
		var err error
		switch strings.ToLower(menuAnswer(input, out, menuPrompt)) {
		case "", "0", "q":
			return nil
		case "1":
			err = appsMenu(input, out)
		case "2":
			err = agentConfigMenu(input, out)
		case "3":
			if yes(menuAnswer(input, out, "Tải bản wj mới nhất? [y/N, Enter = huỷ]")) {
				err = updateSelf(nil, out)
			}
		case "h", "?", "help":
			err = printHelp(nil, input, out)
		default:
			fmt.Fprintln(out, "Không có mục này. Gõ số từ 0 đến 3, hoặc h để xem hướng dẫn.")
		}
		reportMenuResult(out, err)
	}
}

// yes accepts y/yes and the Vietnamese c/có.
func yes(answer string) bool {
	return contains([]string{"y", "yes", "c", "có", "co"}, strings.ToLower(strings.TrimSpace(answer)))
}

func appMenu(action string, input io.Reader, out io.Writer) error {
	return newAppManager().pickApps(action, false, input, out)
}

func appIDs() []string {
	var ids []string
	for _, app := range appCatalog {
		ids = append(ids, app.ID)
	}
	return ids
}

func onboard(input io.Reader, out io.Writer) error {
	fmt.Fprintln(out, "Cài máy mới: tool hỏi từng phần. Enter = bỏ qua phần đó, 0 = dừng và quay lại.")
	// wants is one step's question: 0 stops the whole walk-through, not just the step.
	wants := func(label string) (bool, error) {
		answer := menuAnswer(input, out, label+" [y/N, Enter = bỏ qua, 0 = dừng]")
		if answer == "0" {
			return false, errCancelled
		}
		return yes(answer), nil
	}
	fmt.Fprintln(out, "\nBước 1/4 - Bộ công cụ dòng lệnh (tick chọn từng công cụ + cấu hình PowerShell 5 / shell)")
	install, err := wants("Chọn cài không?")
	if err != nil {
		return err
	}
	if install {
		if err := runToolkit([]string{"install", "cli"}, input, out); errors.Is(err, errCancelled) {
			return err
		} else if err != nil {
			return err
		}
	}
	fmt.Fprintln(out, "\nBước 2/4 - Ứng dụng lập trình")
	if err := appMenu("install", input, out); errors.Is(err, errCancelled) {
		return err
	} else if err != nil {
		fmt.Fprintln(out, "Có ứng dụng cài chưa xong:", err)
	}
	fmt.Fprintln(out, "\nBước 3/4 - Quản lý cửa sổ kiểu i3 (không bắt buộc, đổi phím tắt và cách xếp cửa sổ)")
	install, err = wants("Cài không?")
	if err != nil {
		return err
	}
	if install {
		if err := runToolkit([]string{"install", "wm"}, input, out); err != nil {
			return err
		}
	}
	fmt.Fprintln(out, "\nBước 4/4 - Kết nối / đăng nhập ứng dụng")
	for {
		connect, err := wants("Kết nối một ứng dụng?")
		if err != nil {
			return err
		}
		if !connect {
			fmt.Fprintln(out, "Xong. Mở terminal mới để nhận PATH mới. Gõ wj help khi cần.")
			return nil
		}
		reportMenuResult(out, configureClient(nil, input, out))
	}
}

func toolkitScript(platform, action, module string) (string, error) {
	if action != "install" && action != "uninstall" {
		return "", errors.New("chỉ có install hoặc uninstall")
	}
	if module == "wsl" {
		// WSL is Windows-only, and there is no uninstall: removing a distro deletes its files.
		if platform != "windows" {
			return "", errors.New("wsl chỉ dùng trên Windows")
		}
		if action != "install" {
			return "", errors.New("wsl không có uninstall: gỡ distro sẽ xoá hết file trong đó; tự chạy wsl --unregister Ubuntu nếu chắc chắn")
		}
		return "toolkit/windows/install-wsl.ps1", nil
	}
	if module != "cli" && module != "wm" {
		return "", errors.New("chỉ có cli (công cụ dòng lệnh), wm (quản lý cửa sổ) hoặc wsl (WSL2 + Ubuntu, Windows)")
	}
	switch platform {
	case "windows":
		return "toolkit/windows/" + action + "-" + module + ".ps1", nil
	case "darwin", "linux":
		return "toolkit/unix/" + action + "-" + module + ".sh", nil
	default:
		return "", fmt.Errorf("toolkit is not supported on %s", platform)
	}
}

func toolkitList(out io.Writer) {
	fmt.Fprintln(out, "Bundled tools from Bo_cong_cu:")
	fmt.Fprintln(out, "  cli (tick chọn từng công cụ khi chạy wj tools install cli, hoặc truyền -items ID,ID / -groups 1,2):")
	lastGroup := ""
	for _, t := range cliToolsFor(runtime.GOOS, "install") {
		if t.GroupTitle != lastGroup {
			fmt.Fprintf(out, "    Nhóm %s - %s:\n", t.Group, t.GroupTitle)
			lastGroup = t.GroupTitle
		}
		fmt.Fprintf(out, "      %-24s %s\n", t.ID, t.Name)
	}
	fmt.Fprintf(out, "    Cấu hình shell:\n      %-24s %s\n", cliShellConfigID, cliShellConfigLabel(runtime.GOOS, "install"))
	fmt.Fprintln(out, "  wm Windows: Komorebi + whkd, i3-style keys, monitor workspaces and bars\n  wsl Windows: WSL2 + Ubuntu, ~/.wslconfig (RAM cap), install only\n  wm macOS: AeroSpace and i3-style keys\n  wm Linux: configure an existing i3/Hyprland installation\n\nBoth modules include uninstall. Package availability depends on your OS.\nUse -dry-run to preview an action without extracting or executing scripts.")
}

func runToolkit(args []string, input io.Reader, out io.Writer) error {
	if len(args) == 0 || args[0] == "list" || args[0] == "-help" {
		toolkitList(out)
		return nil
	}
	if args[0] == "shell" {
		return runToolsShell(args[1:], input, out)
	}
	if len(args) < 2 {
		return errors.New("cách dùng: wj tools install|uninstall cli|wm, install wsl, shell [powershell|cmd] [-items ID,ID] [-groups 1,2,4] [-shell powershell|cmd] [-dry-run]; xem: wj help tools")
	}
	action, module := args[0], args[1]
	script, err := toolkitScript(runtime.GOOS, action, module)
	if err != nil {
		return err
	}
	flags := flag.NewFlagSet("tools", flag.ContinueOnError)
	flags.SetOutput(out)
	groups := flags.String("groups", "", "CLI package groups, comma-separated: 1 terminal, 2 utilities, 3 development, 4 agents")
	itemsFlag := flags.String("items", "", "individual CLI tool IDs, comma-separated (e.g. wt,starship,rg,git,shell-config); see wj tools list")
	shellFlag := flags.String("shell", "", "default Windows shell: powershell or cmd (saved and applied to Windows Terminal & Komorebi)")
	dry := flags.Bool("dry-run", false, "show the bundled action without running it")
	if err := flags.Parse(args[2:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("có tham số không hiểu; xem: wj help tools")
	}
	selectedGroups := splitList(*groups)
	rawItems := splitList(*itemsFlag)
	if len(selectedGroups) > 0 && module != "cli" {
		return errors.New("-groups chỉ dùng với cli")
	}
	if len(rawItems) > 0 && module != "cli" {
		return errors.New("-items chỉ dùng với cli")
	}
	if len(selectedGroups) > 0 && len(rawItems) > 0 {
		return errors.New("chỉ dùng -items hoặc -groups, không dùng cả hai cùng lúc")
	}
	for _, group := range selectedGroups {
		if !contains([]string{"1", "2", "3", "4"}, group) {
			return errors.New("-groups chỉ nhận các số 1,2,3,4 cách dấu phẩy")
		}
	}
	newShell := ""
	if strings.TrimSpace(*shellFlag) != "" {
		if newShell, err = normalizeDefaultShell(*shellFlag); err != nil {
			return err
		}
	}
	var selectedItems []string
	configureShell := true
	useItemsMode := false
	if len(rawItems) > 0 {
		useItemsMode = true
		selectedItems, configureShell, err = validateCLIItems(runtime.GOOS, action, rawItems)
		if err != nil {
			return err
		}
	}

	pickedInteractively := false
	if module == "cli" && !*dry && len(selectedGroups) == 0 && len(rawItems) == 0 {
		home, _ := os.UserHomeDir()
		checkItems := cliChecklistItems(runtime.GOOS, action, home)
		opts := checklistOptions{
			Title:           "Cài đặt công cụ dòng lệnh (tick chọn từng công cụ, rồi bấm Enter)",
			ActionLabel:     "cài",
			SelectMissingBy: true,
		}
		if action == "uninstall" {
			opts.Title = "Gỡ công cụ dòng lệnh (tick chọn từng công cụ / cấu hình shell, rồi bấm Enter)"
			opts.ActionLabel = "gỡ"
			opts.SelectMissingBy = false
		}
		picked, err := pickChecklist(input, out, checkItems, opts)
		if err != nil {
			return err
		}
		if len(picked) == 0 {
			fmt.Fprintln(out, "Đã bỏ qua, không thay đổi gì.")
			return nil
		}
		useItemsMode = true
		pickedInteractively = true
		configureShell = contains(picked, cliShellConfigID)
		for _, id := range picked {
			if id != cliShellConfigID {
				selectedItems = append(selectedItems, id)
			}
		}
		fmt.Fprintf(out, "Đã chọn %d mục: %s\n", len(picked), strings.Join(picked, ", "))
	}

	fmt.Fprintf(out, "%s %s on %s using bundled %s\n", action, module, runtime.GOOS, script)
	if module == "cli" {
		if configureShell {
			fmt.Fprintln(out, "Updates the toolkit's marked shell-profile block, command aliases, terminal styling and Git defaults.")
		} else {
			fmt.Fprintln(out, "Installs/removes only the selected packages (shell configuration skipped).")
		}
	} else if module == "wsl" {
		fmt.Fprintln(out, "Enables WSL2 (admin + reboot the first time), writes a marked block in ~/.wslconfig, installs Ubuntu and makes it the default distro.")
	} else {
		fmt.Fprintln(out, "Changes window-manager configuration, shortcuts, workspace layout and desktop/taskbar integration.")
	}
	if len(selectedGroups) > 0 {
		fmt.Fprintln(out, "Selected CLI groups:", strings.Join(selectedGroups, ", "))
	}
	if useItemsMode {
		summary := append([]string(nil), selectedItems...)
		if configureShell {
			summary = append(summary, cliShellConfigID)
		}
		fmt.Fprintln(out, "Selected CLI items:", strings.Join(summary, ", "))
	}
	if *dry {
		fmt.Fprintln(out, "Dry run: no extraction, package installs, configuration changes or processes.")
		return nil
	}
	if !pickedInteractively {
		if !yes(menuAnswer(input, out, "Tiếp tục? [y/N, Enter = huỷ]")) {
			fmt.Fprintln(out, "Đã huỷ.")
			return nil
		}
	}
	if newShell != "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		if err := saveDefaultShell(home, newShell); err != nil {
			return err
		}
	}
	return executeToolkitScript(action, module, useItemsMode, selectedGroups, selectedItems, configureShell, input, out)
}

func executeToolkitScript(action, module string, useItemsMode bool, selectedGroups, selectedItems []string, configureShell bool, input io.Reader, out io.Writer) error {
	script, err := toolkitScript(runtime.GOOS, action, module)
	if err != nil {
		return err
	}
	data, err := bundledToolkit.ReadFile(script)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "wisjoy-toolkit-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, filepath.Base(script))
	if runtime.GOOS == "windows" {
		data = append([]byte{0xef, 0xbb, 0xbf}, data...)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", path)
	} else {
		cmd = exec.Command("bash", path)
	}
	cmd.Env = cleanClaudeEnvironment(os.Environ())
	// The CLI flags and checklist own selection; do not silently inherit unattended WJ_* vars.
	var env []string
	for _, value := range cmd.Env {
		if !strings.HasPrefix(strings.ToUpper(value), "WJ_") {
			env = append(env, value)
		}
	}
	home, _ := os.UserHomeDir()
	env = append(env, "WJ_SHELL="+loadDefaultShell(home))
	if useItemsMode {
		itemsVal := "none"
		if len(selectedItems) > 0 {
			itemsVal = strings.Join(selectedItems, ",")
		}
		cfgVal := "0"
		if configureShell {
			cfgVal = "1"
		}
		env = append(env, "WJ_ITEMS="+itemsVal, "WJ_CONFIGURE="+cfgVal)
	} else {
		env = append(env, "WJ_GROUPS="+strings.Join(selectedGroups, " "), "WJ_CONFIGURE=1")
	}
	cmd.Env = env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = input, out, out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s did not complete; review package results above: %w", action, module, err)
	}
	refreshProcessPath()
	fmt.Fprintln(out, "Xong. Mở terminal mới để nhận PATH/profile mới.")
	return nil
}

// appCommandNames is the first (public) name of each command.
func appCommandNames() []string {
	var out []string
	for _, c := range appCommandTable {
		out = append(out, c.names[0])
	}
	return out
}
