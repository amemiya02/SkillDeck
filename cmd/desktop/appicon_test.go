package main

import (
	"bytes"
	"image/png"
	"testing"
)

func TestAppIconHasTransparentCorners(t *testing.T) {
	t.Parallel()
	img, err := png.Decode(bytes.NewReader(appIcon))
	if err != nil {
		t.Fatalf("decode embedded appicon.png: %v", err)
	}
	b := img.Bounds()
	if b.Dx() < 256 || b.Dy() < 256 {
		t.Fatalf("unexpected appicon dimensions: %dx%d", b.Dx(), b.Dy())
	}
	corners := [][2]int{
		{b.Min.X, b.Min.Y},
		{b.Max.X - 1, b.Min.Y},
		{b.Min.X, b.Max.Y - 1},
		{b.Max.X - 1, b.Max.Y - 1},
	}
	for _, pt := range corners {
		_, _, _, a := img.At(pt[0], pt[1]).RGBA()
		if a != 0 {
			t.Errorf("corner (%d,%d) alpha = %d, want 0 (transparent background for macOS Dock)", pt[0], pt[1], a)
		}
	}
}
