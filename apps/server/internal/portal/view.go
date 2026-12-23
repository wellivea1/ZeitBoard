package portal

import (
	"fmt"
	"math"
	"sort"
	"time"
)

// Freshness thresholds from docs/portal-design.md section 1, for a snapshot
// published without deadlines of its own: past StaleAfter the page says so,
// and past UnavailableAfter it stops making a current-state claim entirely
// rather than presenting an old "awake now". A snapshot made from the shared
// freshness policy carries its own two instants, which follow the forecast
// (ADR-0071), and the page keeps to those.
const (
	StaleAfter       = 6 * time.Hour
	UnavailableAfter = 24 * time.Hour
)

// Qualifier is required on every availability view. The numbers are measured on
// real nights (ADR-0084): over the three days the page shows, a sleep begins one
// to one and a half hours from the middle of its forecast typically, and more
// than two and a half to four one time in ten.
const Qualifier = "This is an estimate from recent patterns. It is often off by an hour or two, and sometimes more."

// NoticeNotMedical keeps the public surface's purpose unambiguous.
const NoticeNotMedical = "This page only shows when someone is likely to be available. It is not medical information, and says nothing about their health."

// NoticeWithDoses replaces it on a link that also shows doses logged as
// skipped (ADR-0058). That page cannot claim to hold no medical information,
// so it says what else it shows, and still claims nothing about a condition.
const NoticeWithDoses = "This page shows when someone is likely to be available and, by their own choice, when they logged a dose as skipped. It is not medical advice, and does not say what the dose was or what it is for."

// AvailabilityView is the rendered form of a Snapshot. Every string here is
// derived from the allowlisted snapshot; none of it reaches back into private
// data.
type AvailabilityView struct {
	Headline    string
	Detail      string
	Freshness   string
	Qualifier   string
	Notice      string
	Windows     []WindowView
	LikelyAwake bool
	Stale       bool
	Unavailable bool
	ZoneLabel   string

	// ZoneIDInput is the raw IANA zone the request form submits, so a
	// visitor's chosen times are interpreted in the same zone the windows are
	// displayed in rather than silently in UTC.
	ZoneIDInput string

	// Figure draws the same windows as a picture: a row per day from local
	// midnight. It adds nothing the window list does not already say.
	Figure []FigureDay

	// Doses are the doses logged as skipped, on a link that shows them
	// (ADR-0058). They do not depend on the forecast, so they are shown
	// whatever it says.
	Doses DosesView

	// Reported is the status the owner reported, when the link may show one
	// and one stands. It leads the page.
	Reported *ReportedView
}

// ReportedView is a status the owner reported, in the page's words. It
// leads the page, above the forecast, and is marked as the owner's own word.
type ReportedView struct {
	Headline string
	Detail   string
}

// buildReported words the reported status that stands at now, or nothing.
// It is read against the clock here, when the page is drawn, so a status
// lapses on the page at the minute it was set to, with nobody refreshing
// anything on the owner's side.
func buildReported(snapshot Snapshot, now time.Time) *ReportedView {
	reported := snapshot.Reported
	if reported == nil || !reported.ExpiresAt.After(now) || reported.ReportedAt.After(now) {
		return nil
	}
	said := "They said so " + describeAgo(now.Sub(reported.ReportedAt)) + "."
	switch reported.Status {
	case presenceTryingToSleep:
		return &ReportedView{Headline: "Trying to sleep", Detail: said + " This is what they reported, not a forecast."}
	case presenceAwake:
		return &ReportedView{Headline: "Awake", Detail: said + " Being awake does not mean being free to answer."}
	case presenceDoNotDisturb:
		return &ReportedView{Headline: "Do not disturb", Detail: "They asked not to be disturbed " + describeAgo(now.Sub(reported.ReportedAt)) + "."}
	case StatusUnavailable:
		return &ReportedView{Headline: "Not a good time right now", Detail: "They have asked not to be contacted for now."}
	default:
		return nil
	}
}

// describeAgo says how long ago something was said, to the minute, then the
// hour: "just now", "12 minutes ago", "3 hours ago".
func describeAgo(age time.Duration) string {
	switch minutes := int(age.Minutes()); {
	case minutes < 1:
		return "just now"
	case minutes == 1:
		return "a minute ago"
	case minutes < 60:
		return fmt.Sprintf("%d minutes ago", minutes)
	case minutes < 120:
		return "an hour ago"
	default:
		return fmt.Sprintf("%d hours ago", minutes/60)
	}
}

// DosesView is what a link with the skipped-doses grant shows.
type DosesView struct {
	Shared bool
	Items  []DoseView
}

