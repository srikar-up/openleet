package assets

import (
	"bytes"
	"image/png"
	"testing"
)

func TestBrandAssetEmbedded(t *testing.T) {
	data, err := BrandFS.ReadFile("brand/openleet.png")
	if err != nil {
		t.Fatalf("brand asset missing: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("brand asset is not PNG: %v", err)
	}
	if img.Bounds().Dx() <= 0 || img.Bounds().Dy() <= 0 {
		t.Fatalf("brand asset has empty bounds: %v", img.Bounds())
	}
}
