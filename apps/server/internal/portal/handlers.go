package portal

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

//go:embed assets/portal.css assets/portal.js assets/request-form.js assets/pages.gohtml assets/fonts
var assetsFS embed.FS

// portalFonts are the only files the font route serves: the Latin cuts of
// the faces the owner's apps use, bundled under the SIL Open Font License
// (texts beside them) so a visitor's browser fetches nothing elsewhere.
var portalFonts = map[string]bool{
	"newsreader-latin-opsz-normal.woff2":  true,
	"newsreader-latin-opsz-italic.woff2":  true,
	"public-sans-latin-wght-normal.woff2": true,
}

var pageTemplates = template.Must(template.ParseFS(assetsFS, "assets/pages.gohtml"))

// pageData is the only value templates ever see. It has no field that could
// carry a private record, which is what makes the canary test in
// portal_leak_test.go a structural guarantee rather than a spot check.
type pageData struct {
	Title      string
	Refresh    bool
	Error      string
	FormAction string
	View       AvailabilityView

	// Request fields. Handle and Message inside RequestView are the visitor's
	// own words being shown back to them; they never appear on the
	// availability page, in a projection DTO, or in an audit row.
	Request       RequestView
	CSRFToken     string
	RecoveryCode  string
	ContinueURL   string
	LinkTokenPath string
	MinLocal      string
	// OwnZone is set on a request form with no waking times to take a zone
	// from: it says UTC, and its script reads the visitor's own instead.
	OwnZone      bool
	CanRequest   bool
	RequestsPath string

	// OwnRequest is the request this browser sent, shown above the button for
	// another so its answer is where the visitor looks first.
	OwnRequest *RequestView

	// Preview renders the page for the owner: the same content, with its
	// links inert, because the owner holds no link token to follow them.
	Preview bool

	// Live loads the page's own script, which keeps an open page current;
	// RefreshAt is the next instant the page's claim changes by itself.
	Live      string
	RefreshAt string

	// Thread fields: a request's messages, shown to its author, and whether
	// a new one may be sent.
	Messages   []MessageView
	CanMessage bool
}

