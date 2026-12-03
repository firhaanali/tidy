package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/firhaanali/tidy/internal/targets"
)

func key(s string) tea.Msg {
	switch s {
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case " ":
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func press(m pickModel, keys ...string) pickModel {
	for _, k := range keys {
		next, _ := m.Update(key(k))
		m = next.(pickModel)
	}
	return m
}

func testPlan(calls *[]string) []planItem {
	c := fakeCleaner{calls: calls, exact: true}
	return []planItem{
		{targets.Target{Name: "big", Path: "/h/big", Cleaner: c}, 3_000_000},
		{targets.Target{Name: "mid", Path: "/h/mid", Cleaner: c}, 2_000_000},
		{targets.Target{Name: "small", Path: "/h/small", Cleaner: c}, 1_000_000},
	}
}

func names(plan []planItem) string {
	var s []string
	for _, p := range plan {
		s = append(s, p.target.Name)
	}
	return strings.Join(s, ",")
}

func TestPicker(t *testing.T) {
	var calls []string
	tests := []struct {
		name string
		keys []string
		want string
	}{
		{"nothing selected by default", []string{"enter"}, ""},
		{"toggle current", []string{" ", "enter"}, "big"},
		{"move and toggle", []string{"down", "down", " ", "up", "x", "enter"}, "mid,small"},
		{"cursor stays in range", []string{"up", "down", "down", "down", "down", " ", "enter"}, "small"},
		{"select all", []string{"a", "enter"}, "big,mid,small"},
		{"toggle all off", []string{"a", "a", "enter"}, ""},
		{"cancel discards selection", []string{"a", "q"}, ""},
		{"esc cancels", []string{" ", "esc"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := press(newPickModel(testPlan(&calls), "/h"), tt.keys...)
			if got := names(m.chosen()); got != tt.want {
				t.Errorf("chosen = %q, want %q", got, tt.want)
			}
			if !m.done && !m.canceled {
				t.Error("model did not finish")
			}
		})
	}
}

func TestPickerView(t *testing.T) {
	var calls []string
	m := press(newPickModel(testPlan(&calls), "/h"), "down", " ")
	v := m.View()
	for _, want := range []string{"> [x] mid", "  [ ] big", "Terpilih: 1, 2.0 MB", "enter lanjut"} {
		if !strings.Contains(v, want) {
			t.Errorf("view missing %q:\n%s", want, v)
		}
	}
	if press(m, "enter").View() != "" {
		t.Error("view should clear after enter")
	}
}
