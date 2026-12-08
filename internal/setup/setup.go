package setup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/lwlee2608/whatsapp-mcp/internal/config"
	"github.com/lwlee2608/whatsapp-mcp/internal/whatsapp"
)

type Options struct {
	ConfigDir string
	DBPath    string
	Out       io.Writer
	Query     string
}

func chats(ctx context.Context, dbPath string) ([]whatsapp.Chat, error) {
	db, err := whatsapp.Open(ctx, dbPath)
	if err != nil {
		return nil, fmt.Errorf("%w; give the terminal Full Disk Access in System Settings, Privacy & Security", err)
	}
	defer db.Close()
	return db.Chats(ctx)
}

const diskAccess = `✗ Cannot open the WhatsApp database: %v
  1. Install the WhatsApp Mac app, sign in, and let it sync.
  2. Open System Settings > Privacy & Security > Full Disk Access.
  3. Turn on the app that runs whatsapp-mcp: your terminal, or Claude Code. Use + to add it if it is not listed.
  4. Quit and reopen that app, then run whatsapp-mcp setup again.
  Full Disk Access lets the app read every file on the disk, so give it only to apps you trust.
`

func Run(ctx context.Context, opts Options) error {
	db, err := whatsapp.Open(ctx, opts.DBPath)
	if err == nil {
		defer db.Close()
		var all []whatsapp.Chat
		if all, err = db.Chats(ctx); err == nil {
			fmt.Fprintf(opts.Out, "✓ Database: %s (%d chats)\n", opts.DBPath, len(all))
			fmt.Fprintln(opts.Out, "→ Then allow a chat: whatsapp-mcp allow chat <name>")
			return nil
		}
	}
	fmt.Fprintf(opts.Out, diskAccess, err)
	return errors.New("WhatsApp database not readable")
}

func Match(all []whatsapp.Chat, query string) []whatsapp.Chat {
	var exact, partial []whatsapp.Chat
	for _, c := range all {
		switch {
		case c.ID == query || strings.EqualFold(c.Name, query):
			exact = append(exact, c)
		case strings.Contains(strings.ToLower(c.Name), strings.ToLower(query)):
			partial = append(partial, c)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	return partial
}

func kind(c whatsapp.Chat) string {
	if c.Group {
		return "group"
	}
	return "direct"
}

func AllowChat(ctx context.Context, opts Options) error {
	all, err := chats(ctx, opts.DBPath)
	if err != nil {
		return err
	}
	query := strings.TrimSpace(opts.Query)
	if query == "" {
		for _, c := range all {
			fmt.Fprintf(opts.Out, "  %s (%s, %s)\n", c.Name, kind(c), c.ID)
		}
		return nil
	}
	found := Match(all, query)
	switch len(found) {
	case 0:
		return fmt.Errorf("no chat matches %q; run whatsapp-mcp allow chat to list chats", query)
	case 1:
	default:
		fmt.Fprintf(opts.Out, "%d chats match %q:\n", len(found), query)
		for _, c := range found {
			fmt.Fprintf(opts.Out, "  %s (%s, %s)\n", c.Name, kind(c), c.ID)
		}
		return errors.New("no chat added; run whatsapp-mcp allow chat <id> with one of the ids above")
	}
	cfg, err := config.Load(opts.ConfigDir)
	if err != nil {
		return err
	}
	chat := config.Chat{ID: found[0].ID, Name: found[0].Name}
	added := cfg.Add(chat)
	if err := config.Save(opts.ConfigDir, cfg); err != nil {
		return err
	}
	if added {
		fmt.Fprintf(opts.Out, "✓ Allowed chat added: %s\n", chat)
	} else {
		fmt.Fprintf(opts.Out, "✓ Chat already allowed: %s\n", chat)
	}
	return nil
}

func AllowAll(opts Options) error {
	cfg, err := config.Load(opts.ConfigDir)
	if err != nil {
		return err
	}
	cfg.All = true
	if err := config.Save(opts.ConfigDir, cfg); err != nil {
		return err
	}
	fmt.Fprintln(opts.Out, "✓ All chats allowed. Text from every contact now reaches the agent, so any contact can try prompt injection.")
	return nil
}

func Status(ctx context.Context, opts Options) error {
	cfg, err := config.Load(opts.ConfigDir)
	if err != nil {
		return err
	}
	all, err := chats(ctx, opts.DBPath)
	if err != nil {
		fmt.Fprintf(opts.Out, "✗ Database: %v\n", err)
	} else {
		fmt.Fprintf(opts.Out, "✓ Database: %s (%d chats)\n", opts.DBPath, len(all))
	}
	if cfg.All {
		fmt.Fprintln(opts.Out, "! All chats allowed")
	}
	if !cfg.All && len(cfg.Chats) == 0 {
		fmt.Fprintln(opts.Out, "! No chats allowed; run whatsapp-mcp allow chat <name>")
	}
	for _, c := range cfg.Chats {
		switch {
		case err != nil:
			fmt.Fprintf(opts.Out, "? %s\n", c)
		case Match(all, c.ID) != nil:
			fmt.Fprintf(opts.Out, "✓ %s\n", c)
		default:
			fmt.Fprintf(opts.Out, "✗ %s: not in the database\n", c)
		}
	}
	return err
}
