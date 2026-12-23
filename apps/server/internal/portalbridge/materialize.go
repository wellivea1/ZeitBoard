// Package portalbridge is the owner-side half of the portal boundary. It is
// the only code that holds both a private read model and the portal store, and
// its single job is to narrow the former into the allowlisted snapshot defined
// in docs/portal-design.md section 5.
//
// The portal package itself never imports this one. That direction matters: a
// public handler cannot reach a sleep session by following an import.
package portalbridge

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"non24.app/core/domain"
	"non24.app/core/estimation"
	"non24.app/core/freshness"
	"non24.app/core/medication"
	"non24.app/core/outlook"
	"non24.app/core/presence"
	"non24.app/server/internal/portal"
)

// SleepSource is the private read model, narrowed to the one call
// materialization needs.
type SleepSource interface {
	EffectiveSleepSessions(ctx context.Context) ([]domain.SleepSession, error)
}

// DoseSource is the private read model of doses, narrowed to the one call a
// link that shows skipped doses needs (ADR-0058). It is read only when some
// link has that grant.
type DoseSource interface {
	EffectiveDoses(ctx context.Context) ([]medication.EffectiveEvent, error)
}

// StatusSource is the private read model of the statuses the owner reported
// (ADR-0070). It is read only when some link may show one.
type StatusSource interface {
	ReportedStatuses(ctx context.Context) ([]presence.Report, error)
}

// SnapshotSink is the portal store, narrowed to publication. Nothing here can
// read the portal database back, and nothing in the portal database can be
// used to reach a sleep session.
type SnapshotSink interface {
	PublishSnapshot(ctx context.Context, profileID string, snapshot portal.Snapshot) error
}

// ProfileSource lists the profiles that should hold a fresh snapshot.
type ProfileSource interface {
	ListActiveProfiles(ctx context.Context, now time.Time) ([]portal.Profile, error)
}

type Materializer struct {
	Sleep     SleepSource
	Doses     DoseSource
	Statuses  StatusSource
	Profiles  ProfileSource
	Sink      SnapshotSink
	Estimator estimation.RobustEstimator
	Now       func() time.Time
}

func (m Materializer) now() time.Time {
	if m.Now != nil {
		return m.Now().UTC()
	}
	return time.Now().UTC()
}

func (m Materializer) estimator() estimation.RobustEstimator {
	if m.Estimator.Config.MinimumEpisodes == 0 {
		return estimation.RobustEstimator{}
	}
	return m.Estimator
}

// Preparation is a computed but unpublished materialization: what would cross
// the boundary, who it would be published to, the sleep history behind it, and
// when it stops being trustworthy on its own.
//
// Computing and publishing are separate so the recompute orchestrator can stamp
// the result before it is written (ADR-0033). The stamp is what stops an
// unchanged projection from advertising itself as a fresh one.
type Preparation struct {
	Snapshot portal.Snapshot
	Profiles []portal.Profile
	Sessions []domain.SleepSession

	// ExpiresAt is the earliest instant the published answer could change with
	// no new evidence at all: the freshness verdict, or a skipped dose leaving
	// the page. Zero means nothing further expires by itself.
	ExpiresAt time.Time

	// DoseRecords render every dose logged as skipped, not only the ones a
	// page shows now, so the input fingerprint does not move with the clock
	// and a new skip is published even when the forecast has not changed.
	DoseRecords []string

	// StatusRecord renders the reported status that stands, or nothing, for
	// the same fingerprint: a new report is published though the forecast
	// has not moved.
	StatusRecord string
}

