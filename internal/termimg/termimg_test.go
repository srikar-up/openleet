package termimg

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func testPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	state := uint32(1)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			state = state*1664525 + 1013904223
			img.Set(x, y, color.RGBA{
				R: uint8(state >> 24),
				G: uint8(state >> 16),
				B: uint8(state >> 8),
				A: 255,
			})
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func testSource(t *testing.T, width, height int) *Source {
	t.Helper()
	source, err := DecodeSource("fixture", testPNG(t, width, height))
	if err != nil {
		t.Fatal(err)
	}
	return source
}

func TestParseMode(t *testing.T) {
	for _, value := range []string{"", "auto", "kitty", "iterm2", "sixel", "halfblock", "ascii", "off"} {
		if _, err := ParseMode(value); err != nil {
			t.Fatalf("ParseMode(%q): %v", value, err)
		}
	}
	if _, err := ParseMode("telepathy"); err == nil {
		t.Fatal("expected unknown mode error")
	}
}

func TestDetectMode(t *testing.T) {
	cases := []struct {
		name string
		caps Capabilities
		want Mode
	}{
		{"explicit kitty", Capabilities{Explicit: ModeKitty, Tmux: true}, ModeKitty},
		{"kitty env", Capabilities{TERM: "xterm-kitty"}, ModeKitty},
		{"kitty window", Capabilities{KittyWindow: "1"}, ModeKitty},
		{"iterm", Capabilities{TermProgram: "iTerm.app"}, ModeITerm2},
		{"wezterm", Capabilities{TermProgram: "WezTerm"}, ModeKitty},
		{"tmux auto disables native", Capabilities{Tmux: true, TERM: "xterm-kitty", Unicode: true}, ModeHalfBlock},
		{"unicode fallback", Capabilities{Unicode: true}, ModeHalfBlock},
		{"ascii fallback", Capabilities{}, ModeASCII},
		{"sixel without metrics", Capabilities{Explicit: ModeSixel, Unicode: true}, ModeHalfBlock},
		{"sixel with metrics", Capabilities{Explicit: ModeSixel, Cell: CellSize{Width: 8, Height: 16}}, ModeSixel},
		{"detected sixel requires metrics", Capabilities{Sixel: true, Cell: CellSize{Width: 8, Height: 16}}, ModeSixel},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := DetectMode(test.caps); got != test.want {
				t.Fatalf("DetectMode = %s, want %s", got, test.want)
			}
		})
	}
}

func TestFitCellsAspectAndTinyBounds(t *testing.T) {
	cols, rows := FitCells(100, 100, 10, 10, CellSize{Width: 10, Height: 20})
	if cols < 1 || rows < 1 || cols > 10 || rows > 10 {
		t.Fatalf("wide cells bounds = %dx%d", cols, rows)
	}
	cols, rows = FitCells(1000, 1, 1, 1, CellSize{})
	if cols != 1 || rows != 1 {
		t.Fatalf("tiny rectangle = %dx%d, want 1x1", cols, rows)
	}
	cols, rows = FitCells(1, 1000, 1, 1, CellSize{})
	if cols != 1 || rows != 1 {
		t.Fatalf("tiny tall rectangle = %dx%d, want 1x1", cols, rows)
	}
}

func TestDecodeSourceCapsAndBrand(t *testing.T) {
	if _, err := DecodeSource("too-big", make([]byte, MaxSourceBytes+1)); err == nil {
		t.Fatal("expected byte cap error")
	}
	if _, err := DecodeSource("bad", []byte("not an image")); err == nil {
		t.Fatal("expected decode error")
	}
	wide := image.NewRGBA(image.Rect(0, 0, MaxDimension+1, 1))
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, wide); err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeSource("too-wide", buffer.Bytes()); err == nil {
		t.Fatal("expected dimension cap error")
	}
	if _, err := DecodeSource("", testPNG(t, 1, 1)); err == nil {
		t.Fatal("expected id error")
	}
}

