package version

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type answer func(*http.Request) (*http.Response, error)

func (a answer) Do(request *http.Request) (*http.Response, error) { return a(request) }

func says(status int, body string) answer {
	return func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	}
}

func TestVersionsAreComparedByNumber(t *testing.T) {
	for _, test := range []struct {
		one, other string
		newer      bool
	}{
		{"0.2.0", "0.1.9", true}, {"0.10.0", "0.9.0", true}, {"v1.0.0", "0.99.99", true},
		{"0.1.0", "0.1.0", false}, {"0.1.0", "0.2.0", false}, {"", "0.1.0", false}, {"0.2", "0.1.0", false},
		{"0.2.0-rc1", "0.1.0", false}, {"0.02.0", "0.1.0", false}, {"0.2.0", "nightly", false},
	} {
		if got := Newer(test.one, test.other); got != test.newer {
			t.Errorf("%q newer than %q: %v", test.one, test.other, got)
		}
	}
	if _, ok := parse(Number); !ok {
		t.Errorf("ZeitBoard's own version %q is none", Number)
	}
}

func TestAsksForTheNewestReleaseAndTellsNothing(t *testing.T) {
	var sent *http.Request
	latest, err := Latest(context.Background(), answer(func(request *http.Request) (*http.Response, error) {
		sent = request
		return says(http.StatusOK, `{"tag_name":"v0.2.0","draft":false,"prerelease":false}`)(request)
	}))
	if err != nil || latest != "0.2.0" {
		t.Fatalf("latest %q, %v", latest, err)
	}
	if sent.URL.String() != latestURL || sent.URL.RawQuery != "" || len(sent.Header) != 2 || sent.Header.Get("User-Agent") != "ZeitBoard" {
		t.Fatalf("asked %s with %v", sent.URL, sent.Header)
	}
	for body, status := range map[string]int{`{"tag_name":"v0.2.0","prerelease":true}`: 200, `{"tag_name":"nightly"}`: 200, `{"message":"Not Found"}`: 404} {
		if latest, err := Latest(context.Background(), says(status, body)); err != nil || latest != "" {
			t.Errorf("%s: %q, %v", body, latest, err)
		}
	}
	for _, trouble := range []answer{says(500, ""), says(200, "<html>"), func(*http.Request) (*http.Response, error) { return nil, errors.New("offline") }} {
		if _, err := Latest(context.Background(), trouble); !errors.Is(err, ErrNoAnswer) {
			t.Errorf("trouble read as %v", err)
		}
	}
}

func TestAVersionIsDownloadedFromItsOwnPage(t *testing.T) {
	if page := Page("0.2.0"); page != ReleasesPage+"/tag/v0.2.0" {
		t.Errorf("0.2.0 is at %s", page)
	}
	if page := Page("../evil"); page != ReleasesPage+"/latest" {
		t.Errorf("what is no version is at %s", page)
	}
}