// DoseView is one dose logged as skipped, written in the zone it was logged
// in: "Yesterday" and "9:05 PM".
type DoseView struct {
	DayLabel  string
	TimeLabel string
}

// FigureWidth is the figure's own coordinate width. Positions are computed
// here on that scale, so the template writes numbers into SVG attributes and
// never a style, which the portal's content-security policy forbids.
const FigureWidth = 240.0

const figureDays = 3

// FigureBeyond reports whether the figure shades any time past the estimate,
// so the legend explains the shading only when there is some.
func (v AvailabilityView) FigureBeyond() bool {
	for _, day := range v.Figure {
		if day.HasBeyond {
			return true
		}
	}
	return false
}

// FigureDay is one row of the figure: a civil day in the display zone.
type FigureDay struct {
	Label string
	Bands []FigureBand
	// Now is where the present falls on today's row.
	HasNow bool
	Now    float64
	// Beyond is where the estimate stops on this row, if it stops here or
	// earlier; the rest of the row is shaded rather than read as empty.
	HasBeyond   bool
	Beyond      float64
	BeyondWidth float64
}

// FigureBand is one likely waking window, or the part of it on this day.
type FigureBand struct {
	X     float64
	Width float64
}

type WindowView struct {
	DayLabel   string
	RangeLabel string
	Current    bool
}

// BuildView classifies a snapshot for display. It is the single place the
// stale and unavailable rules are implemented, so the no-script page and any
// later live layer cannot drift apart.
func BuildView(snapshot Snapshot, now time.Time) AvailabilityView {
	view := AvailabilityView{
		Qualifier:   Qualifier,
		Notice:      NoticeNotMedical,
		ZoneIDInput: "UTC",
	}
	if len(snapshot.Windows) > 0 && snapshot.Windows[0].ZoneID != "" {
		view.ZoneIDInput = snapshot.Windows[0].ZoneID
	}
	now = now.UTC()
	view.Doses = buildDoses(snapshot, now)
	// A reported status does not depend on the forecast, so it is set before
	// the rules that withhold the forecast: old sleep records are no reason to
	// hide what the owner said ten minutes ago.
	view.Reported = buildReported(snapshot, now)
	if view.Doses.Shared {
		view.Notice = NoticeWithDoses
	}

	if snapshot.GeneratedAt.IsZero() {
		view.Unavailable = true
		view.Headline = "Availability is not being shared right now"
		view.Detail = "This link is working, but there is no availability to show yet."
		view.Freshness = "No update has been published yet."
		return view
	}

	age := now.Sub(snapshot.GeneratedAt)
	view.Freshness = describeFreshness(age)

	switch {
	case snapshot.Status == StatusRefused:
		view.Unavailable = true
		view.Headline = "Availability cannot be estimated right now"
		view.Detail = "There is not enough to go by just now. You can still reach out and agree on a time directly."
		return view
	case snapshot.Status == StatusInsufficientData || len(snapshot.Windows) == 0:
		view.Unavailable = true
		// Nothing here is the link's doing: the grant stands, and the evidence
		// is too old or too thin to claim a current state. Saying "this link
		// does not show" sent the owner to check permissions that were fine.
		view.Headline = "When they are likely awake is not known right now"
		view.Detail = "This link is working. You can still reach out and agree on a time directly."
		return view
	case snapshot.withheld(now):
		view.Unavailable = true
		view.Headline = "This availability is out of date"
		view.Detail = "The last update is too old to go by, so it is not shown."
		return view
	}

	view.Stale = snapshot.cautionDue(now)
	location := windowLocation(snapshot.Windows[0].ZoneID)
	view.ZoneLabel = zoneLabel(snapshot.Windows[0].ZoneID, now.In(location))

	upcoming := make([]WindowView, 0, len(snapshot.Windows))
	for _, window := range snapshot.Windows {
		if !window.EndAt.After(now) {
			continue
		}
		current := !window.StartAt.After(now) && window.EndAt.After(now)
		if current {
			view.LikelyAwake = true
		}
		start, end := writtenWindow(window)
		shown := WindowView{DayLabel: describeDay(start, now, location), RangeLabel: describeRange(start, end, location)}
		if current {
			// Already under way, a window says only when it ends: its start is
			// past, which a visitor cannot use. This runs at render rather than
			// at materialization, where it was only correct for the instant the
			// snapshot happened to be written.
			if !end.After(now) {
				end = window.EndAt
			}
			shown = WindowView{DayLabel: describeDay(now, now, location), RangeLabel: describeEnd(now, end, location), Current: true}
		}
		upcoming = append(upcoming, shown)
	}
	view.Windows = upcoming
	view.Figure = buildFigure(snapshot.Windows, snapshot.HorizonEnd, now, location)

	switch {
	case view.LikelyAwake:
		view.Headline = "Likely awake right now"
		// Awake is all the records can say. Whether this is a good time to call
		// is the owner's to say, and nothing here knows it.
		view.Detail = "Based on recent sleep records. Being awake does not mean being free to answer."
	case len(upcoming) > 0:
		view.Headline = "Likely not awake right now"
		view.Detail = fmt.Sprintf("They are next likely to be awake %s.", lowerFirst(upcoming[0].DayLabel)+" from "+startOnly(snapshot.Windows, now, location))
	default:
		view.Unavailable = true
		view.Headline = "Availability is not being shared right now"
		view.Detail = "There is nothing to show yet."
	}

	if view.Stale {
		view.Detail += " This has not been updated for a while, so take it with care."
	}
	return view
}

