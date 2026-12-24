package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"non24.app/core/pairing"
	"non24.app/core/platform/firewall"
	"non24.app/core/qrcode"
	"non24.app/desktop/platform/program"
)

// Settings › Devices, and the rows of the setup that connect one (ADR-0090).

// DeviceDTO is a phone, a computer or an assistant's connector that is kept in
// step.
type DeviceDTO struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Kind         string `json:"kind"` // computer, phone or connector
	ThisComputer bool   `json:"thisComputer"`
	LastSeenAt   string `json:"lastSeenAt,omitempty"`
}

// DevicesDTO is every device, this computer first, and what keeps them in step.
type DevicesDTO struct {
	// Server is "none" while nothing needed one, "here" for this computer, and
	// "elsewhere" for a server on its own or another ZeitBoard.
	Server     string `json:"server"`
	ServerName string `json:"serverName"`
	// AppOnly is a ZeitBoard that was set up to have its server elsewhere.
	AppOnly bool        `json:"appOnly"`
	Devices []DeviceDTO `json:"devices"`
	// Unanswered is this computer being on a network where nothing was ever
	// connected, so that its devices get no answer there.
	Unanswered bool `json:"unanswered"`
	// Blocked is the system keeping devices away from this computer.
	Blocked bool   `json:"blocked"`
	Problem string `json:"problem,omitempty"`
}

type serverDeviceList struct {
	SchemaVersion string `json:"schema_version"`
	Server        pairing.ServerSelf
	Devices       []serverDevice `json:"devices"`
}

