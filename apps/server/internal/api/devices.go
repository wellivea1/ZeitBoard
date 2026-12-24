package api

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"non24.app/core/pairing"
	"non24.app/server/internal/auth"
	"non24.app/server/internal/store"
	syncmodel "non24.app/server/internal/sync"
)

// Host is the server as a new device finds it: who it is, and where. A standing
// server is always there. The one inside ZeitBoard answers a network only while
// someone on it may want something (ADR-0089).
type Host interface {
	Self() pairing.ServerSelf
	// Certificate is the one that connections are shown, in DER.
	Certificate() []byte
	// Expect makes the server reachable for a device that is about to join, and
	// says where it is.
	Expect(ctx context.Context) (port int, hosts []string, err error)
	// Joined and Changed follow a device that joined from an address, and any
	// change to who may want the server.
	Joined(from netip.Addr)
	Changed()
}

const (
	maxDeviceBodyBytes = 16 * 1024
	maxDeviceLabel     = 80

	// seenEvery is how often a device's last request is written down.
	seenEvery = time.Minute
)

type deviceContextKey struct{}

func deviceFromContext(ctx context.Context) store.Device {
	device, _ := ctx.Value(deviceContextKey{}).(store.Device)
	return device
}

func (s *Server) requireDevice(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := auth.BearerToken(r.Header.Get("Authorization"))
		if !ok {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		device, err := s.store.FindDeviceByTokenHash(r.Context(), auth.HashToken(token))
		if err != nil {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		if now := s.now(); s.noteSeen(device.ID, now) {
			_ = s.store.DeviceSeen(r.Context(), device.ID, now) // Only a list shows it.
		}
		ctx := context.WithValue(r.Context(), deviceContextKey{}, device)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) noteSeen(id string, now time.Time) bool {
	last, found := s.seen.Load(id)
	if found && now.Sub(last.(time.Time)) < seenEvery {
		return false
	}
	s.seen.Store(id, now)
	return true
}

// wrongTries counts codes that did not work, by the address they came from.
// Guessing one is hopeless as it is: this keeps it from being tried.
type wrongTries struct {
	mu   sync.Mutex
	from map[netip.Addr]tries
}

type tries struct {
	count int
	until time.Time
}

const (
	mostWrongTries     = 5
	mostWrongAddresses = 1024
)

func (w *wrongTries) allowed(from netip.Addr, now time.Time) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	for address, each := range w.from {
		if !each.until.After(now) {
			delete(w.from, address)
		}
	}
	each, known := w.from[from]
	return each.count < mostWrongTries && (known || len(w.from) < mostWrongAddresses)
}

func (w *wrongTries) add(from netip.Addr, now time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.from == nil {
		w.from = map[netip.Addr]tries{}
	}
	w.from[from] = tries{count: w.from[from].count + 1, until: now.Add(pairing.Lifetime)}
}

func remoteAddress(r *http.Request) netip.Addr {
	address, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}
	}
	return address.Addr().Unmap()
}

// handleJoin lets in a device that has a code (ADR-0090). It is the one route
// that asks for no token.
func (s *Server) handleJoin(w http.ResponseWriter, r *http.Request) {
	from, now := remoteAddress(r), s.now()
	if !s.wrong.allowed(from, now) {
		writeError(w, http.StatusTooManyRequests, "too many wrong codes")
		return
	}
	var request pairing.JoinRequest
	if err := decodeBody(w, r, maxDeviceBodyBytes, &request); err != nil {
		writeDecodeError(w, err)
		return
	}
	label, valid := deviceLabel(request.Label)
	if !valid || (request.Kind != pairing.KindComputer && request.Kind != pairing.KindPhone && request.Kind != pairing.KindConnector) {
		writeError(w, http.StatusBadRequest, "a device needs a name and a kind")
		return
	}
	code, err := pairing.Parse(request.Code)
	if err != nil {
		s.wrong.add(from, now)
		writeError(w, http.StatusForbidden, "the code does not work")
		return
	}
	device, token, err := newDevice(label, request.Kind, from.IsLoopback())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "the device could not be connected")
		return
	}
	used, err := s.store.UsePairing(r.Context(), code.Digest(), device, now)
	if errors.Is(err, store.ErrPairingSpent) {
		s.wrong.add(from, now)
		writeError(w, http.StatusForbidden, "the code does not work")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "the device could not be connected")
		return
	}
	s.host.Joined(from)
	s.host.Changed()
	writeJSON(w, http.StatusCreated, pairing.JoinResponse{
		SchemaVersion: syncmodel.SchemaVersion, DeviceID: device.ID, Token: token, Server: s.host.Self(), HomeZoneID: used.HomeZone,
	})
}

func newDevice(label, kind string, here bool) (store.NewDevice, string, error) {
	id, err := auth.NewDeviceID()
	if err != nil {
		return store.NewDevice{}, "", err
	}
	token, err := auth.NewToken()
	if err != nil {
		return store.NewDevice{}, "", err
	}
	return store.NewDevice{ID: id, Label: label, Kind: kind, Here: here, TokenHash: auth.HashToken(token)}, token, nil
}

// AddHere lets in the ZeitBoard this server is part of, which needs no code.
func AddHere(ctx context.Context, st *store.Store, label string, now time.Time) (id, token string, err error) {
	device, token, err := newDevice(label, pairing.KindComputer, true)
	if err != nil {
		return "", "", err
	}
	return device.ID, token, st.AddDevice(ctx, device, now)
}

