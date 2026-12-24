package sleepfile

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sort"
	"time"

	"non24.app/core/domain"
	"non24.app/core/sleepv1"
)

// Place is where someone was, for a file that does not say.
type Place struct {
	Zone string
	// From and Through are the first and last date a night began there, as
	// "2026-03-05". Both are empty for everywhere the others leave out.
	From, Through string
}

type place struct {
	zone          *time.Location
	from, through string
}

// Sleeps turns the nights into records in the home time zone. A night recorded
// on another clock says so (ADR-0073).
func (f File) Sleeps(home string, places []Place) ([]sleepv1.Observation, error) {
	homeZone, err := time.LoadLocation(home)
	if err != nil || home == "" {
		return nil, errors.New("Choose a time zone.")
	}
	where, err := placesOf(homeZone, places)
	if err != nil {
		return nil, err
	}
	sleeps := make([]sleepv1.Observation, 0, len(f.Nights))
	for _, night := range f.Nights {
		start, end := night.instants(where)
		if !end.After(start) {
			continue // Only a clock that went back in the middle of a nap does this.
		}
		sleep := sleepv1.Observation{
			Kind: sleepv1.KindEpisode, StartAt: start.UTC(), EndAt: end.UTC(), ZoneID: home,
			Sleep: sleepv1.Details{Classification: sleepv1.ClassificationPrincipal},
			Provenance: sleepv1.Provenance{
				AcquisitionMethod: sleepv1.AcquisitionFileImport, EvidenceStatus: f.evidence(),
				RecordedAt: end.UTC(), SourceRecordID: sourceID(night.source),
			},
		}
		if night.Nap {
			sleep.Sleep.Classification = sleepv1.ClassificationNap
		}
		sleep.SourceOffset = away(homeZone, start, end)
		sleeps = append(sleeps, sleep)
	}
	return distinct(sleeps), nil
}

// evidence: a watch saw it, or someone wrote it down.
func (f File) evidence() string {
	if f.Layout == LayoutFitbit || f.Layout == LayoutGoogle {
		return sleepv1.EvidenceDirectlyObserved
	}
	return sleepv1.EvidenceUserReported
}

func placesOf(home *time.Location, places []Place) ([]place, error) {
	var found []place
	everywhere := home
	for _, one := range places {
		zone, err := time.LoadLocation(one.Zone)
		if err != nil || one.Zone == "" {
			return nil, errors.New("Choose a time zone.")
		}
		if one.From == "" && one.Through == "" {
			everywhere = zone
			continue
		}
		_, fromErr := time.Parse(time.DateOnly, one.From)
		_, throughErr := time.Parse(time.DateOnly, one.Through)
		if fromErr != nil || throughErr != nil {
			return nil, errors.New("Choose the first and the last day you were there.")
		}
		if one.Through < one.From {
			return nil, errors.New("The last day is before the first.")
		}
		found = append(found, place{zone: zone, from: one.From, through: one.Through})
	}
	return append(found, place{zone: everywhere}), nil
}

// zoneFor is where someone was when a night began.
func zoneFor(where []place, wall time.Time) *time.Location {
	date := wall.Format(time.DateOnly)
	for _, one := range where {
		if one.from == "" || (date >= one.from && date <= one.through) {
			return one.zone
		}
	}
	return time.UTC
}

// instants turns a clock on a wall into moments, each on the clock it was read
// from. When the clocks go back, an hour comes twice: how long the sleep lasted
// says which one was meant, and where the file does not say that either, it is
// the first.
func (n Night) instants(where []place) (start, end time.Time) {
	if n.Start.Offset != nil && n.End.Offset != nil {
		return n.Start.known(), n.End.known()
	}
	zone := zoneFor(where, n.Start.Wall)
	starts, ends := readings(n.Start.Wall, zone), readings(n.End.Wall, zone)
	start, end = starts[0], ends[0]
	if n.Lasted <= 0 {
		return start, end
	}
	closest := time.Duration(1<<63 - 1)
	for _, from := range starts {
		for _, to := range ends {
			if off := (to.Sub(from) - n.Lasted).Abs(); off < closest {
				closest, start, end = off, from, to
			}
		}
	}
	return start, end
}

