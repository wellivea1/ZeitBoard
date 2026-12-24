package tray

import "errors"

var ErrNotificationsUnavailable = errors.New("desktop notifications are unavailable")

type Callbacks struct {
	Show func()
	Quit func()
	// AvailabilityChanged says whether the icon is there, first and whenever
	// that changes.
	AvailabilityChanged func(bool)
}

type Controller interface {
	Start(Callbacks) error
	Notify(title, message string) error
	Stop() error
}

// New makes the controller. The icon is a Windows icon file, for the systems that
// do not take it from the program itself.
func New(icon []byte) Controller { return newPlatformController(icon) }
