package main

import (
	"errors"
	"io"
	"os"
	"runtime"
	"strings"
)

const (
	setupShellDefaultID = "setup:shell-default"
	setupShellConfigID  = "setup:shell-config"
	setupWMID           = "setup:wm"
	setupWSLID          = "setup:wsl"
	setupNetDiagnoseID  = "setup:net-diagnose"
	setupNetOptimizeID  = "setup:net-optimize"

	unsetupShellConfigID = "unsetup:shell-config"
	unsetupWMID          = "unsetup:wm"
	unsetupNetRevertID   = "unsetup:net-revert"
)

func buildUnifiedInstallItems(platform, home string, findAppFn func(appSpec, string) string) []checkItem {
	var items []checkItem

	// 1. Coding & AI applications (single source of truth; ticking an installed app updates it).
	for _, app := range appCatalog {
		path := findAppFn(app, home)
		installed := path != ""
		note := "chưa cài"
		if installed {
			note = "đã cài · tick để cập nhật"
		}
		items = append(items, checkItem{
			ID:        "app:" + app.ID,
			Label:     app.Name,
			Note:      note,
			Group:     "Ứng dụng AI & lập trình",
			Installed: installed,
		})
	}

	// 2. CLI tools (skip items already shown in appCatalog above so nothing is duplicated).
	for _, t := range cliToolsFor(platform, "install") {
		if t.AppID != "" {
			continue
		}
		installed := isCLIToolInstalled(t, home)
		note := "chưa cài"
		if installed {
			note = "đã cài"
		}
		if t.Note != "" {
			note += " · " + t.Note
		}
		items = append(items, checkItem{
			ID:           "cli:" + t.ID,
			Label:        t.Name,
			Note:         note,
			Group:        "Công cụ: " + t.GroupTitle,
			Installed:    installed,
			NoBulkSelect: t.ID == "docker",
		})
	}

	// 3. System & environment setup items.
	const setupGroup = "Setup môi trường & hệ thống"
	if platform == "windows" {
		curShell := defaultShellLabel(loadDefaultShell(home))
		items = append(items, checkItem{
			ID:           setupShellDefaultID,
			Label:        "Chọn shell mặc định: PowerShell 5 / CMD",
			Note:         "hiện tại: " + curShell + " · áp dụng Windows Terminal & Komorebi",
			Group:        setupGroup,
			NoBulkSelect: true,
		})
	}
	items = append(items, checkItem{
		ID:           setupShellConfigID,
		Label:        cliShellConfigLabel(platform, "install"),
		Note:         "cập nhật profile & terminal",
		Group:        setupGroup,
		NoBulkSelect: true,
	})
	wmLabel := "Setup quản lý cửa sổ (i3 / Hyprland)"
	if platform == "windows" {
		wmLabel = "Setup quản lý cửa sổ Komorebi + whkd (i3-style)"
	} else if platform == "darwin" {
		wmLabel = "Setup quản lý cửa sổ AeroSpace (i3-style)"
	}
	items = append(items, checkItem{
		ID:           setupWMID,
		Label:        wmLabel,
		Note:         "không bắt buộc · áp dụng shell mặc định",
		Group:        setupGroup,
		NoBulkSelect: true,
	})
	if platform == "windows" {
		items = append(items,
			checkItem{
				ID:           setupWSLID,
				Label:        "Setup WSL2 + Ubuntu",
				Note:         "giới hạn RAM tự động",
				Group:        setupGroup,
				NoBulkSelect: true,
			},
			checkItem{
				ID:           setupNetDiagnoseID,
				Label:        "Chẩn đoán mạng Windows (wj net diagnose)",
				Note:         "chỉ đọc: DNS, ping/jitter, Wi-Fi",
				Group:        setupGroup,
				NoBulkSelect: true,
			},
			checkItem{
				ID:           setupNetOptimizeID,
				Label:        "Setup tối ưu độ ổn định mạng Windows (wj net optimize)",
				Note:         "an toàn + sao lưu khôi phục",
				Group:        setupGroup,
				NoBulkSelect: true,
			},
		)
	}
	return items
}

func buildUnifiedUninstallItems(platform, home string) []checkItem {
	var items []checkItem

	const unsetupGroup = "Gỡ setup & hoàn tác"
	items = append(items, checkItem{
		ID:           unsetupShellConfigID,
		Label:        cliShellConfigLabel(platform, "uninstall"),
		Note:         "giữ phần bạn tự viết",
		Group:        unsetupGroup,
		NoBulkSelect: true,
	})
	wmLabel := "Gỡ quản lý cửa sổ (i3 / Hyprland)"
	if platform == "windows" {
		wmLabel = "Gỡ quản lý cửa sổ Komorebi + whkd"
	} else if platform == "darwin" {
		wmLabel = "Gỡ quản lý cửa sổ AeroSpace"
	}
	items = append(items, checkItem{
		ID:           unsetupWMID,
		Label:        wmLabel,
		Note:         "gỡ phím tắt & cấu hình WM",
		Group:        unsetupGroup,
		NoBulkSelect: true,
	})
	if platform == "windows" {
		items = append(items, checkItem{
			ID:           unsetupNetRevertID,
			Label:        "Khôi phục cấu hình mạng Windows về mặc định (wj net revert)",
			Note:         "từ bản sao lưu ~/.wj/network-backup.json",
			Group:        unsetupGroup,
			NoBulkSelect: true,
		})
	}

	for _, t := range cliToolsFor(platform, "uninstall") {
		installed := isCLIToolInstalled(t, home)
		note := "chưa cài"
		if installed {
			note = "đã cài"
		}
		items = append(items, checkItem{
			ID:        "cli:" + t.ID,
			Label:     t.Name,
			Note:      note,
			Group:     "Gỡ công cụ: " + t.GroupTitle,
			Installed: installed,
		})
	}
	return items
}

