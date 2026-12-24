package program

import (
	"io"
	"os"
	"os/exec"
	"strconv"
	"syscall"
)

// keeping ends the process that holds the unpacked file, when ZeitBoard ends.
var keeping io.Closer

// KeepUnpacked keeps the unpacked AppImage there for a few seconds after
// ZeitBoard has ended, in whatever way, and has no other program hold it.
//
// The AppImage's starter gave ZeitBoard a pipe, and puts the unpacked file away
// once nobody has it open any more. The web view's own processes do not get it.
// They end a moment after ZeitBoard, and crashed when their program was gone.
func KeepUnpacked() {
	if !FromAppImage() {
		return
	}
	// It reads until ZeitBoard has ended. A session of its own keeps it from being
	// ended along with ZeitBoard from a terminal.
	keeper := exec.Command("/bin/sh", "-c", "read -r end; sleep 5")
	keeper.Dir, keeper.Env = "/", Environment()
	keeper.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if end, err := keeper.StdinPipe(); err == nil && keeper.Start() == nil {
		keeping = end
	}
	// From here on nothing ZeitBoard starts takes the pipe over: a browser that did
	// would hold the file for as long as it runs.
	open, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return
	}
	for _, entry := range open {
		if number, err := strconv.Atoi(entry.Name()); err == nil && number > syscall.Stderr {
			syscall.CloseOnExec(number)
		}
	}
}
