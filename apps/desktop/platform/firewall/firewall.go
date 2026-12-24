// Package firewall has the system let the phone and other computers on the same
// network reach the server inside ZeitBoard (ADR-0089).
package firewall

import (
	"context"
	"errors"

	"non24.app/core/pairing"
)

// Flag starts the program only to let devices in, with an administrator's
// rights, and to end again.
const Flag = "--let-devices-in"

// ErrRefused is the person answering No.
var ErrRefused = errors.New("the system was told No")

// Open says whether devices on this network get through to the program.
func Open(program string) bool { return open(program) }

// Ask has the system ask whether devices may reach the program, and waits for
// the answer to take effect.
func Ask(ctx context.Context, program string) error { return ask(ctx, program) }

// Allow lets devices in, for a program started with Flag.
func Allow(program string) error { return allow(program) }

// Forget takes back what Allow did.
func Forget(program string) error { return forget(program) }

const (
	firstPort = pairing.DefaultPort
	lastPort  = pairing.LastPort
)
