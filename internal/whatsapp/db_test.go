package whatsapp

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lwlee2608/whatsapp-mcp/internal/whatsapp/fixture"
)

func open(t *testing.T) *DB {
	db, err := Open(context.Background(), fixture.Build(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestOpenRelativePath(t *testing.T) {
	file := fixture.Build(t)
	t.Chdir(filepath.Dir(file))
	db, err := Open(context.Background(), filepath.Base(file))
	if err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
}

func TestChats(t *testing.T) {
	chats, err := open(t).Chats(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range chats {
		got = append(got, fmt.Sprintf("%s %s %v", c.ID, c.Name, c.Group))
	}
	want := fixture.GroupJID + " Family true," + fixture.AliJID + " Ali false," + fixture.CarolJID + " Carol false"
	if strings.Join(got, ",") != want {
		t.Fatalf("chats = %v", got)
	}
	if chats[0].LastMessage.UTC() != appleEpoch.Add(806925960*time.Second) {
		t.Fatalf("last = %v", chats[0].LastMessage)
	}
}

func TestMessages(t *testing.T) {
	db := open(t)
	msgs, err := db.Messages(context.Background(), []string{fixture.AliJID, fixture.GroupJID}, time.Time{}, 5)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range msgs {
		line := fmt.Sprintf("%d %s %s %q", m.ID, m.Chat, m.Sender, m.Text)
		if a := m.Attachment; a != nil {
			line += fmt.Sprintf(" [%s %s %d]", a.Type, a.FileName, a.Size)
		}
		got = append(got, line)
	}
	want := []string{
		`3 Family Bob Tan "beach day" [image IMG-1.jpg 204800]`,
		`20 Family Sid "see map"`,
		`4 Family Dee "dinner at 7"`,
		`5 Ali Ali "" [document report.pdf 51200]`,
		`7 Family me "ok"`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("messages:\n%s", strings.Join(got, "\n"))
	}

	msgs, err = db.Messages(context.Background(), []string{fixture.AliJID}, appleEpoch.Add(806925660*time.Second), 10)
	if err != nil || len(msgs) != 2 || msgs[0].ID != 2 || msgs[0].Sender != "me" {
		t.Fatalf("since = %+v, %v", msgs, err)
	}
}

func TestReadsWhileAppWrites(t *testing.T) {
	file := fixture.Build(t)
	w, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	tx, err := w.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO ZWAMESSAGE (Z_PK, ZCHATSESSION, ZMESSAGEDATE, ZTEXT) VALUES (100, 1, 806930000, 'pending')`); err != nil {
		t.Fatal(err)
	}
	db, err := Open(context.Background(), file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	msgs, err := db.Messages(context.Background(), []string{fixture.AliJID}, time.Time{}, 10)
	if err != nil || len(msgs) != 3 {
		t.Fatalf("messages = %d, %v", len(msgs), err)
	}
}