type serverDevice struct {
	ID         string     `json:"deviceId"`
	Label      string     `json:"label"`
	Kind       string     `json:"kind"`
	Here       bool       `json:"here"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastSeenAt *time.Time `json:"lastSeenAt"`
	RevokedAt  *time.Time `json:"revokedAt"`
}

func (a *App) GetDevices() (DevicesDTO, error) { return a.devicesWithin(a.applicationContext()) }

func (a *App) devicesWithin(ctx context.Context) (DevicesDTO, error) {
	thisComputer := DeviceDTO{Name: computerName(), Kind: pairing.KindComputer, ThisComputer: true}
	list := DevicesDTO{Server: "none", Devices: []DeviceDTO{thisComputer}}
	cfg, token, err := a.requireBackendSync()
	list.AppOnly = a.appOnly(cfg)
	if errors.Is(err, errBackendSyncOff) {
		return list, nil
	}
	list.Server, list.ServerName = "elsewhere", cfg.ServerName
	if cfg.Here {
		list.Server = "here"
	}
	if err != nil {
		list.Problem = serverErrorWords(err)
		return list, nil
	}
	var kept serverDeviceList
	if err := a.newPassiveBackendClient(cfg, token).getJSON(ctx, "/v1/devices", &kept); err != nil {
		list.Problem = serverErrorWords(err)
		return list, nil
	}
	list.ServerName, list.Devices = kept.Server.Name, list.Devices[:0]
	others := false
	for _, device := range kept.Devices {
		if device.RevokedAt != nil {
			continue
		}
		shown := DeviceDTO{ID: device.ID, Name: device.Label, Kind: device.Kind, ThisComputer: device.ID == cfg.DeviceID}
		if device.LastSeenAt != nil {
			shown.LastSeenAt = device.LastSeenAt.Format(time.RFC3339)
		}
		others = others || !device.Here
		list.Devices = append(list.Devices, shown)
	}
	slices.SortStableFunc(list.Devices, func(one, other DeviceDTO) int {
		switch {
		case one.ThisComputer == other.ThisComputer:
			return 0
		case one.ThisComputer:
			return -1
		default:
			return 1
		}
	})
	if cfg.Here && others {
		if server, err := a.ownServer(); err == nil {
			reach := server.Reach()
			list.Unanswered = reach.Networks > 0 && !reach.Answered
		}
		list.Blocked = !devicesGetThrough()
	}
	return list, nil
}

// devicesGetThrough says whether the system lets devices reach this program.
func devicesGetThrough() bool {
	if containOwnServer {
		return true
	}
	program, err := os.Executable()
	return err != nil || firewall.Open(program)
}

// AllowDevices has the system ask whether the phone and other computers on this
// network may reach ZeitBoard.
func (a *App) AllowDevices() error {
	if devicesGetThrough() {
		return nil
	}
	program, err := os.Executable()
	if err != nil {
		return errors.New("ZeitBoard could not find its own program file.")
	}
	ctx, cancel := context.WithTimeout(a.applicationContext(), 3*time.Minute)
	defer cancel()
	if err := firewall.Ask(ctx, program); errors.Is(err, firewall.ErrRefused) {
		return errors.New("Windows was told No, so your phone cannot reach this computer.")
	} else if err != nil {
		return errors.New("Windows did not let ZeitBoard answer your devices. Try again.")
	}
	return nil
}

// AnswerDevicesHere has this computer answer its devices on the network it is
// on now, and whenever it is there again.
func (a *App) AnswerDevicesHere() (DevicesDTO, error) {
	server, err := a.ownServer()
	if err != nil {
		return DevicesDTO{}, err
	}
	if err := server.AnswerHere(); err != nil {
		return DevicesDTO{}, errors.New("That could not be saved. Try again.")
	}
	return a.GetDevices()
}

type DeviceInput struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (a *App) RenameDevice(input DeviceInput) (DevicesDTO, error) {
	name := strings.Join(strings.Fields(input.Name), " ")
	if name == "" || len(name) > 80 {
		return DevicesDTO{}, errors.New("Give it a name of up to 80 characters.")
	}
	return a.changeDevice(http.MethodPut, "/v1/devices/"+url.PathEscape(input.ID), map[string]string{"label": name})
}

// RemoveDevice ends a device's connection. What it sent stays.
func (a *App) RemoveDevice(input DeviceInput) (DevicesDTO, error) {
	return a.changeDevice(http.MethodPost, "/v1/devices/"+url.PathEscape(input.ID)+"/revoke", nil)
}

func (a *App) changeDevice(method, path string, payload any) (DevicesDTO, error) {
	cfg, token, err := a.requireBackendSync()
	if err != nil {
		return DevicesDTO{}, errors.New(serverErrorWords(err))
	}
	if err := a.newDesktopBackendClient(cfg, token).sendJSON(a.applicationContext(), method, path, payload, nil); err != nil {
		return DevicesDTO{}, errors.New(serverErrorWords(err))
	}
	return a.GetDevices()
}

// PairingDTO is a code shown for one new device.
type PairingDTO struct {
	ID        string         `json:"id"`
	Code      string         `json:"code"`
	QRCode    qrcode.Drawing `json:"qrCode"`
	ExpiresAt string         `json:"expiresAt"`
	// State is "waiting", "connected" by the device below, or "ended".
	State  string     `json:"state"`
	Device *DeviceDTO `json:"device,omitempty"`
	// Blocked is no code, because the system would keep the device out.
	// AllowDevices asks it.
	Blocked bool `json:"blocked"`
	// LetIn is a command for the owner, where a firewall that ZeitBoard cannot
	// ask may keep the device out.
	LetIn string `json:"letIn,omitempty"`
}

type serverPairing struct {
	SchemaVersion string        `json:"schema_version"`
	PairingID     string        `json:"pairingId"`
	Code          string        `json:"code"`
	Link          string        `json:"link"`
	State         string        `json:"state"`
	ExpiresAt     time.Time     `json:"expiresAt"`
	Device        *serverDevice `json:"device"`
}

func (p serverPairing) dto() PairingDTO {
	shown := PairingDTO{ID: p.PairingID, Code: p.Code, ExpiresAt: p.ExpiresAt.Format(time.RFC3339), State: p.State}
	if p.Device != nil {
		shown.Device = &DeviceDTO{ID: p.Device.ID, Name: p.Device.Label, Kind: p.Device.Kind}
	}
	return shown
}

// OpenPairing makes a code for one new device, starting ZeitBoard's own server
// when there is none.
func (a *App) OpenPairing() (PairingDTO, error) {
	if err := a.ensureServer(); err != nil {
		return PairingDTO{}, errors.New(serverErrorWords(err))
	}
	cfg, token, err := a.requireBackendSync()
	if err != nil {
		return PairingDTO{}, errors.New(serverErrorWords(err))
	}
	// Asked before the server answers the network, or Windows asks by itself,
	// about a program it names worse than ZeitBoard does.
	if cfg.Here && !devicesGetThrough() {
		return PairingDTO{Blocked: true, State: "ended"}, nil
	}
	var made serverPairing
	err = a.newDesktopBackendClient(cfg, token).postJSON(a.applicationContext(), "/v1/pairings", map[string]string{"homeZoneId": localZoneID()}, &made)
	if err != nil {
		return PairingDTO{}, errors.New(serverErrorWords(err))
	}
	shown := made.dto()
	if shown.QRCode, err = qrcode.Draw(made.Link); err != nil {
		return PairingDTO{}, errors.New("The QR Code could not be drawn. Try again.")
	}
	if link, err := pairing.ParseLink(made.Link); err == nil && cfg.Here {
		shown.LetIn = letDevicesIn(a.applicationContext(), link.Port, program.Environment())
	}
	return shown, nil
}

var letDevicesIn = firewall.LetIn

type PairingInput struct {
	ID string `json:"id"`
}

// GetPairing says whether the device has come.
func (a *App) GetPairing(input PairingInput) (PairingDTO, error) {
	cfg, token, err := a.requireBackendSync()
	if err != nil {
		return PairingDTO{}, errors.New(serverErrorWords(err))
	}
	var kept serverPairing
	err = a.newDesktopBackendClient(cfg, token).getJSON(a.applicationContext(), "/v1/pairings/"+url.PathEscape(input.ID), &kept)
	var refused backendHTTPError
	if errors.As(err, &refused) && refused.StatusCode == http.StatusNotFound {
		return PairingDTO{ID: input.ID, State: "ended"}, nil
	}
	if err != nil {
		return PairingDTO{}, errors.New(serverErrorWords(err))
	}
	return kept.dto(), nil
}

// ClosePairing ends a code nobody used, when the page that showed it goes.
func (a *App) ClosePairing(input PairingInput) error {
	cfg, token, err := a.requireBackendSync()
	if err != nil {
		return nil // Nothing is left to end.
	}
	return a.newDesktopBackendClient(cfg, token).sendJSON(a.applicationContext(), http.MethodDelete, "/v1/pairings/"+url.PathEscape(input.ID), nil, nil)
}

type JoinServerInput struct {
	Code string `json:"code"`
	// Address is only needed for a server on another network.
	Address string `json:"address"`
}

// JoinServer connects this computer to a server on its own, or to another
// ZeitBoard, by the code it shows. What was kept in step here until now goes
// there with it.
func (a *App) JoinServer(input JoinServerInput) (DevicesDTO, error) {
	if err := a.joinServerByCode(input); err != nil {
		return DevicesDTO{}, err
	}
	return a.GetDevices()
}

func (a *App) joinServerByCode(input JoinServerInput) error {
	link, err := pairing.ParseLink(input.Code)
	if err != nil {
		return err
	}
	if strings.TrimSpace(input.Address) != "" {
		host, port, err := pairing.ParseAddress(input.Address)
		if err != nil {
			return err
		}
		link.Hosts, link.Port = []string{host}, port
	}
	earlier, _, err := a.requireBackendSync()
	if earlier.Here && err == nil {
		server, serverErr := a.ownServer()
		if serverErr == nil && link.Code.MadeFor(server.Certificate()) {
			return errors.New("That is this computer's own code. Type the one that the other computer shows.")
		}
		// What the phone sent here comes along.
		if status, err := a.SyncNow(); err != nil || status.Status == "error" {
			return errors.New("This computer could not finish keeping its devices in step, so nothing was changed. Try again.")
		}
	}
	err = a.changeServer(func(ctx context.Context) (backendSyncConfig, string, error) {
		made, err := joinServer(ctx, link, pairing.Device{Label: computerName(), Kind: pairing.KindComputer})
		if err != nil {
			return backendSyncConfig{}, "", err
		}
		return connectionConfig(made, false), made.Token, nil
	})
	if err != nil {
		return asSentence(err)
	}
	if earlier.Here {
		if err := a.dropOwnServer(); err != nil {
			return errors.New("This computer is connected. Its earlier copy of your records could not be removed, and is tried again when ZeitBoard next starts.")
		}
	}
	return nil
}

// joinServer looks for the server and joins it; tests answer for it.
var joinServer = pairing.Join

// LeaveServer ends the connection to a server elsewhere. Everything recorded
// stays here, and there.
func (a *App) LeaveServer() (DevicesDTO, error) {
	cfg, token, err := a.requireBackendSync()
	if cfg.Here || errors.Is(err, errBackendSyncOff) {
		return a.GetDevices()
	}
	if err == nil {
		// So that it is not listed there any more. A server that is gone for
		// good cannot be told.
		ctx, cancel := context.WithTimeout(a.applicationContext(), 5*time.Second)
		_ = a.newDesktopBackendClient(cfg, token).sendJSON(ctx, http.MethodPost, "/v1/devices/"+url.PathEscape(cfg.DeviceID)+"/revoke", nil, nil)
		cancel()
	}
	if err := a.forgetServer(cfg.Runs); err != nil {
		return DevicesDTO{}, err
	}
	return a.GetDevices()
}

func (a *App) forgetServer(runs string) error {
	a.cancelBackendRun()
	a.backendSyncMu.Lock()
	defer a.backendSyncMu.Unlock()
	a.backendConfigMu.Lock()
	defer a.backendConfigMu.Unlock()
	if err := a.saveBackendSyncConfig(backendSyncConfig{Runs: runs}); err != nil {
		return errors.New("That could not be saved. The connection is unchanged.")
	}
	return nil
}

// What a ZeitBoard is set up to run: the app with its own server, or only the
// app.
const (
	runsBoth = "both"
	runsApp  = "app"
)

func (a *App) appOnly(cfg backendSyncConfig) bool {
	switch {
	case cfg.Here || cfg.Runs == runsBoth:
		return false
	case cfg.Runs == runsApp:
		return true
	default:
		return chosenAtInstall() == runsApp
	}
}

// chosenAtInstall is what the setup file was told, which holds until something
// else is chosen here.
var chosenAtInstall = func() string { return installedAs(programFolder()) }

// UseThisComputer has this computer be the server after all.
func (a *App) UseThisComputer() (DevicesDTO, error) {
	cfg, _, err := a.requireBackendSync()
	if errors.Is(err, errBackendSyncOff) {
		if err := a.forgetServer(runsBoth); err != nil {
			return DevicesDTO{}, err
		}
	} else if !cfg.Here {
		return DevicesDTO{}, errors.New("Disconnect this computer from your server first.")
	}
	return a.GetDevices()
}