// Prepare computes the projection as of `now` without publishing it.
func (m Materializer) Prepare(ctx context.Context, now time.Time) (Preparation, error) {
	now = now.UTC()
	prep := Preparation{
		Snapshot: portal.Snapshot{
			Version:     now.UnixMilli(),
			GeneratedAt: now,
		},
	}

	// A materializer without a profile source has no consumers, which is a
	// legitimate configuration: Snapshot is used on its own to assert what
	// would cross the boundary, with nothing on the far side of it.
	if m.Profiles != nil {
		profiles, err := m.Profiles.ListActiveProfiles(ctx, now)
		if err != nil {
			return Preparation{}, fmt.Errorf("list portal profiles: %w", err)
		}
		prep.Profiles = profiles
	}

	// Skipped doses do not depend on the forecast, so they are read before
	// anything that can withhold it.
	if m.Doses != nil && showsDoses(prep.Profiles) {
		doses, err := m.Doses.EffectiveDoses(ctx)
		if err != nil {
			return Preparation{}, fmt.Errorf("read doses: %w", err)
		}
		prep.Snapshot.SkippedDoses, prep.DoseRecords, prep.ExpiresAt = skippedDoses(doses, now)
	}

	// A reported status is the owner's word about now. Like the doses it is
	// read before anything that can withhold the forecast, and only a report
	// the owner marked as shared goes any further.
	if m.Statuses != nil && showsStatus(prep.Profiles) {
		reports, err := m.Statuses.ReportedStatuses(ctx)
		if err != nil {
			return Preparation{}, fmt.Errorf("read reported statuses: %w", err)
		}
		if current, ok := presence.Current(reports, now); ok && current.Shared {
			prep.Snapshot.Reported = &portal.ReportedStatus{
				Status: current.Status, ReportedAt: current.ReportedAt.UTC(), ExpiresAt: current.ExpiresAt.UTC(),
			}
			prep.StatusRecord = current.StatusID
			prep.ExpiresAt = earliest(prep.ExpiresAt, current.ExpiresAt.UTC())
		}
	}

	sessions, err := m.Sleep.EffectiveSleepSessions(ctx)
	if err != nil {
		return Preparation{}, fmt.Errorf("read sleep sessions: %w", err)
	}
	prep.Sessions = sessions

	estimate, err := m.estimator().Estimate(ctx, sessions, now)
	if err != nil {
		var refusal *estimation.EstimationRefusal
		if errors.As(err, &refusal) {
			// A typed refusal is a legitimate outcome, not a failure. The
			// refusal code and message stay private: the public surface
			// learns only that no availability can be shown.
			prep.Snapshot.Status = portal.StatusRefused
			return prep, nil
		}
		return Preparation{}, fmt.Errorf("estimate availability: %w", err)
	}

	// The withholding decision is made here, on the age of the evidence,
	// rather than downstream on the age of this snapshot. `GeneratedAt` is
	// when the published content last changed, and materialization runs after
	// *any* accepted sync push — including a task push that says nothing about
	// sleep. Left to the reader, a stale rhythm would keep reading "updated
	// just now".
	policy := freshness.Default()
	inputs := freshnessInputs(estimate, sessions, now)
	prep.ExpiresAt = earliest(prep.ExpiresAt, policy.NextChange(inputs))
	// The page is handed the same two instants, so what it shows turns when
	// the policy says even if nothing republishes. They follow the forecast
	// and not the hour this snapshot was written (ADR-0071).
	prep.Snapshot.CautionAt, prep.Snapshot.WithheldAt = policy.Deadlines(inputs)
	if !policy.Assess(inputs).MayClaimCurrentState() {
		prep.Snapshot.Status = portal.StatusInsufficientData
		return prep, nil
	}

	windows := withCurrentWakingWindow(wakingWindows(estimate), estimate, sessions)
	if len(windows) == 0 {
		prep.Snapshot.Status = portal.StatusInsufficientData
		return prep, nil
	}
	prep.Snapshot.Status = portal.StatusAvailable
	prep.Snapshot.Windows = windows
	prep.Snapshot.HorizonEnd = windows[len(windows)-1].EndAt
	return prep, nil
}

// showsStatus reports whether any link may show a reported status. Without
// one the reports are not read at all.
func showsStatus(profiles []portal.Profile) bool {
	for _, profile := range profiles {
		if profile.Grants.ReportedStatus != portal.StatusGrantNone {
			return true
		}
	}
	return false
}

// reportedFor cuts a reported status down to what one link may show. A
// contact-only link learns that now is not a good time while the owner is
// trying to sleep or has asked not to be disturbed, and nothing else: not
// which of the two, not when it was said, and nothing at all for "awake".
func reportedFor(level string, reported *portal.ReportedStatus) *portal.ReportedStatus {
	if reported == nil {
		return nil
	}
	switch level {
	case portal.StatusGrantFull:
		copied := *reported
		return &copied
	case portal.StatusGrantContact:
		if reported.Status == presence.TryingToSleep || reported.Status == presence.DoNotDisturb {
			return &portal.ReportedStatus{Status: portal.StatusUnavailable, ExpiresAt: reported.ExpiresAt}
		}
	}
	return nil
}

// showsDoses reports whether any link has the skipped-doses grant. Without one
// the doses are not read at all.
func showsDoses(profiles []portal.Profile) bool {
	for _, profile := range profiles {
		if profile.Grants.SkippedDoses {
			return true
		}
	}
	return false
}

