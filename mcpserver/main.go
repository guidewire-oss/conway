// conway-mcp lets an AI assistant read a person's Conway plans. It speaks the
// Model Context Protocol over standard input and output and calls Conway's
// HTTP API with a read-only access token (specs/038-assistant-tool-server.md).
//
//	CONWAY_URL=https://conway.example.com CONWAY_TOKEN=cwy_... conway-mcp
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const usage = `conway-mcp lets an AI assistant read your Conway plans. It is started by the
assistant, not by hand: it speaks the Model Context Protocol on standard input
and output and offers read-only tools.

Usage:
  conway-mcp            serve tools to the assistant that started it
  conway-mcp --check    test the settings and the connection, then exit
  conway-mcp --version  print the version
  conway-mcp --help     print this text

Settings, from the environment:
  CONWAY_URL    your Conway address, for example https://conway.example.com
  CONWAY_TOKEN  an access token: in Conway, the menu beside your name, API tokens

To register it with Claude Code, use Conway's install script, which tests
the settings first and keeps the token out of every command line:
  https://github.com/guidewire-oss/conway/blob/main/docs/ASSISTANT-TOOLS.md

`

func main() {
	// Standard output belongs to the protocol; everything else goes to standard error.
	log.SetOutput(os.Stderr)
	log.SetFlags(0)
	log.SetPrefix("conway-mcp: ")

	c := newConway(os.Getenv)
	if code, handled := command(os.Args[1:], c, os.Stdout, os.Stderr); handled {
		os.Exit(code)
	}
	if err := c.ready(); err != nil {
		// Not fatal: every tool call repeats this where the person will see it.
		log.Print(err)
	}
	if err := serve(c); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

// serve runs the protocol until the assistant closes standard input or the
// process is told to stop. Neither of those is a failure.
func serve(c *conway) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := newServer(c, version).Run(ctx, &mcp.StdioTransport{})
	if errors.Is(err, context.Canceled) || errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

// command handles the arguments a person types. With none, it reports
// handled=false and the caller serves the protocol.
func command(args []string, c *conway, stdout, stderr io.Writer) (code int, handled bool) {
	if len(args) == 0 {
		return 0, false
	}
	if len(args) > 1 {
		// "--check --typo" must not run the check and report success. The
		// arguments are counted, not repeated: one of them may be a token
		// typed where it does not belong.
		fmt.Fprintf(stderr, "conway-mcp: one argument at most, but got %d. Settings come from the environment, not from arguments.\n\n%s", len(args), usage)
		return 2, true
	}
	switch strings.TrimLeft(args[0], "-") {
	case "help", "h":
		fmt.Fprint(stdout, usage)
		return 0, true
	case "version":
		fmt.Fprintln(stdout, "conway-mcp", version)
		return 0, true
	case "check":
		return check(c, stdout, stderr), true
	}
	fmt.Fprintf(stderr, "conway-mcp: %q is not something conway-mcp understands.\n\n%s", args[0], usage)
	return 2, true
}

// check makes the one request that proves the address and the token work, so
// a person can test their settings without an assistant in the way.
func check(c *conway, stdout, stderr io.Writer) int {
	raw, err := c.call(context.Background(), http.MethodGet, "/api/me", nil, nil)
	if err != nil {
		fmt.Fprintln(stderr, "conway-mcp:", err)
		return 1
	}
	var me struct {
		Username string   `json:"username"`
		Roles    []string `json:"roles"`
	}
	if json.Unmarshal(raw, &me) != nil || me.Username == "" {
		fmt.Fprintf(stderr, "conway-mcp: %s answered, but not as Conway does. Check CONWAY_URL.\n", c.base)
		return 1
	}
	// call has already scrubbed the token out of the answer these came from.
	fmt.Fprintf(stdout, "Connected to %s as %s (roles: %s). The assistant can now use the tools.\n",
		c.base, me.Username, strings.Join(me.Roles, ", "))
	return 0
}
