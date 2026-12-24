package main

import (
	"errors"
	"fmt"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// sayWhyNoWindow tells the person what the toolkit gives up with. The program
// ends right after it, and there is nowhere else to say it.
func sayWhyNoWindow(err error) {
	var fatal *application.FatalError
	if errors.As(err, &fatal) {
		tellWithoutWindow(whyNoWindow(webViewMissing(), err))
	}
}

func whyNoWindow(missing bool, err error) string {
	if missing {
		return "Windows is missing WebView2, which draws ZeitBoard's window.\n\n" +
			"Open ZeitBoard's setup file again and choose Install again. It fetches WebView2 from Microsoft."
	}
	return fmt.Sprintf("ZeitBoard could not open its window. Restart the computer. If that does not help, install ZeitBoard again: everything you have recorded stays.\n\nWhat was reported: %v", err)
}
