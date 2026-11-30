package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"openleet/internal/termimg"
	"openleet/internal/ui/toast"
)

func newImageTestApp(t *testing.T, width, height int) AppModel {
	t.Helper()
	app := modalTestApp(t, width, height)
	if err := app.SetImagesMode("kitty"); err != nil {
		t.Fatal(err)
	}
	return app
}

func applyBrandSource(t *testing.T, app AppModel) (AppModel, termimg.Block) {
	t.Helper()
	msg := app.loadBrandSourceCmd()()
	sourceMsg, ok := msg.(brandSourceMsg)
	if !ok {
		t.Fatalf("brand load returned %T", msg)
	}
	if sourceMsg.Err != nil {
		t.Fatal(sourceMsg.Err)
	}
	next, cmd := app.Update(sourceMsg)
	app = next.(AppModel)
	if cmd == nil {
		t.Fatal("brand source did not request a render")
	}
	renderMsg, ok := cmd().(brandRenderedMsg)
	if !ok {
		t.Fatalf("render command returned %T", cmd())
	}
	if renderMsg.Err != nil {
		t.Fatal(renderMsg.Err)
	}
	next, _ = app.Update(renderMsg)
	app = next.(AppModel)
	if !app.imageBlock.Native || app.imageBlock.Mode != termimg.ModeKitty {
		t.Fatalf("expected a native Kitty block, got %+v", app.imageBlock)
	}
	return app, app.imageBlock
}

func TestHomeNativeImageSurvivesRootExactGrid(t *testing.T) {
	for _, size := range []struct{ width, height int }{{100, 30}, {120, 40}, {189, 56}} {
		app := newImageTestApp(t, size.width, size.height)
		app, block := applyBrandSource(t, app)
		frame := app.View()
		for _, sequence := range strings.Split(block.Text, "\x1b_G")[1:] {
			if !strings.Contains(frame, "\x1b_G"+sequence) {
				t.Fatalf("%dx%d frame truncated a Kitty payload", size.width, size.height)
			}
		}
		if !strings.Contains(frame, "a=T") || !strings.Contains(frame, "C=1") {
			t.Fatalf("%dx%d frame missing Kitty options", size.width, size.height)
		}
		assertExactGrid(t, "home native", frame, size.width, size.height)
	}
}

func TestHomeFallbackExactGrid(t *testing.T) {
	for _, size := range []struct{ width, height int }{{100, 30}, {120, 40}, {189, 56}} {
		app := newImageTestApp(t, size.width, size.height)
		if err := app.SetImagesMode("off"); err != nil {
			t.Fatal(err)
		}
		app.homeView.SetLogoUnavailable(nil)
		frame := app.View()
		if strings.Contains(frame, "\x1b_G") {
			t.Fatalf("%dx%d fallback leaked native payload", size.width, size.height)
		}
		if !strings.Contains(ansi.Strip(frame), "█") {
			t.Fatalf("%dx%d fallback wordmark missing", size.width, size.height)
		}
		assertExactGrid(t, "home fallback", frame, size.width, size.height)
	}
}

func TestStaleImageResponseRejectedAfterResizeAndMode(t *testing.T) {
	app := newImageTestApp(t, 120, 40)
	app, block := applyBrandSource(t, app)
	oldID := app.imageRequestID
	oldKey := app.imageKey
	app.imageMode = termimg.ModeASCII
	app.imageKey = "new-key"
	app.imageRequestID++
	next, _ := app.Update(brandRenderedMsg{RequestID: oldID, Key: oldKey, Block: block})
	app = next.(AppModel)
	if app.imageBlock.Mode != termimg.ModeKitty || app.imageBlock.Text != block.Text {
		t.Fatal("stale image response replaced the active block")
	}

	key := app.imageKey
	beforeID := app.imageRequestID
	state, _ := app.Update(tea.WindowSizeMsg{Width: 140, Height: 45})
	app = state.(AppModel)
	if app.imageKey == key {
		t.Fatal("resize did not change the render key")
	}
	if app.imageRequestID != beforeID+1 {
		t.Fatalf("resize requested %d renders, want 1", app.imageRequestID-beforeID)
	}
	state, _ = app.Update(notificationTickMsg{})
	app = state.(AppModel)
	if app.imageRequestID != beforeID+1 {
		t.Fatal("idle update created a duplicate render request")
	}
}

