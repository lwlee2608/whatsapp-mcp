package whatsapp

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var (
	ErrNoAttachment  = errors.New("no attachment")
	ErrNotDownloaded = errors.New("the WhatsApp app has not downloaded this attachment yet; the user must open it in the WhatsApp app or turn on media auto-download, then try again")
)

type Media struct {
	ChatID    string
	Type      string
	LocalPath string
}

func (d *DB) Media(ctx context.Context, messageID int64) (Media, error) {
	var m Media
	var kind int
	err := d.db.QueryRowContext(ctx, `
		SELECT s.ZCONTACTJID, COALESCE(m.ZMESSAGETYPE, 0), COALESCE(mi.ZMEDIALOCALPATH, '')
		FROM ZWAMESSAGE m
		JOIN ZWACHATSESSION s ON s.Z_PK = m.ZCHATSESSION
		JOIN ZWAMEDIAITEM mi ON mi.Z_PK = m.ZMEDIAITEM
		WHERE m.Z_PK = ?`, messageID).Scan(&m.ChatID, &kind, &m.LocalPath)
	if errors.Is(err, sql.ErrNoRows) {
		return m, ErrNoAttachment
	}
	if err != nil {
		return m, err
	}
	typ, ok := mediaTypes[kind]
	if !ok || typ == "contact" || typ == "location" {
		return m, ErrNoAttachment
	}
	m.Type = typ
	return m, nil
}

func MediaDir(dbPath string) string {
	return filepath.Join(filepath.Dir(dbPath), "Message")
}

func ResolveMedia(mediaDir, local string) (string, error) {
	if local == "" {
		return "", ErrNotDownloaded
	}
	if !filepath.IsLocal(local) {
		return "", fmt.Errorf("attachment path %q is outside the WhatsApp media folder", local)
	}
	base, err := filepath.EvalSymlinks(mediaDir)
	if errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("WhatsApp media folder %s not found", mediaDir)
	}
	if err != nil {
		return "", err
	}
	file, err := filepath.EvalSymlinks(filepath.Join(base, local))
	if errors.Is(err, os.ErrNotExist) {
		return "", ErrNotDownloaded
	}
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(file, base+string(filepath.Separator)) {
		return "", fmt.Errorf("attachment path %q is outside the WhatsApp media folder", local)
	}
	info, err := os.Stat(file)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("attachment path %q is not a file", local)
	}
	return file, nil
}
