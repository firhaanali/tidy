package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/firhaanali/tidy/internal/report"
)

// errPickInterrupted means the picker was stopped with Ctrl+C or a signal.
var errPickInterrupted = errors.New("dibatalkan")

// header and footer lines around the list in View.
const pickChrome = 6

// pickModel is the checklist shown by `tidyup clean -i`. Nothing is
// selected initially; the plan and confirmation prompt still follow.
type pickModel struct {
	items       []planItem
	selected    []bool
	cursor      int
	offset      int // first visible item
	height      int // terminal rows; 0 until known
	home        string
	done        bool // confirmed with enter
	canceled    bool // q or esc
	interrupted bool // ctrl+c
}

func newPickModel(plan []planItem, home string) pickModel {
	return pickModel{items: plan, selected: make([]bool, len(plan)), home: home}
}

func (m pickModel) Init() tea.Cmd { return nil }

func (m pickModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.height = msg.Height
	case tea.KeyMsg:
		switch msg.String() {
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
		case "q", "esc":
			m.canceled = true
			return m, tea.Quit
		case "ctrl+c":
			m.interrupted = true
			return m, tea.Quit
		}
	}
	m.scroll()
	return m, nil
}

// scroll keeps the cursor inside the visible window.
func (m *pickModel) scroll() {
	rows := m.visibleRows()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+rows {
		m.offset = m.cursor - rows + 1
	}
}

func (m pickModel) visibleRows() int {
	if m.height == 0 {
		return len(m.items)
	}
	return max(m.height-pickChrome, 3)
}

func (m pickModel) allSelected() bool {
	for _, s := range m.selected {
		if !s {
			return false
		}
	}
	return true
}

// chosen returns the selection only if it was confirmed with enter.
func (m pickModel) chosen() []planItem {
	if !m.done {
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
	if m.done || m.canceled || m.interrupted {
		return ""
	}
	width := 0
	for _, it := range m.items {
		width = max(width, utf8.RuneCountInString(report.Printable(it.target.Name)))
	}

	var b strings.Builder
	b.WriteString("Pilih cache yang mau dibersihkan:\n\n")
	end := min(m.offset+m.visibleRows(), len(m.items))
	for i := m.offset; i < end; i++ {
		it := m.items[i]
		cursor, box := " ", "[ ]"
		if i == m.cursor {
			cursor = ">"
		}
		if m.selected[i] {
			box = "[x]"
		}
		fmt.Fprintf(&b, "%s %s %-*s  %11s  %s\n", cursor, box, width, report.Printable(it.target.Name),
			estimate(it), report.ShortPath(it.target.Path, m.home))
	}

	var total int64
	count, exact := 0, true
	for i, it := range m.items {
		if m.selected[i] {
			total += it.size
			count++
			exact = exact && it.target.Cleaner.ExactEstimate()
		}
	}
	totalStr := report.HumanSize(total)
	if !exact {
		totalStr = "≤ " + totalStr
	}
	more := ""
	if len(m.items) > end-m.offset {
		more = fmt.Sprintf(" (%d-%d dari %d)", m.offset+1, end, len(m.items))
	}
	fmt.Fprintf(&b, "\nTerpilih: %d, %s%s\n", count, totalStr, more)
	b.WriteString("↑/↓ pindah · spasi pilih · a semua · enter lanjut · q batal\n")
	return b.String()
}

func (a *app) pickTUI(ctx context.Context, plan []planItem) ([]planItem, error) {
	p := tea.NewProgram(newPickModel(plan, a.home),
		tea.WithContext(ctx), tea.WithInput(a.stdin), tea.WithOutput(a.stdout))
	final, err := p.Run()
	if errors.Is(err, tea.ErrInterrupted) || errors.Is(err, tea.ErrProgramKilled) || ctx.Err() != nil {
		return nil, errPickInterrupted
	}
	if err != nil {
		return nil, err
	}
	m := final.(pickModel)
	if m.interrupted {
		return nil, errPickInterrupted
	}
	return m.chosen(), nil
}
