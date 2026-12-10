package setup

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lwlee2608/whatsapp-mcp/internal/config"
	"github.com/lwlee2608/whatsapp-mcp/internal/whatsapp/fixture"
)

var mac = Host{OS: "darwin", App: "Ghostty"}

func denied(t *testing.T) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "ChatStorage.sqlite")
	if err := os.WriteFile(file, nil, 0); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestRun(t *testing.T) {
	ctx := context.Background()
	var out bytes.Buffer
	if err := Run(ctx, Options{DBPath: fixture.Build(t), Out: &out}); err != nil || !strings.Contains(out.String(), "✓ Database") {
		t.Fatalf("run = %q, %v", out.String(), err)
	}
	out.Reset()
	if err := Run(ctx, Options{DBPath: denied(t), Out: &out, Host: mac}); err == nil || !strings.Contains(out.String(), "Full Disk Access") {
		t.Fatalf("run = %q, %v", out.String(), err)
	}
	out.Reset()
	if err := Run(ctx, Options{DBPath: "/nonexistent/ChatStorage.sqlite", Out: &out, Host: mac}); err == nil || !strings.Contains(out.String(), "Install the WhatsApp Mac app") || strings.Contains(out.String(), "Full Disk Access lets") {
		t.Fatalf("run = %q, %v", out.String(), err)
	}
}

func TestAllowChatAndStatus(t *testing.T) {
	ctx := context.Background()
	var out bytes.Buffer
	opts := Options{ConfigDir: t.TempDir(), DBPath: fixture.Build(t), Out: &out, Host: mac}

	if err := AllowChat(ctx, opts); err != nil || !strings.Contains(out.String(), "Family (group, "+fixture.GroupJID+")") {
		t.Fatalf("list = %q, %v", out.String(), err)
	}
	opts.Query = "a"
	if err := AllowChat(ctx, opts); err == nil || !strings.Contains(err.Error(), "no chat added") {
		t.Fatalf("ambiguous = %v", err)
	}
	opts.Query = "ali"
	if err := AllowChat(ctx, opts); err != nil {
		t.Fatal(err)
	}
	cfg, _ := config.Load(opts.ConfigDir)
	if len(cfg.Chats) != 1 || cfg.Chats[0].ID != fixture.AliJID || cfg.All {
		t.Fatalf("config = %+v", cfg)
	}

	out.Reset()
	if err := Status(ctx, opts); err != nil || !strings.Contains(out.String(), "✓ Ali ("+fixture.AliJID+")") {
		t.Fatalf("status = %q, %v", out.String(), err)
	}
	if err := AllowAll(opts); err != nil {
		t.Fatal(err)
	}
	if cfg, _ = config.Load(opts.ConfigDir); !cfg.All || len(cfg.Chats) != 1 {
		t.Fatalf("config = %+v", cfg)
	}

	out.Reset()
	opts.DBPath = denied(t)
	if err := Status(ctx, opts); err == nil || !strings.Contains(out.String(), "Full Disk Access") {
		t.Fatalf("status = %q, %v", out.String(), err)
	}
}
