//go:build !windows && !linux

package tray

import "fmt"

type unsupportedController struct{}

func newPlatformController([]byte) Controller       { return unsupportedController{} }
func (unsupportedController) Start(Callbacks) error { return ErrNotificationsUnavailable }
func (unsupportedController) Notify(string, string) error {
	return fmt.Errorf("%w on this platform", ErrNotificationsUnavailable)
}
func (unsupportedController) Stop() error { return nil }
