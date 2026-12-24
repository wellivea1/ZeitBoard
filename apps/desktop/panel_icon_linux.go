package main

import _ "embed"

// panelIcon is drawn beside the clock. Windows takes it from the program itself.
//
//go:embed build/windows/icon.ico
var panelIcon []byte
