// Command zeitboard-history says how well ZeitBoard would have forecast a real
// sleep history, without the history leaving the computer or entering the
// repository. It reads the same files the app does.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	"non24.app/core/domain"
	"non24.app/core/sleepfile"
	"non24.app/core/sleepv1"
	storage "non24.app/core/storage/sqlite"
	"non24.app/desktop/internal/history"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("zeitboard-history", flag.ContinueOnError)
	zone := flags.String("zone", "UTC", "the time zone the nights were in, for files that do not say")
	database := flags.String("database", "", "read a copy of ZeitBoard's own database instead of files")
	output := flags.String("out", "", "also write the report to this file")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: zeitboard-history [--zone ZONE] [--out FILE] EXPORT...")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	sessions, err := read(*database, *zone, flags.Args())
	if err != nil {
		return err
	}
	summaries, err := history.RunBacktestMatrix(context.Background(), sessions)
	if err != nil {
		return err
	}
	report := history.FormatBacktestMarkdown(summaries)
	fmt.Print(report)
	if *output == "" {
		return nil
	}
	return os.WriteFile(*output, []byte(report), 0o600)
}

func read(database, zone string, files []string) ([]domain.SleepSession, error) {
	if database != "" {
		store, err := storage.Open(database)
		if err != nil {
			return nil, err
		}
		defer store.Close()
		return store.EffectiveSleepSessions(context.Background())
	}
	if len(files) == 0 {
		return nil, errors.New("name an export, or a folder of them")
	}
	found, err := sleepfile.Read(files...)
	if err != nil {
		return nil, err
	}
	sleeps, err := found.Sleeps(zone, nil)
	if err != nil {
		return nil, err
	}
	for i := range sleeps {
		sleeps[i].ObservationID = fmt.Sprintf("night_%05d", i)
	}
	fmt.Printf("Read %d sleeps; %d entries could not be read.\n\n", len(sleeps), len(found.Unread))
	return sleepv1.Fold(sleeps, nil)
}
