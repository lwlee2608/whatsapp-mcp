package setup

import (
	"context"
	_ "embed"
	"errors"
	"io/fs"
	"os"
	"runtime"
	"strings"
	"text/template"

	"github.com/lwlee2608/whatsapp-mcp/internal/whatsapp"
)

//go:embed access.tmpl
var accessText string

var access = template.Must(template.New("access").Parse(accessText))

var appNames = map[string]string{
	"com.apple.Terminal":             "Terminal",
	"com.googlecode.iterm2":          "iTerm",
	"com.mitchellh.ghostty":          "Ghostty",
	"dev.warp.Warp-Stable":           "Warp",
	"net.kovidgoyal.kitty":           "kitty",
	"com.github.wez.wezterm":         "WezTerm",
	"org.alacritty":                  "Alacritty",
	"com.microsoft.VSCode":           "Visual Studio Code",
	"com.anthropic.claudefordesktop": "Claude",
}

type Host struct {
	OS  string
	App string
}

func CurrentHost() Host {
	return Host{OS: runtime.GOOS, App: appNames[os.Getenv("__CFBundleIdentifier")]}
}

func render(name string, h Host) string {
	var b strings.Builder
	if err := access.ExecuteTemplate(&b, name, h); err != nil {
		panic(err)
	}
	return b.String()
}

func Instructions(ctx context.Context, dbPath string, h Host) string {
	db, err := whatsapp.Open(ctx, dbPath)
	if err == nil {
		db.Close()
	}
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return render("absent", h)
	case err != nil:
		return render("blocked", h)
	}
	return render("ok", h)
}

func fix(err error, h Host) string {
	if errors.Is(err, fs.ErrNotExist) {
		return render("missing", h)
	}
	return render("steps", h)
}
