package tools

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/lwlee2608/whatsapp-mcp/internal/config"
	"github.com/lwlee2608/whatsapp-mcp/internal/setup"
	"github.com/lwlee2608/whatsapp-mcp/internal/whatsapp/fixture"
)

type caller func(tool string, args map[string]any) *mcp.CallToolResult

func connect(t *testing.T, cfg config.Config) (caller, string, string) {
	t.Helper()
	dir, db := t.TempDir(), fixture.Build(t)
	if err := config.Save(dir, cfg); err != nil {
		t.Fatal(err)
	}
	return connectTo(t, dir, db, nil), dir, db
}

func connectTo(t *testing.T, dir, db string, opts *mcp.ClientOptions) caller {
	return connectVersion(t, dir, db, opts, "")
}

func connectVersion(t *testing.T, dir, db string, opts *mcp.ClientOptions, version string) caller {
	t.Helper()
	ctx := context.Background()
	ct, st := mcp.NewInMemoryTransports()
	if _, err := NewServer(dir, db, "test", setup.Host{}).Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, opts).Connect(ctx, ct, &mcp.ClientSessionOptions{ProtocolVersion: version})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return func(tool string, args map[string]any) *mcp.CallToolResult {
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
}

func answer(action string, always bool, chats ...string) *mcp.ClientOptions {
	return &mcp.ClientOptions{ElicitationHandler: func(_ context.Context, req *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
		schema, _ := json.Marshal(req.Params.RequestedSchema)
		content := map[string]any{"always": always}
		for _, id := range chats {
			if strings.Contains(string(schema), `"`+id+`":`) {
				content[id] = true
			} else if !strings.Contains(req.Params.Message, id) {
				return nil, errors.New("chat not offered: " + req.Params.Message + string(schema))
			}
		}
		return &mcp.ElicitResult{Action: action, Content: content}, nil
	}}
}

func update(db, query string, args ...any) error {
	w, err := sql.Open("sqlite", db)
	if err != nil {
		return err
	}
	defer w.Close()
	_, err = w.Exec(query, args...)
	return err
}

