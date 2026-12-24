package version

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// ReleasesPage is where every version is downloaded.
	ReleasesPage = "https://github.com/wellivea1/ZeitBoard/releases"
	// PhoneApp is the newest version's file for the phone. A phone that opens
	// this address downloads it, without a page in between.
	PhoneApp  = ReleasesPage + "/latest/download/ZeitBoard.apk"
	latestURL = "https://api.github.com/repos/wellivea1/ZeitBoard/releases/latest"

	lookTimeout     = 20 * time.Second
	maxReleaseBytes = 1 << 20
)

// ErrNoAnswer is GitHub not answering, for the person.
var ErrNoAnswer = errors.New("GitHub could not be reached. Try again later.")

// Newer says whether one version comes after another. What is no version comes
// after nothing.
func Newer(one, other string) bool {
	first, firstOK := parse(one)
	second, secondOK := parse(other)
	if !firstOK || !secondOK {
		return false
	}
	for i := range first {
		if first[i] != second[i] {
			return first[i] > second[i]
		}
	}
	return false
}

func parse(text string) (parts [3]int, ok bool) {
	numbers := strings.Split(strings.TrimPrefix(text, "v"), ".")
	if len(numbers) != len(parts) {
		return parts, false
	}
	for i, number := range numbers {
		value, err := strconv.Atoi(number)
		if err != nil || value < 0 || number != strconv.Itoa(value) {
			return parts, false
		}
		parts[i] = value
	}
	return parts, true
}

// Doer sends the one request this makes.
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// Latest asks GitHub which version is the newest one released, or gives "" when
// there is none yet. It sends nothing about the person or this computer, not even
// the version it is of.
func Latest(ctx context.Context, client Doer) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, lookTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, latestURL, nil)
	if err != nil {
		return "", err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "ZeitBoard")
	response, err := client.Do(request)
	if err != nil {
		return "", ErrNoAnswer
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return "", nil
	default:
		return "", ErrNoAnswer
	}
	var release struct {
		Tag        string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxReleaseBytes)).Decode(&release); err != nil {
		return "", ErrNoAnswer
	}
	parts, ok := parse(release.Tag)
	if !ok || release.Draft || release.Prerelease {
		return "", nil
	}
	return fmt.Sprintf("%d.%d.%d", parts[0], parts[1], parts[2]), nil
}

// Page is where one version is downloaded.
func Page(number string) string {
	if _, ok := parse(number); !ok {
		return ReleasesPage + "/latest"
	}
	return ReleasesPage + "/tag/v" + url.PathEscape(strings.TrimPrefix(number, "v"))
}