func TestDecodeJPEGAndGIF(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for index := 0; index < 16; index++ {
		img.Set(index%4, index/4, color.RGBA{R: uint8(index * 9), G: 40, B: 80, A: 255})
	}
	var jpegData bytes.Buffer
	if err := jpeg.Encode(&jpegData, img, nil); err != nil {
		t.Fatal(err)
	}
	source, err := DecodeSource("jpeg", jpegData.Bytes())
	if err != nil || source.Format != "jpeg" || source.Width != 4 || source.Height != 4 {
		t.Fatalf("jpeg decode = %+v, %v", source, err)
	}
	var gifData bytes.Buffer
	if err := gif.Encode(&gifData, img, nil); err != nil {
		t.Fatal(err)
	}
	source, err = DecodeSource("gif", gifData.Bytes())
	if err != nil || source.Format != "gif" || source.Width != 4 || source.Height != 4 {
		t.Fatalf("gif decode = %+v, %v", source, err)
	}
}

func TestKittyChunkingAndReservedFrame(t *testing.T) {
	source := testSource(t, 256, 256)
	block, err := Render(source, ModeKitty, Options{Cols: 20, Rows: 10, Caps: Capabilities{Explicit: ModeKitty}})
	if err != nil {
		t.Fatal(err)
	}
	if !block.Native || block.Mode != ModeKitty || block.Cols != 20 || block.Rows != 10 {
		t.Fatalf("unexpected block: %+v", block)
	}
	lines := strings.Split(block.Text, "\n")
	if len(lines) != block.Rows {
		t.Fatalf("rows = %d, want %d", len(lines), block.Rows)
	}
	for index, line := range lines {
		if width := ansi.StringWidth(line); width != block.Cols {
			t.Fatalf("row %d width = %d, want %d", index, width, block.Cols)
		}
	}
	chunks := regexp.MustCompile(`\x1b_G([^;]*);([^\x1b]*)\x1b\\`).FindAllStringSubmatch(block.Text, -1)
	if len(chunks) < 2 {
		t.Fatalf("expected multiple Kitty chunks, got %d", len(chunks))
	}
	var combined strings.Builder
	for index, chunk := range chunks {
		if index == 0 {
			if !strings.Contains(chunk[1], "C=1") || !strings.Contains(chunk[1], "c=20") || !strings.Contains(chunk[1], "r=10") {
				t.Fatalf("first chunk options = %q", chunk[1])
			}
			if !strings.Contains(chunk[1], "i=") {
				t.Fatal("first chunk missing stable id")
			}
		}
		if !strings.Contains(chunk[1], "m=") {
			t.Fatalf("chunk %d missing continuation flag: %q", index, chunk[1])
		}
		combined.WriteString(chunk[2])
	}
	decoded, err := base64.StdEncoding.DecodeString(combined.String())
	if err != nil {
		t.Fatalf("base64 decode: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(decoded))
	if err != nil {
		t.Fatalf("chunk payload is not PNG: %v", err)
	}
	if img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 {
		t.Fatalf("decoded PNG bounds = %v", img.Bounds())
	}
	if !strings.Contains(block.Text, "\x1b7") || !strings.Contains(block.Text, "\x1b8") {
		t.Fatal("native frame is missing cursor save/restore")
	}
}

func TestKittyCleanupIsTargeted(t *testing.T) {
	sequence := KittyCleanup("fixture")
	if !strings.Contains(sequence, "a=d") || !strings.Contains(sequence, "d=I") || !strings.Contains(sequence, "i=") {
		t.Fatalf("cleanup = %q", sequence)
	}
	if strings.Contains(sequence, "d=A") {
		t.Fatal("cleanup must not delete all images")
	}
}

func TestITerm2Parameters(t *testing.T) {
	source := testSource(t, 8, 8)
	block, err := Render(source, ModeITerm2, Options{Cols: 4, Rows: 3, Caps: Capabilities{Explicit: ModeITerm2}})
	if err != nil {
		t.Fatal(err)
	}
	if !block.Native || !strings.Contains(block.Text, "\x1b]1337;File=") {
		t.Fatalf("missing iTerm2 OSC: %q", block.Text)
	}
	if !strings.Contains(block.Text, "width="+strconv.Itoa(block.Cols)) || !strings.Contains(block.Text, "height="+strconv.Itoa(block.Rows)) {
		t.Fatalf("cell params missing: %q", block.Text)
	}
	if !strings.Contains(block.Text, "inline=1") || !strings.Contains(block.Text, "doNotMoveCursor=1") {
		t.Fatalf("inline/cursor params missing")
	}
	if !strings.Contains(block.Text, ":") {
		t.Fatal("missing base64 content separator")
	}
}

func TestSixelUsesInjectedMetrics(t *testing.T) {
	source := testSource(t, 4, 4)
	block, err := Render(source, ModeSixel, Options{
		Cols: 2, Rows: 1, Cell: CellSize{Width: 8, Height: 16},
		Caps: Capabilities{Explicit: ModeSixel},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !block.Native || !strings.Contains(block.Text, "\x1bP") || !strings.Contains(block.Text, "q") {
		t.Fatalf("sixel wrapper missing: %q", block.Text)
	}
	if width := ansi.StringWidth(strings.Split(block.Text, "\n")[0]); width != block.Cols {
		t.Fatalf("sixel reserved width = %d", width)
	}
}

func TestHalfBlockAlphaAndExactWidth(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{})
	source, err := DecodeSource("transparent", encodePNG(t, img))
	if err != nil {
		t.Fatal(err)
	}
	block, err := Render(source, ModeHalfBlock, Options{
		Cols: 3, Rows: 2, Background: color.RGBA{R: 255, A: 255},
	})
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(block.Text, "\n")
	if len(lines) != 2 {
		t.Fatalf("rows = %d", len(lines))
	}
	for index, line := range lines {
		if width := ansi.StringWidth(line); width != 3 {
			t.Fatalf("row %d width = %d", index, width)
		}
	}
	if !strings.Contains(block.Text, "255;0;0") {
		t.Fatalf("theme background was not composited: %q", block.Text)
	}
}

func TestASCIIPrintableOnly(t *testing.T) {
	source := testSource(t, 16, 16)
	block, err := Render(source, ModeASCII, Options{Cols: 10, Rows: 5})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range strings.ReplaceAll(block.Text, "\n", "") {
		if !strings.ContainsRune(" .:-=+*#%@", r) {
			t.Fatalf("non-printable/ramp rune %q in %q", r, block.Text)
		}
	}
	for index, line := range strings.Split(block.Text, "\n") {
		if width := ansi.StringWidth(line); width != 10 {
			t.Fatalf("row %d width = %d", index, width)
		}
	}
}

func TestCacheReuseInvalidationAndBounds(t *testing.T) {
	source := testSource(t, 8, 8)
	cache := NewCache(2)
	options := Options{Cols: 2, Rows: 2, Caps: Capabilities{Explicit: ModeASCII}}
	if _, err := cache.Render(source, ModeASCII, options); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.Render(source, ModeASCII, options); err != nil {
		t.Fatal(err)
	}
	hits, misses := cache.Stats()
	if hits != 1 || misses != 1 {
		t.Fatalf("stats = %d/%d, want 1/1", hits, misses)
	}
	changed := options
	changed.Cols = 3
	if _, err := cache.Render(source, ModeASCII, changed); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.Render(source, ModeASCII, changed); err != nil {
		t.Fatal(err)
	}
	if cache.Len() != 2 {
		t.Fatalf("cache len = %d", cache.Len())
	}
	third := options
	third.Rows = 3
	if _, err := cache.Render(source, ModeASCII, third); err != nil {
		t.Fatal(err)
	}
	if cache.Len() != 2 {
		t.Fatalf("cache exceeded bound: %d", cache.Len())
	}
	withBackground := options
	withBackground.Background = color.RGBA{R: 1, A: 255}
	before := cache.Len()
	if _, err := cache.Render(source, ModeASCII, withBackground); err != nil {
		t.Fatal(err)
	}
	if cache.Len() == before && before == 2 {
		// A full cache evicts one entry and stays at the limit; verify stats moved.
		hits, misses = cache.Stats()
		if misses < 4 {
			t.Fatal("background change did not miss the cache")
		}
	}
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}
