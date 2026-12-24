package shell

import (
	"context"
	"errors"
	"testing"
)

func TestAClosedDialogIsAnEmptyAnswer(t *testing.T) {
	for _, message := range []string{"cancelled by user", "show dialog: Cancelled by user"} {
		if path, err := chosen("", errors.New(message)); path != "" || err != nil {
			t.Fatalf("%q read as %q, %v", message, path, err)
		}
	}
	failure := errors.New("no such folder")
	if _, err := chosen("", failure); !errors.Is(err, failure) {
		t.Fatalf("a real failure was hidden: %v", err)
	}
	if path, err := chosen(`C:\nights.csv`, nil); path != `C:\nights.csv` || err != nil {
		t.Fatalf("a choice was lost: %q, %v", path, err)
	}
}

func TestNothingIsAskedOrAnnouncedWithoutAWindow(t *testing.T) {
	if _, err := OpenFileDialog(context.Background(), OpenDialogOptions{}); err == nil {
		t.Fatal("a dialog was offered with no window to show it over")
	}
	if _, err := SaveFileDialog(context.Background(), SaveDialogOptions{}); err == nil {
		t.Fatal("a dialog was offered with no window to show it over")
	}
	Announce(context.Background(), "zeitboard:sync-applied")
	OpenBrowser(context.Background(), "https://example.test/")
}
