package ui

import (
	"context"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"vktui/internal/vk"
)

// mixSettings is the VK Mix tuning popup (mood, familiarity, language).
type mixSettings struct {
	loading bool
	err     string
	title   string
	cats    []vk.MixCategory
	sel     map[string]string // category id → option id
	row     int               // 0..len(cats)-1 = category, len(cats) = action row
	action  int               // 0 = Сбросить, 1 = Применить
}

type mixSettingsMsg struct {
	set vk.MixSettings
	err error
}

const (
	mixHitOption = iota + 1
	mixHitReset
	mixHitApply
)

type mixHit struct {
	y        int
	x0, x1   int
	kind     int
	cat, opt string
}

func (m *Model) openMixSettings() tea.Cmd {
	if m.mixSet != nil {
		return nil
	}
	ms := &mixSettings{loading: true, sel: map[string]string{}}
	for k, v := range m.cfg.MixOptions {
		if k != "" && v != "" {
			ms.sel[k] = v
		}
	}
	m.mixSet = ms
	api := m.api
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		set, err := api.StreamMixSettings(ctx)
		return mixSettingsMsg{set: set, err: err}
	}
}

func visibleMixCategories(cats []vk.MixCategory) []vk.MixCategory {
	out := make([]vk.MixCategory, 0, len(cats))
	for _, c := range cats {
		if len(c.Options) == 0 || strings.Contains(strings.ToLower(c.Type), "hidden") {
			continue
		}
		out = append(out, c)
	}
	return out
}

func (m *Model) cycleMixOption(cat vk.MixCategory, d int) {
	ms := m.mixSet
	if ms == nil || len(cat.Options) == 0 {
		return
	}
	cur := ms.sel[cat.ID]
	idx := -1
	for i, o := range cat.Options {
		if o.ID == cur {
			idx = i
			break
		}
	}
	n := len(cat.Options)
	var next int
	if idx < 0 {
		if d > 0 {
			next = 0
		} else {
			next = n - 1
		}
	} else {
		next = (idx + d + n) % n
	}
	ms.sel[cat.ID] = cat.Options[next].ID
}

func (m *Model) applyMixSettings() tea.Cmd {
	ms := m.mixSet
	if ms == nil {
		return nil
	}
	sel := make(map[string]string, len(ms.sel))
	for k, v := range ms.sel {
		if k != "" && v != "" {
			sel[k] = v
		}
	}
	m.cfg.MixOptions = sel
	_ = m.cfg.Save()
	m.mixSet = nil
	delete(m.cache, secMix)
	m.setStatus("Настройки VK Микса применены", false)
	if m.side == int(secMix) {
		return m.reloadSection()
	}
	return nil
}

func (m *Model) mixSettingsKey(key string) tea.Cmd {
	ms := m.mixSet
	if ms == nil {
		return nil
	}
	if key == "esc" || key == "q" {
		m.mixSet = nil
		return nil
	}
	if ms.loading {
		return nil
	}
	if ms.err != "" && len(ms.cats) == 0 {
		if key == "enter" || key == " " {
			m.mixSet = nil
		}
		return nil
	}
	n := len(ms.cats) + 1
	switch key {
	case "up", "k":
		ms.row = (ms.row + n - 1) % n
	case "down", "j":
		ms.row = (ms.row + 1) % n
	case "left", "h":
		if ms.row < len(ms.cats) {
			m.cycleMixOption(ms.cats[ms.row], -1)
		} else {
			ms.action = (ms.action + 1) % 2
		}
	case "right", "l":
		if ms.row < len(ms.cats) {
			m.cycleMixOption(ms.cats[ms.row], 1)
		} else {
			ms.action = (ms.action + 1) % 2
		}
	case "enter", " ":
		if ms.row < len(ms.cats) {
			m.cycleMixOption(ms.cats[ms.row], 1)
		} else if ms.action == 0 {
			ms.sel = map[string]string{}
		} else {
			return m.applyMixSettings()
		}
	}
	return nil
}

