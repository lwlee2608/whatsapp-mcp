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
	msgs, err := db.Messages(context.Background(), Filter{ChatIDs: []string{fixture.AliJID, fixture.GroupJID}, Count: 5})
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

	msgs, err = db.Messages(context.Background(), Filter{ChatIDs: []string{fixture.AliJID}, Since: appleEpoch.Add(806925660 * time.Second), Count: 10})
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
	msgs, err := db.Messages(context.Background(), Filter{ChatIDs: []string{fixture.AliJID}, Count: 10})
	if err != nil || len(msgs) != 3 {
		t.Fatalf("messages = %d, %v", len(msgs), err)
	}
}

func lines(msgs []Message) string {
	var got []string
	for _, m := range msgs {
		got = append(got, fmt.Sprintf("%d %q %s", m.ID, m.Text, m.Kind))
	}
	return strings.Join(got, "\n")
}

func TestMessageKinds(t *testing.T) {
	msgs, err := open(t).Messages(context.Background(), Filter{ChatIDs: []string{fixture.CarolJID}, Count: 10})
	if err != nil {
		t.Fatal(err)
	}
	want := "30 \"\" deleted\n31 \"\" call\n32 \"\" type 99\n33 \"ÜBER 100% Kuchen\" \n34 \"long title\" \n8 \"carol secret\" "
	if got := lines(msgs); got != want {
		t.Fatalf("kinds:\n%s", got)
	}
}

func TestMessagesBefore(t *testing.T) {
	msgs, err := open(t).Messages(context.Background(), Filter{ChatIDs: []string{fixture.CarolJID}, Before: appleEpoch.Add(806925630 * time.Second), Count: 10})
	if err != nil {
		t.Fatal(err)
	}
	if got := lines(msgs); got != "30 \"\" deleted\n31 \"\" call" {
		t.Fatalf("before:\n%s", got)
	}
}

func TestSearchText(t *testing.T) {
	db := open(t)
	all := []string{fixture.AliJID, fixture.GroupJID, fixture.CarolJID}
	for query, want := range map[string]string{
		"über":  "33 \"ÜBER 100% Kuchen\" ",
		"100%":  "33 \"ÜBER 100% Kuchen\" ",
		"_":     "",
		"BEACH": "3 \"beach day\" ",
		"hi":    "1 \"hi from ali\" \n2 \"hi ali\" ",
	} {
		msgs, err := db.Messages(context.Background(), Filter{ChatIDs: all, Text: query, Count: 10})
		if err != nil {
			t.Fatal(err)
		}
		if got := lines(msgs); got != want {
			t.Fatalf("search %q:\n%s", query, got)
		}
	}
	msgs, err := db.Messages(context.Background(), Filter{ChatIDs: []string{fixture.AliJID}, Text: "carol", Count: 10})
	if err != nil || len(msgs) != 0 {
		t.Fatalf("search outside chats = %v, %v", lines(msgs), err)
	}
}

func TestReplies(t *testing.T) {
	msgs, err := open(t).Messages(context.Background(), Filter{ChatIDs: []string{fixture.CarolJID, fixture.AliJID}, Count: 20})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range msgs {
		if m.ReplyTo != 0 || m.Quote != "" {
			got = append(got, fmt.Sprintf("%d -> %d %q", m.ID, m.ReplyTo, m.Quote))
		}
	}
	// Message 1 in Ali quotes message 8 in Carol: never linked across chats.
	if strings.Join(got, ",") != `8 -> 33 "ÜBER 100% Kuchen"` {
		t.Fatalf("replies = %v", got)
	}
}

func TestQuotedStanza(t *testing.T) {
	for in, want := range map[string]string{
		"\x2a\x03S33":                   "S33",
		"\x08\x01\x2a\x02ab":            "ab",
		"\x12\x01x\x2a\x01z":            "z",
		"\x0d\x00\x00\x00\x00\x2a\x01q": "q",
		"\x2a\x09ab":                    "",
		"":                              "",
		"\x2a":                          "",
	} {
		if got := quotedStanza([]byte(in)); got != want {
			t.Fatalf("quotedStanza(%q) = %q, want %q", in, got, want)
		}
	}
}
