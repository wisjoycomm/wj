package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/term"
)

type checkItem struct {
	ID           string
	Label        string
	Note         string
	Group        string
	Checked      bool
	Installed    bool
	NoBulkSelect bool // excluded from 'a' quick-select; still toggleable individually with Space
}

type checklistOptions struct {
	Title           string
	ActionLabel     string
	SelectMissingBy bool // when true, 'a' selects not-installed items first; otherwise selects installed items first
}

// pickChecklist lets the user tick multiple items and confirm all at once.
// On an interactive terminal it opens a keyboard checkbox UI (↑↓ move, Space tick,
// a toggle all, g toggle group, c clear, Enter confirm, Esc/q/0 cancel).
// On non-TTY inputs (pipes, scripts, tests) it falls back to typed numbers.
func pickChecklist(input io.Reader, out io.Writer, items []checkItem, opts checklistOptions) ([]string, error) {
	if len(items) == 0 {
		return nil, nil
	}
	if inFile, ok := input.(*os.File); ok {
		if outFile, okOut := out.(*os.File); okOut {
			if picked, usedTTY, err := runChecklistScreen(inFile, outFile, items, opts); usedTTY {
				return picked, err
			}
		}
	}
	return pickChecklistLine(input, out, items, opts)
}

func runChecklistScreen(inFile, outFile *os.File, items []checkItem, opts checklistOptions) ([]string, bool, error) {
	size := func() (int, int) {
		if w, h, err := term.GetSize(int(outFile.Fd())); err == nil && w > 0 && h > 0 {
			return w, h
		}
		return 100, 30
	}
	if w, h := size(); w < 40 || h < 8 {
		return nil, false, nil
	}
	keys, restore, opened := openKeys(inFile)
	if !opened {
		return nil, false, nil
	}
	defer restore()
	defer enableTerminalEscapes()()
	fmt.Fprint(outFile, "\x1b[?1049h\x1b[?25l\x1b[2J\x1b[H")
	picked, err := checklistLoop(keys, outFile, items, opts, size)
	fmt.Fprint(outFile, "\x1b[?25h\x1b[?1049l")
	return picked, true, err
}

type checklistRow struct {
	isHeader bool
	group    string
	itemIdx  int
}

func buildChecklistRows(items []checkItem) []checklistRow {
	var rows []checklistRow
	lastGroup := ""
	for i, it := range items {
		if it.Group != "" && it.Group != lastGroup {
			rows = append(rows, checklistRow{isHeader: true, group: it.Group, itemIdx: -1})
			lastGroup = it.Group
		}
		rows = append(rows, checklistRow{itemIdx: i})
	}
	return rows
}