func (m *Model) mixSettingsMouse(e tea.MouseMsg) tea.Cmd {
	ms := m.mixSet
	if ms == nil {
		return nil
	}
	if ms.loading || (ms.err != "" && len(ms.cats) == 0) {
		if e.Action == tea.MouseActionPress && e.Button == tea.MouseButtonLeft {
			m.mixSet = nil
		}
		return nil
	}
	innerW, content, hits := m.mixBoxLayout()
	x, y := m.mixBoxOrigin(innerW, len(content))
	totalW, totalH := innerW+2, len(content)+2
	if e.Button == tea.MouseButtonWheelUp || e.Button == tea.MouseButtonWheelDown {
		n := len(ms.cats) + 1
		d := 1
		if e.Button == tea.MouseButtonWheelUp {
			d = -1
		}
		ms.row = (ms.row + d + n) % n
		return nil
	}
	if e.Action != tea.MouseActionPress || e.Button != tea.MouseButtonLeft {
		return nil
	}
	if e.X < x || e.X >= x+totalW || e.Y < y || e.Y >= y+totalH {
		m.mixSet = nil
		return nil
	}
	relY := e.Y - y - 1
	relX := e.X - x - 1
	for _, h := range hits {
		if h.y != relY || relX < h.x0 || relX >= h.x1 {
			continue
		}
		switch h.kind {
		case mixHitOption:
			for i := range ms.cats {
				if ms.cats[i].ID != h.cat {
					continue
				}
				ms.row = i
				for _, o := range ms.cats[i].Options {
					if o.ID == h.opt {
						ms.sel[ms.cats[i].ID] = o.ID
					}
				}
			}
		case mixHitReset:
			ms.sel = map[string]string{}
			ms.action = 0
		case mixHitApply:
			return m.applyMixSettings()
		}
		return nil
	}
	return nil
}

func padANSI(s string, w int) string {
	if d := w - ansi.StringWidth(s); d > 0 {
		return s + strings.Repeat(" ", d)
	}
	return s
}

func (m *Model) mixBoxOrigin(innerW, contentH int) (x, y int) {
	x = (m.w - (innerW + 2)) / 2
	if x < 0 {
		x = 0
	}
	y = (m.h - (contentH + 2)) / 2
	if y < 0 {
		y = 0
	}
	return x, y
}