// buildDoses lists the doses logged as skipped in the window a link shows,
// newest first. A dose older than that is dropped here, at render, so the page
// is right however long ago the snapshot was written.
func buildDoses(snapshot Snapshot, now time.Time) DosesView {
	view := DosesView{Shared: snapshot.DosesShared}
	if !snapshot.DosesShared {
		return view
	}
	shown := make([]SkippedDose, 0, len(snapshot.SkippedDoses))
	for _, dose := range snapshot.SkippedDoses {
		if dose.At.After(now) || now.Sub(dose.At) >= SkippedDoseWindow {
			continue
		}
		shown = append(shown, dose)
	}
	sort.SliceStable(shown, func(i, j int) bool { return shown[i].At.After(shown[j].At) })
	for _, dose := range shown {
		location := windowLocation(dose.ZoneID)
		view.Items = append(view.Items, DoseView{
			DayLabel:  describePastDay(dose.At, now, location),
			TimeLabel: formatClock(dose.At.In(location)),
		})
	}
	return view
}

// describePastDay names a day already begun: "Today", "Yesterday", or the date.
func describePastDay(value, now time.Time, location *time.Location) string {
	switch daysBetween(value.In(location), now.In(location)) {
	case 0:
		return "Today"
	case 1:
		return "Yesterday"
	default:
		return value.In(location).Format("Mon, Jan 2")
	}
}

// nextChange is the next instant the page's claim changes with no new
// estimate: a window opening or closing, the estimate turning stale or
// unavailable, or a skipped dose leaving the page. An open page refreshes
// itself then.
func nextChange(snapshot Snapshot, now time.Time) time.Time {
	var next time.Time
	consider := func(at time.Time) {
		if at.After(now) && (next.IsZero() || at.Before(next)) {
			next = at
		}
	}
	for _, window := range snapshot.Windows {
		consider(window.StartAt)
		consider(window.EndAt)
	}
	cautionAt, withheldAt := snapshot.deadlines()
	consider(cautionAt)
	consider(withheldAt)
	if snapshot.DosesShared {
		for _, dose := range snapshot.SkippedDoses {
			consider(dose.At.Add(SkippedDoseWindow))
		}
	}
	if snapshot.Reported != nil {
		consider(snapshot.Reported.ExpiresAt)
	}
	return next
}

// buildFigure lays the windows on three civil days from local midnight. A
// window is drawn from now at the earliest, like the list: the page never
// implies knowledge about a past the visitor cannot use. Days that are 23 or
// 25 hours long across a clock change keep their true proportions.
func buildFigure(windows []Window, horizon, now time.Time, location *time.Location) []FigureDay {
	local := now.In(location)
	midnight := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, location)
	position := func(at, dayStart time.Time, length time.Duration) float64 {
		return math.Round(float64(at.Sub(dayStart))/float64(length)*FigureWidth*100) / 100
	}
	days := make([]FigureDay, 0, figureDays)
	for index := 0; index < figureDays; index++ {
		start := midnight.AddDate(0, 0, index)
		end := midnight.AddDate(0, 0, index+1)
		length := end.Sub(start)
		day := FigureDay{Label: describeDay(start, now, location)}
		for _, window := range windows {
			from := latest(window.StartAt, now, start)
			to := window.EndAt
			if to.After(end) {
				to = end
			}
			if !to.After(from) {
				continue
			}
			x := position(from, start, length)
			day.Bands = append(day.Bands, FigureBand{X: x, Width: math.Max(0.5, position(to, start, length)-x)})
		}
		if index == 0 {
			day.HasNow, day.Now = true, position(now, start, length)
		}
		if !horizon.IsZero() && horizon.Before(end) {
			day.HasBeyond = true
			day.Beyond = math.Max(0, position(horizon, start, length))
			day.BeyondWidth = FigureWidth - day.Beyond
		}
		days = append(days, day)
	}
	return days
}