// skippedDoses narrows doses to what a link may show: the time and zone of each
// one logged as skipped and not excluded, from the last 72 hours (ADR-0058).
// The medication, its name, the note and every identifier stay here. It also
// renders every such dose for the input fingerprint, and says when the next
// one will leave the page.
func skippedDoses(doses []medication.EffectiveEvent, now time.Time) ([]portal.SkippedDose, []string, time.Time) {
	var (
		shown   []portal.SkippedDose
		records []string
		expires time.Time
	)
	for _, dose := range doses {
		if dose.Excluded || dose.Event.Status != medication.EventSkipped {
			continue
		}
		at := dose.Event.DoseAt.UTC()
		zoneID := dose.Event.ZoneID
		if zoneID == "" {
			zoneID = "UTC"
		}
		records = append(records, "skipped\x1f"+dose.Event.EventID+"\x1f"+strconv.FormatInt(at.UnixNano(), 10)+"\x1f"+zoneID)
		leaves := at.Add(portal.SkippedDoseWindow)
		if !leaves.After(now) {
			continue
		}
		// A dose logged ahead of its time is kept; the page shows it once its
		// time has come.
		shown = append(shown, portal.SkippedDose{At: at, ZoneID: zoneID})
		expires = earliest(expires, leaves)
		if at.After(now) {
			expires = earliest(expires, at)
		}
	}
	return shown, records, expires
}

// earliest is the earlier of two instants, where zero means none.
func earliest(a, b time.Time) time.Time {
	switch {
	case a.IsZero():
		return b
	case b.IsZero() || a.Before(b):
		return a
	default:
		return b
	}
}

// Snapshot computes the allowlisted projection without publishing it, at the
// materializer's own clock. Publication is deliberately not part of it, so the
// boundary can be asserted directly on the value that would cross it.
func (m Materializer) Snapshot(ctx context.Context) (portal.Snapshot, error) {
	prep, err := m.Prepare(ctx, m.now())
	if err != nil {
		return portal.Snapshot{}, err
	}
	return prep.Snapshot, nil
}

// freshnessInputs derives the shared policy's inputs from an estimate and the
// sessions behind it. The freshness reason itself never crosses to the portal;
// a visitor learns only that no availability is shown.
func freshnessInputs(estimate domain.PhaseEstimate, sessions []domain.SleepSession, now time.Time) freshness.Inputs {
	in := freshness.Inputs{Now: now}
	for _, session := range sessions {
		// A record the owner excluded says nothing about where they are now.
		// Counted here, excluding a bad recent record put an old forecast
		// back on the shared page as current.
		if session.Suppressed {
			continue
		}
		for _, interval := range session.Intervals {
			end := interval.Interval.End.UTC
			if end.After(in.LatestSleepEnd) {
				in.LatestSleepEnd = end
			}
			// Prefer when the evidence was recorded over when the sleep
			// occurred: a record entered today about last week's sleep is
			// fresh evidence, and a week-old record of last night's sleep is
			// not. Fall back to the interval itself when provenance is absent.
			recorded := interval.EndEvidence.RecordedAt
			if session.CreatedAt.After(recorded) {
				recorded = session.CreatedAt
			}
			if recorded.IsZero() {
				recorded = end
			}
			if recorded.After(in.NewestEvidence) {
				in.NewestEvidence = recorded
			}
		}
	}
	if len(estimate.PredictedSleepWindows) > 0 {
		in.ExpectedSleepOnset = estimate.PredictedSleepWindows[0].Interval.Start.UTC
		in.ExpectedSleepEnd = estimate.PredictedSleepWindows[0].Interval.End.UTC
	}
	return in
}

// wakingWindows narrows predicted waking availability to instants and a zone.
// Window IDs, estimate IDs, confidence levels, explanations, and every input
// session ID are dropped here; confidence in particular is withheld because
// ADR-0022 measured the buckets inverted (High 0.61 hit rate below Medium
// 0.81), so publishing a label would misinform a visitor.
//
// Nothing here depends on the current instant. Windows used to be filtered and
// clipped against `now` at this point, which made the stored snapshot a function
// of the moment it was written and so impossible to compare against the next
// one. Both rules now live where they belong — at render, in portal.BuildView
// and the availability DTO — where they keep working as time passes instead of
// being correct only at the instant of materialization.
//
// Each window is published without the parts a predicted sleep window also
// covers. The estimator's windows are envelopes: a waking one opens before the
// sleep before it is sure to have ended, and closes after the next may have
// begun. Published whole, the page said "Likely awake right now" through
// hours the owner's own Home draws as uncertain. What is left is the time the
// model places outside every sleep envelope, as Home's outlook reads it.
func wakingWindows(estimate domain.PhaseEstimate) []portal.Window {
	windows := make([]portal.Window, 0, len(estimate.PredictedWakingWindows))
	forecastEnd := outlook.ForecastEnd(estimate)
	for _, window := range estimate.PredictedWakingWindows {
		interval := window.Interval
		if interval.End.UTC.After(forecastEnd) {
			interval.End.UTC = forecastEnd
		}
		zoneID := interval.Start.ZoneID
		if zoneID == "" {
			zoneID = "UTC"
		}
		for _, clear := range outsideSleep(interval.Start.UTC.UTC(), interval.End.UTC.UTC(), estimate.PredictedSleepWindows) {
			windows = append(windows, portal.Window{StartAt: clear[0], EndAt: clear[1], ZoneID: zoneID})
		}
	}
	return windows
}

