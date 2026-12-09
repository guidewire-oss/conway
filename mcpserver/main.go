// conway-mcp lets an AI assistant read a person's Conway plans. It speaks the
// Model Context Protocol over standard input and output and calls Conway's
// HTTP API with a read-only access token (specs/038-assistant-tool-server.md).
//
//	CONWAY_URL=https://conway.example.com CONWAY_TOKEN=cwy_... conway-mcp
package main

import (
	"context"
	"errors"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	// Standard output belongs to the protocol; everything else goes to standard error.
	log.SetOutput(os.Stderr)
	log.SetFlags(0)
	log.SetPrefix("conway-mcp: ")

	c := newConway(os.Getenv)
	if err := c.ready(); err != nil {
		// Not fatal: every tool call repeats this where the person will see it.
		log.Print(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := newServer(c, version).Run(ctx, &mcp.StdioTransport{})
	if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, io.EOF) {
		log.Print(err)
		os.Exit(1)
	}
}
