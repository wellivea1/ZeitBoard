// Package firewall has the system let the phone and other computers on the same
// network reach the server inside ZeitBoard (ADR-0089).
package firewall

import (
	"context"
	"errors"

	"non24.app/core/pairing"
)

// AllowFlag and ForgetFlag start the program only to do that one thing, with an
// administrator's rights, and to end again.
const (
	AllowFlag  = "--let-devices-in"
	ForgetFlag = "--keep-devices-out"
)

// ErrRefused is the person answering No.
var ErrRefused = errors.New("the system was told No")

// Open says whether devices on this network get through to the program.
func Open(program string) bool { return open(program) }

// Ask has the system ask whether devices may reach the program, and waits for
// the answer to take effect.
func Ask(ctx context.Context, program string) error { return ask(ctx, program) }

// AskToForget has the system ask whether that may be taken back, for a program
// that is being removed. Without a rule there is nothing to ask.
func AskToForget(ctx context.Context, program string) error { return askToForget(ctx, program) }

// Allow lets devices in, for a program started with AllowFlag.
func Allow(program string) error { return allow(program) }

// Forget takes back what Allow did.
func Forget(program string) error { return forget(program) }

// LetIn is the command with which the person lets devices reach a port, where a
// firewall that ZeitBoard cannot ask may be keeping them out. Elsewhere it is "".
// The environment is for the firewall's own program.
func LetIn(ctx context.Context, port int, environment []string) string {
	return letIn(ctx, port, environment)
}

const (
	firstPort = pairing.DefaultPort
	lastPort  = pairing.LastPort
)
