// Package qrcode draws QR Codes for a window and for a terminal.
package qrcode

import (
	"fmt"
	"strings"

	"rsc.io/qr"
)

// Drawing is a QR Code as a shape: squares of one unit in a square of Size
// units. Whoever draws it leaves four units of paper around it.
type Drawing struct {
	Size int    `json:"size"`
	Path string `json:"path"` // as in an SVG path's d
}

// Draw makes the shape. Runs of squares are drawn as one, which keeps hairlines
// from showing between them.
func Draw(text string) (Drawing, error) {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return Drawing{}, err
	}
	var path strings.Builder
	for y := range code.Size {
		for x := 0; x < code.Size; x++ {
			start := x
			for x < code.Size && code.Black(x, y) {
				x++
			}
			if x > start {
				fmt.Fprintf(&path, "M%d %dh%dv1h-%dz", start, y, x-start, x-start)
			}
		}
	}
	return Drawing{Size: code.Size, Path: path.String()}, nil
}

// Terminal draws a QR Code with letters: two rows in each line, dark on light
// whatever the terminal's own colours are.
func Terminal(text string) (string, error) {
	code, err := qr.Encode(text, qr.L)
	if err != nil {
		return "", err
	}
	const margin = 2
	var lines strings.Builder
	for y := -margin; y < code.Size+margin; y += 2 {
		lines.WriteString("\x1b[30;107m") // black on bright white
		for x := -margin; x < code.Size+margin; x++ {
			switch above, below := code.Black(x, y), code.Black(x, y+1); {
			case above && below:
				lines.WriteString("█")
			case above:
				lines.WriteString("▀")
			case below:
				lines.WriteString("▄")
			default:
				lines.WriteString(" ")
			}
		}
		lines.WriteString("\x1b[0m\n")
	}
	return lines.String(), nil
}
