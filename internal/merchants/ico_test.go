package merchants

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"testing"
)

// testICO builds an icon with one 32-bit bitmap whose top-left pixel is opaque red.
func testICO(size int) []byte {
	bmp := make([]byte, 40+size*size*4)
	binary.LittleEndian.PutUint32(bmp, 40)
	binary.LittleEndian.PutUint32(bmp[4:], uint32(size))
	binary.LittleEndian.PutUint32(bmp[8:], uint32(size*2))
	binary.LittleEndian.PutUint16(bmp[14:], 32)
	copy(bmp[40+(size-1)*size*4:], []byte{0, 0, 255, 255})
	ico := append([]byte{0, 0, 1, 0, 1, 0}, make([]byte, 16)...)
	ico[6], ico[7] = byte(size), byte(size)
	binary.LittleEndian.PutUint32(ico[14:], uint32(len(bmp)))
	binary.LittleEndian.PutUint32(ico[18:], 22)
	return append(ico, bmp...)
}

func TestIcoToPNG(t *testing.T) {
	ico := testICO(48)
	img, err := png.Decode(bytes.NewReader(icoToPNG(ico)))
	if err != nil || img.Bounds().Dx() != 48 || img.Bounds().Dy() != 48 {
		t.Fatalf("decode: %v", err)
	}
	if r, g, b, a := img.At(0, 0).RGBA(); r != 0xffff || g != 0 || b != 0 || a != 0xffff {
		t.Fatalf("top-left pixel = %x %x %x %x, want red", r, g, b, a)
	}
	if icoToPNG(testICO(32)) != nil {
		t.Fatal("small icons are not usable")
	}
	for n := range ico { // truncated input must neither panic nor yield an image
		if icoToPNG(ico[:n]) != nil {
			t.Fatalf("image from input truncated to %d bytes", n)
		}
	}
}
