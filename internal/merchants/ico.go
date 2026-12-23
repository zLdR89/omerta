package merchants

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
)

// minIconSize is the smallest edge length that still looks sharp in lists.
const minIconSize = 48

// icoToPNG returns the largest usable image of a favicon.ico as PNG: an embedded PNG or an
// uncompressed 32-bit bitmap of at least minIconSize pixels. It returns nil otherwise.
func icoToPNG(b []byte) []byte {
	if len(b) < 6 || !bytes.Equal(b[:4], []byte{0, 0, 1, 0}) {
		return nil
	}
	var best []byte
	bestSize := minIconSize - 1
	for i, n := 0, int(binary.LittleEndian.Uint16(b[4:])); i < n && 6+(i+1)*16 <= len(b); i++ {
		e := b[6+i*16:]
		size := int(e[0])
		if size == 0 {
			size = 256
		}
		length, offset := uint64(binary.LittleEndian.Uint32(e[8:])), uint64(binary.LittleEndian.Uint32(e[12:]))
		if size <= bestSize || offset+length > uint64(len(b)) {
			continue
		}
		data := b[offset : offset+length]
		if rasterType(data) == "image/png" {
			if !tinyPNG(data) {
				best, bestSize = data, size
			}
		} else if p := bitmapToPNG(data); p != nil {
			best, bestSize = p, size
		}
	}
	return best
}

// bitmapToPNG converts the headerless 32-bit bitmap of an icon entry. Its height counts the
// colour rows plus the transparency mask; rows are stored bottom-up as BGRA.
func bitmapToPNG(b []byte) []byte {
	if len(b) < 40 {
		return nil
	}
	header := int(binary.LittleEndian.Uint32(b))
	w, h := int(int32(binary.LittleEndian.Uint32(b[4:]))), int(int32(binary.LittleEndian.Uint32(b[8:])))/2
	bits, compression := binary.LittleEndian.Uint16(b[14:]), binary.LittleEndian.Uint32(b[16:])
	if header != 40 || bits != 32 || compression != 0 || w < minIconSize || h < minIconSize || w > 256 || h > 256 || len(b) < header+w*h*4 {
		return nil
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	visible := false
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			p := b[header+((h-1-y)*w+x)*4:]
			img.SetNRGBA(x, y, color.NRGBA{R: p[2], G: p[1], B: p[0], A: p[3]})
			visible = visible || p[3] != 0
		}
	}
	if !visible {
		return nil
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil
	}
	return out.Bytes()
}