func (m *Model) mixBoxLayout() (int, []string, []mixHit) {
	ms := m.mixSet
	innerW := m.w - 12
	if innerW < 56 {
		innerW = 56
	}
	if innerW > 92 {
		innerW = 92
	}
	if maxW := m.w - 4; innerW > maxW {
		innerW = maxW
	}
	if innerW < 10 {
		innerW = max(10, m.w-4)
	}
	if ms == nil {
		return innerW, nil, nil
	}
	var lines []string
	var hits []mixHit
	push := func(s string) {
		lines = append(lines, padANSI(s, innerW))
	}
	blank := strings.Repeat(" ", innerW)
	if ms.loading {
		push(sDim.Render(fit(" Загрузка…", innerW)))
		return innerW, lines, hits
	}
	if ms.err != "" && len(ms.cats) == 0 {
		push(sErr.Render(fit(" "+ms.err, innerW)))
		return innerW, lines, hits
	}
	compact := m.h < 18
	for ci, cat := range ms.cats {
		if ci > 0 && !compact {
			push(blank)
		}
		label := " " + strings.ToUpper(cat.Title)
		if ms.row == ci {
			push(sGreenB.Render(fit(label, innerW)))
		} else {
			push(sFaint.Render(fit(label, innerW)))
		}
		var cur strings.Builder
		curW := 0
		lineY := len(lines)
		flush := func() {
			if curW > 0 {
				push(cur.String())
				cur.Reset()
				curW = 0
				lineY = len(lines)
			}
		}
		for _, opt := range cat.Options {
			token := "[" + clean(opt.Title) + "]"
			if ansi.StringWidth(token) > innerW {
				token = ansi.Truncate(token, innerW, "…")
			}
			tw := ansi.StringWidth(token)
			styled := sTitle.UnsetBold().Render(token)
			if ms.sel[cat.ID] == opt.ID {
				styled = sGreenB.Render(token)
			}
			if curW > 0 && curW+1+tw > innerW {
				flush()
			}
			if curW > 0 {
				cur.WriteString(" ")
				curW++
			}
			x0 := curW
			cur.WriteString(styled)
			curW += tw
			hits = append(hits, mixHit{y: lineY, x0: x0, x1: curW, kind: mixHitOption, cat: cat.ID, opt: opt.ID})
		}
		flush()
	}
	if !compact {
		push(blank)
	}
	// Action row: [ Сбросить ]    [ Применить ]
	actionY := len(lines)
	rowActive := ms.row == len(ms.cats)
	resetLabel := "[ Сбросить ]"
	applyLabel := "[ Применить ]"
	resetStyled := sDim.Render(resetLabel)
	applyStyled := sDim.Render(applyLabel)
	if rowActive && ms.action == 0 {
		resetStyled = sSel.Render(resetLabel)
	}
	if rowActive && ms.action == 1 {
		applyStyled = sSel.Render(applyLabel)
	} else if !rowActive {
		applyStyled = sGreen.Render(applyLabel)
	}
	var b strings.Builder
	b.WriteString(" ")
	x := 1
	resetX := x
	b.WriteString(resetStyled)
	x += ansi.StringWidth(resetLabel)
	hits = append(hits, mixHit{y: actionY, x0: resetX, x1: resetX + ansi.StringWidth(resetLabel), kind: mixHitReset})
	b.WriteString(strings.Repeat(" ", 4))
	x += 4
	applyX := x
	b.WriteString(applyStyled)
	hits = append(hits, mixHit{y: actionY, x0: applyX, x1: applyX + ansi.StringWidth(applyLabel), kind: mixHitApply})
	push(b.String())
	return innerW, lines, hits
}

func (m *Model) overlayMixSettings(lines []string) []string {
	ms := m.mixSet
	if ms == nil {
		return lines
	}
	innerW, content, _ := m.mixBoxLayout()
	x, y := m.mixBoxOrigin(innerW, len(content))
	title := " " + ms.title + " "
	if strings.TrimSpace(ms.title) == "" {
		title = " Настроить VK Микс "
	}
	if ansi.StringWidth(clean(title)) > innerW-2 {
		title = ansi.Truncate(clean(title), innerW-2, "…")
	}
	titleW := ansi.StringWidth(title)
	top := sGreen.Render("╭─") + sTitle.Render(title) + sGreen.Render(strings.Repeat("─", max(0, innerW-1-titleW))+"╮")
	hint := " ↑↓ · ←→ · Enter · Esc "
	if ansi.StringWidth(hint) > innerW-1 {
		hint = ansi.Truncate(hint, innerW-1, "")
	}
	hintW := ansi.StringWidth(hint)
	bottom := sGreen.Render("╰─") + sFaint.Render(hint) + sGreen.Render(strings.Repeat("─", max(0, innerW-1-hintW))+"╯")
	box := make([]string, 0, len(content)+2)
	box = append(box, top)
	for _, l := range content {
		box = append(box, sGreen.Render("│")+l+sGreen.Render("│"))
	}
	box = append(box, bottom)
	out := append([]string(nil), lines...)
	for i, bl := range box {
		row := y + i
		if row < 0 || row >= len(out) {
			continue
		}
		base := out[row]
		left := ansi.Truncate(base, x, "")
		if pad := x - ansi.StringWidth(left); pad > 0 {
			left += strings.Repeat(" ", pad)
		}
		right := ansi.TruncateLeft(base, x+innerW+2, "")
		out[row] = left + "\x1b[0m" + bl + "\x1b[0m" + right
	}
	return out
}
