package main

import (
	"os"
	"strconv"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// developmentServer is where a build made with the "server" tag serves the
// real app to a browser, for working on it. A build without the tag, which is
// every build anyone installs, has no such server and ignores this.
func developmentServer() application.ServerOptions {
	port, err := strconv.Atoi(os.Getenv("ZEITBOARD_DEV_PORT"))
	if err != nil || port <= 0 || port > 65535 {
		port = 34115
	}
	return application.ServerOptions{Host: "127.0.0.1", Port: port}
}
