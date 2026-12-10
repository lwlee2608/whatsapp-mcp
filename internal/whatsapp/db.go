package whatsapp

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

var appleEpoch = time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)

const (
	sessionDirect = 0
	sessionGroup  = 1
	typeSystem    = 6
)

var mediaTypes = map[int]string{
	1: "image", 2: "video", 3: "audio", 4: "contact", 5: "location",
	8: "document", 11: "gif", 15: "sticker",
}

type Chat struct {
	ID          string
	Name        string
	Group       bool
	LastMessage time.Time
}

type Attachment struct {
	Type     string
	FileName string
	Size     int64
}

type Message struct {
	ID         int64
	ChatID     string
	Chat       string
	Sender     string
	FromMe     bool
	Time       time.Time
	Text       string
	Attachment *Attachment
}

type DB struct{ db, contacts *sql.DB }

func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "Group Containers", "group.net.whatsapp.WhatsApp.shared", "ChatStorage.sqlite"), nil
}

func Open(ctx context.Context, file string) (*DB, error) {
	file, err := filepath.Abs(file)
	if err != nil {
		return nil, fmt.Errorf("open WhatsApp database: %w", err)
	}
	db, err := openReadOnly(ctx, file)
	if err != nil {
		return nil, fmt.Errorf("open WhatsApp database: %w", err)
	}
	contacts, err := openReadOnly(ctx, filepath.Join(filepath.Dir(file), "ContactsV2.sqlite"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		_ = db.Close()
		return nil, fmt.Errorf("open WhatsApp contacts: %w", err)
	}
	return &DB{db, contacts}, nil
}

func openReadOnly(ctx context.Context, file string) (*sql.DB, error) {
	if _, err := os.Stat(file); err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Set("mode", "ro")
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "query_only(1)")
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: file, RawQuery: q.Encode()}).String())
	if err != nil {
		return nil, err
	}
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func (d *DB) Close() error {
	if d.contacts != nil {
		_ = d.contacts.Close()
	}
	return d.db.Close()
}

func (d *DB) Chats(ctx context.Context) ([]Chat, error) {
	rows, err := d.db.QueryContext(ctx, `
		SELECT ZCONTACTJID, COALESCE(ZPARTNERNAME, ''), ZSESSIONTYPE, COALESCE(ZLASTMESSAGEDATE, 0)
		FROM ZWACHATSESSION
		WHERE ZSESSIONTYPE IN (?, ?) AND ZCONTACTJID IS NOT NULL
		ORDER BY ZLASTMESSAGEDATE DESC`, sessionDirect, sessionGroup)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var chats []Chat
	for rows.Next() {
		var c Chat
		var kind int
		var last float64
		if err := rows.Scan(&c.ID, &c.Name, &kind, &last); err != nil {
			return nil, err
		}
		c.Group = kind == sessionGroup
		c.LastMessage = appleTime(last)
		if c.Name == "" {
			c.Name = c.ID
		}
		chats = append(chats, c)
	}
	return chats, rows.Err()
}

func (d *DB) Messages(ctx context.Context, chatIDs []string, since time.Time, count int) ([]Message, error) {
	if len(chatIDs) == 0 {
		return nil, nil
	}
	args := []any{typeSystem}
	for _, id := range chatIDs {
		args = append(args, id)
	}
	where := ""
	if !since.IsZero() {
		where = " AND m.ZMESSAGEDATE >= ?"
		args = append(args, since.Sub(appleEpoch).Seconds())
	}
	args = append(args, count)
	rows, err := d.db.QueryContext(ctx, `
		SELECT * FROM (
			SELECT m.Z_PK, s.ZCONTACTJID, COALESCE(s.ZPARTNERNAME, s.ZCONTACTJID), COALESCE(m.ZISFROMME, 0),
				COALESCE(NULLIF(gm.ZCONTACTNAME, ''), CASE WHEN s.ZSESSIONTYPE = 0 THEN s.ZPARTNERNAME END, ''),
				COALESCE((SELECT ZPUSHNAME FROM ZWAPROFILEPUSHNAME WHERE ZJID = COALESCE(gm.ZMEMBERJID, m.ZFROMJID) LIMIT 1), ''),
				COALESCE(gm.ZMEMBERJID, m.ZFROMJID, ''),
				COALESCE(m.ZMESSAGEDATE, 0), COALESCE(m.ZTEXT, ''), COALESCE(m.ZMESSAGETYPE, 0),
				COALESCE(mi.ZTITLE, ''), COALESCE(mi.ZMEDIALOCALPATH, ''), COALESCE(mi.ZFILESIZE, 0)
			FROM ZWAMESSAGE m
			JOIN ZWACHATSESSION s ON s.Z_PK = m.ZCHATSESSION
			LEFT JOIN ZWAGROUPMEMBER gm ON gm.Z_PK = m.ZGROUPMEMBER
			LEFT JOIN ZWAMEDIAITEM mi ON mi.Z_PK = m.ZMEDIAITEM
			WHERE COALESCE(m.ZMESSAGETYPE, 0) != ? AND s.ZCONTACTJID IN (?`+strings.Repeat(", ?", len(chatIDs)-1)+`)`+where+`
			ORDER BY m.ZMESSAGEDATE DESC, m.Z_PK DESC
			LIMIT ?
		) ORDER BY 8, 1`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var msgs []Message
	names := map[string]string{}
	for rows.Next() {
		var m Message
		var date float64
		var kind int
		var push, jid, title, local string
		var size int64
		if err := rows.Scan(&m.ID, &m.ChatID, &m.Chat, &m.FromMe, &m.Sender, &push, &jid, &date, &m.Text, &kind, &title, &local, &size); err != nil {
			return nil, err
		}
		m.Time = appleTime(date)
		if m.FromMe {
			m.Sender = "me"
		}
		if m.Sender == "" {
			name, ok := names[jid]
			if !ok {
				if name, err = d.contactName(ctx, jid); err != nil {
					return nil, err
				}
				names[jid] = name
			}
			m.Sender = cmp.Or(name, push, jid)
		}
		if typ, ok := mediaTypes[kind]; ok {
			name := ""
			if local != "" {
				name = path.Base(local)
			}
			switch {
			case typ == "document" && title != "":
				name = title
			case m.Text == "" && title != name:
				m.Text = title
			}
			m.Attachment = &Attachment{Type: typ, FileName: name, Size: size}
		}
		msgs = append(msgs, m)
	}
	return msgs, rows.Err()
}

func (d *DB) contactName(ctx context.Context, jid string) (string, error) {
	if d.contacts == nil || jid == "" {
		return "", nil
	}
	var name string
	err := d.contacts.QueryRowContext(ctx, `
		SELECT ZFULLNAME FROM ZWAADDRESSBOOKCONTACT
		WHERE (ZLID = ? OR ZWHATSAPPID = ?) AND ZFULLNAME != '' LIMIT 1`, jid, jid).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return name, err
}

func appleTime(sec float64) time.Time {
	if sec == 0 {
		return time.Time{}
	}
	return appleEpoch.Add(time.Duration(sec * float64(time.Second))).Local()
}