func (h *Handler) handleStylesheet(w http.ResponseWriter, r *http.Request) {
	data, err := assetsFS.ReadFile("assets/portal.css")
	if err != nil {
		h.writeGeneric(w, r, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (h *Handler) handleScript(w http.ResponseWriter, r *http.Request) {
	h.serveScript(w, r, "assets/portal.js")
}

func (h *Handler) handleFormScript(w http.ResponseWriter, r *http.Request) {
	h.serveScript(w, r, "assets/request-form.js")
}

func (h *Handler) serveScript(w http.ResponseWriter, r *http.Request, name string) {
	data, err := assetsFS.ReadFile(name)
	if err != nil {
		h.writeGeneric(w, r, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (h *Handler) handleFont(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !portalFonts[name] {
		h.writeGeneric(w, r, http.StatusNotFound)
		return
	}
	data, err := assetsFS.ReadFile("assets/fonts/" + name)
	if err != nil {
		h.writeGeneric(w, r, http.StatusInternalServerError)
		return
	}
	// Unlike every page, a font is the same for every visitor and carries
	// nothing about the owner, so it may be kept.
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("Content-Type", "font/woff2")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (h *Handler) handlePage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	profile := profileFromContext(ctx)
	if _, ok := h.sessionFor(r, profile); !ok {
		h.renderPasscode(w, r, "")
		return
	}
	// The page's script refreshes an open page in place; that is a read of
	// availability, not another visit.
	event := EventPageView
	if r.Header.Get("X-Portal-Refresh") == "1" {
		event = EventAvailabilityRead
	}
	_ = h.store.RecordAccess(ctx, profile.ID, event, sourceFromContext(ctx), h.now())

	snapshot, err := h.store.ReadSnapshot(ctx, profile.ID)
	if err != nil {
		// A missing snapshot is a legitimate state: the link exists but
		// nothing has been materialized for it yet. Anything else — a decrypt
		// failure, a corrupt row — renders the same empty page to the visitor
		// but must not vanish silently, because only the operator can act on
		// it. The profile id is opaque; the link token is never logged.
		if !errors.Is(err, ErrNoSnapshot) {
			log.Printf("portal: snapshot unreadable for profile %s: %v", profile.ID, err)
		}
		snapshot = Snapshot{}
	}
	now := h.now()
	view := BuildView(snapshot, now)
	// Someone who asked for a time comes back to the same link for the answer.
	var own *RequestView
	if request, ownErr := h.store.RequestOfSession(ctx, requestCookieValue(r), profile.ID, now); ownErr == nil {
		shown := h.requestView(request)
		shown.Path = requestPath(r.PathValue("linkToken"), request.ID)
		own = &shown
	} else if !errors.Is(ownErr, ErrRequestNotFound) {
		log.Printf("portal: a visitor's own request is unreadable for profile %s: %v", profile.ID, ownErr)
	}
	refreshAt := ""
	if next := nextChange(snapshot, now); !next.IsZero() {
		refreshAt = next.UTC().Format(time.RFC3339)
	}
	h.renderPage(w, r, http.StatusOK, "dashboard", pageData{
		Title:        "Availability",
		Refresh:      true,
		Live:         "stream",
		RefreshAt:    refreshAt,
		View:         view,
		CanRequest:   profile.Grants.AllowRequests,
		RequestsPath: requestsPath(r.PathValue("linkToken")),
		OwnRequest:   own,
	})
}

func (h *Handler) renderPasscode(w http.ResponseWriter, r *http.Request, message string) {
	h.renderPage(w, r, http.StatusOK, "passcode", pageData{
		Title:      "Passcode required",
		FormAction: sessionPath(r.PathValue("linkToken")),
		Error:      message,
		View:       AvailabilityView{Notice: NoticeNotMedical},
	})
}

func (h *Handler) handleSession(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	profile := profileFromContext(ctx)
	sourceID := sourceFromContext(ctx)
	bucket := "passcode:" + profile.ID + ":" + sourceID

	if err := r.ParseForm(); err != nil {
		h.writeGeneric(w, r, http.StatusBadRequest)
		return
	}
	delay, err := h.store.PasscodeDelay(ctx, bucket, h.now())
	if err != nil {
		h.writeGeneric(w, r, http.StatusServiceUnavailable)
		return
	}
	if delay > 0 {
		_ = h.store.RecordAccess(ctx, profile.ID, EventThrottled, sourceID, h.now())
		w.Header().Set("Retry-After", retryAfterSeconds(delay))
		h.renderPage(w, r, http.StatusTooManyRequests, "passcode", pageData{
			Title:      "Passcode required",
			FormAction: sessionPath(r.PathValue("linkToken")),
			Error:      "Too many attempts. Wait a moment and try again.",
			View:       AvailabilityView{Notice: NoticeNotMedical},
		})
		return
	}

	passcode := r.PostFormValue("passcode")
	if err := h.store.VerifyPasscode(ctx, profile.ID, passcode); err != nil {
		if _, noteErr := h.store.NotePasscodeFailure(ctx, bucket, h.now()); noteErr != nil {
			h.writeGeneric(w, r, http.StatusServiceUnavailable)
			return
		}
		_ = h.store.RecordAccess(ctx, profile.ID, EventPasscodeRejected, sourceID, h.now())
		h.renderPage(w, r, http.StatusUnauthorized, "passcode", pageData{
			Title:      "Passcode required",
			FormAction: sessionPath(r.PathValue("linkToken")),
			Error:      "That passcode did not match.",
			View:       AvailabilityView{Notice: NoticeNotMedical},
		})
		return
	}

	if err := h.store.ClearPasscodeFailures(ctx, bucket); err != nil {
		h.writeGeneric(w, r, http.StatusServiceUnavailable)
		return
	}
	// Rotate: any session presented alongside this login is discarded rather
	// than reused, so a fixated cookie value cannot survive authentication.
	if cookie, err := r.Cookie(sessionCookieName); err == nil && cookie.Value != "" {
		_ = h.store.DeleteSession(ctx, cookie.Value)
	}
	token, err := h.store.CreateSession(ctx, profile, h.now())
	if err != nil {
		h.writeGeneric(w, r, http.StatusServiceUnavailable)
		return
	}
	_ = h.store.RecordAccess(ctx, profile.ID, EventPasscodeAccepted, sourceID, h.now())

	// MaxAge is derived from the handler's clock, not time.Now: mixing an
	// injected clock with the wall clock can produce a negative MaxAge, which
	// browsers read as "delete this cookie immediately".
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token.Session,
		Path:     "/",
		Expires:  token.ExpiresAt,
		MaxAge:   int(token.ExpiresAt.Sub(h.now()).Seconds()),
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	http.Redirect(w, r, pagePath(r.PathValue("linkToken")), http.StatusSeeOther)
}

// availabilityDTO is the exact public allowlist from docs/portal-design.md
// section 5. Adding a field widens the public boundary and must go through
// that review; TestAvailabilityDTOAllowlist fails otherwise.
type availabilityDTO struct {
	Version     int64       `json:"version"`
	Windows     []windowDTO `json:"windows"`
	GeneratedAt string      `json:"generatedAt"`
	HorizonEnd  string      `json:"horizonEnd"`
	Status      string      `json:"status"`

	// SkippedDoses is present only on a link with the skipped-doses grant
	// (ADR-0058), as a list even when it is empty, so a reader can tell
	// "none logged" from "not shared".
	SkippedDoses *[]skippedDoseDTO `json:"skippedDoses,omitempty"`

	// Reported is the status the owner reported, on a link that may show
	// one, while it stands (ADR-0070).
	Reported *reportedDTO `json:"reported,omitempty"`
}

type reportedDTO struct {
	Status     string `json:"status"`
	ReportedAt string `json:"reportedAt,omitempty"`
	ExpiresAt  string `json:"expiresAt"`
}

type skippedDoseDTO struct {
	At     string `json:"at"`
	ZoneID string `json:"zoneId"`
}

type windowDTO struct {
	StartAt string `json:"startAt"`
	EndAt   string `json:"endAt"`
	ZoneID  string `json:"zoneId"`
}

func (h *Handler) handleAvailability(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	profile := profileFromContext(ctx)
	_ = h.store.RecordAccess(ctx, profile.ID, EventAvailabilityRead, sourceFromContext(ctx), h.now())

	snapshot, err := h.store.ReadSnapshot(ctx, profile.ID)
	if err != nil {
		if !errors.Is(err, ErrNoSnapshot) {
			log.Printf("portal: snapshot unreadable for profile %s: %v", profile.ID, err)
		}
		writeJSON(w, http.StatusOK, availabilityDTO{
			Windows: []windowDTO{},
			Status:  StatusInsufficientData,
		})
		return
	}
	writeJSON(w, http.StatusOK, toAvailabilityDTO(snapshot, h.now()))
}

func toAvailabilityDTO(snapshot Snapshot, now time.Time) availabilityDTO {
	dto := availabilityDTO{
		Version:     snapshot.Version,
		Windows:     []windowDTO{},
		GeneratedAt: formatTime(snapshot.GeneratedAt),
		HorizonEnd:  formatTime(snapshot.HorizonEnd),
		Status:      snapshot.Status,
	}
	if dto.Status == "" {
		dto.Status = StatusInsufficientData
	}
	// Skipped doses do not depend on the forecast, so they are set before the
	// rules that withhold it, and dropped past their window as the page does.
	if snapshot.DosesShared {
		doses := []skippedDoseDTO{}
		for _, dose := range snapshot.SkippedDoses {
			if dose.At.After(now) || now.Sub(dose.At) >= SkippedDoseWindow {
				continue
			}
			doses = append(doses, skippedDoseDTO{At: formatTime(dose.At), ZoneID: dose.ZoneID})
		}
		dto.SkippedDoses = &doses
	}
	// A reported status lapses for a JSON reader at the minute it does on the
	// page, and like the doses it does not wait on the forecast.
	if reported := snapshot.Reported; reported != nil && reported.ExpiresAt.After(now) && !reported.ReportedAt.After(now) {
		dto.Reported = &reportedDTO{Status: reported.Status, ExpiresAt: formatTime(reported.ExpiresAt)}
		if !reported.ReportedAt.IsZero() {
			dto.Reported.ReportedAt = formatTime(reported.ReportedAt)
		}
	}
	// Apply the same age rules the rendered page applies, so a JSON consumer
	// cannot present an out-of-date "awake now" the HTML would have withheld.
	if snapshot.withheld(now) {
		dto.Status = StatusInsufficientData
		return dto
	}
	if dto.Status != StatusAvailable {
		return dto
	}
	for _, window := range snapshot.Windows {
		if !window.EndAt.After(now) {
			continue
		}
		// Same clip the rendered page applies, for the same reason: a JSON
		// consumer must not receive a start time the HTML would have hidden.
		startAt := window.StartAt
		if startAt.Before(now) {
			startAt = now
		}
		dto.Windows = append(dto.Windows, windowDTO{
			StartAt: formatTime(startAt),
			EndAt:   formatTime(window.EndAt),
			ZoneID:  window.ZoneID,
		})
	}
	if len(dto.Windows) == 0 {
		dto.Status = StatusInsufficientData
	}
	return dto
}

// writeGeneric emits one uniform failure. The message never varies with the
// reason, so a caller cannot tell an unknown link from a revoked one.
func (h *Handler) writeGeneric(w http.ResponseWriter, r *http.Request, status int) {
	title, message := genericMessage(status)
	if wantsJSON(r) {
		writeJSON(w, status, map[string]string{"status": "unavailable", "message": message})
		return
	}
	h.renderPage(w, r, status, "generic", pageData{Title: title, Error: message})
}

func genericMessage(status int) (string, string) {
	switch status {
	case http.StatusTooManyRequests:
		return "Too many requests", "This link has received too many requests recently. Try again shortly."
	case http.StatusUnauthorized:
		return "Passcode required", "This page needs a passcode. Open the link again to enter it."
	case http.StatusForbidden:
		return "Request refused", "This request could not be accepted. Open the link directly and try again."
	default:
		// 410 and every unexpected status collapse here on purpose: unknown,
		// expired, and revoked links must be indistinguishable.
		return "Link unavailable", "This link is no longer available."
	}
}

func wantsJSON(r *http.Request) bool {
	if strings.HasSuffix(r.URL.Path, "/availability") {
		return true
	}
	accept := r.Header.Get("Accept")
	return strings.Contains(accept, "application/json") && !strings.Contains(accept, "text/html")
}

func (h *Handler) renderPage(w http.ResponseWriter, r *http.Request, status int, name string, data pageData) {
	var buffer bytes.Buffer
	if err := pageTemplates.ExecuteTemplate(&buffer, name, data); err != nil {
		// Render into a buffer first so a template failure cannot emit a
		// half-written page with a 200 already committed.
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("<!DOCTYPE html><title>Unavailable</title><p>This page is unavailable."))
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buffer.Bytes())
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func pagePath(token string) string {
	return (&url.URL{Path: "/p/" + token}).String()
}

func sessionPath(token string) string {
	return (&url.URL{Path: "/p/" + token + "/session"}).String()
}
