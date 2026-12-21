package resources

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"testing"
)

func TestIconAssetsAreTrulyTransparent(t *testing.T) {
	img, err := png.Decode(bytes.NewReader(IconPNG))
	if err != nil {
		t.Fatalf("decode icon.png: %v", err)
	}
	b := img.Bounds()
	for _, pt := range [][2]int{{b.Min.X, b.Min.Y}, {b.Max.X - 1, b.Min.Y}, {b.Min.X, b.Max.Y - 1}, {b.Max.X - 1, b.Max.Y - 1}} {
		_, _, _, a := img.At(pt[0], pt[1]).RGBA()
		if a != 0 {
			t.Fatalf("icon.png corner (%d,%d) must be transparent, got alpha=%d", pt[0], pt[1], a)
		}
	}

	if len(IconICO) < 6 {
		t.Fatalf("icon.ico too short: %d bytes", len(IconICO))
	}
	count := int(binary.LittleEndian.Uint16(IconICO[4:6]))
	if count == 0 {
		t.Fatalf("icon.ico contains no images")
	}
	for i := 0; i < count; i++ {
		ent := 6 + i*16
		size := int(binary.LittleEndian.Uint32(IconICO[ent+8 : ent+12]))
		off := int(binary.LittleEndian.Uint32(IconICO[ent+12 : ent+16]))
		frame, err := png.Decode(bytes.NewReader(IconICO[off : off+size]))
		if err != nil {
			t.Fatalf("decode icon.ico frame %d: %v", i, err)
		}
		fb := frame.Bounds()
		_, _, _, a := frame.At(fb.Min.X, fb.Min.Y).RGBA()
		if a != 0 {
			t.Fatalf("icon.ico frame %d (%dx%d) corner (0,0) must be transparent, got alpha=%d", i, fb.Dx(), fb.Dy(), a)
		}
	}
}
