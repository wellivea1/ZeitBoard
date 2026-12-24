package sleepfile

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
)

// Table is a table nobody has described: a spreadsheet saved as CSV, or another
// app's export. ZeitBoard guesses how to read it and shows its guess on the first
// lines, and whoever knows the table can choose otherwise.
type Table struct {
	Header []string
	First  []TableLine
	Lines  int // that hold something
	// Starts and Ends are the ways to read when a night began and ended.
	Starts, Ends []Option
	// Dates are the ways its dates can be read, when the file itself leaves
	// that open, and Days what the date can be of, when a night has only one.
	Dates, Days []Option
	Chosen      Choice

	columns []column
	rows    []tableRow
}

// Option is one way to read something, in the table's own words.
type Option struct {
	ID, Label string
}

// Choice is how a table is read, by the options' ids. An empty one takes
// ZeitBoard's guess.
type Choice struct {
	Start, End, Dates, Day string
}

// TableLine is one of the table's lines, and how it is read.
type TableLine struct {
	Cells []string
	Night *Night // nil when it cannot be read
	Why   string // then, a sentence
}

type tableRow struct {
	where string
	cells []string
}

var errOneTable = errors.New("Choose one spreadsheet at a time.")

var dayOptions = []Option{
	{ID: dayAsleep, Label: "The day you fell asleep"},
	{ID: dayAwake, Label: "The day you woke up"},
	{ID: dayEvening, Label: "The day before you woke up"},
}

const (
	monthFirst = "month"
	dayFirst   = "day"

	dayAsleep  = "asleep"
	dayAwake   = "awake"
	dayEvening = "evening"

	firstLines   = 3
	maxTableRows = maxNights + 1
)

func (f *File) readTable(name string, data []byte) error {
	if bytes.IndexByte(data, 0) >= 0 {
		return ErrNoSleep
	}
	reader := csv.NewReader(bytes.NewReader(data))
	reader.Comma = separator(data)
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	reader.TrimLeadingSpace = reader.Comma != '\t'
	rows, broken := allRows(reader)
	if len(rows) == 0 {
		return ErrNoSleep
	}
	if names := named(rows[0].cells); isGoogle(names) || googleCSV.MatchString(name) {
		if !isGoogle(names) {
			return errOtherLayout
		}
		again := csv.NewReader(bytes.NewReader(data))
		again.FieldsPerRecord = -1
		_, _ = again.Read()
		f.googleSleeps(name, again, names)
		return nil
	}
	if f.Table != nil {
		return errOneTable
	}
	table := &Table{}
	table.Header, table.rows = headed(rows)
	if !table.describe() {
		return ErrNoSleep
	}
	f.Layout, f.Table = LayoutTable, table
	if err := f.Choose(Choice{}); err != nil {
		return err
	}
	if broken != "" {
		f.Unread = append(f.Unread, Unread{Where: broken, Why: "The rest of the file could not be read."})
	}
	return nil
}

func isGoogle(names map[string]int) bool {
	_, start := names["sleep start"]
	_, end := names["sleep end"]
	_, offset := names["start utc offset"]
	return start && end && offset
}

// allRows reads a table to its end, or to where it breaks off, and says where
// that was.
func allRows(reader *csv.Reader) (rows []tableRow, broken string) {
	for len(rows) < maxTableRows {
		cells, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return rows, fmt.Sprintf("line %d", len(rows)+1)
		}
		line, _ := reader.FieldPos(0)
		if strings.TrimSpace(strings.Join(cells, "")) != "" {
			rows = append(rows, tableRow{where: fmt.Sprintf("line %d", line), cells: cells})
		}
	}
	return rows, ""
}

// headed finds the names of the columns: the last line above the first night
// that has several words and no date. There may be a title above it, or no names
// at all.
func headed(rows []tableRow) (header []string, nights []tableRow) {
	first := 0
	for first < len(rows) && !holdsDates(rows[first].cells) {
		first++
	}
	width := 0
	for _, row := range rows {
		width = max(width, len(row.cells))
	}
	top := first - 1
	for top >= 0 && filledCells(rows[top].cells) < 2 {
		top--
	}
	header = make([]string, width)
	if top < 0 {
		return header, rows
	}
	header = padded(rows[top].cells, width)
	for _, row := range rows[top+1:] {
		// Some apps repeat the names above every night.
		if header[0] == "" || cell(row.cells, 0) != header[0] {
			nights = append(nights, row)
		}
	}
	return header, nights
}

