package main

import (
	"fmt"
	"html/template"
	"math"
	"strings"
)

type medicationReportHTMLMonth struct {
	Label string
	Rows  []MedicationClinicalActogramRowDTO
}

// An hour label on the chart's axis, placed on the same 240-unit scale as the
// rows so it sits over its rule.
type medicationReportHTMLTick struct {
	X      float64
	Anchor string
	Label  string
}

type medicationReportHTMLDriftPoint struct {
	Day        string
	OnsetLabel string
	Source     string
	X          float64
	ObservedY  float64
	FitY       float64
	BandLowY   float64
	BandHighY  float64
}

type medicationReportHTMLDriftSegment struct {
	X1 float64
	Y1 float64
	X2 float64
	Y2 float64
}

type medicationReportHTMLView struct {
	Report MedicationClinicalReportDTO
	// Double is the 48-hour orientation. TextRows describe each day once:
	// the repeated right half of a double-plot row is left out.
	Double           bool
	TextRows         []MedicationClinicalActogramRowDTO
	Ticks            []medicationReportHTMLTick
	Months           []medicationReportHTMLMonth
	DriftPoints      []medicationReportHTMLDriftPoint
	ObservedSegments []medicationReportHTMLDriftSegment
	FitSegments      []medicationReportHTMLDriftSegment
	DriftBand        string
}

func renderMedicationClinicalReportHTML(report MedicationClinicalReportDTO) (string, error) {
	view := medicationReportHTMLView{
		Report:   report,
		Double:   report.Actogram.Orientation == medicationReportDoublePlot,
		TextRows: medicationReportTextRows(report.Actogram.Rows),
		Ticks:    medicationReportHTMLTicks(report.Actogram.AxisLabels),
		Months:   medicationReportHTMLMonths(report.Actogram.Rows),
	}
	view.DriftPoints, view.ObservedSegments, view.FitSegments, view.DriftBand = medicationReportHTMLDrift(report.Drift)
	tmpl, err := template.New("clinician-report").Funcs(template.FuncMap{
		// The chart is drawn in shares of its own width, as the rules behind it
		// are, so a bar and the hour it reaches meet at any page size.
		"chartX": func(percent float64) float64 { return math.Round(percent*100) / 100 },
		"chartW": func(percent float64) float64 { return math.Max(0.3, math.Round(percent*100)/100) },
		// A sleep is drawn as a bar; everything else in the chart is a line.
		"isSleep": func(kind string) bool { return kind == "forecast" || strings.HasPrefix(kind, "sleep_") },
		"title": func(value string) string {
			if value == "" {
				return ""
			}
			return strings.ToUpper(value[:1]) + value[1:]
		},
	}).Parse(medicationClinicalReportTemplate)
	if err != nil {
		return "", err
	}
	var output strings.Builder
	if err := tmpl.Execute(&output, view); err != nil {
		return "", err
	}
	return strings.TrimSpace(output.String()), nil
}

func medicationReportHTMLTicks(labels []string) []medicationReportHTMLTick {
	ticks := make([]medicationReportHTMLTick, 0, len(labels))
	for index, label := range labels {
		anchor := "middle"
		switch index {
		case 0:
			anchor = "start"
		case len(labels) - 1:
			anchor = "end"
		}
		x := 0.0
		if len(labels) > 1 {
			x = math.Round(float64(index)/float64(len(labels)-1)*100*100) / 100
		}
		ticks = append(ticks, medicationReportHTMLTick{X: x, Anchor: anchor, Label: label})
	}
	return ticks
}

