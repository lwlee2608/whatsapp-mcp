package setup

import (
	"context"
	"strings"
	"testing"

	"github.com/lwlee2608/whatsapp-mcp/internal/whatsapp/fixture"
)

func TestInstructions(t *testing.T) {
	ctx := context.Background()
	blocked, missing := denied(t), "/nonexistent/ChatStorage.sqlite"
	for _, tc := range []struct {
		name, db string
		host     Host
		want     []string
	}{
		{"ok", fixture.Build(t), mac, []string{"allow_chat", "whatsapp-setup"}},
		{"named app", blocked, mac, []string{"could not open", "Turn on Ghostty.", "Quit Ghostty with Cmd+Q", "not need it"}},
		{"unknown app", blocked, Host{}, []string{"Turn on your terminal app, or the Claude app"}},
		{"no database", missing, mac, []string{"could not find", "Install the WhatsApp Mac app"}},
	} {
		got := Instructions(ctx, tc.db, tc.host)
		for _, w := range tc.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %q lacks %q", tc.name, got, w)
			}
		}
	}
}

func TestCurrentHost(t *testing.T) {
	t.Setenv("__CFBundleIdentifier", "com.mitchellh.ghostty")
	if got := CurrentHost().App; got != "Ghostty" {
		t.Errorf("known app = %q", got)
	}
	t.Setenv("__CFBundleIdentifier", "dev.zed.Zed")
	if got := CurrentHost().App; got != "" {
		t.Errorf("unknown app = %q", got)
	}
}
