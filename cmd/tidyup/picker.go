package main

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/firhaanali/tidy/internal/report"
)

// pickModel is the checklist shown by `tidyup clean -i`. Nothing is
// selected initially; the plan and confirmation prompt still follow.
type pickModel struct {
	items    []planItem
	selected []bool
	cursor   int
	home     string
	done     bool
	canceled bool
}

func newPickModel(plan []planItem, home string) pickModel {
	return pickModel{items: plan, selected: make([]bool, len(plan)), home: home}
}

func (m pickModel) Init() tea.Cmd { return nil }

func (m pickModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch key.String() {
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < len(m.items)-1 {
			m.cursor++
		}
	case " ", "x":
		m.selected[m.cursor] = !m.selected[m.cursor]
	case "a":
		all := !m.allSelected()
		for i := range m.selected {
			m.selected[i] = all
		}
	case "enter":
		m.done = true
		return m, tea.Quit
	case "q", "esc", "ctrl+c":
		m.canceled = true
		return m, tea.Quit
	}
	return m, nil
}

func (m pickModel) allSelected() bool {
	for _, s := range m.selected {
		if !s {
			return false
		}
	}
	return true
}

func (m pickModel) chosen() []planItem {
	if m.canceled {
		return nil
	}
	var out []planItem
	for i, it := range m.items {
		if m.selected[i] {
			out = append(out, it)
		}
	}
	return out
}

func estimate(p planItem) string {
	s := report.HumanSize(p.size)
	if !p.target.Cleaner.ExactEstimate() {
		s = "≤ " + s
	}
	return s
}

func (m pickModel) View() string {
	if m.done || m.canceled {
		return ""
	}
	width := 0
	for _, it := range m.items {
		width = max(width, len(it.target.Name))
	}

	var b strings.Builder
	b.WriteString("Pilih cache yang mau dibersihkan:\n\n")
	var total int64
	count := 0
	for i, it := range m.items {
		cursor, box := " ", "[ ]"
		if i == m.cursor {
			cursor = ">"
		}
		if m.selected[i] {
			box = "[x]"
			total += it.size
			count++
		}
		fmt.Fprintf(&b, "%s %s %-*s  %11s  %s\n", cursor, box, width, report.Printable(it.target.Name),
			estimate(it), report.ShortPath(it.target.Path, m.home))
	}
	fmt.Fprintf(&b, "\nTerpilih: %d, %s\n", count, report.HumanSize(total))
	b.WriteString("↑/↓ pindah · spasi pilih · a semua · enter lanjut · q batal\n")
	return b.String()
}

func (a *app) pickTUI(plan []planItem) ([]planItem, error) {
	p := tea.NewProgram(newPickModel(plan, a.home), tea.WithInput(a.stdin), tea.WithOutput(a.stdout))
	final, err := p.Run()
	if err != nil {
		return nil, err
	}
	return final.(pickModel).chosen(), nil
}
