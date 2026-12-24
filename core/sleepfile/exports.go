package sleepfile

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// Fitbit's files, and those Google Health writes since it took Fitbit over. The
// layouts are described by others, not by Google, and Google is changing them.
// So what is not as expected is said, and never guessed at.

var errOtherLayout = errors.New("This file is not laid out as ZeitBoard knows it. Google may have changed it.")

// fitbitLog is one sleep in "sleep-2026-03-05.json". It has no time zone.
type fitbitLog struct {
	LogID    json.Number `json:"logId"`
	Start    string      `json:"startTime"`
	End      string      `json:"endTime"`
	Duration int64       `json:"duration"` // thousandths of a second
	Main     *bool       `json:"mainSleep"`
}

const fitbitJSONTime = "2006-01-02T15:04:05.999"

func (f *File) readFitbitJSON(name string, data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if token, err := decoder.Token(); err != nil || token != json.Delim('[') {
		return errOtherLayout
	}
	for number := 1; decoder.More(); number++ {
		where := fmt.Sprintf("%s, %d", name, number)
		var log fitbitLog
		if err := decoder.Decode(&log); err != nil {
			var wrongKind *json.UnmarshalTypeError
			if errors.As(err, &wrongKind) {
				f.Unread = append(f.Unread, Unread{Where: where, Why: "It is not written as ZeitBoard knows it."})
				continue
			}
			f.Unread = append(f.Unread, Unread{Where: where, Why: "The file ends in the middle of it."})
			break
		}
		start, startErr := time.Parse(fitbitJSONTime, log.Start)
		end, endErr := time.Parse(fitbitJSONTime, log.End)
		if startErr != nil || endErr != nil {
			if log.Start == "" && log.End == "" && log.LogID == "" {
				return errOtherLayout
			}
			f.Unread = append(f.Unread, Unread{Where: where, Why: "Its times could not be read."})
			continue
		}
		lasted := time.Duration(log.Duration) * time.Millisecond
		night := Night{Where: where, Start: Moment{Wall: start}, End: Moment{Wall: end}, Lasted: lasted, source: "fitbit-log|" + log.LogID.String()}
		if log.LogID == "" {
			night.source = "fitbit|" + log.Start + "|" + log.End
		}
		// Someone whose sleep moves has two real sleeps on some dates, and
		// Fitbit calls only one of them the main one.
		night.Nap = end.Sub(start) < shortSleep && (log.Main == nil || !*log.Main)
		f.add(night)
	}
	f.Layout = LayoutFitbit
	return nil
}

func isFitbitCSV(data []byte) bool {
	line, _, _ := bytes.Cut(data, []byte("\n"))
	return strings.TrimSpace(strings.Trim(string(line), "\"\r")) == "Sleep"
}

const fitbitCSVTime = "2006-01-02 3:04PM"

// readFitbitCSV reads what fitbit.com's own export page gave, a month at a time.
func (f *File) readFitbitCSV(name string, data []byte) error {
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1
	if _, err := reader.Read(); err != nil { // "Sleep"
		return errOtherLayout
	}
	header, err := reader.Read()
	if err != nil {
		return errOtherLayout
	}
	columns := named(header)
	start, hasStart := columns["start time"]
	end, hasEnd := columns["end time"]
	if !hasStart || !hasEnd {
		return errOtherLayout
	}
	f.eachRow(reader, name, func(where string, row []string) {
		begins, startErr := time.Parse(fitbitCSVTime, cell(row, start))
		ends, endErr := time.Parse(fitbitCSVTime, cell(row, end))
		if startErr != nil || endErr != nil {
			f.Unread = append(f.Unread, Unread{Where: where, Why: "Its times could not be read."})
			return
		}
		f.add(Night{Where: where, Start: Moment{Wall: begins}, End: Moment{Wall: ends}, Nap: ends.Sub(begins) < shortSleep,
			source: "fitbit|" + begins.Format(time.RFC3339) + "|" + ends.Format(time.RFC3339)})
	})
	f.Layout = LayoutFitbit
	return nil
}

