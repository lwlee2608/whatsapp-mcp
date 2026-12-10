package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/lwlee2608/whatsapp-mcp/internal/config"
	"github.com/lwlee2608/whatsapp-mcp/internal/setup"
	"github.com/lwlee2608/whatsapp-mcp/internal/tools"
	"github.com/lwlee2608/whatsapp-mcp/internal/whatsapp"
)

var AppVersion = "dev"

const usage = `Usage:
  whatsapp-mcp                       run the MCP server on stdio
  whatsapp-mcp setup [--no-register] check the database opens, and register with Claude Code
  whatsapp-mcp allow chat [name|id]  list chats, or allow one
  whatsapp-mcp allow all             allow every chat
  whatsapp-mcp status                show the database and the allowed chats
  whatsapp-mcp --version             print the version
`

func main() {
	initLogger(os.Getenv("LOG_LEVEL"))

	args := os.Args[1:]
	switch {
	case len(args) == 0:
		serve()
	case len(args) == 1 && args[0] == "--version":
		fmt.Println(AppVersion)
	case len(args) > 0 && args[0] == "setup":
		runSetup(args[1:])
	case len(args) > 1 && args[0] == "allow" && args[1] == "chat":
		run(strings.Join(args[2:], " "), setup.AllowChat)
	case len(args) == 2 && args[0] == "allow" && args[1] == "all":
		run("", func(_ context.Context, opts setup.Options) error { return setup.AllowAll(opts) })
	case len(args) == 1 && args[0] == "status":
		run("", setup.Status)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
}

func paths() (string, string, error) {
	dir, err := config.Dir()
	if err != nil {
		return "", "", err
	}
	if db := os.Getenv("WHATSAPP_MCP_DB"); db != "" {
		db, err := filepath.Abs(db)
		return dir, db, err
	}
	db, err := whatsapp.DefaultPath()
	return dir, db, err
}

func serve() {
	slog.Info("whatsapp-mcp", "version", AppVersion)
	dir, db, err := paths()
	if err != nil {
		slog.Error("paths", "error", err)
		os.Exit(1)
	}
	if err := tools.NewServer(dir, db, AppVersion, setup.CurrentHost()).Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(query string, cmd func(context.Context, setup.Options) error) {
	dir, db, err := paths()
	if err == nil {
		err = cmd(context.Background(), setup.Options{ConfigDir: dir, DBPath: db, Out: os.Stdout, Query: query, Host: setup.CurrentHost()})
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "✗", err)
		os.Exit(1)
	}
}
