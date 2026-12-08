package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

const fileName = "config.json"

type Chat struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (c Chat) String() string {
	return fmt.Sprintf("%s (%s)", c.Name, c.ID)
}

type Config struct {
	All   bool   `json:"all,omitempty"`
	Chats []Chat `json:"chats"`
}

func Dir() (string, error) {
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "whatsapp-mcp"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "whatsapp-mcp"), nil
}

func Load(dir string) (Config, error) {
	var cfg Config
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	return cfg, json.Unmarshal(data, &cfg)
}

func Save(dir string, cfg Config) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, fileName+".*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(append(data, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, fileName))
}

func (c *Config) Add(chat Chat) (added bool) {
	for i, old := range c.Chats {
		if old.ID == chat.ID {
			c.Chats[i] = chat
			return false
		}
	}
	c.Chats = append(c.Chats, chat)
	return true
}

func (c Config) Allowed(id string) bool {
	return c.All || slices.ContainsFunc(c.Chats, func(ch Chat) bool { return ch.ID == id })
}