// outsideSleep is the part of [start, end) no predicted sleep window covers,
// as stretches in order.
func outsideSleep(start, end time.Time, sleep []domain.AvailabilityWindow) [][2]time.Time {
	clear := [][2]time.Time{{start, end}}
	for _, window := range sleep {
		from, to := window.Interval.Start.UTC.UTC(), window.Interval.End.UTC.UTC()
		if !to.After(from) {
			continue
		}
		var next [][2]time.Time
		for _, stretch := range clear {
			if !to.After(stretch[0]) || !from.Before(stretch[1]) {
				next = append(next, stretch)
				continue
			}
			if from.After(stretch[0]) {
				next = append(next, [2]time.Time{stretch[0], from})
			}
			if to.Before(stretch[1]) {
				next = append(next, [2]time.Time{to, stretch[1]})
			}
		}
		clear = next
	}
	kept := clear[:0]
	for _, stretch := range clear {
		if stretch[1].After(stretch[0]) {
			kept = append(kept, stretch)
		}
	}
	return kept
}

// withCurrentWakingWindow adds the waking period already under way. The
// estimator forecasts waking windows only after each predicted sleep, so on
// its own the page would say "not awake right now" for the whole of every
// day the owner is awake, and "Likely waking windows" would begin tomorrow.
//
// The period runs from the observed wake at the end of the newest sleep the
// estimate used to the earliest likely start of the next one. Its start is a
// record, not a forecast; its end is the conservative bound, so the page stops
// calling the owner awake as soon as sleep could have begun. Whether now falls
// inside it is decided at render time, like every other window.
func withCurrentWakingWindow(windows []portal.Window, estimate domain.PhaseEstimate, sessions []domain.SleepSession) []portal.Window {
	if len(estimate.InputSessionIDs) == 0 || len(estimate.PredictedSleepWindows) == 0 {
		return windows
	}
	newest := estimate.InputSessionIDs[len(estimate.InputSessionIDs)-1]
	var wake domain.ZonedInstant
	for _, session := range sessions {
		if session.ID == newest && len(session.Intervals) > 0 {
			wake = session.Intervals[len(session.Intervals)-1].Interval.End
		}
	}
	nextSleep := estimate.PredictedSleepWindows[0].Interval.Start
	if wake.UTC.IsZero() || !nextSleep.UTC.After(wake.UTC) {
		return windows
	}
	zoneID := nextSleep.ZoneID
	if zoneID == "" {
		zoneID = "UTC"
	}
	current := portal.Window{StartAt: wake.UTC.UTC(), EndAt: nextSleep.UTC.UTC(), ZoneID: zoneID}
	return append([]portal.Window{current}, windows...)
}

// Publish writes a prepared projection to every profile it was prepared for.
// The snapshot must already carry the stamp it is to be published under, so
// that repeating a publication rewrites the same answer rather than announcing
// a new one.
func (m Materializer) Publish(ctx context.Context, prep Preparation) error {
	for _, profile := range prep.Profiles {
		published := prep.Snapshot
		// Doses go only to a link that shows them; every other link's snapshot
		// is exactly what it was before there were doses to show.
		published.DosesShared = profile.Grants.SkippedDoses
		if !published.DosesShared {
			published.SkippedDoses = nil
		}
		// Each link gets as much of a reported status as its owner chose,
		// and a link they did not choose for gets none.
		published.Reported = reportedFor(profile.Grants.ReportedStatus, prep.Snapshot.Reported)
		if !profile.Grants.WakingWindows {
			// A link without the windows grant still gets a row so the page
			// can render an honest "not shared" state rather than 404.
			published.Windows = nil
			published.HorizonEnd = time.Time{}
			published.Status = portal.StatusInsufficientData
		}
		if err := m.Sink.PublishSnapshot(ctx, profile.ID, published); err != nil {
			return fmt.Errorf("publish portal snapshot: %w", err)
		}
	}
	return nil
}