func checklistLoop(keys keySource, out io.Writer, src []checkItem, opts checklistOptions, size func() (int, int)) ([]string, error) {
	items := append([]checkItem(nil), src...)
	rows := buildChecklistRows(items)
	itemToRow := make([]int, len(items))
	hasGroups := false
	for rIdx, row := range rows {
		if row.isHeader {
			hasGroups = true
		} else {
			itemToRow[row.itemIdx] = rIdx
		}
	}
	cursor := 0
	scroll := 0
	notice := ""

	countChecked := func() int {
		n := 0
		for _, it := range items {
			if it.Checked {
				n++
			}
		}
		return n
	}

	toggleAll := func() {
		// Prefer toggling the natural target subset first (uninstalled for install, installed for update/uninstall),
		// skipping items marked NoBulkSelect so optional/heavy setups are only ticked deliberately.
		hasEligible := false
		allEligibleChecked := true
		for _, it := range items {
			if it.NoBulkSelect {
				continue
			}
			eligible := (opts.SelectMissingBy && !it.Installed) || (!opts.SelectMissingBy && it.Installed)
			if eligible {
				hasEligible = true
				if !it.Checked {
					allEligibleChecked = false
				}
			}
		}
		if hasEligible && !allEligibleChecked {
			for i := range items {
				if items[i].NoBulkSelect {
					continue
				}
				eligible := (opts.SelectMissingBy && !items[i].Installed) || (!opts.SelectMissingBy && items[i].Installed)
				if eligible {
					items[i].Checked = true
				}
			}
			return
		}
		allBulkChecked := true
		hasBulk := false
		for _, it := range items {
			if it.NoBulkSelect {
				continue
			}
			hasBulk = true
			if !it.Checked {
				allBulkChecked = false
			}
		}
		if hasBulk {
			for i := range items {
				if !items[i].NoBulkSelect {
					items[i].Checked = !allBulkChecked
				}
			}
			return
		}
		allChecked := countChecked() == len(items)
		for i := range items {
			items[i].Checked = !allChecked
		}
	}

	toggleGroup := func() {
		group := items[cursor].Group
		if group == "" {
			return
		}
		anyUnchecked := false
		for _, it := range items {
			if it.Group == group && !it.Checked {
				anyUnchecked = true
				break
			}
		}
		for i := range items {
			if items[i].Group == group {
				items[i].Checked = anyUnchecked
			}
		}
	}

	for {
		width, height := size()
		// Reserve 2 lines for header + blank, 3 lines for footer + notice.
		bodyHeight := max(height-5, 3)
		curRow := itemToRow[cursor]
		if curRow < scroll {
			scroll = curRow
		}
		// Keep a group header visible right above its first item.
		if curRow > 0 && rows[curRow-1].isHeader && scroll == curRow {
			scroll = curRow - 1
		}
		if curRow >= scroll+bodyHeight {
			scroll = curRow - bodyHeight + 1
		}
		if maxScroll := max(len(rows)-bodyHeight, 0); scroll > maxScroll {
			scroll = maxScroll
		}
		if scroll < 0 {
			scroll = 0
		}

		frame := renderChecklistFrame(items, rows, cursor, scroll, bodyHeight, width, opts, countChecked(), hasGroups, notice)
		if _, err := io.WriteString(out, frame); err != nil {
			return nil, err
		}

		ev, ok := keys.next(250 * time.Millisecond)
		if !ok {
			continue
		}
		notice = ""
		switch ev.kind {
		case keyUp:
			if cursor > 0 {
				cursor--
			}
		case keyDown:
			if cursor < len(items)-1 {
				cursor++
			}
		case keyPgUp:
			cursor = max(cursor-bodyHeight, 0)
		case keyPgDn:
			cursor = min(cursor+bodyHeight, len(items)-1)
		case keyHome:
			cursor = 0
		case keyEnd:
			cursor = len(items) - 1
		case keyEnter:
			var picked []string
			for _, it := range items {
				if it.Checked {
					picked = append(picked, it.ID)
				}
			}
			if len(picked) == 0 {
				notice = "Chưa tick mục nào. Bấm Space để tick, hoặc Esc/q để quay lại."
				continue
			}
			return picked, nil
		case keyEsc, keyCtrlC, keyCtrlD, keyEOF:
			return nil, errCancelled
		case keyRune:
			switch ev.r {
			case ' ', 'x', 'X':
				items[cursor].Checked = !items[cursor].Checked
			case 'k', 'K':
				if cursor > 0 {
					cursor--
				}
			case 'j', 'J':
				if cursor < len(items)-1 {
					cursor++
				}
			case 'a':
				toggleAll()
			case 'A':
				allChecked := countChecked() == len(items)
				for i := range items {
					items[i].Checked = !allChecked
				}
			case 'g', 'G':
				toggleGroup()
			case 'c', 'C':
				for i := range items {
					items[i].Checked = false
				}
			case 'q', 'Q', '0':
				return nil, errCancelled
			}
		}
	}
}

