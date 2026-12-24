package sleepfile

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"non24.app/core/domain"
	"non24.app/core/sleepv1"
)

// ownNights is the sleep ZeitBoard itself writes: what Settings exports, with
// the corrections beside the nights, or a plain list of nights.
type ownNights struct {
	SchemaVersion  string            `json:"schema_version"`
	Observations   []json.RawMessage `json:"observations"`
	ObservationSet *struct {
		Observations []json.RawMessage `json:"observations"`
	} `json:"observation_set"`
	CorrectionSet *struct {
		Corrections []json.RawMessage `json:"corrections"`
	} `json:"correction_set"`
}

// readOwn reads the nights as they stood when they were written: with the
// owner's corrections made, and without what was left out.
func (f *File) readOwn(name string, data []byte) error {
	var written ownNights
	if err := json.Unmarshal(data, &written); err != nil {
		return ErrNoSleep
	}
	raw := written.Observations
	if written.ObservationSet != nil {
		raw = written.ObservationSet.Observations
	}
	if written.SchemaVersion != "v1" || raw == nil {
		return ErrNoSleep
	}
	corrections := map[string][]sleepv1.Correction{}
	if written.CorrectionSet != nil {
		for _, value := range written.CorrectionSet.Corrections {
			// One that cannot be read leaves its night as it was recorded.
			if correction, err := sleepv1.DecodeCorrection(value); err == nil {
				corrections[correction.TargetObservationID] = append(corrections[correction.TargetObservationID], correction)
			}
		}
	}
	for i, value := range raw {
		where := fmt.Sprintf("%s, %d", name, i+1)
		night, left, err := ownNight(value, corrections)
		switch {
		case err != nil:
			f.Unread = append(f.Unread, Unread{Where: where, Why: "It is not written as ZeitBoard knows it."})
		case !left:
			night.Where = where
			f.add(night)
		}
	}
	f.Layout = LayoutZeitBoard
	return nil
}

// ownNight is one of them, or that it was left out of the forecast.
func ownNight(value json.RawMessage, corrections map[string][]sleepv1.Correction) (night Night, left bool, err error) {
	observation, err := sleepv1.DecodeObservation(value)
	if err != nil {
		return Night{}, false, err
	}
	sessions, err := sleepv1.Fold([]sleepv1.Observation{observation}, corrections[observation.ObservationID])
	if errors.Is(err, sleepv1.ErrCorrectionReviewRequired) {
		sessions, err = sleepv1.Fold([]sleepv1.Observation{observation}, nil)
	}
	if err != nil {
		return Night{}, false, err
	}
	session := sessions[0]
	if session.Suppressed {
		return Night{}, true, nil
	}
	interval := session.Intervals[0].Interval
	night = Night{Nap: session.EffectiveClassification() == domain.SleepClassificationNap, source: "zeitboard|" + observation.ObservationID}
	if observation.Provenance.SourceRecordID != "" {
		night.source = observation.Provenance.SourceRecordID
	}
	if night.Start, err = ownMoment(interval.Start, observation.SourceOffset, true); err != nil {
		return Night{}, false, err
	}
	night.End, err = ownMoment(interval.End, observation.SourceOffset, false)
	return night, false, err
}

func ownMoment(at domain.ZonedInstant, away *sleepv1.SourceOffset, start bool) (Moment, error) {
	local, err := at.InLocation()
	if err != nil {
		return Moment{}, err
	}
	_, offset := local.Zone()
	if away != nil {
		offset = away.EndSeconds
		if start {
			offset = away.StartSeconds
		}
	}
	return Moment{Wall: at.UTC.Add(time.Duration(offset) * time.Second), Offset: &offset}, nil
}
