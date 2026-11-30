package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"openleet/internal/config"
	"openleet/internal/storage"
	"openleet/internal/ui/toast"
)

func modalTestApp(t *testing.T, width, height int) AppModel {
	t.Helper()
	mgr, err := storage.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app := NewAppModel(config.DefaultConfig(), mgr)
	state, _ := app.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return state.(AppModel)
}

func modalKey(value string) tea.KeyMsg {
	switch value {
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "ctrl+n":
		return tea.KeyMsg{Type: tea.KeyCtrlN}
	case "ctrl+p":
		return tea.KeyMsg{Type: tea.KeyCtrlP}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(value)}
	}
}

func TestRootModalPriorityPaintAndKeySequence(t *testing.T) {
	app := modalTestApp(t, 100, 30)
	app.currentView = ViewSolve
	app = app.openCommandPalette()
	app = app.openHelpDialog()
	app.quick.paletteOpen = true // stale overlap must not paint or own keys
	app = app.openAccountMenu()

	if got := app.activeModal(); got != rootModalAccount {
		t.Fatalf("active modal = %v, want account", got)
	}
	plain := ansi.Strip(app.View())
	if !strings.Contains(plain, "Log in") && !strings.Contains(plain, "Sync now") {
		t.Fatalf("account menu was not painted:\n%s", plain)
	}
	if strings.Contains(plain, "COMMANDS") || strings.Contains(plain, "KEYS") {
		t.Fatalf("stale overlays painted together:\n%s", plain)
	}
	assertExactGrid(t, "overlapping account", app.View(), 100, 30)

	state, _ := app.Update(modalKey("esc"))
	app = state.(AppModel)
	if app.activeModal() != rootModalDialog {
		t.Fatalf("after account close active = %v, want dialog", app.activeModal())
	}
	plain = ansi.Strip(app.View())
	if !strings.Contains(plain, "KEYS") || strings.Contains(plain, "COMMANDS") {
		t.Fatalf("dialog did not take over paint:\n%s", plain)
	}

	state, _ = app.Update(modalKey("esc"))
	app = state.(AppModel)
	if app.activeModal() != rootModalPalette {
		t.Fatalf("after dialog close active = %v, want palette", app.activeModal())
	}
	if !strings.Contains(ansi.Strip(app.View()), "COMMANDS") {
		t.Fatalf("palette did not take over paint")
	}

	app.topBarFocus = topBarTargetSettings
	state, _ = app.Update(modalKey("esc"))
	app = state.(AppModel)
	if app.activeModal() != rootModalNone {
		t.Fatalf("after palette close active = %v, want none", app.activeModal())
	}
	if app.topBarFocus != topBarTargetSettings {
		t.Fatalf("chrome focus was not restored: %v", app.topBarFocus)
	}
	assertExactGrid(t, "root overlays", app.View(), 100, 30)
}

func TestToastExpiryPausedBehindModalAndResumes(t *testing.T) {
	app := modalTestApp(t, 120, 40)
	now := time.Now()
	app.notifier.Push(toast.Info, "paused toast", "", toast.Options{}, now)
	app = app.openCommandPalette()
	if len(app.notifier.Visible()) == 0 {
		t.Fatal("toast should exist before modal pause")
	}
	app.notifier.Tick(now.Add(10 * time.Minute))
	if len(app.notifier.Visible()) == 0 {
		t.Fatal("toast expired while a root modal was open")
	}
	state, _ := app.Update(modalKey("esc"))
	app = state.(AppModel)
	app.notifier.Tick(time.Now().Add(10 * time.Minute))
	if len(app.notifier.Visible()) != 0 {
		t.Fatal("toast did not resume expiry after modal close")
	}
}

func TestSettingsModalOwnsKeysBeforeGlobalShortcuts(t *testing.T) {
	app := modalTestApp(t, 100, 30)
	app = app.openSettings("ai")
	state, _ := app.Update(modalKey("c"))
	app = state.(AppModel)
	if !app.settingsView.ModalOpen() {
		t.Fatal("integration picker did not open")
	}

	state, _ = app.Update(modalKey("ctrl+n"))
	app = state.(AppModel)
	if !app.settingsView.ModalOpen() || app.quick.dialogOpen || app.quick.paletteOpen {
		t.Fatalf("ctrl+n escaped the Settings modal: modal=%v dialog=%v palette=%v", app.settingsView.ModalOpen(), app.quick.dialogOpen, app.quick.paletteOpen)
	}
	state, _ = app.Update(modalKey("ctrl+p"))
	app = state.(AppModel)
	if !app.settingsView.ModalOpen() || app.quick.paletteOpen {
		t.Fatalf("ctrl+p escaped the Settings modal")
	}

	// A top-bar press is consumed by the Settings modal, not click-through.
	state, _ = app.Update(tea.MouseMsg{X: 5, Y: 0, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	app = state.(AppModel)
	if app.accountMenuOpen || app.quick.paletteOpen || app.currentView != ViewSettings {
		t.Fatalf("settings modal click leaked to chrome: account=%v palette=%v view=%v", app.accountMenuOpen, app.quick.paletteOpen, app.currentView)
	}
	if !app.settingsView.ModalOpen() {
		t.Fatal("settings modal should remain open after a chrome click")
	}
	assertExactGrid(t, "settings integration", app.View(), 100, 30)

	app.width, app.height = 120, 40
	app.settingsView.SetSize(120, 38)
	assertExactGrid(t, "settings integration wide", app.View(), 120, 40)
}

func TestSettingsContentHeightMatchesViewChrome(t *testing.T) {
	app := modalTestApp(t, 100, 30)
	app.StartAt(ViewSettings)
	if got, want := app.settingsView.Height(), app.height-2; got != want {
		t.Fatalf("StartAt settings height = %d, want %d", got, want)
	}
	app.OpenSettingsSection("ai")
	if got, want := app.settingsView.Height(), app.height-2; got != want {
		t.Fatalf("OpenSettingsSection height = %d, want %d", got, want)
	}
	app = app.openSettings("")
	if got, want := app.settingsView.Height(), app.height-2; got != want {
		t.Fatalf("openSettings height = %d, want %d", got, want)
	}
}