func (m Moment) known() time.Time {
	return m.Wall.Add(-time.Duration(*m.Offset) * time.Second).In(time.FixedZone("", *m.Offset))
}

// readings are the moments a clock in a zone showed a time: one, two when the
// clocks went back, or, when they went forward over it, the moment it would have
// been.
func readings(wall time.Time, zone *time.Location) []time.Time {
	var found []time.Time
	for _, around := range []time.Duration{-24 * time.Hour, 24 * time.Hour} {
		_, offset := wall.Add(around).In(zone).Zone()
		at := wall.Add(-time.Duration(offset) * time.Second).In(zone)
		if _, shown := at.Zone(); shown == offset && (len(found) == 0 || !found[0].Equal(at)) {
			found = append(found, at)
		}
	}
	if len(found) == 0 {
		_, before := wall.Add(-24 * time.Hour).In(zone).Zone()
		return []time.Time{wall.Add(-time.Duration(before) * time.Second).In(zone)}
	}
	sort.Slice(found, func(i, j int) bool { return found[i].Before(found[j]) })
	return found
}

// away is the clock a night was recorded on, when it was not home's.
func away(home *time.Location, start, end time.Time) *sleepv1.SourceOffset {
	_, homeStart := start.In(home).Zone()
	_, homeEnd := end.In(home).Zone()
	_, startOffset := start.Zone()
	_, endOffset := end.Zone()
	if startOffset == homeStart && endOffset == homeEnd {
		return nil
	}
	return &sleepv1.SourceOffset{StartSeconds: startOffset, EndSeconds: endOffset}
}

// Missing leaves out the sleeps that are here already, from a phone or an
// earlier file. The same sleep is seldom recorded to the same minute, so any
// that shares more than half of itself with one here counts as here.
func Missing(sleeps []sleepv1.Observation, here []domain.TimeRange) []sleepv1.Observation {
	known := append([]domain.TimeRange(nil), here...)
	sort.Slice(known, func(i, j int) bool { return known[i].Start.UTC.Before(known[j].Start.UTC) })
	missing := make([]sleepv1.Observation, 0, len(sleeps))
	for _, sleep := range sleeps {
		// No sleep is longer than a day, so no earlier one can reach this far.
		first := sort.Search(len(known), func(i int) bool {
			return known[i].Start.UTC.After(sleep.StartAt.Add(-24 * time.Hour))
		})
		found := false
		for i := first; i < len(known) && known[i].Start.UTC.Before(sleep.EndAt) && !found; i++ {
			found = sameSleep(sleep.StartAt, sleep.EndAt, known[i].Start.UTC, known[i].End.UTC)
		}
		if !found {
			missing = append(missing, sleep)
		}
	}
	return missing
}

func sameSleep(start, end, otherStart, otherEnd time.Time) bool {
	from, to := start, end
	if otherStart.After(from) {
		from = otherStart
	}
	if otherEnd.Before(to) {
		to = otherEnd
	}
	return 2*to.Sub(from) > min(end.Sub(start), otherEnd.Sub(otherStart))
}

// distinct keeps one record of each sleep where the files hold two, as when
// they overlap or come in Fitbit's layout and in Google's. The longer one stays:
// the other is often a part of it.
func distinct(sleeps []sleepv1.Observation) []sleepv1.Observation {
	sort.SliceStable(sleeps, func(i, j int) bool { return sleeps[i].StartAt.Before(sleeps[j].StartAt) })
	kept := make([]sleepv1.Observation, 0, len(sleeps))
	for _, sleep := range sleeps {
		if last := len(kept) - 1; last >= 0 && sameSleep(sleep.StartAt, sleep.EndAt, kept[last].StartAt, kept[last].EndAt) {
			if sleep.EndAt.Sub(sleep.StartAt) > kept[last].EndAt.Sub(kept[last].StartAt) {
				kept[last] = sleep
			}
			continue
		}
		kept = append(kept, sleep)
	}
	return kept
}

// sourceID is the same for the same night in another copy of the export, and
// says nothing about it.
func sourceID(source string) string {
	sum := sha256.Sum256([]byte(source))
	return "file-" + hex.EncodeToString(sum[:16])
}