// googleSleeps reads "UserSleeps_2026-03-05", whose times are in UTC beside how
// far the watch's clock was from it.
func (f *File) googleSleeps(name string, reader *csv.Reader, columns map[string]int) {
	start, end := columns["sleep start"], columns["sleep end"]
	startOffset, hasOffset := columns["start utc offset"]
	endOffset, hasEndOffset := columns["end utc offset"]
	id, hasID := columns["sleep id"]
	if !hasEndOffset {
		endOffset = startOffset
	}
	f.eachRow(reader, name, func(where string, row []string) {
		begins, startErr := absolute(cell(row, start))
		ends, endErr := absolute(cell(row, end))
		if startErr != nil || endErr != nil {
			f.Unread = append(f.Unread, Unread{Where: where, Why: "Its times could not be read."})
			return
		}
		night := Night{Where: where, Start: Moment{Wall: begins}, End: Moment{Wall: ends}, Nap: ends.Sub(begins) < shortSleep,
			source: "google|" + begins.Format(time.RFC3339) + "|" + ends.Format(time.RFC3339)}
		if hasID && cell(row, id) != "" {
			night.source = "fitbit-log|" + cell(row, id)
		}
		first, firstErr := offsetSeconds(cell(row, startOffset))
		last, lastErr := offsetSeconds(cell(row, endOffset))
		if !hasOffset || firstErr != nil || lastErr != nil {
			first, last = 0, 0 // The instants are right; only the clock on the wall is not known.
		}
		night.Start = Moment{Wall: begins.Add(time.Duration(first) * time.Second), Offset: &first}
		night.End = Moment{Wall: ends.Add(time.Duration(last) * time.Second), Offset: &last}
		f.add(night)
	})
	f.Layout = LayoutGoogle
}

// absolute reads an instant, such as "2026-03-05T04:12:30Z" or "2026-03-05
// 04:12:30+0000".
func absolute(text string) (time.Time, error) {
	text = strings.Replace(strings.TrimSpace(text), " ", "T", 1)
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999Z0700", "2006-01-02T15:04Z07:00"} {
		if at, err := time.Parse(layout, text); err == nil {
			return at.UTC(), nil
		}
	}
	return time.Time{}, errors.New("not a time with a zone")
}

// offsetSeconds reads "-05:00", "+0530" or "-18000s".
func offsetSeconds(text string) (int, error) {
	text = strings.TrimSpace(text)
	if text == "Z" || text == "UTC" {
		return 0, nil
	}
	for _, layout := range []string{"-07:00", "-0700", "-07"} {
		if at, err := time.Parse(layout, text); err == nil {
			_, offset := at.Zone()
			return offset, nil
		}
	}
	seconds, err := strconv.Atoi(strings.TrimSuffix(text, "s"))
	if err != nil || seconds < -18*3600 || seconds > 18*3600 {
		return 0, errors.New("not an offset")
	}
	return seconds, nil
}

// named finds columns by name, whatever their case and however their words are
// joined.
func named(header []string) map[string]int {
	columns := map[string]int{}
	for i, name := range header {
		name = strings.Join(strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return r == ' ' || r == '_' || r == '-' }), " ")
		if _, taken := columns[name]; !taken {
			columns[name] = i
		}
	}
	return columns
}

func cell(row []string, column int) string {
	if column < 0 || column >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[column])
}

// eachRow gives every row that is not empty, and lists those that break off.
func (f *File) eachRow(reader *csv.Reader, name string, read func(where string, row []string)) {
	for {
		row, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return
		}
		line, _ := reader.FieldPos(0)
		where := fmt.Sprintf("%s, line %d", name, line)
		if err != nil {
			f.Unread = append(f.Unread, Unread{Where: where, Why: "The rest of the file could not be read."})
			return
		}
		if strings.TrimSpace(strings.Join(row, "")) != "" {
			read(where, row)
		}
	}
}
