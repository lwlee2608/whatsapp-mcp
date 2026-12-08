package tools

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/lwlee2608/whatsapp-mcp/internal/config"
	"github.com/lwlee2608/whatsapp-mcp/internal/whatsapp/fixture"
)

var png = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89")

func media(t *testing.T, db, local string, data []byte) string {
	t.Helper()
	file := filepath.Join(filepath.Dir(db), "Message", local)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestDownloadedImageReturnsPathAndInline(t *testing.T) {
	call, _, db := connect(t, config.Config{All: true})
	file := media(t, db, "Media/"+fixture.GroupJID+"/a/b/IMG-1.jpg", png)
	res := call("get_attachment", map[string]any{"message_id": 3})
	out := decode[GetAttachmentOutput](t, res)
	want, _ := filepath.EvalSymlinks(file)
	if out.Path != want || out.Type != "image" || !out.Inline {
		t.Fatalf("out = %+v", out)
	}
	if len(res.Content) != 2 {
		t.Fatalf("content = %d", len(res.Content))
	}
	img, ok := res.Content[1].(*mcp.ImageContent)
	if !ok || img.MIMEType != "image/png" || !bytes.Equal(img.Data, png) {
		t.Fatalf("image = %+v", res.Content[1])
	}
}

func TestLargeOrNonImageIsPathOnly(t *testing.T) {
	call, _, db := connect(t, config.Config{All: true})
	media(t, db, "Media/"+fixture.GroupJID+"/a/b/IMG-1.jpg", append(png, make([]byte, maxImageBytes)...))
	media(t, db, "Media/"+fixture.AliJID+"/c/d/3F2A9C.pdf", []byte("%PDF-1.4"))
	for _, id := range []int{3, 5} {
		res := call("get_attachment", map[string]any{"message_id": id})
		if out := decode[GetAttachmentOutput](t, res); out.Inline || out.Path == "" || len(res.Content) != 1 {
			t.Fatalf("%d: %+v", id, out)
		}
	}
}

func TestMissingFileIsNotDownloaded(t *testing.T) {
	call, _, db := connect(t, config.Config{Chats: []config.Chat{ali}})
	if err := os.Mkdir(filepath.Join(filepath.Dir(db), "Message"), 0o700); err != nil {
		t.Fatal(err)
	}
	res := call("get_attachment", map[string]any{"message_id": 5})
	if !res.IsError || !strings.Contains(text(res), "has not downloaded") || !strings.Contains(text(res), "auto-download") {
		t.Fatalf("res = %s", text(res))
	}
}

func TestAttachmentNotAllowedIsRefused(t *testing.T) {
	call, dir, db := connect(t, config.Config{Chats: []config.Chat{ali}})
	media(t, db, "Media/"+fixture.GroupJID+"/a/b/IMG-1.jpg", png)
	for _, id := range []int{3, 1, 999} {
		res := call("get_attachment", map[string]any{"message_id": id})
		if !res.IsError || !strings.Contains(text(res), "no attachment in an allowed chat") || strings.Contains(text(res), "IMG-1") {
			t.Fatalf("%d = %s", id, text(res))
		}
	}
	if err := config.Save(dir, config.Config{}); err != nil {
		t.Fatal(err)
	}
	if res := call("get_attachment", map[string]any{"message_id": 5}); !res.IsError || !strings.Contains(text(res), "no chats allowed") {
		t.Fatalf("empty = %s", text(res))
	}
}
