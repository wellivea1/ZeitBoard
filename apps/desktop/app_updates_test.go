package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"non24.app/core/version"
)

type releases struct {
	tag   string
	asked int
}

func (r *releases) Do(*http.Request) (*http.Response, error) {
	r.asked++
	if r.tag == "" {
		return nil, errors.New("offline")
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"tag_name":"` + r.tag + `"}`))}, nil
}

func withReleases(t *testing.T, tag string) *releases {
	t.Helper()
	fake := &releases{tag: tag}
	before := releasesHTTP
	releasesHTTP = fake
	t.Cleanup(func() { releasesHTTP = before })
	return fake
}

func TestGitHubIsAskedOnlyWhenThatWasChosen(t *testing.T) {
	app := newTestApp(t)
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	app.nowFn = func() time.Time { return now }
	fake := withReleases(t, "v99.0.0")
	app.lookForUpdateDaily(context.Background())
	if update := app.GetUpdate(); fake.asked != 0 || update.Daily || update.Asked || update.Version != version.Number {
		t.Fatalf("GitHub was asked %d times unasked: %+v", fake.asked, update)
	}
	if _, err := app.SetDailyUpdates(UpdateInput{Daily: true}); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		app.lookForUpdateDaily(context.Background())
		now = now.Add(7 * time.Hour)
	}
	if update := app.GetUpdate(); fake.asked != 1 || update.Newest != "99.0.0" || update.Hidden {
		t.Fatalf("asked %d times within a day: %+v", fake.asked, update)
	}
	now = now.Add(4 * time.Hour)
	app.lookForUpdateDaily(context.Background())
	if fake.asked != 2 {
		t.Fatalf("asked %d times in the next day", fake.asked)
	}
}

func TestAHiddenVersionIsNamedAgainByItsSuccessor(t *testing.T) {
	app := newTestApp(t)
	fake := withReleases(t, "v99.0.0")
	if _, err := app.LookForUpdate(); err != nil {
		t.Fatal(err)
	}
	if hidden, err := app.HideUpdate(); err != nil || !hidden.Hidden {
		t.Fatalf("hidden %+v, %v", hidden, err)
	}
	fake.tag = "v99.1.0"
	if found, err := app.LookForUpdate(); err != nil || found.Hidden || found.Newest != "99.1.0" {
		t.Fatalf("found %+v, %v", found, err)
	}
	var opened string
	before := openInBrowser
	openInBrowser = func(_ context.Context, address string) { opened = address }
	defer func() { openInBrowser = before }()
	app.OpenUpdatePage()
	if opened != version.ReleasesPage+"/tag/v99.1.0" {
		t.Fatalf("opened %s", opened)
	}
	// Once this version is the newest, there is nothing to say.
	fake.tag = "v" + version.Number
	if found, err := app.LookForUpdate(); err != nil || found.Newest != "" || !found.Asked {
		t.Fatalf("found %+v, %v", found, err)
	}
	fake.tag = ""
	if _, err := app.LookForUpdate(); err == nil || !strings.HasSuffix(err.Error(), ".") {
		t.Fatalf("offline: %v, want a sentence", err)
	}
}
