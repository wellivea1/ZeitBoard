package main

import (
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// webViewClient is Microsoft's own number for WebView2. Its installer writes
// the version there, for the computer or for one account.
const webViewClient = `Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`

func webViewMissing() bool {
	for path, root := range map[string]registry.Key{
		`SOFTWARE\WOW6432Node\` + webViewClient: registry.LOCAL_MACHINE,
		`Software\` + webViewClient:             registry.CURRENT_USER,
	} {
		key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		version, _, err := key.GetStringValue("pv")
		_ = key.Close()
		if err == nil && version != "" && version != "0.0.0.0" {
			return false
		}
	}
	return true
}

func tellWithoutWindow(words string) {
	text, err := windows.UTF16PtrFromString(words)
	if err != nil {
		return
	}
	title, _ := windows.UTF16PtrFromString("ZeitBoard")
	_, _ = windows.MessageBox(0, text, title, windows.MB_OK|windows.MB_ICONERROR|windows.MB_SETFOREGROUND)
}