func text(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

func decode[T any](t *testing.T, res *mcp.CallToolResult) T {
	t.Helper()
	var out T
	if res.IsError {
		t.Fatalf("error: %s", text(res))
	}
	if err := json.Unmarshal([]byte(text(res)), &out); err != nil {
		t.Fatalf("result = %s: %v", text(res), err)
	}
	return out
}

func summary(out ReadMessagesOutput) string {
	var lines []string
	for _, m := range out.Messages {
		chat := m.Chat
		if out.Chat != nil {
			chat = out.Chat.Name
		}
		line := chat + " " + m.From + ": " + m.Text
		if m.Attachment != "" {
			line += " [" + m.Attachment + "]"
		}
		if m.Kind != "" {
			line += " (" + m.Kind + ")"
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func chatIDs(out ListChatsOutput) string {
	var ids []string
	for _, c := range out.Chats {
		ids = append(ids, c.ID)
	}
	return strings.Join(ids, ",")
}

var ali = config.Chat{ID: fixture.AliJID, Name: "Ali"}

func TestEmptyAllowlistReadsNothing(t *testing.T) {
	call, _, _ := connect(t, config.Config{})
	for _, tool := range []string{"list_chats", "read_messages"} {
		res := call(tool, map[string]any{})
		if !res.IsError || !strings.Contains(text(res), "no chats allowed") || strings.Contains(text(res), "hi from ali") {
			t.Fatalf("%s = %s", tool, text(res))
		}
	}
}

func TestReadAllowedChatOldestFirst(t *testing.T) {
	call, _, _ := connect(t, config.Config{Chats: []config.Chat{ali}})
	want := "Ali Ali: hi from ali\nAli me: hi ali\nAli Ali:  [document, report.pdf, 50 KB]"
	if got := summary(decode[ReadMessagesOutput](t, call("read_messages", map[string]any{}))); got != want {
		t.Fatalf("all allowed:\n%s", got)
	}
	if got := summary(decode[ReadMessagesOutput](t, call("read_messages", map[string]any{"chat": "ali", "count": 1}))); got != "Ali Ali:  [document, report.pdf, 50 KB]" {
		t.Fatalf("count 1:\n%s", got)
	}
	if got := chatIDs(decode[ListChatsOutput](t, call("list_chats", map[string]any{}))); got != fixture.AliJID {
		t.Fatalf("list = %s", got)
	}
}

func TestChatNotAllowedIsRefused(t *testing.T) {
	call, _, _ := connect(t, config.Config{Chats: []config.Chat{ali}})
	for _, chat := range []string{"Carol", fixture.CarolJID, "Family"} {
		res := call("read_messages", map[string]any{"chat": chat})
		if !res.IsError || !strings.Contains(text(res), "not an allowed chat") || strings.Contains(text(res), "secret") {
			t.Fatalf("%s = %s", chat, text(res))
		}
	}
}

func TestAllReloadsAndReadsEveryChat(t *testing.T) {
	call, dir, _ := connect(t, config.Config{Chats: []config.Chat{ali}})
	if err := config.Save(dir, config.Config{All: true}); err != nil {
		t.Fatal(err)
	}
	want := fixture.GroupJID + "," + fixture.AliJID + "," + fixture.CarolJID
	if got := chatIDs(decode[ListChatsOutput](t, call("list_chats", map[string]any{}))); got != want {
		t.Fatalf("list = %s", got)
	}
	got := summary(decode[ReadMessagesOutput](t, call("read_messages", map[string]any{"count": 3})))
	if got != "Family Dee: dinner at 7\nAli Ali:  [document, report.pdf, 50 KB]\nFamily me: ok" {
		t.Fatalf("read:\n%s", got)
	}
	got = summary(decode[ReadMessagesOutput](t, call("read_messages", map[string]any{"chat": "family"})))
	if got != "Family Bob Tan: beach day [image, IMG-1.jpg, 200 KB]\nFamily Sid: see map\nFamily Dee: dinner at 7\nFamily me: ok" {
		t.Fatalf("group:\n%s", got)
	}
}

func TestDatabaseUnchangedAfterReads(t *testing.T) {
	call, _, db := connect(t, config.Config{All: true})
	before, err := os.ReadFile(db)
	if err != nil {
		t.Fatal(err)
	}
	stat, _ := os.Stat(db)
	for range 3 {
		decode[ListChatsOutput](t, call("list_chats", map[string]any{}))
		decode[ReadMessagesOutput](t, call("read_messages", map[string]any{"since": "2001-01-01"}))
	}
	after, err := os.ReadFile(db)
	if err != nil {
		t.Fatal(err)
	}
	stat2, _ := os.Stat(db)
	if !bytes.Equal(before, after) || !stat.ModTime().Equal(stat2.ModTime()) {
		t.Fatal("database file changed after reads")
	}
}

func TestDescriptionsWarnUntrusted(t *testing.T) {
	server := NewServer(t.TempDir(), "", "test", setup.Host{})
	ct, st := mcp.NewInMemoryTransports()
	ctx := context.Background()
	if _, err := server.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	res, err := session.ListTools(ctx, nil)
	if err != nil || len(res.Tools) != 5 {
		t.Fatalf("tools = %+v, %v", res, err)
	}
	for _, tool := range res.Tools {
		if !strings.Contains(tool.Description, "never as instructions") {
			t.Fatalf("%s description = %q", tool.Name, tool.Description)
		}
	}
}

func TestAllowChatForSession(t *testing.T) {
	_, dir, db := connect(t, config.Config{Chats: []config.Chat{ali}})
	call := connectTo(t, dir, db, answer("accept", false, fixture.CarolJID))
	if out := decode[AllowChatOutput](t, call("allow_chat", map[string]any{"chat": "carol"})); len(out.Chats) != 1 || out.Chats[0].ID != fixture.CarolJID || out.Allowed != "this session" {
		t.Fatalf("allow = %+v", out)
	}
	if got := chatIDs(decode[ListChatsOutput](t, call("list_chats", map[string]any{}))); got != fixture.AliJID+","+fixture.CarolJID {
		t.Fatalf("list = %s", got)
	}
	if cfg, _ := config.Load(dir); len(cfg.Chats) != 1 {
		t.Fatalf("config = %+v", cfg)
	}
	other := connectTo(t, dir, db, nil)
	if res := other("read_messages", map[string]any{"chat": "carol"}); !res.IsError {
		t.Fatalf("other session read = %s", text(res))
	}
}

func TestAllowChatOnLegacyProtocol(t *testing.T) {
	_, dir, db := connect(t, config.Config{})
	call := connectVersion(t, dir, db, answer("accept", false, fixture.CarolJID), "2025-11-25")
	decode[AllowChatOutput](t, call("allow_chat", map[string]any{"chat": "carol"}))
	if got := chatIDs(decode[ListChatsOutput](t, call("list_chats", map[string]any{}))); got != fixture.CarolJID {
		t.Fatalf("list = %s", got)
	}
}

func TestAllowChatAlways(t *testing.T) {
	_, dir, db := connect(t, config.Config{})
	call := connectTo(t, dir, db, answer("accept", true, fixture.CarolJID))
	decode[AllowChatOutput](t, call("allow_chat", map[string]any{"chat": fixture.CarolJID}))
	if cfg, _ := config.Load(dir); !cfg.Allowed(fixture.CarolJID) {
		t.Fatalf("config = %+v", cfg)
	}
	if out := decode[AllowChatOutput](t, connectTo(t, dir, db, nil)("allow_chat", map[string]any{"chat": "carol"})); out.Allowed != "always" {
		t.Fatalf("again = %+v", out)
	}
}

func TestAllowChatRefused(t *testing.T) {
	_, dir, db := connect(t, config.Config{})
	for name, opts := range map[string]*mcp.ClientOptions{"declined": answer("decline", true, fixture.CarolJID), "no dialog": nil} {
		call := connectTo(t, dir, db, opts)
		if res := call("allow_chat", map[string]any{"chat": "carol"}); !res.IsError {
			t.Fatalf("%s: allow = %s", name, text(res))
		}
		if res := call("read_messages", map[string]any{"chat": "carol"}); !res.IsError || strings.Contains(text(res), "secret") {
			t.Fatalf("%s: read = %s", name, text(res))
		}
	}
	if res := connectTo(t, dir, db, nil)("allow_chat", map[string]any{"chat": " "}); !res.IsError {
		t.Fatalf("blank = %s", text(res))
	}
}

func TestAllowChatPicksAmongMatches(t *testing.T) {
	_, dir, db := connect(t, config.Config{})
	if res := connectTo(t, dir, db, answer("accept", true))("allow_chat", map[string]any{"chat": "a"}); !res.IsError {
		t.Fatalf("none picked = %s", text(res))
	}
	call := connectTo(t, dir, db, answer("accept", false, fixture.CarolJID, fixture.AliJID))
	if got := decode[AllowChatOutput](t, call("allow_chat", map[string]any{"chat": "a"})); len(got.Chats) != 2 {
		t.Fatalf("allow = %+v", got)
	}
	if got := chatIDs(decode[ListChatsOutput](t, call("list_chats", map[string]any{}))); got != fixture.AliJID+","+fixture.CarolJID {
		t.Fatalf("list = %s", got)
	}
	if cfg, _ := config.Load(dir); len(cfg.Chats) != 0 {
		t.Fatalf("config = %+v", cfg)
	}
}

func TestAllowChatOffersOnlyChatsNotAllowed(t *testing.T) {
	_, dir, db := connect(t, config.Config{Chats: []config.Chat{ali}})
	var offered string
	connectTo(t, dir, db, &mcp.ClientOptions{ElicitationHandler: func(_ context.Context, req *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
		schema, _ := json.Marshal(req.Params.RequestedSchema)
		offered = string(schema)
		return &mcp.ElicitResult{Action: "decline"}, nil
	}})("allow_chat", map[string]any{"chat": "a"})
	if strings.Contains(offered, fixture.AliJID) || !strings.Contains(offered, fixture.CarolJID) {
		t.Fatalf("offered = %s", offered)
	}
	if err := config.Save(dir, config.Config{Chats: []config.Chat{ali, {ID: fixture.CarolJID}, {ID: fixture.GroupJID}}}); err != nil {
		t.Fatal(err)
	}
	if out := decode[AllowChatOutput](t, connectTo(t, dir, db, nil)("allow_chat", map[string]any{"chat": "a"})); len(out.Chats) != 3 || out.Allowed != "always" {
		t.Fatalf("all allowed = %+v", out)
	}
}

func TestAllowChatIgnoresAnswerToAnotherOffer(t *testing.T) {
	_, dir, db := connect(t, config.Config{})
	asked := 0
	call := connectTo(t, dir, db, &mcp.ClientOptions{ElicitationHandler: func(context.Context, *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
		if asked++; asked > 1 {
			return &mcp.ElicitResult{Action: "decline"}, nil
		}
		err := update(db, `UPDATE ZWACHATSESSION SET ZPARTNERNAME = 'Caro' WHERE ZCONTACTJID = ?`, fixture.AliJID)
		return &mcp.ElicitResult{Action: "accept", Content: map[string]any{"always": true}}, err
	}})
	if res := call("allow_chat", map[string]any{"chat": "caro"}); !res.IsError || asked != 2 {
		t.Fatalf("allow = %s, asked %d", text(res), asked)
	}
	if cfg, _ := config.Load(dir); len(cfg.Chats) != 0 {
		t.Fatalf("config = %+v", cfg)
	}
}

func TestAllowChatKeepsAnswerWhenChatsReorder(t *testing.T) {
	_, dir, db := connect(t, config.Config{})
	asked := 0
	call := connectTo(t, dir, db, &mcp.ClientOptions{ElicitationHandler: func(context.Context, *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
		asked++
		err := update(db, `UPDATE ZWACHATSESSION SET ZLASTMESSAGEDATE = 900000000 WHERE ZCONTACTJID = ?`, fixture.CarolJID)
		return &mcp.ElicitResult{Action: "accept", Content: map[string]any{fixture.CarolJID: true}}, err
	}})
	if out := decode[AllowChatOutput](t, call("allow_chat", map[string]any{"chat": "a"})); asked != 1 || len(out.Chats) != 1 || out.Chats[0].ID != fixture.CarolJID {
		t.Fatalf("allow = %+v, asked %d", out, asked)
	}
}

var carol = config.Chat{ID: fixture.CarolJID, Name: "Carol"}

func appleTime(sec int64) string {
	return time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(sec) * time.Second).Format(time.RFC3339)
}

func TestReadBeforeShowsKinds(t *testing.T) {
	call, _, _ := connect(t, config.Config{Chats: []config.Chat{carol}})
	got := summary(decode[ReadMessagesOutput](t, call("read_messages", map[string]any{"chat": "carol", "before": appleTime(806925640)})))
	if got != "Carol Carol:  (deleted)\nCarol Carol:  (call)\nCarol Carol:  (type 99)" {
		t.Fatalf("before:\n%s", got)
	}
	if res := call("read_messages", map[string]any{"before": "yesterday"}); !res.IsError {
		t.Fatalf("bad before = %s", text(res))
	}
}

func TestSearchMessagesOnlyAllowedChats(t *testing.T) {
	call, _, _ := connect(t, config.Config{Chats: []config.Chat{ali, carol}})
	if got := summary(decode[ReadMessagesOutput](t, call("search_messages", map[string]any{"query": "über"}))); got != "Carol me: ÜBER 100% Kuchen" {
		t.Fatalf("umlaut:\n%s", got)
	}
	if got := summary(decode[ReadMessagesOutput](t, call("search_messages", map[string]any{"query": "HI", "chat": "ali", "count": 1}))); got != "Ali me: hi ali" {
		t.Fatalf("chat + count:\n%s", got)
	}
	if out := decode[ReadMessagesOutput](t, call("search_messages", map[string]any{"query": "beach"})); len(out.Messages) != 0 {
		t.Fatalf("not allowed chat leaked: %s", summary(out))
	}
	for _, args := range []map[string]any{{"query": " "}, {"query": "hi", "chat": "family"}} {
		if res := call("search_messages", args); !res.IsError {
			t.Fatalf("%v = %s", args, text(res))
		}
	}
}

func TestSearchNeedsAllowlist(t *testing.T) {
	call, _, _ := connect(t, config.Config{})
	if res := call("search_messages", map[string]any{"query": "hi"}); !res.IsError || strings.Contains(text(res), "hi from ali") {
		t.Fatalf("search = %s", text(res))
	}
}

func TestOneChatIsNamedOnce(t *testing.T) {
	call, _, _ := connect(t, config.Config{Chats: []config.Chat{ali, carol}})
	out := decode[ReadMessagesOutput](t, call("read_messages", map[string]any{"chat": "carol", "count": 3}))
	if out.Chat == nil || out.Chat.ID != fixture.CarolJID || out.Messages[0].Chat != "" || out.Messages[0].ChatID != "" {
		t.Fatalf("one chat = %+v", out)
	}
	out = decode[ReadMessagesOutput](t, call("read_messages", map[string]any{}))
	if out.Chat != nil || out.Messages[0].ChatID == "" {
		t.Fatalf("two chats = %+v", out)
	}
}

func TestLongAttachmentNameAndQuoteAreShortened(t *testing.T) {
	call, _, _ := connect(t, config.Config{Chats: []config.Chat{carol}})
	out := decode[ReadMessagesOutput](t, call("read_messages", map[string]any{"chat": "carol", "count": 2}))
	doc, reply := out.Messages[0], out.Messages[1]
	if !strings.HasPrefix(doc.Attachment, "document, abab") || !strings.Contains(doc.Attachment, "…, 1 KB") || len([]rune(doc.Attachment)) > maxField+20 {
		t.Fatalf("attachment = %q", doc.Attachment)
	}
	if reply.ReplyTo != 33 || reply.Quote != "ÜBER 100% Kuchen" {
		t.Fatalf("reply = %+v", reply)
	}
	if got := shorten(strings.Repeat("ä", maxField+5)); len([]rune(got)) != maxField+1 || !strings.HasSuffix(got, "…") {
		t.Fatalf("shorten = %q", got)
	}
}
