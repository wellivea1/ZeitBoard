package main

import (
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"non24.app/core/storage/sqlite"
)

// No refusal reads as it came over the wire: not its status, not its JSON.
func TestServerRefusalsReadAsSentences(t *testing.T) {
	refused := func(status int, body string) error { return backendHTTPError{StatusCode: status, Message: body} }
	for _, tc := range []struct {
		err  error
		want string
	}{
		{refused(http.StatusForbidden, `{"error":"invalid enrollment secret"}`), "That is not the enrollment secret your server has."},
		{refused(http.StatusUnauthorized, `{"error":"authentication required"}`), "Your server no longer knows this computer. Connect it again under Settings › Sync."},
		{refused(http.StatusConflict, `{"error":"proposal already decided"}`), "You already answered this."},
		{refused(http.StatusNotFound, "404 page not found"), "Your server runs an older ZeitBoard. Update it."},
		{refused(http.StatusNotFound, `{"error":"device not found"}`), "That is no longer on your server."},
		{refused(http.StatusInternalServerError, `{"error":"sync push failed"}`), "Your server ran into a problem. Try again in a while."},
		{refused(http.StatusBadRequest, `{"error":"invalid sync batch"}`), "Your server refused that."},
		{errors.New("decode page: unexpected EOF"), "That did not finish. Everything on this computer is as it was. Try again."},
		{fmt.Errorf("pull tasks: %w", errServerRestored), errServerRestored.Error()},
		{nil, ""},
	} {
		if got := serverErrorWords(tc.err); got != tc.want {
			t.Errorf("%v reads %q, want %q", tc.err, got, tc.want)
		}
	}
	for reason, words := range serverRefusals {
		if strings.Contains(words, reason) || !strings.HasSuffix(words, ".") {
			t.Errorf("%q reads %q", reason, words)
		}
	}
}

// A server that made its own certificate is not said to be down.
func TestAnUntrustedCertificateIsToldFromAServerThatIsDown(t *testing.T) {
	untrusted := &url.Error{Op: "Get", URL: "https://zeitboard.example", Err: x509.UnknownAuthorityError{}}
	if got := unanswered(untrusted); !errors.Is(got, errServerCertificate) {
		t.Errorf("an untrusted certificate reads %v", got)
	}
	if got := unanswered(errors.New("connection refused")); !errors.Is(got, errBackendUnreachable) {
		t.Errorf("a server that is down reads %v", got)
	}
}

func TestOnlyWhatWasWrittenForTheOwnerIsShown(t *testing.T) {
	for message, want := range map[string]string{
		"save task: " + sqlite.ErrTaskRevisionConflict.Error(): sqlite.ErrTaskRevisionConflict.Error(),
		"3 people are listed.":                                 "3 people are listed.",
		"Add it yourself: tomorrow at 9:00 AM.":                "Add it yourself: tomorrow at 9:00 AM.",
		"task revision conflict":                               "",
		"open C:\\data\\zeitboard.db: access denied":           "",
		"": "",
	} {
		got, ok := ownerSentence(message)
		if !ok {
			got = ""
		}
		if got != want {
			t.Errorf("%q gives %q, want %q", message, got, want)
		}
	}
	closed := recordsClosed(errors.New("unable to open database file (14)"))
	if closed.Error() != errRecordsClosed.Error() || errors.Unwrap(closed) == nil {
		t.Errorf("closed records read %v and lose their cause", closed)
	}
}
