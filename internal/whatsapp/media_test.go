package whatsapp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lwlee2608/whatsapp-mcp/internal/whatsapp/fixture"
)

func TestMedia(t *testing.T) {
	db := open(t)
	m, err := db.Media(context.Background(), 3)
	if err != nil || m.ChatID != fixture.GroupJID || m.Type != "image" || m.LocalPath != "Media/"+fixture.GroupJID+"/a/b/IMG-1.jpg" {
		t.Fatalf("media = %+v, %v", m, err)
	}
	for _, id := range []int64{1, 999} {
		if _, err := db.Media(context.Background(), id); !errors.Is(err, ErrNoAttachment) {
			t.Fatalf("%d: %v", id, err)
		}
	}
}

func write(t *testing.T, file string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestResolveMedia(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "Message")
	write(t, filepath.Join(dir, "Media", "a.jpg"))
	write(t, filepath.Join(root, "secret.txt"))
	if err := os.Symlink(filepath.Join(root, "secret.txt"), filepath.Join(dir, "Media", "link.jpg")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(root, filepath.Join(dir, "Media", "up")); err != nil {
		t.Fatal(err)
	}

	got, err := ResolveMedia(dir, "Media/a.jpg")
	if err != nil || !strings.HasSuffix(got, filepath.Join("Message", "Media", "a.jpg")) || !filepath.IsAbs(got) {
		t.Fatalf("resolve = %q, %v", got, err)
	}
	for _, local := range []string{"", "Media/missing.jpg"} {
		if _, err := ResolveMedia(dir, local); !errors.Is(err, ErrNotDownloaded) {
			t.Fatalf("%q: %v", local, err)
		}
	}
	for _, local := range []string{"../secret.txt", "Media/../../secret.txt", filepath.Join(root, "secret.txt"), "Media/link.jpg", "Media/up/secret.txt"} {
		if _, err := ResolveMedia(dir, local); err == nil || !strings.Contains(err.Error(), "outside the WhatsApp media folder") {
			t.Fatalf("%q: %v", local, err)
		}
	}
}