func medicationReportTextRows(rows []MedicationClinicalActogramRowDTO) []MedicationClinicalActogramRowDTO {
	result := make([]MedicationClinicalActogramRowDTO, 0, len(rows))
	for _, row := range rows {
		sleep := make([]MedicationClinicalSleepSegmentDTO, 0, len(row.Sleep))
		for _, segment := range row.Sleep {
			if !segment.Repeat {
				sleep = append(sleep, segment)
			}
		}
		annotations := make([]MedicationClinicalAnnotationDTO, 0, len(row.Annotations))
		for _, annotation := range row.Annotations {
			if !annotation.Repeat {
				annotations = append(annotations, annotation)
			}
		}
		row.Sleep, row.Annotations = sleep, annotations
		result = append(result, row)
	}
	return result
}

func medicationReportHTMLMonths(rows []MedicationClinicalActogramRowDTO) []medicationReportHTMLMonth {
	months := make([]medicationReportHTMLMonth, 0)
	for _, row := range rows {
		if row.MonthLabel != "" || len(months) == 0 {
			label := row.MonthLabel
			if label == "" {
				label = row.CivilDate[:7]
			}
			months = append(months, medicationReportHTMLMonth{Label: label, Rows: []MedicationClinicalActogramRowDTO{}})
		}
		months[len(months)-1].Rows = append(months[len(months)-1].Rows, row)
	}
	return months
}

func medicationReportHTMLDrift(drift MedicationClinicalDriftDTO) ([]medicationReportHTMLDriftPoint, []medicationReportHTMLDriftSegment, []medicationReportHTMLDriftSegment, string) {
	if len(drift.Points) == 0 || drift.YMaxHour <= drift.YMinHour {
		return []medicationReportHTMLDriftPoint{}, []medicationReportHTMLDriftSegment{}, []medicationReportHTMLDriftSegment{}, ""
	}
	points := make([]medicationReportHTMLDriftPoint, 0, len(drift.Points))
	mapY := func(value float64) float64 {
		return 160 - ((value-drift.YMinHour)/(drift.YMaxHour-drift.YMinHour))*140
	}
	for index, point := range drift.Points {
		x := 20.0
		if len(drift.Points) > 1 {
			x += float64(index) / float64(len(drift.Points)-1) * 680
		}
		points = append(points, medicationReportHTMLDriftPoint{
			Day: point.Day, OnsetLabel: point.OnsetLabel, Source: point.Source,
			X: math.Round(x*100) / 100, ObservedY: math.Round(mapY(point.OnsetHour)*100) / 100, FitY: math.Round(mapY(point.FitHour)*100) / 100,
			BandLowY: math.Round(mapY(point.BandLowHour)*100) / 100, BandHighY: math.Round(mapY(point.BandHighHour)*100) / 100,
		})
	}
	bandParts := make([]string, 0, len(points)*2)
	for _, point := range points {
		bandParts = append(bandParts, fmt.Sprintf("%.2f,%.2f", point.X, point.BandHighY))
	}
	for index := len(points) - 1; index >= 0; index-- {
		bandParts = append(bandParts, fmt.Sprintf("%.2f,%.2f", points[index].X, points[index].BandLowY))
	}
	observed := make([]medicationReportHTMLDriftSegment, 0, len(points)-1)
	fit := make([]medicationReportHTMLDriftSegment, 0, len(points)-1)
	for index := 1; index < len(points); index++ {
		observed = append(observed, medicationReportHTMLDriftSegment{X1: points[index-1].X, Y1: points[index-1].ObservedY, X2: points[index].X, Y2: points[index].ObservedY})
		fit = append(fit, medicationReportHTMLDriftSegment{X1: points[index-1].X, Y1: points[index-1].FitY, X2: points[index].X, Y2: points[index].FitY})
	}
	return points, observed, fit, strings.Join(bandParts, " ")
}

