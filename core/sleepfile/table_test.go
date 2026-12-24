package sleepfile

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func nightsRead(t *testing.T, found File) []string {
	t.Helper()
	var result []string
	for _, night := range found.Nights {
		text := night.Start.Wall.Format("01-02 15:04") + " to " + night.End.Wall.Format("01-02 15:04")
		if night.Nap {
			text += " nap"
		}
		result = append(result, text)
	}
	return result
}

func wantNights(t *testing.T, found File, want ...string) {
	t.Helper()
	if got := nightsRead(t, found); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("read\n%s\nwant\n%s\nunread %+v, chosen %+v", strings.Join(got, "\n"), strings.Join(want, "\n"), found.Unread, found.Table.Chosen)
	}
}

func TestReadsTablesAsPeopleWriteThem(t *testing.T) {
	for name, test := range map[string]struct {
		table string
		want  []string
	}{
		"a date and two times": {"Date,Bed,Up,Notes\n12/19/2026,11:40 PM,7:55 AM,restless\n12/21/2026,12:15 AM,8:30 AM,\n12/22/2026,1:05 AM,9:20 AM,cold\n",
			[]string{"12-19 23:40 to 12-20 07:55", "12-21 00:15 to 12-21 08:30", "12-22 01:05 to 12-22 09:20"}},
		"the date of waking up": {"date;asleep;awake\n19.12.2026;23:40;07:55\n20.12.2026;00:15;08:30\n21.12.2026;01:05;09:20\n",
			[]string{"12-18 23:40 to 12-19 07:55", "12-20 00:15 to 12-20 08:30", "12-21 01:05 to 12-21 09:20"}},
		"the evening's date for a time after midnight": {"Night,Fell asleep,Woke up\n2026-12-18,23:10,07:00\n2026-12-19,23:40,07:55\n2026-12-20,00:15,08:30\n2026-12-21,01:05,09:20\n",
			[]string{"12-18 23:10 to 12-19 07:00", "12-19 23:40 to 12-20 07:55", "12-21 00:15 to 12-21 08:30", "12-22 01:05 to 12-22 09:20"}},
		"both ends with a date, days first": {"Start,End\n03/12/2026 23:40,04/12/2026 07:55\n04/12/2026 23:50,05/12/2026 08:00\n06/12/2026 00:30,06/12/2026 08:20\n",
			[]string{"12-03 23:40 to 12-04 07:55", "12-04 23:50 to 12-05 08:00", "12-06 00:30 to 12-06 08:20"}},
		"four columns": {"Start date,Start time,End date,End time\nMar 5 2026,23:40,Mar 6 2026,07:55\n\"March 7, 2026\",00:10,\"March 7, 2026\",08:05\n",
			[]string{"03-05 23:40 to 03-06 07:55", "03-07 00:10 to 03-07 08:05"}},
		"a start and a length": {"Went to sleep,Duration (min),Type\n2026-03-05 23:40:00,495,night\n2026-03-06 15:00:00,40,nap\n",
			[]string{"03-05 23:40 to 03-06 07:55", "03-06 15:00 to 03-06 15:40 nap"}},
		"lengths in words": {"sleep_start\tslept\n5 March 2026 23:40\t8h 15m\n7 March 2026 00:10\t7:55\n",
			[]string{"03-05 23:40 to 03-06 07:55", "03-07 00:10 to 03-07 08:05"}},
		"no names, a title and a nap": {"My sleep,,\n,,\n2026-03-05,23:40,07:55\n2026-03-06,14:00,14:45\n",
			[]string{"03-05 23:40 to 03-06 07:55", "03-06 14:00 to 03-06 14:45 nap"}},
		"names above every night, and longer lines": {"Id,Tz,From,To,Sched,Hours,\"23:45\",\"23:50\"\n1,Europe/Prague,05. 03. 2026 23:40,06. 03. 2026 7:55,06. 03. 2026 7:00,8.166,0.1,0.2\nId,Tz,From,To,Sched,Hours,\"0:15\"\n2,Europe/Prague,07. 03. 2026 0:10,07. 03. 2026 8:05,07. 03. 2026 7:00,7.9,0.1\n",
			[]string{"03-05 23:40 to 03-06 07:55", "03-07 00:10 to 03-07 08:05"}},
		"a date with a time nobody entered": {"Day,Lights out,Wake time\n2026-03-05 00:00:00,23:40:00,07:55:00\n2026-03-07 00:00:00,00:10:00,08:05:00\n",
			[]string{"03-05 23:40 to 03-06 07:55", "03-07 00:10 to 03-07 08:05"}},
		"empty nights": {"Date,Bed,Up\n2026-03-05,23:40,07:55\n2026-03-06,,\n2026-03-08,00:10,08:05\n",
			[]string{"03-05 23:40 to 03-06 07:55", "03-08 00:10 to 03-08 08:05"}},
	} {
		t.Run(name, func(t *testing.T) {
			found := read(t, file(t, "sleep-log.csv", test.table))
			if found.Layout != LayoutTable || len(found.Unread) != 0 {
				t.Fatalf("read as %+v, unread %+v", found.Layout, found.Unread)
			}
			wantNights(t, found, test.want...)
		})
	}
}