func renderChecklistFrame(items []checkItem, rows []checklistRow, cursor, scroll, bodyHeight, width int, opts checklistOptions, checkedCount int, hasGroups bool, notice string) string {
	var b strings.Builder
	b.WriteString("\x1b[H\x1b[2J")
	title := opts.Title
	if title == "" {
		title = "Chọn mục"
	}
	fmt.Fprintf(&b, "\x1b[1;36m%s\x1b[0m  (đã tick: \x1b[1;32m%d\x1b[0m/%d)\r\n\r\n", title, checkedCount, len(items))

	maxLabel := 0
	for _, it := range items {
		if l := len([]rune(it.Label)); l > maxLabel {
			maxLabel = l
		}
	}
	if maxLabel > 34 {
		maxLabel = 34
	}

	end := min(scroll+bodyHeight, len(rows))
	for rIdx := scroll; rIdx < end; rIdx++ {
		row := rows[rIdx]
		if row.isHeader {
			fmt.Fprintf(&b, "  \x1b[1;33m── %s ──\x1b[0m\r\n", row.group)
			continue
		}
		it := items[row.itemIdx]
		pointer := "  "
		if row.itemIdx == cursor {
			pointer = "\x1b[1;36m> \x1b[0m"
		}
		box := "[ ]"
		if it.Checked {
			box = "\x1b[1;32m[x]\x1b[0m"
		}
		label := it.Label
		pad := max(maxLabel-len([]rune(label)), 0)
		lineLabel := label + strings.Repeat(" ", pad)
		if row.itemIdx == cursor {
			lineLabel = "\x1b[1m" + lineLabel + "\x1b[0m"
		}
		note := ""
		if it.Note != "" {
			if it.Installed {
				note = "  \x1b[32m" + it.Note + "\x1b[0m"
			} else {
				note = "  \x1b[90m" + it.Note + "\x1b[0m"
			}
		}
		line := fmt.Sprintf("%s%s %s%s", pointer, box, lineLabel, note)
		_ = width
		b.WriteString(line)
		b.WriteString("\r\n")
	}

	b.WriteString("\r\n")
	if scroll > 0 || end < len(rows) {
		var scrollHint []string
		if scroll > 0 {
			scrollHint = append(scrollHint, "↑ còn ở trên")
		}
		if end < len(rows) {
			scrollHint = append(scrollHint, "↓ còn ở dưới")
		}
		fmt.Fprintf(&b, "\x1b[90m%s\x1b[0m\r\n", strings.Join(scrollHint, " · "))
	}
	action := opts.ActionLabel
	if action == "" {
		action = "xác nhận"
	}
	var controls []string
	controls = append(controls, "↑↓ di chuyển", "Space tick/bỏ tick", "a chọn nhanh")
	if hasGroups {
		controls = append(controls, "g chọn cả nhóm")
	}
	controls = append(controls, "c bỏ hết", fmt.Sprintf("Enter %s (%d)", action, checkedCount), "Esc/q quay lại")
	fmt.Fprintf(&b, "\x1b[36m%s\x1b[0m\r\n", strings.Join(controls, "  ·  "))
	if notice != "" {
		fmt.Fprintf(&b, "\x1b[33m%s\x1b[0m\r\n", notice)
	}
	return b.String()
}

// pickChecklistLine is the non-TTY fallback for pipes, scripts and tests.
func pickChecklistLine(input io.Reader, out io.Writer, items []checkItem, opts checklistOptions) ([]string, error) {
	if opts.Title != "" {
		fmt.Fprintln(out, opts.Title)
	}
	width := len(strconv.Itoa(len(items)))
	ids := make([]string, len(items))
	lastGroup := ""
	for i, it := range items {
		ids[i] = it.ID
		if it.Group != "" && it.Group != lastGroup {
			fmt.Fprintf(out, "\n  -- %s --\n", it.Group)
			lastGroup = it.Group
		}
		mark := "[ ]"
		if it.Checked {
			mark = "[x]"
		}
		if it.Note != "" {
			fmt.Fprintf(out, "  %*d. %s %-28s %s\n", width, i+1, mark, it.Label, it.Note)
		} else {
			fmt.Fprintf(out, "  %*d. %s %s\n", width, i+1, mark, it.Label)
		}
	}
	answer := menuAnswer(input, out, "Gõ số mục cần chọn, nhiều số cách nhau dấu cách (vd 1 2 8, 1-3), all = tất cả, Enter = bỏ qua, 0 = quay lại")
	if answer == "" {
		return nil, nil
	}
	if answer == "0" {
		return nil, errCancelled
	}
	return parseChoices(answer, ids)
}