func holdsDates(cells []string) bool {
	for i := range cells {
		if kind := cellKind(cell(cells, i)); kind == holdsDate || kind == holdsMoment {
			return true
		}
	}
	return false
}

func filledCells(cells []string) int {
	filled := 0
	for i := range cells {
		if cell(cells, i) != "" {
			filled++
		}
	}
	return filled
}

// separator is the character between the columns. A spreadsheet that writes a
// comma inside its numbers separates with semicolons.
func separator(data []byte) rune {
	line, _, _ := bytes.Cut(data, []byte("\n"))
	best, most := ',', 0
	for _, candidate := range []rune{',', ';', '\t'} {
		if count := bytes.Count(line, []byte(string(candidate))); count > most {
			best, most = candidate, count
		}
	}
	return best
}

// Choose reads the table another way.
func (f *File) Choose(choice Choice) error {
	table := f.Table
	if table == nil {
		return nil
	}
	guess := table.guess(choice)
	reading, ok := table.reading(guess)
	if !ok {
		return errors.New("Choose which columns hold your sleep.")
	}
	table.Chosen = guess
	table.Days = nil
	if table.loneDate(guess) {
		table.Days = dayOptions
	}
	f.Nights, f.Unread, table.First, table.Lines = nil, nil, nil, 0
	for _, row := range table.rows {
		night, why := reading.night(row.cells)
		if why == blankLine {
			continue
		}
		table.Lines++
		if why == "" {
			night.Where = row.where
			night.source = "table|" + night.Start.Wall.Format(time.RFC3339) + "|" + night.End.Wall.Format(time.RFC3339)
			before := len(f.Nights)
			f.add(night)
			if len(f.Nights) == before {
				why = f.Unread[len(f.Unread)-1].Why
			}
		} else {
			f.Unread = append(f.Unread, Unread{Where: row.where, Why: why})
		}
		if len(table.First) < firstLines {
			line := TableLine{Cells: padded(row.cells, len(table.Header)), Why: why}
			if why == "" {
				line.Night = &night
			}
			table.First = append(table.First, line)
		}
	}
	return f.finish()
}

func padded(cells []string, width int) []string {
	line := make([]string, width)
	for i := range line {
		line[i] = cell(cells, i)
	}
	return line
}

// describe finds out what each column holds, and the ways that leaves to read a
// night. False when nothing in the table can be a night.
func (t *Table) describe() bool {
	t.columns = make([]column, len(t.Header))
	for i, name := range t.Header {
		t.columns[i] = describeColumn(name, t.rows, i)
	}
	var dates, times []int
	for i, column := range t.columns {
		switch column.kind {
		case holdsMoment:
			t.Starts = append(t.Starts, Option{ID: fmt.Sprint(i), Label: t.label(i)})
			t.Ends = append(t.Ends, Option{ID: fmt.Sprint(i), Label: t.label(i)})
		case holdsDate:
			dates = append(dates, i)
		case holdsTime:
			times = append(times, i)
		case holdsLength:
			t.Ends = append(t.Ends, Option{ID: fmt.Sprintf("%d long", i), Label: t.label(i) + ", how long it lasted"})
		}
	}
	for _, date := range dates {
		for _, clock := range times {
			option := Option{ID: fmt.Sprintf("%d+%d", date, clock), Label: t.label(date) + " and " + t.label(clock)}
			t.Starts = append(t.Starts, option)
			if len(dates) > 1 {
				t.Ends = append(t.Ends, option)
			}
		}
	}
	for _, clock := range times {
		t.Ends = append(t.Ends, Option{ID: fmt.Sprintf("%d next", clock), Label: t.label(clock)})
	}
	if order := t.dateOrder(); order == "" {
		t.Dates = []Option{{ID: monthFirst, Label: "Month, day, year"}, {ID: dayFirst, Label: "Day, month, year"}}
	}
	return len(t.Starts) > 0 && len(t.Ends) > 0 && !(len(t.Starts) == 1 && len(t.Ends) == 1 && t.Starts[0].ID == t.Ends[0].ID)
}

func (t *Table) label(column int) string {
	if name := t.Header[column]; name != "" {
		return name
	}
	return fmt.Sprintf("Column %d", column+1)
}

