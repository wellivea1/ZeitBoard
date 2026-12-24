package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"non24.app/core/platform/firewall"
	"non24.app/core/qrcode"
	"non24.app/server/internal/daemon"
	"non24.app/server/internal/service"
)

var errNoServer = errors.New("There is no ZeitBoard server set up on this computer. Set one up with \"zeitboardd setup\", or name its configuration with -config.")

// pair shows a code for a new device: in the terminal, or, for the setup file,
// as files in a folder.
func pair(ctx context.Context, options *flag.FlagSet, config *string, args []string, out io.Writer) error {
	into := options.String("into", "", "")
	if err := options.Parse(args); err != nil {
		return err
	}
	if *config == "" {
		if *config = service.ConfigPath(); *config != "" {
			if err := service.ActAsServer(); err != nil {
				return err
			}
		}
	}
	if *into != "" {
		// Whoever reads the folder is told there what went wrong.
		return reported(filepath.Join(*into, problemFile), showInFiles(ctx, *config, *into))
	}
	if *config == "" {
		return errNoServer
	}
	waiting, err := daemon.OpenPairing(ctx, *config)
	if errors.Is(err, fs.ErrPermission) {
		return asAdministrator()
	}
	if err != nil {
		return err
	}
	restore := terminalDraws()
	defer restore()
	return showInTerminal(ctx, *config, waiting, os.Stdin, out)
}

// where says which computer this is, for someone with several.
func where(waiting *daemon.Waiting) string {
	return strings.Join(append([]string{waiting.Name}, waiting.Link.Hosts...), ", ")
}

func showInTerminal(ctx context.Context, config string, waiting *daemon.Waiting, in io.Reader, out io.Writer) error {
	enter := bufio.NewReader(in)
	for {
		drawn, err := qrcode.Terminal(waiting.Link.String())
		if err != nil {
			return errors.Join(err, waiting.Close())
		}
		fmt.Fprintf(out, "\n%s\nScan this in ZeitBoard on your phone, or type this code there or on your other computer:\n\n    %s\n\n%s\nIt works once, and a new one follows after ten minutes. Ctrl+C ends.\n",
			drawn, waiting.Link.Code.Grouped(), where(waiting))
		if command := firewall.LetIn(ctx, waiting.Link.Port, os.Environ()); command != "" {
			fmt.Fprintf(out, "If the device does not connect, a firewall may be keeping it out. This lets it in:\n\n    %s\n", command)
		}
		name, err := waiting.Device(ctx)
		if closed := waiting.Close(); err == nil {
			err = closed
		}
		switch {
		case errors.Is(err, context.Canceled):
			return nil
		case err == nil:
			fmt.Fprintf(out, "\n%s is connected.\nPress Enter for another code, or close this window.\n", name)
			if _, err := enter.ReadString('\n'); err != nil {
				return nil //nolint:nilerr // Nobody is there to ask for another.
			}
		case !errors.Is(err, daemon.ErrCodeEnded):
			return err
		}
		if waiting, err = daemon.OpenPairing(ctx, config); err != nil {
			return err
		}
	}
}

// The files showInFiles writes. The words have three lines: the code, which
// computer this is, and the last device that came.
const (
	wordsFile   = "code.txt"
	imageFile   = "code.bmp"
	problemFile = "problem.txt"
	imageUnit   = 8
)

// showInFiles keeps a code in a folder, and a new one after it, until the folder
// is gone.
func showInFiles(ctx context.Context, config, folder string) error {
	if config == "" {
		return errNoServer
	}
	came := ""
	for {
		waiting, err := daemon.OpenPairing(ctx, config)
		if err != nil {
			return err
		}
		image, err := qrcode.Bitmap(waiting.Link.String(), imageUnit)
		if err == nil {
			err = replaceFile(filepath.Join(folder, imageFile), image)
		}
		if err == nil {
			err = replaceFile(filepath.Join(folder, wordsFile), []byte(waiting.Link.Code.Grouped()+"\r\n"+where(waiting)+"\r\n"+came+"\r\n"))
		}
		if err != nil {
			return errors.Join(err, waiting.Close())
		}
		looking, stop := whileThere(ctx, folder)
		name, err := waiting.Device(looking)
		stop()
		if closed := waiting.Close(); err == nil {
			err = closed
		}
		switch {
		case errors.Is(err, context.Canceled):
			return nil
		case err == nil:
			came = name
		case !errors.Is(err, daemon.ErrCodeEnded):
			return err
		}
	}
}
