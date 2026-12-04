// Command uex-mcp is a Model Context Protocol server for the UEX Corp API
// (uexcorp.space), serving Star Citizen trade data over stdio.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/xenoweaver/sc-mcp/internal/refdata"
	"github.com/xenoweaver/sc-mcp/internal/scwiki"
	"github.com/xenoweaver/sc-mcp/internal/tools"
	"github.com/xenoweaver/sc-mcp/internal/uex"
)

const (
	appName = "Mabinigion"
	version = "0.3.0"
)

func main() {
	log.SetOutput(os.Stderr) // stdout carries the MCP protocol
	log.SetPrefix("uex-mcp: ")
	log.SetFlags(0)

	baseURL := flag.String("base-url", envOr("UEX_BASE_URL", uex.DefaultBaseURL), "UEX API base URL")
	tokenFile := flag.String("token-file", os.Getenv("UEX_TOKEN_FILE"),
		"file holding the UEX bearer token (default: .bearer in the working directory, then beside the executable)")
	wikiURL := flag.String("wiki-url", envOr("SCWIKI_BASE_URL", scwiki.DefaultBaseURL), "Star Citizen Wiki API base URL (blueprints, missions, ships, items)")
	flag.Parse()

	token, source := loadToken(*tokenFile)
	if token == "" {
		log.Print("no UEX token found (set UEX_API_TOKEN or --token-file); continuing unauthenticated")
	} else {
		log.Printf("using UEX token from %s", source)
	}

	userAgent := fmt.Sprintf("%s/%s (uex-mcp)", appName, version)
	client := uex.New(uex.Options{BaseURL: *baseURL, Token: token, UserAgent: userAgent})
	// The wiki API is a separate service: it never receives the UEX token.
	wiki := scwiki.New(*wikiURL, userAgent, nil)
	server := mcp.NewServer(
		&mcp.Implementation{Name: "uex-mcp", Title: "UEX Star Citizen trade data", Version: version},
		&mcp.ServerOptions{Instructions: tools.Instructions},
	)
	tools.Register(server, &tools.Deps{Client: client, Ref: refdata.New(client), Wiki: wiki})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := server.Run(ctx, &mcp.StdioTransport{}); err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}

// loadToken returns the bearer token and a description of where it came
// from. The token itself is never logged.
func loadToken(file string) (token, source string) {
	if t := strings.TrimSpace(os.Getenv("UEX_API_TOKEN")); t != "" {
		return t, "UEX_API_TOKEN"
	}
	candidates := []string{file}
	if file == "" {
		candidates = []string{".bearer"}
		if exe, err := os.Executable(); err == nil {
			candidates = append(candidates, filepath.Join(filepath.Dir(exe), ".bearer"))
		}
	}
	for _, p := range candidates {
		b, err := os.ReadFile(p)
		if err != nil {
			if file != "" {
				log.Printf("cannot read token file: %v", err)
			}
			continue
		}
		if t := strings.TrimSpace(string(b)); t != "" {
			return t, p
		}
	}
	return "", ""
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
