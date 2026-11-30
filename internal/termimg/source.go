package termimg

import (
	"bytes"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"strings"
)

const (
	MaxSourceBytes = 8 << 20 // 8 MiB
	MaxPixels      = 16_000_000
	MaxDimension   = 8192
)

// Source is a decoded terminal image with stable identity for caching.
type Source struct {
	ID     string
	Format string
	Bytes  []byte
	Image  image.Image
	Width  int
	Height int
	Pixels int
}

// DecodeSource decodes PNG, JPEG, or GIF bytes with hard byte/dimension caps.
func DecodeSource(id string, data []byte) (*Source, error) {
	if strings.TrimSpace(id) == "" {
		return nil, fmt.Errorf("image source id is required")
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("image %q is empty", id)
	}
	if len(data) > MaxSourceBytes {
		return nil, fmt.Errorf("image %q exceeds %d bytes", id, MaxSourceBytes)
	}
	format := ""
	decoded, err := png.Decode(bytes.NewReader(data))
	if err == nil {
		format = "png"
	} else if decoded, err = jpeg.Decode(bytes.NewReader(data)); err == nil {
		format = "jpeg"
	} else if decoded, err = gif.Decode(bytes.NewReader(data)); err == nil {
		format = "gif"
	} else {
		return nil, fmt.Errorf("image %q is not PNG/JPEG/GIF: %w", id, err)
	}
	bounds := decoded.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("image %q has empty bounds", id)
	}
	if width > MaxDimension || height > MaxDimension {
		return nil, fmt.Errorf("image %q is %dx%d, exceeds %d px per side", id, width, height, MaxDimension)
	}
	pixels := width * height
	if pixels > MaxPixels {
		return nil, fmt.Errorf("image %q has %d pixels, exceeds %d", id, pixels, MaxPixels)
	}
	raw := append([]byte(nil), data...)
	return &Source{ID: id, Format: format, Bytes: raw, Image: decoded, Width: width, Height: height, Pixels: pixels}, nil
}