// dateOrder is how the numbers in a date are ordered, when some date in the
// table can only be read one way, or none is written in numbers alone.
func (t *Table) dateOrder() string {
	canMonth, canDay, numbers := true, true, false
	for i, column := range t.columns {
		if column.kind != holdsDate && column.kind != holdsMoment {
			continue
		}
		for _, row := range t.rows {
			first, second, open := numericDate(cell(row.cells, i))
			if !open {
				continue
			}
			numbers = true
			canMonth = canMonth && first <= 12
			canDay = canDay && second <= 12
		}
	}
	switch {
	case !numbers || canMonth && !canDay:
		return monthFirst
	case canDay && !canMonth:
		return dayFirst
	default:
		return ""
	}
}

// guess fills in what was not chosen, and drops what the table does not offer.
func (t *Table) guess(choice Choice) Choice {
	if !offered(t.Starts, choice.Start) {
		choice.Start = t.likely(t.Starts, startWords, "")
	}
	if !offered(t.Ends, choice.End) || sameColumn(choice.Start, choice.End) {
		choice.End = t.likely(t.Ends, endWords, choice.Start)
	}
	if !offered(t.Dates, choice.Dates) {
		choice.Dates = t.dateOrder()
	}
	open := choice.Dates == ""
	if t.loneDate(choice) {
		if !offered(dayOptions, choice.Day) {
			choice.Day = ""
		}
	} else {
		choice.Day = dayAsleep
	}
	if !open && choice.Day != "" {
		return choice
	}
	// What the table leaves open is settled by trying: nights do not overlap,
	// and one follows another by about a day.
	best, least := choice, time.Duration(1<<63-1)
	for _, order := range []string{monthFirst, dayFirst} {
		if !open && order != choice.Dates {
			continue
		}
		for _, day := range t.likelyDays(choice.Start) {
			if choice.Day != "" && day != choice.Day {
				continue
			}
			trial := choice
			trial.Dates, trial.Day = order, day
			if off := t.strain(trial); off < least {
				best, least = trial, off
			}
		}
	}
	return best
}

// likelyDays puts first what a lone date is most often of. The last two differ
// by a day throughout, so no trying tells them apart, only the date's name.
func (t *Table) likelyDays(start string) []string {
	from, _ := fieldOf(start)
	if from.date >= 0 && hasAnyWord(t.Header[from.date], []string{"night", "evening", "bed"}) {
		return []string{dayAsleep, dayEvening, dayAwake}
	}
	return []string{dayAsleep, dayAwake, dayEvening}
}

func offered(options []Option, id string) bool {
	for _, option := range options {
		if option.ID == id {
			return true
		}
	}
	return false
}

// loneDate says whether one date has to serve for both ends of a night, so that
// it matters which.
func (t *Table) loneDate(choice Choice) bool {
	return strings.Contains(choice.Start, "+") && strings.HasSuffix(choice.End, " next")
}

// likely is the option whose columns' names say it best, and otherwise the
// first that is not already taken.
func (t *Table) likely(options []Option, words []string, taken string) string {
	best, most := "", -1
	for _, option := range options {
		if sameColumn(option.ID, taken) {
			continue
		}
		from, _ := fieldOf(option.ID)
		score := 0
		for i, word := range words {
			if hasWord(t.Header[from.clock], word) {
				score = 2 * (len(words) - i)
				if from.date >= 0 && hasWord(t.Header[from.date], word) {
					score++ // "End date and End time", not "Start date and End time".
				}
				break
			}
		}
		if score > most {
			best, most = option.ID, score
		}
	}
	return best
}

// strain is how badly a reading fits what nights do. Every one that starts
// before the last has ended costs a day, and so does every one not read.
func (t *Table) strain(choice Choice) time.Duration {
	reading, ok := t.reading(choice)
	if !ok {
		return time.Duration(1<<63 - 1)
	}
	var starts []Night
	strain := time.Duration(0)
	for i, row := range t.rows {
		if i == 400 {
			break
		}
		night, why := reading.night(row.cells)
		if why == blankLine {
			continue
		}
		if why != "" || !night.End.Wall.After(night.Start.Wall) {
			strain += 24 * time.Hour
			continue
		}
		starts = append(starts, night)
	}
	sort.SliceStable(starts, func(i, j int) bool { return starts[i].Start.Wall.Before(starts[j].Start.Wall) })
	for i := 1; i < len(starts); i++ {
		if starts[i].Start.Wall.Before(starts[i-1].End.Wall) {
			strain += 24 * time.Hour
		}
		strain += (starts[i].Start.Wall.Sub(starts[i-1].Start.Wall) - 24*time.Hour).Abs() / 24
	}
	return strain
}
