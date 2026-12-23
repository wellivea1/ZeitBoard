package assistant

import (
	"encoding/xml"
	"errors"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// A model may draw. It says what to draw, in the SVG it knows best, and
// ZeitBoard decides how that looks: one thin line in the ink of the owner's
// theme, a few named tones, one size of type. What it writes is read here into
// marks, so no markup of a model's ever reaches a window: an element, a number
// or a path outside the short list below is left out.

const (
	drawingWidth     = 240
	minDrawingHeight = 40
	maxDrawingHeight = 360
	maxDrawingBytes  = 16 * 1024
	maxDrawingMarks  = 400
	maxDrawingDepth  = 8
	maxMarkText      = 80
)

// Drawing is a small line drawing on a sheet 240 wide.
type Drawing struct {
	Height int    `json:"height"`
	Marks  []Mark `json:"marks"`
}

// Mark is one mark of a drawing: a shape by SVG's own name and numbers, a clock
// face, or a group of marks.
type Mark struct {
	Shape     string             `json:"shape"`
	Numbers   map[string]float64 `json:"numbers,omitempty"`
	Path      string             `json:"path,omitempty"`
	Points    string             `json:"points,omitempty"`
	Transform string             `json:"transform,omitempty"`
	Text      string             `json:"text,omitempty"`
	Anchor    string             `json:"anchor,omitempty"`
	// Tones are how it is inked, by name.
	Tones []string `json:"tones,omitempty"`
	// Time, From and To are a clock's hands and the span marked on it, as "16:14".
	Time  string `json:"time,omitempty"`
	From  string `json:"from,omitempty"`
	To    string `json:"to,omitempty"`
	Marks []Mark `json:"marks,omitempty"`
}

// fills are how a shape may be filled: lightly, with hatching, whole, or with the
// paper's own colour, which hides what is behind it.
var fills = []string{"tint", "hatch", "solid", "paper"}

// tones are how a mark may be inked: lighter, in the accent colour, heavier,
// dashed, and filled.
var tones = append([]string{"soft", "accent", "bold", "dash"}, fills...)

// shapeNumbers are the numbers each shape needs. A line's and a rectangle's
// origin may be left out, as in SVG.
var shapeNumbers = map[string][]string{
	"line":    {"x1", "y1", "x2", "y2"},
	"rect":    {"x", "y", "width", "height"},
	"circle":  {"cx", "cy", "r"},
	"ellipse": {"cx", "cy", "rx", "ry"},
	"text":    {"x", "y"},
	"clock":   {"cx", "cy", "r"},
}

var (
	pathPattern      = regexp.MustCompile(`^\s*[Mm][MmLlHhVvCcSsQqTtAaZz0-9eE.,+\-\s]*$`)
	pointsPattern    = regexp.MustCompile(`^[0-9eE.,+\-\s]+$`)
	transformPattern = regexp.MustCompile(`^\s*(?:(?:translate|rotate|scale)\(\s*-?[0-9.]+(?:[\s,]+-?[0-9.]+){0,2}\s*\)[\s,]*)+$`)
	clockTimePattern = regexp.MustCompile(`^(?:[01]?[0-9]|2[0-3]):[0-5][0-9]$`)
)

var errNothingDrawn = errors.New("nothing in the drawing can be drawn")

// readDrawing reads a model's SVG as marks. It leaves out what it does not know,
// and fails only on markup that cannot be read or draws nothing.
func readDrawing(svg string, height int) (*Drawing, error) {
	if len(svg) > maxDrawingBytes {
		return nil, errors.New("the drawing is too long")
	}
	reader := drawingReader{decoder: xml.NewDecoder(strings.NewReader("<svg>" + svg + "</svg>"))}
	// A stray "&" in a label is not worth a drawing.
	reader.decoder.Strict = false
	if _, err := reader.decoder.Token(); err != nil {
		return nil, err
	}
	marks, err := reader.marks(0)
	if err != nil {
		return nil, err
	}
	if len(marks) == 0 {
		return nil, errNothingDrawn
	}
	return &Drawing{Height: min(max(height, minDrawingHeight), maxDrawingHeight), Marks: marks}, nil
}

type drawingReader struct {
	decoder *xml.Decoder
	count   int
}

// marks reads the marks inside the element just opened, up to its end.
func (r *drawingReader) marks(depth int) ([]Mark, error) {
	var marks []Mark
	for {
		token, err := r.decoder.Token()
		if err != nil {
			return nil, err
		}
		switch element := token.(type) {
		case xml.EndElement:
			return marks, nil
		case xml.StartElement:
			read, err := r.element(element, depth)
			if err != nil {
				return nil, err
			}
			for _, mark := range read {
				if r.count < maxDrawingMarks {
					r.count++
					marks = append(marks, mark)
				}
			}
		}
	}
}

// element reads one element to its end: the marks it comes to, if any.
func (r *drawingReader) element(element xml.StartElement, depth int) ([]Mark, error) {
	attributes := make(map[string]string, len(element.Attr))
	for _, attribute := range element.Attr {
		attributes[attribute.Name.Local] = strings.TrimSpace(attribute.Value)
	}
	mark := Mark{Shape: element.Name.Local, Tones: tonesOf(attributes)}
	if transform := attributes["transform"]; len(transform) <= 120 && transformPattern.MatchString(transform) {
		mark.Transform = transform
	}
	switch mark.Shape {
	case "svg", "g":
		if depth >= maxDrawingDepth {
			return nil, r.decoder.Skip()
		}
		marks, err := r.marks(depth + 1)
		if err != nil || len(marks) == 0 || mark.Shape == "svg" {
			return marks, err
		}
		mark.Shape, mark.Marks = "group", marks
		return []Mark{mark}, nil
	case "text":
		text, err := r.text()
		if err != nil {
			return nil, err
		}
		mark.Text, mark.Anchor = text, allowedValue(attributes["text-anchor"], "middle", "end")
		// A label is ink, whatever its fill is said to be.
		mark.Tones = slices.DeleteFunc(mark.Tones, func(tone string) bool { return !slices.Contains([]string{"soft", "accent", "bold"}, tone) })
		if text == "" || !mark.readNumbers(attributes) {
			return nil, nil
		}
		return []Mark{mark}, nil
	}
	if err := r.decoder.Skip(); err != nil {
		return nil, err
	}
	if !mark.readShape(attributes) {
		return nil, nil
	}
	return []Mark{mark}, nil
}

// text is what a text element says, its own and its parts'.
func (r *drawingReader) text() (string, error) {
	var said strings.Builder
	for depth := 0; ; {
		token, err := r.decoder.Token()
		if err != nil {
			return "", err
		}
		switch part := token.(type) {
		case xml.CharData:
			said.Write(part)
		case xml.StartElement:
			depth++
		case xml.EndElement:
			if depth == 0 {
				words := strings.Join(strings.Fields(said.String()), " ")
				if utf8.RuneCountInString(words) > maxMarkText {
					words = ""
				}
				return safeAnswer(words), nil
			}
			depth--
		}
	}
}

// readShape reads the geometry of any shape but a group and a label, reporting
// whether it can be drawn.
func (m *Mark) readShape(attributes map[string]string) bool {
	switch m.Shape {
	case "path":
		m.Path = attributes["d"]
		return len(m.Path) <= 4000 && pathPattern.MatchString(m.Path)
	case "polyline", "polygon":
		m.Points = attributes["points"]
		return len(m.Points) <= 4000 && pointsPattern.MatchString(m.Points)
	case "clock":
		return m.readNumbers(attributes) && m.readClock(attributes)
	default:
		return m.readNumbers(attributes)
	}
}

func (m *Mark) readClock(attributes map[string]string) bool {
	m.Numbers["hours"] = 12
	if attributes["hours"] == "24" {
		m.Numbers["hours"] = 24
	}
	clockTime := func(name string) string {
		if value := attributes[name]; clockTimePattern.MatchString(value) {
			return value
		}
		return ""
	}
	m.Time, m.From, m.To = clockTime("time"), clockTime("from"), clockTime("to")
	if m.From == "" || m.To == "" {
		m.From, m.To = "", ""
	}
	return m.Numbers["r"] >= 12
}

// readNumbers reads the numbers a shape needs, near enough to the sheet to be
// on it. A radius or a size is more than nothing.
func (m *Mark) readNumbers(attributes map[string]string) bool {
	needed, known := shapeNumbers[m.Shape]
	if !known {
		return false
	}
	m.Numbers = make(map[string]float64, len(needed)+1)
	for _, name := range needed {
		text, given := attributes[name]
		if !given && (name[0] == 'x' || name[0] == 'y') {
			text = "0"
		}
		value, err := strconv.ParseFloat(strings.TrimSuffix(text, "px"), 64)
		if err != nil || math.IsNaN(value) || math.Abs(value) > 1000 {
			return false
		}
		if value <= 0 && slices.Contains([]string{"r", "rx", "ry", "width", "height"}, name) {
			return false
		}
		m.Numbers[name] = math.Round(value*100) / 100
	}
	return true
}

// tonesOf are a mark's tones: those its class names, and what a model that wrote
// ordinary SVG meant by a dash or a fill.
func tonesOf(attributes map[string]string) []string {
	var found []string
	for _, tone := range strings.Fields(attributes["class"]) {
		if slices.Contains(tones, tone) && !slices.Contains(found, tone) {
			found = append(found, tone)
		}
	}
	if dash := attributes["stroke-dasharray"]; dash != "" && dash != "none" && !slices.Contains(found, "dash") {
		found = append(found, "dash")
	}
	if slices.ContainsFunc(found, func(tone string) bool { return slices.Contains(fills, tone) }) {
		return found
	}
	switch strings.ToLower(attributes["fill"]) {
	case "", "none", "transparent":
		return found
	case "white", "#fff", "#ffffff":
		return append(found, "paper")
	case "black", "currentcolor", "#000", "#000000":
		return append(found, "solid")
	default:
		return append(found, "tint")
	}
}

// words are what a drawing says in its labels.
func (d *Drawing) words() []string {
	var said []string
	var read func([]Mark)
	read = func(marks []Mark) {
		for _, mark := range marks {
			if mark.Text != "" {
				said = append(said, mark.Text)
			}
			read(mark.Marks)
		}
	}
	read(d.Marks)
	return said
}
