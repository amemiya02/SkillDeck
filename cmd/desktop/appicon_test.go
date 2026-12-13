package main

import (
	"bytes"
	"encoding/binary"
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

func TestWindowsAppIconICO(t *testing.T) {
	t.Parallel()
	if len(appIconICO) < 6 {
		t.Fatalf("embedded appicon.ico too short: %d bytes", len(appIconICO))
	}
	if reserved := binary.LittleEndian.Uint16(appIconICO[0:2]); reserved != 0 {
		t.Fatalf("ICO reserved = %d, want 0", reserved)
	}
	if typ := binary.LittleEndian.Uint16(appIconICO[2:4]); typ != 1 {
		t.Fatalf("ICO type = %d, want 1 (icon)", typ)
	}
	count := int(binary.LittleEndian.Uint16(appIconICO[4:6]))
	if count == 0 {
		t.Fatal("ICO contains no images")
	}
	if len(appIconICO) < 6+count*16 {
		t.Fatalf("ICO truncated: %d bytes for %d entries", len(appIconICO), count)
	}

	seen := make(map[int]bool, count)
	for i := 0; i < count; i++ {
		e := appIconICO[6+i*16 : 6+(i+1)*16]
		w := int(e[0])
		if w == 0 {
			w = 256
		}
		h := int(e[1])
		if h == 0 {
			h = 256
		}
		if w != h {
			t.Errorf("entry %d dimensions %dx%d not square", i, w, h)
		}
		size := int(binary.LittleEndian.Uint32(e[8:12]))
		offset := int(binary.LittleEndian.Uint32(e[12:16]))
		if size <= 0 || offset < 6+count*16 || offset+size > len(appIconICO) {
			t.Fatalf("entry %d (%dx%d) invalid payload range [%d:%d] in %d bytes", i, w, h, offset, offset+size, len(appIconICO))
		}
		img, err := png.Decode(bytes.NewReader(appIconICO[offset : offset+size]))
		if err != nil {
			t.Fatalf("entry %d (%dx%d) decode PNG: %v", i, w, h, err)
		}
		b := img.Bounds()
		if b.Dx() != w || b.Dy() != h {
			t.Errorf("entry %d PNG dimensions = %dx%d, header says %dx%d", i, b.Dx(), b.Dy(), w, h)
		}
		_, _, _, centerA := img.At(b.Min.X+w/2, b.Min.Y+h/2).RGBA()
		if centerA == 0 {
			t.Errorf("entry %d (%dx%d) center pixel is transparent", i, w, h)
		}
		_, _, _, cornerA := img.At(b.Min.X, b.Min.Y).RGBA()
		if cornerA != 0 {
			t.Errorf("entry %d (%dx%d) top-left corner alpha = %d, want 0 (transparent rounded tile)", i, w, h, cornerA)
		}
		seen[w] = true
	}

	for _, want := range []int{16, 24, 32, 48, 64, 128, 256} {
		if !seen[want] {
			t.Errorf("appicon.ico missing required Windows icon size %dx%d", want, want)
		}
	}
}
