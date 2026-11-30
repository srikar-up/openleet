package termimg

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/png"
	"math"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/iterm2"
	"github.com/charmbracelet/x/ansi/sixel"
)

// Options controls one block render.
type Options struct {
	Cols       int
	Rows       int
	Cell       CellSize
	Background color.Color
	Caps       Capabilities
}

// Block is a terminal-ready image block that reserves exactly Cols x Rows cells.
type Block struct {
	Cols   int
	Rows   int
	Native bool
	Mode   Mode
	Text   string
}

// FitCells aspect-fits an image into a cell rectangle. When metrics are
// unavailable it uses a 1:2 character-cell convention for display sizing only;
// Sixel never uses that convention as pixel metrics.
func FitCells(imageWidth, imageHeight, cols, rows int, cell CellSize) (int, int) {
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	if imageWidth <= 0 || imageHeight <= 0 {
		return 1, 1
	}
	var widthPx, heightPx float64
	if cell.Valid() {
		widthPx = float64(cols) * cell.Width
		heightPx = float64(rows) * cell.Height
	} else {
		widthPx = float64(cols)
		heightPx = float64(rows) * 2
	}
	scale := math.Min(widthPx/float64(imageWidth), heightPx/float64(imageHeight))
	if scale <= 0 || math.IsInf(scale, 0) || math.IsNaN(scale) {
		return 1, 1
	}
	outCols := int(math.Ceil(float64(imageWidth) * scale / func() float64 {
		if cell.Valid() {
			return cell.Width
		}
		return 1
	}()))
	outRows := int(math.Ceil(float64(imageHeight) * scale / func() float64 {
		if cell.Valid() {
			return cell.Height
		}
		return 2
	}()))
	if outCols < 1 {
		outCols = 1
	}
	if outRows < 1 {
		outRows = 1
	}
	if outCols > cols {
		outCols = cols
	}
	if outRows > rows {
		outRows = rows
	}
	return outCols, outRows
}

// Render paints one image using a resolved or auto-detected mode.
func Render(source *Source, mode Mode, opts Options) (Block, error) {
	if source == nil || source.Image == nil {
		return Block{}, fmt.Errorf("image source is required")
	}
	if opts.Cols < 1 {
		opts.Cols = 1
	}
	if opts.Rows < 1 {
		opts.Rows = 1
	}
	caps := opts.Caps
	caps.Cell = opts.Cell
	caps.Explicit = mode
	if mode == "" || mode == ModeAuto {
		mode = DetectMode(caps)
	} else {
		mode = DetectMode(caps)
	}
	if mode == ModeSixel && !opts.Cell.Valid() {
		if caps.Unicode {
			mode = ModeHalfBlock
		} else {
			mode = ModeASCII
		}
	}
	cols, rows := FitCells(source.Width, source.Height, opts.Cols, opts.Rows, opts.Cell)
	switch mode {
	case ModeKitty:
		seq, err := kittySequence(source, cols, rows)
		if err != nil {
			return Block{}, err
		}
		return Block{Cols: cols, Rows: rows, Native: true, Mode: mode, Text: nativeFrame(cols, rows, seq)}, nil
	case ModeITerm2:
		seq, err := iterm2Sequence(source, cols, rows)
		if err != nil {
			return Block{}, err
		}
		return Block{Cols: cols, Rows: rows, Native: true, Mode: mode, Text: nativeFrame(cols, rows, seq)}, nil
	case ModeSixel:
		seq, err := sixelSequence(source)
		if err != nil {
			return Block{}, err
		}
		return Block{Cols: cols, Rows: rows, Native: true, Mode: mode, Text: nativeFrame(cols, rows, seq)}, nil
	case ModeASCII:
		return Block{Cols: cols, Rows: rows, Mode: mode, Text: asciiText(source, cols, rows)}, nil
	case ModeOff:
		return Block{Cols: cols, Rows: rows, Mode: mode, Text: blankText(cols, rows)}, nil
	default:
		return Block{Cols: cols, Rows: rows, Mode: ModeHalfBlock, Text: halfBlockText(source, cols, rows, opts.Background)}, nil
	}
}

func nativeFrame(cols, rows int, sequence string) string {
	blank := strings.Repeat(" ", cols)
	lines := make([]string, rows)
	for index := range lines {
		lines[index] = blank
	}
	last := blank
	last += "\x1b7" // save cursor at the final reserved row
	last += "\x1b[1G"
	if rows > 1 {
		last += fmt.Sprintf("\x1b[%dA", rows-1)
	}
	last += sequence
	last += "\x1b8" // restore to the final reserved row
	lines[rows-1] = last
	return strings.Join(lines, "\n")
}

func kittyImageID(sourceID string) uint32 {
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(sourceID))
	id := hash.Sum32() & 0x7fffffff
	if id == 0 {
		id = 1
	}
	return id
}

func pngBytes(source *Source) ([]byte, error) {
	if source.Format == "png" {
		return source.Bytes, nil
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, source.Image); err != nil {
		return nil, fmt.Errorf("encode PNG for %q: %w", source.ID, err)
	}
	return buffer.Bytes(), nil
}

