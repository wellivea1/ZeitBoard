package main

import (
	"errors"
	"strings"
	"testing"
)

func TestAMissingWindowIsExplained(t *testing.T) {
	broken := errors.New("the controller failed")
	if words := whyNoWindow(true, broken); !strings.Contains(words, "WebView2") || strings.Contains(words, broken.Error()) {
		t.Fatalf("without WebView2: %s", words)
	}
	if words := whyNoWindow(false, broken); !strings.Contains(words, broken.Error()) || strings.Contains(words, "WebView2") {
		t.Fatalf("with it: %s", words)
	}
	sayWhyNoWindow(broken) // An ordinary error is no reason for a message.
}