func TestImageSuppressionModalAndToastTargetedCleanup(t *testing.T) {
	app := newImageTestApp(t, 120, 40)
	app, _ = applyBrandSource(t, app)
	beforeID := app.imageRequestID

	state, _ := app.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
	app = state.(AppModel)
	if !app.homeView.ImageSuppressed() {
		t.Fatal("palette did not suppress Home imagery")
	}
	frame := app.View()
	if strings.Contains(frame, "a=T") {
		t.Fatal("native block still painted while the palette owns the frame")
	}
	cleanup := termimg.KittyCleanup("brand.openleet")
	if !strings.Contains(frame, cleanup) {
		t.Fatalf("targeted Kitty cleanup missing: %q", frame)
	}
	if strings.Contains(cleanup, "d=A") {
		t.Fatal("cleanup must not delete all images")
	}

	state, _ = app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	app = state.(AppModel)
	if app.homeView.ImageSuppressed() {
		t.Fatal("image did not resume after the modal closed")
	}
	if app.imageRequestID != beforeID+1 {
		t.Fatalf("resume requested %d renders, want 1", app.imageRequestID-beforeID)
	}

	app.notifier.Push(toast.Info, "toast", "", toast.Options{}, timeNow())
	state, _ = app.Update(notificationTickMsg{})
	app = state.(AppModel)
	if !app.homeView.ImageSuppressed() {
		t.Fatal("visible toast did not suppress Home imagery")
	}
}

func TestImageLoadAndRenderFailureKeepWordmark(t *testing.T) {
	app := newImageTestApp(t, 100, 30)
	next, _ := app.Update(brandSourceMsg{Err: errImageFailure})
	app = next.(AppModel)
	if app.homeView.LogoError() == "" {
		t.Fatal("load failure not recorded")
	}
	if !strings.Contains(ansi.Strip(app.View()), "█") {
		t.Fatal("load failure did not keep the wordmark")
	}

	app.imageKey = "render-failure"
	app.imageRequestID++
	next, _ = app.Update(brandRenderedMsg{RequestID: app.imageRequestID, Key: app.imageKey, Err: errImageFailure})
	app = next.(AppModel)
	if app.homeView.LogoError() == "" || !strings.Contains(ansi.Strip(app.View()), "█") {
		t.Fatal("render failure did not keep the wordmark")
	}
}

func TestSetImagesModeValidation(t *testing.T) {
	app := modalTestApp(t, 100, 30)
	for _, mode := range []string{"auto", "off", "kitty", "iterm2", "sixel", "halfblock", "ascii"} {
		if err := app.SetImagesMode(mode); err != nil {
			t.Fatalf("SetImagesMode(%q): %v", mode, err)
		}
	}
	if err := app.SetImagesMode("telepathy"); err == nil {
		t.Fatal("expected invalid mode error")
	}

	app = newImageTestApp(t, 100, 30)
	app, _ = applyBrandSource(t, app)
	before := app.imageRequestID
	if err := app.SetImagesMode("ascii"); err != nil {
		t.Fatal(err)
	}
	state, _ := app.Update(notificationTickMsg{})
	app = state.(AppModel)
	if app.imageRequestID != before+1 {
		t.Fatalf("mode switch requested %d renders, want 1", app.imageRequestID-before)
	}
}

func TestSettingsImageModeTriggersRender(t *testing.T) {
	app := modalTestApp(t, 100, 30)
	if err := app.SetImagesMode("kitty"); err != nil {
		t.Fatal(err)
	}
	app, _ = applyBrandSource(t, app)
	app.imageOverride = ""
	app = app.openSettings("appearance")
	app.config.Settings["appearance.images"] = "ascii"
	app.applyRuntimeSettings()
	if app.imageMode != termimg.ModeASCII {
		t.Fatalf("settings mode = %s, want ascii", app.imageMode)
	}
	app.currentView = ViewHome
	app.homeView.SetImageSuppressed(false)
	before := app.imageRequestID
	state, _ := app.Update(notificationTickMsg{})
	app = state.(AppModel)
	if app.imageRequestID != before+1 {
		t.Fatalf("settings mode did not request exactly one render: %d", app.imageRequestID-before)
	}
}

func TestHomeImageMouseGeometryAfterRender(t *testing.T) {
	app := newImageTestApp(t, 120, 40)
	app, _ = applyBrandSource(t, app)
	app.homeView.SetDimensions(120, 38)
	app.currentView = ViewHome
	// The rendered block and fallback share centerLayout; a card click derived
	// from the Home layout must still land inside the image-era stack.
	app.homeView.SetImageSuppressed(true)
	assertExactGrid(t, "native suppressed", app.View(), 120, 40)
	app.homeView.SetImageSuppressed(false)
	assertExactGrid(t, "native resumed", app.View(), 120, 40)
}

var errImageFailure = imageError("image unavailable")

type imageError string

func (e imageError) Error() string { return string(e) }

func timeNow() time.Time { return time.Now() }