func TestTellsNamedZonesAndOffsetsInATable(t *testing.T) {
	named := read(t, file(t, "log.csv", "Id,Tz,From,To\n1,Europe/Prague,2026-03-05 23:40,2026-03-06 07:55\n2,Asia/Tokyo,2026-06-07 00:10,2026-06-07 08:05\n"))
	written := read(t, file(t, "log.csv", "start_at,end_at\n2026-03-05T23:40:00+01:00,2026-03-06T07:55:00+01:00\n2026-06-06T15:10:00Z,2026-06-06T23:05:00Z\n"))
	for name, found := range map[string]File{"named": named, "written": written} {
		if found.NeedsZone() {
			t.Fatalf("%s: the table says where", name)
		}
		result := sleeps(t, found, "Europe/Prague")
		wantSleep(t, result[0], "2026-03-05T23:40:00+01:00", "2026-03-06T07:55:00+01:00", "principal")
		wantSleep(t, result[1], "2026-06-07T00:10:00+09:00", "2026-06-07T08:05:00+09:00", "principal")
	}
}

func TestShowsItsGuessAndTakesAnother(t *testing.T) {
	found := read(t, file(t, "sleep-log.csv", "Date,Bed,Up,Notes\n3/4/2026,11:40 PM,7:55 AM,restless\n3/6/2026,12:15 AM,8:30 AM,\nsome day,1:05 AM,9:20 AM,cold\n3/8/2026,1:30 AM,nine,\n"))
	table := found.Table
	if table.Lines != 4 || len(table.First) != 3 || len(found.Nights) != 2 || len(found.Unread) != 2 {
		t.Fatalf("read as %+v", found)
	}
	if first := table.First[0]; first.Cells[0] != "3/4/2026" || first.Night == nil || first.Why != "" {
		t.Fatalf("first line %+v", first)
	}
	if third := table.First[2]; third.Night != nil || third.Why != unreadStart {
		t.Fatalf("third line %+v", third)
	}
	if fmt.Sprint(table.Starts) != "[{0+1 Date and Bed} {0+2 Date and Up}]" || fmt.Sprint(table.Ends) != "[{1 next Bed} {2 next Up}]" {
		t.Fatalf("offered %v and %v", table.Starts, table.Ends)
	}
	if table.Chosen != (Choice{Start: "0+1", End: "2 next", Dates: monthFirst, Day: dayAsleep}) || len(table.Dates) != 2 || len(table.Days) != 3 {
		t.Fatalf("guessed %+v of %v and %v", table.Chosen, table.Dates, table.Days)
	}
	if err := found.Choose(Choice{Start: "0+1", End: "2 next", Dates: dayFirst, Day: dayAwake}); err != nil {
		t.Fatal(err)
	}
	wantNights(t, found, "04-02 23:40 to 04-03 07:55", "06-03 00:15 to 06-03 08:30")
	// An option the table does not have falls back on the guess, never on
	// nothing.
	if err := found.Choose(Choice{Start: "9+9", End: "0+1", Dates: "week", Day: "other"}); err != nil {
		t.Fatal(err)
	}
	if found.Table.Chosen != (Choice{Start: "0+1", End: "2 next", Dates: monthFirst, Day: dayAsleep}) {
		t.Fatalf("chose %+v", found.Table.Chosen)
	}
}

