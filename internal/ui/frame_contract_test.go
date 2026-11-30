package ui

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"openleet/internal/config"
	"openleet/internal/storage"
)

func assertExactGrid(t *testing.T, label, frame string, width, height int) {
	t.Helper()
	if strings.ContainsRune(frame, '\r') {
		t.Fatalf("%s: frame contains CR", label)
	}
	rows := strings.Split(frame, "\n")
	if len(rows) != height {
		t.Fatalf("%s: got %d rows, want %d", label, len(rows), height)
	}
	for i, row := range rows {
		if !utf8.ValidString(row) {
			t.Fatalf("%s: row %d is invalid UTF-8", label, i)
		}
		if got := ansi.StringWidth(row); got != width {
			t.Fatalf("%s: row %d is %d cells, want %d", label, i, got, width)
		}
	}
}

func TestAllViewsExactGridContract(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "openleet_frame_contract")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	cfg := config.DefaultConfig()
	mgr, err := storage.NewManager(tempDir)
	if err != nil {
		t.Fatal(err)
	}

	app := NewAppModel(cfg, mgr)
	sizes := []struct{ w, h int }{
		{100, 30},
		{120, 40},
		{189, 56},
	}
	views := []ViewMode{
		ViewHome,
		ViewRoadmap,
		ViewSolve,
		ViewStats,
		ViewSettings,
	}

	for _, size := range sizes {
		state, _ := app.Update(tea.WindowSizeMsg{Width: size.w, Height: size.h})
		app = state.(AppModel)
		for _, view := range views {
			app.currentView = view
			assertExactGrid(t, fmt.Sprintf("view %d", view), app.View(), size.w, size.h)
		}
	}
}

func TestOverlayFramesExactGridContract(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "openleet_overlay_contract")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	cfg := config.DefaultConfig()
	mgr, err := storage.NewManager(tempDir)
	if err != nil {
		t.Fatal(err)
	}

	app := NewAppModel(cfg, mgr)
	state, _ := app.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	app = state.(AppModel)
	app.currentView = ViewSolve

	cases := []struct {
		name string
		app  AppModel
	}{
		{"command palette", app.openCommandPalette()},
		{"account menu", app.openAccountMenu()},
		{"help dialog", app.openHelpDialog()},
	}
	for _, tc := range cases {
		assertExactGrid(t, tc.name, tc.app.View(), 100, 30)
	}
}
