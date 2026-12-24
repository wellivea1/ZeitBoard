package tray

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/color"
	"image/png"
)

// Pixels is an icon as a desktop on Linux takes it over its message bus: rows of
// alpha, red, green and blue.
type Pixels struct {
	Width, Height int32
	Data          []byte
}

// iconPixels reads the sizes a panel may want out of a Windows icon file, which
// holds each as a PNG.
func iconPixels(ico []byte, from, to int) ([]Pixels, error) {
	const head, entry = 6, 16
	if len(ico) < head {
		return nil, errors.New("not an icon file")
	}
	var sizes []Pixels
	for i := range int(binary.LittleEndian.Uint16(ico[4:])) {
		at := head + i*entry
		if at+entry > len(ico) {
			return nil, errors.New("the icon file is cut short")
		}
		size, offset := binary.LittleEndian.Uint32(ico[at+8:]), binary.LittleEndian.Uint32(ico[at+12:])
		if uint64(offset)+uint64(size) > uint64(len(ico)) {
			return nil, errors.New("the icon file is cut short")
		}
		picture, err := png.Decode(bytes.NewReader(ico[offset : offset+size]))
		if err != nil {
			return nil, err
		}
		bounds := picture.Bounds()
		if bounds.Dx() < from || bounds.Dx() > to {
			continue
		}
		data := make([]byte, 0, 4*bounds.Dx()*bounds.Dy())
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				c := color.NRGBAModel.Convert(picture.At(x, y)).(color.NRGBA)
				data = append(data, c.A, c.R, c.G, c.B)
			}
		}
		sizes = append(sizes, Pixels{Width: int32(bounds.Dx()), Height: int32(bounds.Dy()), Data: data}) //nolint:gosec // At most 256.
	}
	return sizes, nil
}
