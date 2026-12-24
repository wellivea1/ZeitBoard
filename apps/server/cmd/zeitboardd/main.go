// Command zeitboardd is ZeitBoard's server for a computer that only serves.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"non24.app/core/version"
	"non24.app/server/internal/daemon"
	"non24.app/server/internal/service"
)

const usage = `ZeitBoard's server, for a computer that is always on.

  zeitboardd setup     make its keys, and run it whenever this computer runs
  zeitboardd pair      show a QR Code and a code that connect a phone or computer
  zeitboardd remove    stop it and take it away; what it holds stays
                       (--delete-records deletes that too, for good)
  zeitboardd run       run it here, until this window closes
  zeitboardd version

Options of run and pair:
  -config FILE         its configuration; docs/self-hosting.md says what is in it
Options of run:
  -log FILE            write its log there
  -check-config        only look whether the configuration is right
`

const maxLogBytes = 10 << 20

func main() {
	log.SetFlags(log.LstdFlags)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := start(ctx, os.Args[1:], os.Stdout)
	stop()
	switch {
	case errors.Is(err, flag.ErrHelp):
		fmt.Print(usage)
	case err != nil:
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// start does what the first word says. Without one it runs, as Windows and
// systemd start it.
func start(ctx context.Context, args []string, out io.Writer) error {
	command := "run"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command, args = args[0], args[1:]
	}
	options := flag.NewFlagSet(command, flag.ContinueOnError)
	options.SetOutput(io.Discard)
	config := options.String("config", "", "")
	switch command {
	case "run":
		return run(options, config, args)
	case "pair":
		return pair(ctx, options, config, args, out)
	case "setup":
		// The setup file has no terminal to show an error in.
		report := options.String("report", "", "")
		if err := options.Parse(args); err != nil {
			return err
		}
		if err := reported(*report, service.Setup(ctx)); err != nil {
			return err
		}
		fmt.Fprintln(out, "The server is running, and starts with this computer.\nNow connect your phone or another computer: zeitboardd pair")
		return nil
	case "remove":
		records := options.Bool("delete-records", false, "")
		report := options.String("report", "", "")
		if err := options.Parse(args); err != nil {
			return err
		}
		return reported(*report, service.Remove(ctx, *records))
	case "version":
		fmt.Fprintln(out, version.Number)
		return nil
	case "help":
		return flag.ErrHelp
	}
	return fmt.Errorf("There is no %q. The commands are setup, pair, remove, run and version.", command)
}

func reported(path string, err error) error {
	if path != "" && err != nil {
		if written := os.WriteFile(path, []byte(err.Error()), 0o600); written != nil {
			return errors.Join(err, written)
		}
	}
	return err
}

func run(options *flag.FlagSet, config *string, args []string) error {
	serviceName := options.String("service-name", "", "")
	logPath := options.String("log", "", "")
	checkConfig := options.Bool("check-config", false, "")
	if err := options.Parse(args); err != nil {
		return err
	}
	if *logPath != "" {
		writer, err := daemon.OpenRotatingLog(*logPath, maxLogBytes)
		if err != nil {
			return fmt.Errorf("open log file: %w", err)
		}
		log.SetOutput(writer)
		defer writer.Close()
	}
	if *checkConfig {
		if err := daemon.ValidateConfig(*config); err != nil {
			return fmt.Errorf("validate config: %w", err)
		}
		log.Print("configuration is valid")
		return nil
	}
	err := daemon.Run(*config, *serviceName)
	if err != nil {
		log.Print(err) // Into the log file too, where a service has one.
	}
	return err
}
