package qrcode

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"rsc.io/qr"
)

const link = "ZEITBOARD:1/K7QM2XPD9RTAVHC4/47115/192.168.1.24/HOME-PC.LOCAL"

// The shape covers exactly the dark squares, once each.
func TestTheShapeIsTheCode(t *testing.T) {
	drawing, err := Draw(link)
	if err != nil {
		t.Fatal(err)
	}
	code, err := qr.Encode(link, qr.M)
	if err != nil {
		t.Fatal(err)
	}
	drawn := make(map[[2]int]bool)
	run := regexp.MustCompile(`M(\d+) (\d+)h(\d+)v1h-(\d+)z`)
	for _, part := range run.FindAllStringSubmatch(drawing.Path, -1) {
		var n [4]int
		for i := range n {
			n[i], _ = strconv.Atoi(part[i+1])
		}
		if n[2] != n[3] {
			t.Fatalf("%s does not close", part[0])
		}
		for x := n[0]; x < n[0]+n[2]; x++ {
			if drawn[[2]int{x, n[1]}] {
				t.Fatalf("%d, %d is drawn twice", x, n[1])
			}
			drawn[[2]int{x, n[1]}] = true
		}
	}
	if rest := run.ReplaceAllString(drawing.Path, ""); rest != "" || drawing.Size != code.Size {
		t.Fatalf("left over: %q, size %d for %d", rest, drawing.Size, code.Size)
	}
	for y := range code.Size {
		for x := range code.Size {
			if drawn[[2]int{x, y}] != code.Black(x, y) {
				t.Fatalf("%d, %d is wrong", x, y)
			}
		}
	}
	// A code this short stays coarse enough for an old camera.
	if code.Size > 33 {
		t.Fatalf("the QR Code has %d squares a side", code.Size)
	}
}

func TestATerminalShowsEverySquare(t *testing.T) {
	text, err := Terminal(link)
	if err != nil {
		t.Fatal(err)
	}
	code, _ := qr.Encode(link, qr.L)
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if want := (code.Size + 4 + 1) / 2; len(lines) != want {
		t.Fatalf("%d lines for %d squares", len(lines), code.Size)
	}
	for row, line := range lines {
		cells := []rune(strings.TrimSuffix(strings.TrimPrefix(line, "\x1b[30;107m"), "\x1b[0m"))
		if len(cells) != code.Size+4 {
			t.Fatalf("line %d has %d cells", row, len(cells))
		}
		for column, cell := range cells {
			x, y := column-2, row*2-2
			if above := cell == '█' || cell == '▀'; above != code.Black(x, y) {
				t.Fatalf("%d, %d is wrong", x, y)
			}
			if below := cell == '█' || cell == '▄'; below != code.Black(x, y+1) {
				t.Fatalf("%d, %d is wrong", x, y+1)
			}
		}
	}
}

// The phone's own reader is tried on this drawing in its tests, so the file has
// to be what this package draws.
func TestThePhoneIsTriedOnThisDrawing(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "pairing", "qr-code.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Drawing
		Text string `json:"text"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if drawing, err := Draw(file.Text); err != nil || drawing != file.Drawing {
		t.Fatalf("%q is drawn otherwise now: %+v, %v", file.Text, drawing, err)
	}
}