func latest(values ...time.Time) time.Time {
	result := values[0]
	for _, value := range values[1:] {
		if value.After(result) {
			result = value
		}
	}
	return result
}

func windowLocation(zoneID string) *time.Location {
	if zoneID == "" {
		return time.UTC
	}
	location, err := time.LoadLocation(zoneID)
	if err != nil {
		return time.UTC
	}
	return location
}

func zoneLabel(zoneID string, local time.Time) string {
	abbreviation := local.Format("MST")
	if zoneID == "" {
		return abbreviation
	}
	return fmt.Sprintf("%s (%s)", abbreviation, zoneID)
}

func startOnly(windows []Window, now time.Time, location *time.Location) string {
	for _, window := range windows {
		if window.EndAt.After(now) && window.StartAt.After(now) {
			start, _ := writtenWindow(window)
			return formatClock(start.In(location))
		}
	}
	return "an unknown time"
}

// describeWhen says how long ago something happened, in words that need no
// time zone: a thread's reader may be anywhere.
func describeWhen(at, now time.Time) string {
	age := now.Sub(at)
	switch {
	case age < time.Minute:
		return "just now"
	case age < time.Hour:
		minutes := int(age / time.Minute)
		if minutes == 1 {
			return "a minute ago"
		}
		return fmt.Sprintf("%d minutes ago", minutes)
	case age < 24*time.Hour:
		hours := int(age / time.Hour)
		if hours == 1 {
			return "an hour ago"
		}
		return fmt.Sprintf("%d hours ago", hours)
	default:
		days := int(age / (24 * time.Hour))
		if days == 1 {
			return "yesterday"
		}
		return fmt.Sprintf("%d days ago", days)
	}
}

func describeDay(value time.Time, now time.Time, location *time.Location) string {
	local := value.In(location)
	today := now.In(location)
	switch daysBetween(today, local) {
	case 0:
		return "Today"
	case 1:
		return "Tomorrow"
	default:
		return local.Format("Mon, Jan 2")
	}
}

func daysBetween(from, to time.Time) int {
	fromDay := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, from.Location())
	toDay := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, to.Location())
	return int(toDay.Sub(fromDay).Hours() / 24)
}

// forecastStep is how finely the page writes the forecast's times. To the
// minute, they would claim the exactness the page goes on to deny.
const forecastStep = 15 * time.Minute

// writtenWindow is when a window is written as starting and ending: at the
// quarter hours inside it, so the page never offers waking time the forecast
// does not. One too short to hold two of them is written as it is.
func writtenWindow(window Window) (start, end time.Time) {
	start = window.StartAt.Add(forecastStep - 1).Truncate(forecastStep)
	end = window.EndAt.Truncate(forecastStep)
	if !end.After(start) {
		return window.StartAt, window.EndAt
	}
	return start, end
}

// describeEnd is the end of what is already under way: "Until 5:00 PM", or
// "Until 1:00 AM on Thu, Dec 24".
func describeEnd(now, end time.Time, location *time.Location) string {
	localEnd := end.In(location)
	if daysBetween(now.In(location), localEnd) == 0 {
		return "Until " + formatClock(localEnd)
	}
	return "Until " + formatClock(localEnd) + " on " + localEnd.Format("Mon, Jan 2")
}

func describeRange(start, end time.Time, location *time.Location) string {
	localStart := start.In(location)
	localEnd := end.In(location)
	if daysBetween(localStart, localEnd) == 0 {
		return fmt.Sprintf("%s to %s", formatClock(localStart), formatClock(localEnd))
	}
	return fmt.Sprintf("%s to %s on %s", formatClock(localStart), formatClock(localEnd), localEnd.Format("Mon, Jan 2"))
}

func formatClock(value time.Time) string {
	return value.Format("3:04 PM")
}

func describeFreshness(age time.Duration) string {
	switch {
	case age < 0:
		return "Updated just now."
	case age < 2*time.Minute:
		return "Updated just now."
	case age < time.Hour:
		return fmt.Sprintf("Updated %d minutes ago.", int(age.Minutes()))
	case age < 2*time.Hour:
		return "Updated about an hour ago."
	case age < 48*time.Hour:
		return fmt.Sprintf("Updated about %d hours ago.", int(age.Hours()))
	default:
		return fmt.Sprintf("Last updated %d days ago.", int(age.Hours()/24))
	}
}

func lowerFirst(value string) string {
	if value == "" {
		return value
	}
	if value[0] >= 'A' && value[0] <= 'Z' {
		return string(value[0]+('a'-'A')) + value[1:]
	}
	return value
}