const medicationClinicalReportTemplate = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src data:">
  <title>Sleep and medication report</title>
  <style>
    :root { color-scheme: light; font-family: Inter, "Segoe UI", Arial, sans-serif; color: #17211c; background: #fff; }
    * { box-sizing: border-box; }
    body { margin: 0; font-size: 10pt; line-height: 1.35; }
    main { max-width: 11in; margin: 0 auto; padding: .35in; }
    h1, h2, h3, p { margin-top: 0; }
    h1 { margin-bottom: 4pt; font-size: 20pt; letter-spacing: -.02em; }
    h2 { margin-bottom: 8pt; padding-bottom: 4pt; border-bottom: 1.5pt solid #233f34; font-size: 13pt; }
    h3 { margin: 10pt 0 4pt; font-size: 10.5pt; }
    .report-meta { display: grid; grid-template-columns: repeat(4, 1fr); margin: 12pt 0; border-top: 1pt solid #819188; border-bottom: 1pt solid #819188; }
    .report-meta div { padding: 6pt 8pt; border-right: 1pt solid #d4dbd7; }
    .report-meta div:last-child { border-right: 0; }
    .report-meta dt { color: #58665f; font-size: 7.5pt; font-weight: 700; letter-spacing: .06em; text-transform: uppercase; }
    .report-meta dd { margin: 2pt 0 0; font-weight: 650; }
    .notice { margin: 10pt 0; padding: 7pt 9pt; border-left: 3pt solid #365d4c; background: #f2f5f3; }
    .redactions { margin: 0; padding-left: 16pt; columns: 2; }
    .month { break-before: page; page-break-before: always; break-after: page; page-break-after: always; }
    .month:last-child { break-after: auto; page-break-after: auto; }
    .month-heading { display: flex; align-items: baseline; justify-content: space-between; margin-bottom: 4pt; }
    .month-heading h2 { flex: 1; margin: 0; }
    .axis { display: grid; grid-template-columns: 48pt 1fr; align-items: end; margin: 3pt 0; color: #5b6862; font-size: 7pt; }
    .axis svg.ticks { height: 8pt; }
    .axis text { fill: #5b6862; font-size: 7pt; }
    .actogram-row { display: grid; grid-template-columns: 48pt 1fr; min-height: 13pt; border-top: .5pt solid #d8ddda; break-inside: avoid; }
    .actogram-row.weekend { background: #f4f6f5; }
    .actogram-row .date { padding: 1.5pt 4pt; font-size: 7.2pt; font-variant-numeric: tabular-nums; }
    .actogram-row .track { border-left: .5pt solid #9ba7a1; background-image: linear-gradient(to right, transparent calc(25% - .75pt), #d9dfdc calc(25% - .75pt), #d9dfdc 25%, transparent 25%, transparent calc(50% - .75pt), #d9dfdc calc(50% - .75pt), #d9dfdc 50%, transparent 50%, transparent calc(75% - .75pt), #d9dfdc calc(75% - .75pt), #d9dfdc 75%, transparent 75%); }
    .actogram-row .track.double { background-image: linear-gradient(to right, transparent calc(50% - .75pt), #9ba7a1 calc(50% - .75pt), #9ba7a1 50%, transparent 50%), repeating-linear-gradient(to right, transparent 0, transparent calc(12.5% - .75pt), #d9dfdc calc(12.5% - .75pt), #d9dfdc 12.5%); }
    svg { display: block; width: 100%; height: 12pt; overflow: visible; }
    rect.sleep_observed { fill: #315e91; }
    rect.sleep_inferred { fill: #9eb4c8; stroke: #315e91; stroke-width: .6; stroke-dasharray: 2 1; }
    rect.sleep_nap { fill: #6f8fae; }
    rect.forecast { fill: #d7e1ea; stroke: #758b9f; stroke-width: .6; stroke-dasharray: 2 1; }
    line.annotation { stroke-width: 1.5pt; }
    line.medication_taken { stroke: #255b46; }
    line.medication_skipped { stroke: #745b28; stroke-dasharray: 1.5 1; }
    line.medication_start { stroke: #4e3e78; stroke-width: 2pt; }
    line.context_travel, line.context_illness, line.context_disruption, line.context_forced_schedule { stroke: #7a4d3a; }
    .no-data { fill: #6a756f; font-size: 7pt; }
    .legend { display: flex; flex-wrap: wrap; gap: 5pt 12pt; margin: 7pt 0 0; padding-top: 5pt; border-top: .5pt solid #9ba7a1; font-size: 7.5pt; }
        .legend svg { display: inline-block; width: 12pt; height: 9pt; margin-right: 4pt; vertical-align: middle; }

    table { width: 100%; border-collapse: collapse; margin: 5pt 0 12pt; font-size: 8pt; }
    th { padding: 4pt; border-top: 1pt solid #617069; border-bottom: 1pt solid #617069; text-align: left; font-size: 7pt; letter-spacing: .04em; text-transform: uppercase; }
    td { padding: 4pt; border-bottom: .5pt solid #d5dcd8; vertical-align: top; }
    tbody tr:nth-child(even) { background: #f7f8f7; }
    .summary-grid { display: grid; grid-template-columns: repeat(4, 1fr); border-top: 1pt solid #617069; border-bottom: 1pt solid #617069; margin: 8pt 0 14pt; }
    .summary-grid div { padding: 6pt; border-right: .5pt solid #d5dcd8; }
    .summary-grid div:last-child { border-right: 0; }
    .summary-grid strong { display: block; font-size: 13pt; }
    .summary-grid span { color: #5b6862; font-size: 7.5pt; }
    .drift-chart { width: 100%; height: 180px; border: .5pt solid #cbd3cf; background: #fbfcfb; }
    .drift-band { fill: #315e91; opacity: .14; }
    .drift-observed { stroke: #315e91; stroke-width: 1.5; }
    .drift-fit { stroke: #365d4c; stroke-width: 1.25; stroke-dasharray: 4 2; }
    .drift-point { fill: #315e91; }
    .association { break-inside: avoid; margin: 10pt 0 14pt; padding-top: 6pt; border-top: 1pt solid #617069; }
    .context-list { margin: 4pt 0 0; padding-left: 16pt; }
    .footer { margin-top: 14pt; padding-top: 8pt; border-top: 1pt solid #617069; color: #44524b; font-size: 7.5pt; }
    .sr-only { position: absolute; width: 1px; height: 1px; padding: 0; margin: -1px; overflow: hidden; clip: rect(0,0,0,0); white-space: nowrap; border: 0; }
    @media print {
      @page { size: letter landscape; margin: .35in; }
      main { max-width: none; padding: 0; }
      .print-help { display: none; }
    }
  </style>
</head>
<body>
<main>
  <header>
    <h1>Sleep and medication report</h1>
    <p>Made by the person it describes, from their own records in ZeitBoard. It shows what was recorded and gives no instructions.</p>
    <dl class="report-meta">
      <div><dt>Days covered</dt><dd>{{.Report.Range.Label}}</dd></div>
      <div><dt>Each row runs</dt><dd>{{.Report.Range.DayStartLabel}}{{if .Double}}, and shows two days{{end}}</dd></div>
      <div><dt>Made on</dt><dd>{{.Report.GeneratedLabel}}</dd></div>
      <div><dt>Sleep records</dt><dd>{{if eq .Report.Status "ready"}}Every day has some{{else if eq .Report.Status "partial"}}Some days have none{{else}}None in these days{{end}}</dd></div>
    </dl>
    <p class="print-help">To make a PDF, open this file in a browser and print it. It works without the internet.</p>
    <p class="notice"><strong>How to read this.</strong> {{.Report.Notice}}</p>
    <h2>Left out of this report</h2>
    <ul class="redactions">{{range .Report.Redactions}}<li>{{.}}</li>{{end}}</ul>
  </header>

  <section>
    <h2>In short</h2>
    <div class="summary-grid">
      <div><strong>{{.Report.Summary.CalendarRows}}</strong><span>days</span></div>
      <div><strong>{{.Report.Summary.ObservedSleepSegments}}</strong><span>recorded sleeps</span></div>
      <div><strong>{{.Report.Summary.NoDataRows}}</strong><span>days with no recorded sleep</span></div>
      <div><strong>{{.Report.Summary.MedicationEvents}}</strong><span>doses shown</span></div>
    </div>
    <p>{{.Report.Message}}</p>
  </section>

  {{range .Months}}
  <section class="month">
    <div class="month-heading"><h2>{{.Label}}</h2></div>
    <div class="axis"><span>Date</span><svg class="ticks" aria-hidden="true">{{range $.Ticks}}<text x="{{.X}}%" y="7pt" text-anchor="{{.Anchor}}">{{.Label}}</text>{{end}}</svg></div>
    {{range .Rows}}
    <div class="actogram-row{{if .Weekend}} weekend{{end}}">
      <span class="date">{{.DayLabel}}</span>
      <div class="track{{if $.Double}} double{{end}}">
        <svg role="img" aria-label="{{.CivilDate}}: {{if .NoData}}no recorded sleep{{else}}{{len .Sleep}} recorded or forecast sleeps{{end}}, {{len .Annotations}} other marks">
          {{if .NoData}}<text class="no-data" x="4pt" y="8.5pt">none recorded</text>{{end}}
          {{range .Sleep}}<rect class="{{.Kind}}" x="{{chartX .StartPercent}}%" y="3pt" width="{{chartW .WidthPercent}}%" height="6pt"><title>{{.StartLabel}} to {{.WakeLabel}}; {{.Source}}</title></rect>{{end}}
          {{range .Annotations}}<line class="annotation {{.Kind}}" x1="{{chartX .PositionPercent}}%" x2="{{chartX .PositionPercent}}%" y1="1pt" y2="11pt"><title>{{.Label}} at {{.AtLabel}}{{with .Detail}}; {{.}}{{end}}</title></line>{{end}}
        </svg>
      </div>
    </div>
    {{end}}
    <div class="legend" aria-label="What the marks mean">{{range $.Report.Actogram.Legend}}<span><svg viewBox="0 0 16 12" aria-hidden="true">{{if isSleep .Kind}}<rect class="{{.Kind}}" x="0.5" y="3" width="15" height="6"/>{{else}}<line class="annotation {{.Kind}}" x1="8" x2="8" y1="1" y2="11"/>{{end}}</svg>{{.Label}}</span>{{end}}</div>
  </section>
  {{end}}

  <table class="sr-only">
    <caption>The chart as text, one day to a row</caption>
    <thead><tr><th>Date</th><th>Sleep and forecast</th><th>Doses and disruptions</th></tr></thead>
    <tbody>
      {{range .TextRows}}
      <tr>
        <td>{{.CivilDate}}</td>
        <td>{{if .Sleep}}{{range $index, $segment := .Sleep}}{{if $index}}; {{end}}{{$segment.StartLabel}} to {{$segment.WakeLabel}}, {{$segment.Source}}{{end}}{{else if .NoData}}No recorded sleep{{else}}Not yet{{end}}</td>
        <td>{{if .Annotations}}{{range $index, $annotation := .Annotations}}{{if $index}}; {{end}}{{$annotation.Label}} at {{$annotation.AtLabel}}{{with $annotation.Detail}}, {{.}}{{end}}{{end}}{{else}}None{{end}}</td>
      </tr>
      {{end}}
    </tbody>
  </table>

  <section>
    <h2>Sleep-onset drift</h2>
    <p>{{.Report.Drift.Summary}}</p>
    {{if .DriftPoints}}
    <svg class="drift-chart" viewBox="0 0 720 180" role="img" aria-label="When sleep began each day, and the trend through it">
      <polygon class="drift-band" points="{{.DriftBand}}"><title>The range around the trend</title></polygon>
      {{range .ObservedSegments}}<line class="drift-observed" x1="{{.X1}}" y1="{{.Y1}}" x2="{{.X2}}" y2="{{.Y2}}" />{{end}}
      {{range .FitSegments}}<line class="drift-fit" x1="{{.X1}}" y1="{{.Y1}}" x2="{{.X2}}" y2="{{.Y2}}" />{{end}}
      {{range .DriftPoints}}<circle class="drift-point" cx="{{.X}}" cy="{{.ObservedY}}" r="2.4"><title>{{.Day}} {{.OnsetLabel}}; {{.Source}}</title></circle>{{end}}
    </svg>
    <table>
      <thead><tr><th>Date</th><th>Sleep began</th><th>Source</th></tr></thead>
      <tbody>{{range .DriftPoints}}<tr><td>{{.Day}}</td><td>{{.OnsetLabel}}</td><td>{{.Source}}</td></tr>{{end}}</tbody>
    </table>
    {{else}}<p>There are too few nights in these days to draw a trend.</p>{{end}}
  </section>

  {{if .Report.Adherence}}
  <section>
    <h2>Doses recorded, beside sleep</h2>
    <p>Only doses marked as scheduled are counted as taken or skipped here. A dose nobody recorded is not counted as missed.</p>
    <table>
      <thead><tr><th>Medication</th><th>Scheduled doses recorded</th><th>Taken</th><th>Skipped</th><th>As needed</th><th>In words</th></tr></thead>
      <tbody>{{range .Report.Adherence}}<tr><td>{{.MedicationLabel}}</td><td>{{.RecordedScheduled}}</td><td>{{.Taken}}</td><td>{{.Skipped}}</td><td>{{.AsNeeded}}</td><td>{{.Summary}}</td></tr>{{end}}</tbody>
    </table>
    <h3>Each dose</h3>
    <table>
      <thead><tr><th>Time</th><th>Medication</th><th>Status</th><th>Schedule</th><th>After waking</th><th>Before sleep</th><th>Note</th></tr></thead>
      <tbody>{{range .Report.Events}}<tr><td>{{.CivilTime}}</td><td>{{.MedicationLabel}}</td><td>{{title .Status}}</td><td>{{.ScheduleContext}}</td><td>{{.WakeContext}}</td><td>{{.SleepContext}}</td><td>{{if .Note}}{{.Note}}{{else}}-{{end}}</td></tr>{{end}}</tbody>
    </table>
  </section>
  {{end}}

  {{if .Report.Associations}}
  <section>
    <h2>Sleep before and after a medication was started</h2>
    <p>This does not show that a medication caused a change. Disruptions in the same weeks are listed, because they may have played a part.</p>
    {{range .Report.Associations}}
    <article class="association">
      <h3>{{.MedicationLabel}}, started {{.StartedLabel}}</h3>
      <p>{{.Message}}</p>
      <table>
        <thead><tr><th></th><th>Nights</th><th>Dates</th><th>Sleep began</th></tr></thead>
        <tbody><tr><td>Before</td><td>{{.Before.EpisodeCount}}</td><td>{{.Before.RangeLabel}}</td><td>{{.Before.SlopeLabel}}</td></tr><tr><td>After</td><td>{{.After.EpisodeCount}}</td><td>{{.After.RangeLabel}}</td><td>{{.After.SlopeLabel}}</td></tr></tbody>
      </table>
      <h3>Disruptions in the same weeks</h3>
      {{if .Context}}<ul class="context-list">{{range .Context}}<li><strong>{{.KindLabel}}</strong>, {{.RangeLabel}}. {{.TimingLabel}}.{{with .Note}} Note: {{.}}{{end}}</li>{{end}}</ul>{{else}}<p>None noted.</p>{{end}}
    </article>
    {{end}}
  </section>
  {{end}}

  <footer class="footer">
    <h2>Where this comes from, and its limits</h2>
    <ul>{{range .Report.Provenance}}<li>{{.}}</li>{{end}}</ul>
    <p>{{.Report.Notice}}</p>
  </footer>
</main>
</body>
</html>
`
