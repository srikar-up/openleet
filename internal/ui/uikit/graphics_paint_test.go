package uikit

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"openleet/internal/termimg"
)

func TestPaintBackgroundPreservesNativeGraphicsPayload(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 96, 96))
	state := uint32(7)
	for y := 0; y < 96; y++ {
		for x := 0; x < 96; x++ {
			state = state*1664525 + 1013904223
			img.Set(x, y, color.RGBA{R: uint8(state >> 24), G: uint8(state >> 16), B: uint8(state >> 8), A: 255})
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatal(err)
	}
	source, err := termimg.DecodeSource("paint-fixture", buffer.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	block, err := termimg.Render(source, termimg.ModeKitty, termimg.Options{
		Cols: 12, Rows: 6, Caps: termimg.Capabilities{Explicit: termimg.ModeKitty},
	})
	if err != nil {
		t.Fatal(err)
	}
	painted := PaintBackground(block.Text, lipgloss.AdaptiveColor{Light: "#101010", Dark: "#101010"})
	sequences := regexp.MustCompile(`\x1b_G[^\x1b]*\x1b\\`).FindAllString(block.Text, -1)
	if len(sequences) == 0 {
		t.Fatal("fixture did not produce Kitty sequences")
	}
	for _, sequence := range sequences {
		if !strings.Contains(painted, sequence) {
			t.Fatalf("PaintBackground altered native payload: %q", sequence)
		}
	}
	rows := strings.Split(painted, "\n")
	if len(rows) != block.Rows {
		t.Fatalf("painted rows = %d, want %d", len(rows), block.Rows)
	}
	for index, row := range rows {
		if width := ansi.StringWidth(row); width != block.Cols {
			t.Fatalf("painted row %d width = %d, want %d", index, width, block.Cols)
		}
	}
}
