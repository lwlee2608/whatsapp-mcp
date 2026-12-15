package whatsapp

import (
	"cmp"
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"modernc.org/sqlite"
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

// Confirmed by forensic write-ups (swift-whatsapp-messages, iLEAPP); the schema is undocumented.
var eventTypes = map[int]string{14: "deleted", 59: "call"}

// wa_contains folds case in Go because SQLite's LIKE folds ASCII only, which misses umlauts.
func init() {
	sqlite.MustRegisterDeterministicScalarFunction("wa_contains", 2, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		haystack, _ := args[0].(string)
		needle, _ := args[1].(string)
		return strings.Contains(strings.ToLower(haystack), strings.ToLower(needle)), nil
	})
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
	Kind       string
	Attachment *Attachment
	// ReplyTo is the id of the quoted message, set only when it is in the same chat; Quote is its text.
	ReplyTo int64
	Quote   string
}

// Filter selects the latest Count messages of ChatIDs. Since is inclusive, Before exclusive,
// and Text matches the message text or attachment title, ignoring case.
type Filter struct {
	ChatIDs       []string
	Since, Before time.Time
	Text          string
	Count         int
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
	contacts, _ := openReadOnly(ctx, filepath.Join(filepath.Dir(file), "ContactsV2.sqlite"))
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

func (d *DB) Messages(ctx context.Context, f Filter) ([]Message, error) {
	if len(f.ChatIDs) == 0 {
		return nil, nil
	}
	args := []any{typeSystem}
	for _, id := range f.ChatIDs {
		args = append(args, id)
	}
	where := ""
	if !f.Since.IsZero() {
		where += " AND m.ZMESSAGEDATE >= ?"
		args = append(args, f.Since.Sub(appleEpoch).Seconds())
	}
	if !f.Before.IsZero() {
		where += " AND m.ZMESSAGEDATE < ?"
		args = append(args, f.Before.Sub(appleEpoch).Seconds())
	}
	if f.Text != "" {
		where += " AND (wa_contains(m.ZTEXT, ?) OR wa_contains(mi.ZTITLE, ?))"
		args = append(args, f.Text, f.Text)
	}
	args = append(args, f.Count)
	rows, err := d.db.QueryContext(ctx, `
		SELECT * FROM (
			SELECT m.Z_PK, s.ZCONTACTJID, COALESCE(s.ZPARTNERNAME, s.ZCONTACTJID), COALESCE(m.ZISFROMME, 0),
				COALESCE(NULLIF(gm.ZCONTACTNAME, ''), CASE WHEN s.ZSESSIONTYPE = 0 THEN s.ZPARTNERNAME END, ''),
				COALESCE((SELECT ZPUSHNAME FROM ZWAPROFILEPUSHNAME WHERE ZJID = COALESCE(gm.ZMEMBERJID, m.ZFROMJID) LIMIT 1), ''),
				COALESCE(gm.ZMEMBERJID, m.ZFROMJID, ''),
				COALESCE(m.ZMESSAGEDATE, 0), COALESCE(m.ZTEXT, ''), COALESCE(m.ZMESSAGETYPE, 0),
				COALESCE(mi.ZTITLE, ''), COALESCE(mi.ZMEDIALOCALPATH, ''), COALESCE(mi.ZFILESIZE, 0), mi.ZMETADATA
			FROM ZWAMESSAGE m
			JOIN ZWACHATSESSION s ON s.Z_PK = m.ZCHATSESSION
			LEFT JOIN ZWAGROUPMEMBER gm ON gm.Z_PK = m.ZGROUPMEMBER
			LEFT JOIN ZWAMEDIAITEM mi ON mi.Z_PK = m.ZMEDIAITEM
			WHERE COALESCE(m.ZMESSAGETYPE, 0) != ? AND s.ZCONTACTJID IN (?`+strings.Repeat(", ?", len(f.ChatIDs)-1)+`)`+where+`
			ORDER BY m.ZMESSAGEDATE DESC, m.Z_PK DESC
			LIMIT ?
		) ORDER BY 8, 1`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var msgs []Message
	quoted := map[int]string{}
	names := map[string]string{}
	for rows.Next() {
		var m Message
		var date float64
		var kind int
		var push, jid, title, local string
		var size int64
		var meta []byte
		if err := rows.Scan(&m.ID, &m.ChatID, &m.Chat, &m.FromMe, &m.Sender, &push, &jid, &date, &m.Text, &kind, &title, &local, &size, &meta); err != nil {
			return nil, err
		}
		if stanza := quotedStanza(meta); stanza != "" {
			quoted[len(msgs)] = stanza
		}
		m.Time = appleTime(date)
		if m.FromMe {
			m.Sender = "me"
		}
		if m.Sender == "" {
			name, ok := names[jid]
			if !ok {
				name = d.contactName(ctx, jid)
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
		} else if event, ok := eventTypes[kind]; ok {
			m.Kind = event
		} else if kind != 0 && m.Text == "" {
			m.Kind = fmt.Sprintf("type %d", kind)
		}
		msgs = append(msgs, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return msgs, d.resolveQuotes(ctx, msgs, quoted)
}

// resolveQuotes links replies to the quoted message. It only links a message in the same chat,
// so a reply never shows text from a chat the agent may not read.
func (d *DB) resolveQuotes(ctx context.Context, msgs []Message, quoted map[int]string) error {
	if len(quoted) == 0 {
		return nil
	}
	var args []any
	for _, stanza := range quoted {
		args = append(args, stanza)
	}
	rows, err := d.db.QueryContext(ctx, `
		SELECT m.ZSTANZAID, s.ZCONTACTJID, m.Z_PK, COALESCE(m.ZTEXT, '')
		FROM ZWAMESSAGE m JOIN ZWACHATSESSION s ON s.Z_PK = m.ZCHATSESSION
		WHERE m.ZSTANZAID IN (?`+strings.Repeat(", ?", len(args)-1)+`)`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	type target struct {
		id   int64
		text string
	}
	found := map[[2]string]target{}
	for rows.Next() {
		var stanza, chat string
		var t target
		if err := rows.Scan(&stanza, &chat, &t.id, &t.text); err != nil {
			return err
		}
		found[[2]string{stanza, chat}] = t
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i, stanza := range quoted {
		if t, ok := found[[2]string{stanza, msgs[i].ChatID}]; ok {
			msgs[i].ReplyTo, msgs[i].Quote = t.id, t.text
		}
	}
	return nil
}

// quotedStanza reads field 5 of ZWAMEDIAITEM.ZMETADATA, the stanza id of the quoted message
// (msgvault issue #2364, swift-whatsapp-messages). It returns "" for anything it cannot parse.
func quotedStanza(b []byte) string {
	varint := func() (uint64, bool) {
		var v uint64
		for shift := 0; shift < 64; shift += 7 {
			if len(b) == 0 {
				return 0, false
			}
			c := b[0]
			b = b[1:]
			v |= uint64(c&0x7f) << shift
			if c&0x80 == 0 {
				return v, true
			}
		}
		return 0, false
	}
	for len(b) > 0 {
		key, ok := varint()
		if !ok {
			return ""
		}
		switch key & 7 {
		case 0:
			if _, ok := varint(); !ok {
				return ""
			}
		case 1, 5:
			n := 8
			if key&7 == 5 {
				n = 4
			}
			if len(b) < n {
				return ""
			}
			b = b[n:]
		case 2:
			n, ok := varint()
			if !ok || n > uint64(len(b)) {
				return ""
			}
			if key>>3 == 5 {
				return string(b[:n])
			}
			b = b[n:]
		default:
			return ""
		}
	}
	return ""
}

func (d *DB) contactName(ctx context.Context, jid string) string {
	if d.contacts == nil || jid == "" {
		return ""
	}
	var name string
	_ = d.contacts.QueryRowContext(ctx, `
		SELECT ZFULLNAME FROM ZWAADDRESSBOOKCONTACT
		WHERE (ZLID = ? OR ZWHATSAPPID = ?) AND ZFULLNAME != '' LIMIT 1`, jid, jid).Scan(&name)
	return name
}

func appleTime(sec float64) time.Time {
	if sec == 0 {
		return time.Time{}
	}
	return appleEpoch.Add(time.Duration(sec * float64(time.Second))).Local()
}
