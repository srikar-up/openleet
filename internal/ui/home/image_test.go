package home

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"openleet/internal/config"
	"openleet/internal/termimg"
)

func testHomeModel() Model {
	return New(config.DefaultConfig(), nil, nil, 120, 40)
}

func testLogoBlock(cols, rows int) termimg.Block {
	lines := make([]string, rows)
	for index := range lines {
		lines[index] = strings.Repeat("█", cols)
	}
	return termimg.Block{Cols: cols, Rows: rows, Mode: termimg.ModeHalfBlock, Text: strings.Join(lines, "\n")}
}

func TestLogoGeometrySharedWithMouseHitTesting(t *testing.T) {
	m := testHomeModel()
	m.input.Blur()
	m.SetLogoBlock(testLogoBlock(24, 5))
	layout := m.centerLayout()
	if layout.logoH != 5 {
		t.Fatalf("logo height = %d, want block rows 5", layout.logoH)
	}
	if layout.cardTop != 6 {
		t.Fatalf("card top = %d, want 6", layout.cardTop)
	}
	startY := (m.height - layout.stackH) / 2
	if startY < 0 {
		startY = 0
	}
	cardY := startY + layout.cardTop + 1
	next, _ := m.Update(tea.MouseMsg{X: m.width / 2, Y: cardY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	clicked := next
	if !clicked.input.Focused() {
		t.Fatal("click on the card derived from the shared layout did not focus the input")
	}
}

func TestHomeBlockModesRenderExactCells(t *testing.T) {
	for _, mode := range []termimg.Mode{termimg.ModeHalfBlock, termimg.ModeASCII} {
		m := testHomeModel()
		lines := make([]string, 4)
		for index := range lines {
			if mode == termimg.ModeASCII {
				lines[index] = strings.Repeat("#", 20)
			} else {
				lines[index] = strings.Repeat("\x1b[38;2;1;2;3m\x1b[48;2;4;5;6m▀", 20)
			}
		}
		m.SetLogoBlock(termimg.Block{Cols: 20, Rows: 4, Mode: mode, Text: strings.Join(lines, "\n")})
		view := ansi.Strip(m.View())
		if mode == termimg.ModeASCII && !strings.Contains(view, strings.Repeat("#", 20)) {
			t.Fatalf("ASCII block not painted")
		}
		if mode == termimg.ModeHalfBlock && strings.Count(view, "▀") < 20 {
			t.Fatalf("half-block cells not painted")
		}
		for index, line := range strings.Split(m.View(), "\n") {
			if width := ansi.StringWidth(line); width != m.width {
				t.Fatalf("%s row %d width = %d, want %d", mode, index, width, m.width)
			}
		}
	}
}

func TestWordmarkFallbackWhenImageUnavailable(t *testing.T) {
	m := testHomeModel()
	m.SetLogoUnavailable(nil)
	layout := m.centerLayout()
	if layout.logoH != lipglossHeight(RenderLogo(m.pal.Text, m.pal.Accent, m.pal.Background, m.width)) {
		t.Fatalf("fallback logo height drifted")
	}
	if !strings.Contains(ansi.Strip(m.View()), "█") {
		t.Fatal("fallback wordmark missing")
	}
}

func lipglossHeight(value string) int {
	return strings.Count(value, "\n") + 1
}

func TestNativeBlockReservedCellsAndPayload(t *testing.T) {
	m := testHomeModel()
	sequence := "\x1b_Ga=T,f=100,C=1,c=20,r=4,i=7;AAAA\x1b\\"
	text := strings.Repeat(" ", 20) + sequence
	lines := []string{strings.Repeat(" ", 20), strings.Repeat(" ", 20), strings.Repeat(" ", 20), text}
	m.SetLogoBlock(termimg.Block{Cols: 20, Rows: 4, Native: true, Mode: termimg.ModeKitty, Text: strings.Join(lines, "\n")})
	view := m.View()
	if !strings.Contains(view, sequence) {
		t.Fatalf("Home view truncated the native payload:\n%q", view)
	}
	for index, line := range strings.Split(view, "\n") {
		if width := ansi.StringWidth(line); width != m.width {
			t.Fatalf("row %d width = %d, want %d", index, width, m.width)
		}
	}
}