func TestADateThatCanOnlyBeReadOneWayIsNotAsked(t *testing.T) {
	for table, order := range map[string]string{
		"Start,End\n12/19/2026 23:40,12/20/2026 07:55\n01/02/2027 00:10,01/02/2027 08:00\n": monthFirst,
		"Start,End\n19/12/2026 23:40,20/12/2026 07:55\n01/02/2027 00:10,01/02/2027 08:00\n": dayFirst,
		"Start,End\n2026-12-03 23:40,2026-12-04 07:55\n":                                    monthFirst,
	} {
		found := read(t, file(t, "log.csv", table))
		if len(found.Table.Dates) != 0 || found.Table.Chosen.Dates != order || len(found.Table.Days) != 0 {
			t.Fatalf("asked %v and %v, chose %+v", found.Table.Dates, found.Table.Days, found.Table.Chosen)
		}
	}
}

func TestATableWithoutTwoEndsIsNoSleep(t *testing.T) {
	for _, table := range []string{
		"Date,Weight\n2026-03-05,70\n2026-03-06,71\n",
		"Name,Phone\nAda,555-0100\n",
		"Started\n2026-03-05 23:40\n",
	} {
		if found, err := Read(file(t, "table.csv", table)); err == nil && len(found.Nights) > 0 {
			t.Fatalf("%q was read as %v", table, nightsRead(t, found))
		}
	}
}

func TestReadsManyNightsQuickly(t *testing.T) {
	var table strings.Builder
	table.WriteString("Date,Bed,Up\n")
	start := time.Date(2016, 1, 1, 23, 0, 0, 0, time.UTC)
	for i := 0; i < 3650; i++ {
		night := start.Add(time.Duration(i) * (24*time.Hour + 50*time.Minute))
		fmt.Fprintf(&table, "%s,%s,%s\n", night.Format("1/2/2006"), night.Format("3:04 PM"), night.Add(8*time.Hour).Format("3:04 PM"))
	}
	began := time.Now()
	found := read(t, file(t, "ten-years.csv", table.String()))
	if len(found.Nights) != 3650 || len(sleeps(t, found, "America/New_York")) != 3650 {
		t.Fatalf("%d nights, want 3650; unread %v", len(found.Nights), found.Unread)
	}
	if took := time.Since(began); took > 5*time.Second {
		t.Fatalf("ten years took %s", took)
	}
}

func FuzzReadsAnyTableWithoutFailing(f *testing.F) {
	f.Add("Date,Bed,Up\n12/19/2026,11:40 PM,7:55 AM\n")
	f.Add("From;To;Tz\n05. 03. 2026 23:40;06. 03. 2026 7:55;Europe/Prague\n")
	f.Add("a,b\n2026-02-30 24:61,1h\n\"open")
	f.Fuzz(func(t *testing.T, contents string) {
		found := File{Name: "fuzz.csv"}
		if err := found.readTable("fuzz.csv", []byte(contents)); err != nil {
			return
		}
		if _, err := found.Sleeps("America/New_York", nil); err != nil {
			t.Fatal(err)
		}
	})
}
