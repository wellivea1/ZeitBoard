package qrcode

import (
	"encoding/binary"
	"testing"

	"rsc.io/qr"
)

func TestTheBitmapIsTheCode(t *testing.T) {
	const unit = 3
	data, err := Bitmap(link, unit)
	if err != nil {
		t.Fatal(err)
	}
	code, err := qr.Encode(link, qr.M)
	if err != nil {
		t.Fatal(err)
	}
	side := int(binary.LittleEndian.Uint32(data[18:]))
	if string(data[:2]) != "BM" || side != (code.Size+8)*unit || int(binary.LittleEndian.Uint32(data[2:])) != len(data) {
		t.Fatalf("%d bytes, %d wide", len(data), side)
	}
	row := (side*3 + 3) &^ 3
	for y := range side {
		for x := range side {
			black := data[54+(side-1-y)*row+x*3] == 0
			if want := code.Black(x/unit-4, y/unit-4); black != want {
				t.Fatalf("%d, %d is black: %v, want %v", x, y, black, want)
			}
		}
	}
}
