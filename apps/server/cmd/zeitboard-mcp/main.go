// Command zeitboard-mcp gives an assistant a few tools on the owner's ZeitBoard
// server (ADR-0012). It joins the server once, with a code like any other
// device, and then runs for the assistant that starts it.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	"non24.app/core/pairing"
	"non24.app/server/internal/mcp"
)

const usage = `zeitboard-mcp gives an assistant a few tools on your ZeitBoard server.

  zeitboard-mcp connect CODE            join the server that shows the code
  zeitboard-mcp connect CODE ADDRESS    the same, for a server on another network
  zeitboard-mcp                         run, for the assistant that starts it

ZeitBoard shows a code in Settings > Devices, and a server on its own shows one
with "zeitboardd pair".
`

func main() {
	log.SetOutput(os.Stderr)
	log.SetFlags(0)
	if len(os.Args) > 1 {
		if os.Args[1] != "connect" || len(os.Args) < 3 {
			fmt.Fprint(os.Stderr, usage)
			os.Exit(2)
		}
		code, address := splitCode(os.Args[2:])
		made, err := mcp.Connect(context.Background(), code, address)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("Connected to %s. The assistant can start zeitboard-mcp now.\n", made.ServerName)
		return
	}
	cfg := mcp.LoadConfig()
	fmt.Fprintln(os.Stderr, cfg.StartupMessage())
	if err := mcp.NewServer(cfg).Serve(context.Background(), os.Stdin, os.Stdout); err != nil {
		log.Fatalf("ZeitBoard connector stopped: %v", err)
	}
}

// splitCode takes a code typed in fours without quotes, and an address after it.
func splitCode(typed []string) (code, address string) {
	for n := 1; n <= len(typed); n++ {
		code = strings.Join(typed[:n], "")
		if _, err := pairing.ParseLink(code); err == nil {
			return code, strings.Join(typed[n:], " ")
		}
	}
	return strings.Join(typed, ""), ""
}