func deviceLabel(typed string) (string, bool) {
	label := strings.Join(strings.Fields(typed), " ")
	return label, label != "" && len(label) <= maxDeviceLabel
}

type pairingResponse struct {
	SchemaVersion string        `json:"schema_version"`
	PairingID     string        `json:"pairingId"`
	Code          string        `json:"code,omitempty"` // only when it is made
	Link          string        `json:"link,omitempty"` // what the QR Code holds
	State         string        `json:"state"`          // waiting, connected or ended
	ExpiresAt     time.Time     `json:"expiresAt"`
	Device        *store.Device `json:"device,omitempty"` // the one that used it
}

// handleOpenPairing makes a code for a new device. The device asking says the
// home time zone, so that nobody types it again.
func (s *Server) handleOpenPairing(w http.ResponseWriter, r *http.Request) {
	var request struct {
		HomeZoneID string `json:"homeZoneId"`
	}
	if err := decodeBody(w, r, maxDeviceBodyBytes, &request); err != nil {
		writeDecodeError(w, err)
		return
	}
	if _, err := time.LoadLocation(request.HomeZoneID); err != nil || len(request.HomeZoneID) > maxDeviceLabel {
		writeError(w, http.StatusBadRequest, "unknown time zone")
		return
	}
	made, link, err := MakeCode(r.Context(), s.store, s.host, request.HomeZoneID, s.now())
	if errors.Is(err, store.ErrTooManyCodes) {
		writeError(w, http.StatusTooManyRequests, "too many codes are open")
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "the server cannot be reached by another device")
		return
	}
	writeJSON(w, http.StatusCreated, pairingResponse{SchemaVersion: syncmodel.SchemaVersion, PairingID: made.ID,
		Code: link.Code.Grouped(), Link: link.String(), State: "waiting", ExpiresAt: made.ExpiresAt})
}

// MakeCode makes a code for the server at host, and says where it is.
func MakeCode(ctx context.Context, st *store.Store, host Host, homeZone string, now time.Time) (store.Pairing, pairing.Link, error) {
	code, err := pairing.New(host.Certificate())
	if err != nil {
		return store.Pairing{}, pairing.Link{}, err
	}
	id, err := auth.NewPairingID()
	if err != nil {
		return store.Pairing{}, pairing.Link{}, err
	}
	made := store.Pairing{ID: id, HomeZone: homeZone, ExpiresAt: now.Add(pairing.Lifetime).UTC().Truncate(time.Second)}
	if err := st.AddPairing(ctx, made, code.Digest(), now); err != nil {
		return store.Pairing{}, pairing.Link{}, err
	}
	port, hosts, err := host.Expect(ctx)
	if err != nil {
		_ = st.RemovePairing(ctx, id)
		host.Changed()
		return store.Pairing{}, pairing.Link{}, err
	}
	return made, pairing.Link{Code: code, Port: port, Hosts: hosts}, nil
}

func (s *Server) handlePairing(w http.ResponseWriter, r *http.Request) {
	kept, err := s.store.Pairing(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrPairingNotFound) {
		writeError(w, http.StatusNotFound, "pairing not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "pairing read failed")
		return
	}
	response := pairingResponse{SchemaVersion: syncmodel.SchemaVersion, PairingID: kept.ID, State: "waiting", ExpiresAt: kept.ExpiresAt}
	switch {
	case kept.DeviceID != "":
		devices, err := s.store.ListDevices(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "device list failed")
			return
		}
		response.State = "connected"
		for _, device := range devices {
			if device.ID == kept.DeviceID {
				response.Device = &device
			}
		}
	case !kept.ExpiresAt.After(s.now()):
		response.State = "ended"
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleClosePairing(w http.ResponseWriter, r *http.Request) {
	if err := s.store.RemovePairing(r.Context(), r.PathValue("id")); err != nil {
		writeError(w, http.StatusInternalServerError, "pairing could not be ended")
		return
	}
	s.host.Changed()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListDevices(w http.ResponseWriter, r *http.Request) {
	devices, err := s.store.ListDevices(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "device list failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"schema_version": syncmodel.SchemaVersion,
		"server":         s.host.Self(),
		"devices":        devices,
	})
}

func (s *Server) handleRenameDevice(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Label string `json:"label"`
	}
	if err := decodeBody(w, r, maxDeviceBodyBytes, &request); err != nil {
		writeDecodeError(w, err)
		return
	}
	label, valid := deviceLabel(request.Label)
	if !valid {
		writeError(w, http.StatusBadRequest, "a device needs a name")
		return
	}
	s.writeDeviceChange(w, s.store.RenameDevice(r.Context(), r.PathValue("id"), label), "renamed")
}

func (s *Server) handleRevokeDevice(w http.ResponseWriter, r *http.Request) {
	s.writeDeviceChange(w, s.store.RevokeDevice(r.Context(), r.PathValue("id"), s.now()), "revoked")
	s.host.Changed()
}

func (s *Server) writeDeviceChange(w http.ResponseWriter, err error, done string) {
	switch {
	case errors.Is(err, store.ErrDeviceNotFound):
		writeError(w, http.StatusNotFound, "device not found")
	case err != nil:
		writeError(w, http.StatusInternalServerError, "the device could not be changed")
	default:
		writeJSON(w, http.StatusOK, map[string]string{"schema_version": syncmodel.SchemaVersion, "status": done})
	}
}
