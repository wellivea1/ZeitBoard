package qrcode

import (
	"encoding/binary"

	"rsc.io/qr"
)

// Bitmap draws a QR Code as a Windows bitmap, black on white with its margin,
// for the setup file, whose window shows no other kind of drawing.
func Bitmap(text string, unit int) ([]byte, error) {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return nil, err
	}
	const margin = 4
	side := (code.Size + 2*margin) * unit
	row := (side*3 + 3) &^ 3 // Rows end on four bytes.
	const header = 54
	data := make([]byte, header+row*side)
	copy(data, "BM")
	put := binary.LittleEndian
	put.PutUint32(data[2:], uint32(len(data)))
	put.PutUint32(data[10:], header)
	put.PutUint32(data[14:], 40)
	put.PutUint32(data[18:], uint32(side))
	put.PutUint32(data[22:], uint32(side))
	put.PutUint16(data[26:], 1)
	put.PutUint16(data[28:], 24)
	put.PutUint32(data[34:], uint32(row*side))
	for y := range side {
		line := data[header+(side-1-y)*row:] // The last row comes first.
		for x := range side {
			shade := byte(0xFF)
			if code.Black(x/unit-margin, y/unit-margin) {
				shade = 0
			}
			line[x*3], line[x*3+1], line[x*3+2] = shade, shade, shade
		}
	}
	return data, nil
}
