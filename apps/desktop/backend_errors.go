package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"
)

// What a failed exchange with the owner's server means, in words for the owner.
//
// The screen used to show the exchange itself: "backend returned HTTP 403:
// {"error":"invalid enrollment secret"}".

// errServerCertificate is a server this computer cannot verify, which is what
// a server that made its own certificate looks like until it is chosen.
var errServerCertificate = errors.New("This computer does not trust your server's certificate. If your server made its own, choose it under Settings › Sync.")

// errServerUnreadable is an answer in a shape this version does not know.
var errServerUnreadable = errors.New("Your server sent something ZeitBoard could not read. Check that both run the same version.")

// errServerRestored is a server whose history is behind what was read from it.
var errServerRestored = errors.New("Your server was set back to an earlier state. Connect to it again under Settings › Sync.")

// serverRefusals are the refusals whose reason the owner can act on.
var serverRefusals = map[string]string{
	"invalid enrollment secret":            "That is not the enrollment secret your server has.",
	"authentication required":              "Your server no longer knows this computer. Connect it again under Settings › Sync.",
	"proposal already decided":             "You already answered this.",
	"request already decided":              "You already answered this.",
	"approval token expired":               "This is no longer waiting for an answer. Reload the list.",
	"invalid approval token":               "This is no longer waiting for an answer. Reload the list.",
	"share profile not found":              "That link is no longer on your server.",
	"this link no longer carries messages": "That link no longer carries messages.",
	"this conversation is closed":          "That conversation is closed.",
	"server history changed after a restore; re-enroll to reconcile records": errServerRestored.Error(),
}

// serverErrorWords is what to tell the owner about err.
func serverErrorWords(err error) string {
	if err == nil {
		return ""
	}
	var refused backendHTTPError
	if errors.As(err, &refused) {
		return refusalWords(refused)
	}
	if words, ok := ownerSentence(err.Error()); ok {
		return words
	}
	return "That did not finish. Everything on this computer is as it was. Try again."
}

func refusalWords(refused backendHTTPError) string {
	var body struct {
		Error string `json:"error"`
	}
	reason := strings.TrimSpace(refused.Message)
	if json.Unmarshal([]byte(refused.Message), &body) == nil && body.Error != "" {
		reason = body.Error
	}
	if words, known := serverRefusals[reason]; known {
		return words
	}
	switch status := refused.StatusCode; {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return "Your server did not accept this computer. Connect it again under Settings › Sync."
	case status == http.StatusNotFound && body.Error == "":
		// No such address on that server, rather than no such record.
		return "Your server runs an older ZeitBoard. Update it."
	case status == http.StatusNotFound:
		return "That is no longer on your server."
	case status == http.StatusConflict:
		return "That changed on your server meanwhile. Try again."
	case status == http.StatusTooManyRequests:
		return "Your server is busy. Try again in a minute."
	case status >= http.StatusInternalServerError:
		return "Your server ran into a problem. Try again in a while."
	default:
		return "Your server refused that."
	}
}

// unanswered says why a request got no answer: a certificate that is not
// trusted looks like a server that is down until it is told apart.
func unanswered(err error) error {
	var untrusted *tls.CertificateVerificationError
	var unknown x509.UnknownAuthorityError
	if errors.As(err, &untrusted) || errors.As(err, &unknown) {
		return errServerCertificate
	}
	return errBackendUnreachable
}

// ownerSentence finds the sentence written for the owner in an error, past
// anything code on the way put before it ("save task: That task changed…").
//
// An error for the log is a lowercase clause without a full stop, by Go
// convention, and one for the owner is a sentence. The window keeps to the
// same rule (wailsBridge.ts), so an error nobody wrote for the owner is never
// shown to them.
func ownerSentence(message string) (string, bool) {
	message = strings.TrimSpace(message)
	for {
		first, _ := utf8.DecodeRuneInString(message)
		if unicode.IsUpper(first) || unicode.IsDigit(first) {
			last, _ := utf8.DecodeLastRuneInString(message)
			return message, strings.ContainsRune(".!?…", last)
		}
		_, rest, found := strings.Cut(message, ": ")
		if !found {
			return "", false
		}
		message = rest
	}
}