func unifiedInstallMenu(input io.Reader, out io.Writer) error {
	m := newAppManager()
	items := buildUnifiedInstallItems(runtime.GOOS, m.home, m.find)
	picked, err := pickChecklist(input, out, items, checklistOptions{
		Title:           "Cài đặt & setup (tick chọn nhiều mục rồi bấm Enter chạy 1 thể)",
		ActionLabel:     "cài / chạy",
		SelectMissingBy: true,
	})
	if err != nil || len(picked) == 0 {
		return err
	}

	var installApps, updateApps, cliItems []string
	var pickShell, runShellConfig, runWM, runWSL, runNetDiag, runNetOpt bool
	for _, id := range picked {
		switch {
		case strings.HasPrefix(id, "app:"):
			appID := strings.TrimPrefix(id, "app:")
			if app, err := appByID(appID); err == nil && m.find(app, m.home) != "" {
				updateApps = append(updateApps, appID)
			} else {
				installApps = append(installApps, appID)
			}
		case strings.HasPrefix(id, "cli:"):
			cliItems = append(cliItems, strings.TrimPrefix(id, "cli:"))
		case id == setupShellDefaultID:
			pickShell = true
		case id == setupShellConfigID:
			runShellConfig = true
		case id == setupWMID:
			runWM = true
		case id == setupWSLID:
			runWSL = true
		case id == setupNetDiagnoseID:
			runNetDiag = true
		case id == setupNetOptimizeID:
			runNetOpt = true
		}
	}

	var errs []error
	if pickShell {
		if _, err := pickDefaultShell(input, out); err != nil {
			if errors.Is(err, errCancelled) {
				return err
			}
			errs = append(errs, err)
		}
	}
	if len(installApps) > 0 {
		if err := m.run([]string{"install", strings.Join(installApps, ",")}, input, out); err != nil {
			errs = append(errs, err)
		}
	}
	if len(updateApps) > 0 {
		if err := m.run([]string{"update", strings.Join(updateApps, ",")}, input, out); err != nil {
			errs = append(errs, err)
		}
	}
	if len(cliItems) > 0 || runShellConfig {
		if err := executeToolkitScript("install", "cli", true, nil, cliItems, runShellConfig, input, out); err != nil {
			errs = append(errs, err)
		}
	}
	if runWM {
		if err := executeToolkitScript("install", "wm", false, nil, nil, true, input, out); err != nil {
			errs = append(errs, err)
		}
	}
	if runWSL {
		if err := executeToolkitScript("install", "wsl", false, nil, nil, true, input, out); err != nil {
			errs = append(errs, err)
		}
	}
	if runNetDiag {
		if err := runNet([]string{"diagnose"}, input, out); err != nil {
			errs = append(errs, err)
		}
	}
	if runNetOpt {
		if err := netOptimizeWithPicker(input, out); err != nil && !errors.Is(err, errCancelled) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func unifiedUninstallMenu(input io.Reader, out io.Writer) error {
	home, _ := os.UserHomeDir()
	items := buildUnifiedUninstallItems(runtime.GOOS, home)
	picked, err := pickChecklist(input, out, items, checklistOptions{
		Title:           "Gỡ cài đặt & gỡ setup (tick chọn nhiều mục rồi bấm Enter gỡ 1 thể)",
		ActionLabel:     "gỡ",
		SelectMissingBy: false,
	})
	if err != nil || len(picked) == 0 {
		return err
	}

	var cliItems []string
	var removeShellConfig, removeWM, revertNet bool
	for _, id := range picked {
		switch {
		case strings.HasPrefix(id, "cli:"):
			cliItems = append(cliItems, strings.TrimPrefix(id, "cli:"))
		case id == unsetupShellConfigID:
			removeShellConfig = true
		case id == unsetupWMID:
			removeWM = true
		case id == unsetupNetRevertID:
			revertNet = true
		}
	}

	var errs []error
	if len(cliItems) > 0 || removeShellConfig {
		if err := executeToolkitScript("uninstall", "cli", true, nil, cliItems, removeShellConfig, input, out); err != nil {
			errs = append(errs, err)
		}
	}
	if removeWM {
		if err := executeToolkitScript("uninstall", "wm", false, nil, nil, true, input, out); err != nil {
			errs = append(errs, err)
		}
	}
	if revertNet {
		if err := runNet([]string{"revert"}, input, out); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
