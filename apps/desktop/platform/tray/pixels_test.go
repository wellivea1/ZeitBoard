package tray

import (
	"os"
	"testing"
)

func TestThePanelsSizesComeFromTheOneIconFile(t *testing.T) {
	ico, err := os.ReadFile("../../build/windows/icon.ico")
	if err != nil {
		t.Fatal(err)
	}
	sizes, err := iconPixels(ico, 20, 64)
	if err != nil || len(sizes) != 6 {
		t.Fatalf("%d sizes, %v", len(sizes), err)
	}
	for _, size := range sizes {
		if size.Width != size.Height || len(size.Data) != int(4*size.Width*size.Height) {
			t.Errorf("%dx%d has %d bytes", size.Width, size.Height, len(size.Data))
		}
		// In the middle of the left edge is the tile's navy, wholly there.
		if left := size.Data[4*size.Width*(size.Height/2):]; left[0] != 0xff || left[1] != 0x1b || left[2] != 0x27 || left[3] != 0x40 {
			t.Errorf("%dx%d begins with %x", size.Width, size.Height, left[:4])
		}
	}
	if _, err := iconPixels(ico[:200], 1, 256); err == nil {
		t.Error("half a file was read")
	}
	if _, err := iconPixels(nil, 1, 256); err == nil {
		t.Error("nothing was read as an icon")
	}
}