func kittySequence(source *Source, cols, rows int) (string, error) {
	data, err := pngBytes(source)
	if err != nil {
		return "", err
	}
	encoded := base64.StdEncoding.EncodeToString(data)
	const chunkSize = 4096
	id := kittyImageID(source.ID)
	var builder strings.Builder
	for offset := 0; offset < len(encoded); offset += chunkSize {
		end := offset + chunkSize
		if end > len(encoded) {
			end = len(encoded)
		}
		more := "1"
		if end == len(encoded) {
			more = "0"
		}
		options := []string{}
		if offset == 0 {
			options = append(options,
				"a=T", "f=100", "q=2", "C=1",
				"c="+strconv.Itoa(cols), "r="+strconv.Itoa(rows),
				"i="+strconv.FormatUint(uint64(id), 10),
			)
		}
		options = append(options, "m="+more)
		builder.WriteString(ansi.KittyGraphics([]byte(encoded[offset:end]), options...))
	}
	return builder.String(), nil
}

// KittyCleanup deletes only the stable image id for one source.
func KittyCleanup(sourceID string) string {
	id := kittyImageID(sourceID)
	return ansi.KittyGraphics(nil,
		"a=d", "d=I", "q=2", "i="+strconv.FormatUint(uint64(id), 10),
	)
}

func iterm2Sequence(source *Source, cols, rows int) (string, error) {
	data, err := pngBytes(source)
	if err != nil {
		return "", err
	}
	encoded := base64.StdEncoding.EncodeToString(data)
	file := iterm2.File{
		Name:            source.ID,
		Size:            int64(len(data)),
		Width:           iterm2.Cells(cols),
		Height:          iterm2.Cells(rows),
		Inline:          true,
		DoNotMoveCursor: true,
		Content:         []byte(encoded),
	}
	return ansi.ITerm2(file), nil
}

func sixelSequence(source *Source) (string, error) {
	var buffer bytes.Buffer
	encoder := sixel.Encoder{}
	if err := encoder.Encode(&buffer, source.Image); err != nil {
		return "", fmt.Errorf("encode sixel for %q: %w", source.ID, err)
	}
	return ansi.SixelGraphics(0, 1, 0, buffer.Bytes()), nil
}

func halfBlockText(source *Source, cols, rows int, background color.Color) string {
	bounds := source.Image.Bounds()
	bg := background
	if bg == nil {
		bg = color.RGBA{A: 255}
	}
	lines := make([]string, 0, rows)
	for row := 0; row < rows; row++ {
		var line strings.Builder
		for col := 0; col < cols; col++ {
			top := sample(source.Image, bounds, col, row*2, cols, rows*2, bg)
			bottom := sample(source.Image, bounds, col, row*2+1, cols, rows*2, bg)
			topR, topG, topB := top.R, top.G, top.B
			bottomR, bottomG, bottomB := bottom.R, bottom.G, bottom.B
			line.WriteString(fmt.Sprintf("\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm▀",
				topR, topG, topB, bottomR, bottomG, bottomB))
		}
		line.WriteString("\x1b[0m")
		lines = append(lines, line.String())
	}
	return strings.Join(lines, "\n")
}

func asciiText(source *Source, cols, rows int) string {
	bounds := source.Image.Bounds()
	ramp := []rune(" .:-=+*#%@")
	lines := make([]string, 0, rows)
	for row := 0; row < rows; row++ {
		var line strings.Builder
		for col := 0; col < cols; col++ {
			pixel := sample(source.Image, bounds, col, row, cols, rows, color.RGBA{A: 255})
			luminance := 0.2126*float64(pixel.R) + 0.7152*float64(pixel.G) + 0.0722*float64(pixel.B)
			index := int(luminance / 256 * float64(len(ramp)))
			if index < 0 {
				index = 0
			}
			if index >= len(ramp) {
				index = len(ramp) - 1
			}
			line.WriteRune(ramp[index])
		}
		lines = append(lines, line.String())
	}
	return strings.Join(lines, "\n")
}

func blankText(cols, rows int) string {
	line := strings.Repeat(" ", cols)
	lines := make([]string, rows)
	for index := range lines {
		lines[index] = line
	}
	return strings.Join(lines, "\n")
}

func sample(img image.Image, bounds image.Rectangle, col, row, cols, rows int, background color.Color) color.RGBA {
	if cols < 1 || rows < 1 {
		return color.RGBA{A: 255}
	}
	x := bounds.Min.X + col*bounds.Dx()/cols
	y := bounds.Min.Y + row*bounds.Dy()/rows
	r, g, b, a := img.At(x, y).RGBA()
	br, bg, bb, _ := background.RGBA()
	if a < 0xffff {
		r = (r*a + br*(0xffff-a)) / 0xffff
		g = (g*a + bg*(0xffff-a)) / 0xffff
		b = (b*a + bb*(0xffff-a)) / 0xffff
	}
	return color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 255}
}
