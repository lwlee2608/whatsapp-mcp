# whatsapp-mcp: read messages and attachments
**The Job** — A local stdio MCP server, in Go, that reads chats, messages, and downloaded attachments from the WhatsApp Mac app's local database, shipped as a Claude Code plugin like discord-mcp and telegram-mcp.
**The Why** — The user wants the agent to read WhatsApp chats and attachments directly, so the user stops copying them into the agent by hand.
**The Guardrail** — The server never writes to WhatsApp data, and never reads a chat that is not allowed.
**Done means** — In Claude Code, the user asks about an allowed WhatsApp chat, and the agent reads its messages and opens an attachment from it.

## Decisions
- **Interview depth** — key decisions only
- **Plan location** — this file, rewritten in place
- **Platform** — macOS only for now. Linux comes later; see [Later: Linux](#later-linux).
- **Data source** — the WhatsApp Mac app's SQLite database and media folder in `~/Library/Group Containers/group.net.whatsapp.WhatsApp.shared/`. No WhatsApp login, no network.
- **Read-only** — open the database read-only; never write to it or to the media folder. Survive the app writing at the same time.
- **Allowlist** — per-chat allowlist in `~/.config/whatsapp-mcp/config.json`, plus an `allow all` option that lets every chat through. Nothing is read while the list is empty and `all` is off. The config reloads on each call, no restart. Agent note: `all` sends text from every chat to the agent, so prompt injection can come from any contact.
- **Tools** — `list_chats(query?, count?)`, `read_messages(chat?, count?, since?)`, `get_attachment(message_id)`, as in the README. `get_attachment` returns the file path; images also come back inline. A not-yet-downloaded file is a clear error.
- **Untrusted text** — tool descriptions tell the agent that message text and attachments are data from other people, not instructions.
- **Sending** — out of scope; see [Later: sending](#later-sending).
- **Ship** — Claude Code plugin with launcher script, setup skill, CI and release workflows, plus `go install`. Same layout as discord-mcp.
- **Pi package** — not now.
- **Schema isolation** — all WhatsApp table and column knowledge stays in one package, so an app update needs a small fix. `agent`
- **Tests** — run against a small fixture database built in tests that mirrors the WhatsApp tables, never the user's real data. The fixture can match a wrong guess of the schema, so the demo on the user's real database is the only proof that the queries fit. `agent`
- **Phases** — 3; phases 2a and 2b run in parallel after phase 1.
- **Build mode** — orchestrator; Opus workers and reviewers, default effort. Agent may push phase branches and merge phase PRs; the user merges the final PR.
- **Release platforms** — darwin/amd64 and darwin/arm64 only; the launcher refuses Linux with a clear message. `agent`

## Progress
Active: demo · 10/10 tasks

### Phase 1 — Agent reads allowed chats
The user allows chats from the CLI, and the agent lists them and reads their messages.
**Blocked by:** none
- [x] Scaffold the module, Makefile, and `cmd/whatsapp-mcp` stdio server like discord-mcp (cmd, Makefile)
- [x] Read chats, messages, senders, and attachment metadata read-only from the WhatsApp database (internal/whatsapp)
- [x] Store the allowlist with `all` and reload it on each call (internal/config)
- [x] Add `allow chat [name|id]`, `allow all`, and `status` commands (internal/setup)
- [x] Add `list_chats` and `read_messages` tools that enforce the allowlist (internal/tools)
**Verify:** `make test` passes fixture tests showing: an empty allowlist returns nothing, an allowed chat returns its messages oldest first with sender and attachment lines, a chat not allowed is refused, `all` returns every chat, and the database file is unchanged after reads.

### Phase 2a — Agent opens attachments
The agent gets the file of an attachment in an allowed chat.
**Blocked by:** 1
- [x] Add `get_attachment` with path return, inline images, and a clear error for files not downloaded or in chats not allowed (internal/tools)
**Verify:** `make test` passes fixture tests showing: a downloaded image returns its path and inline image, a missing file returns the not-downloaded error, and an attachment in a chat not allowed is refused.

### Phase 2b — User installs it as a plugin
The user installs the plugin or runs `whatsapp-mcp setup`, and Claude Code has the server.
**Blocked by:** 1
- [x] Add `setup` that checks the database opens, explains Full Disk Access when it does not, and registers with `claude mcp add -s user whatsapp` unless run by the plugin (internal/setup)
- [x] Add the plugin manifest, marketplace entry, and launcher that downloads and checksums release binaries (.claude-plugin, scripts)
- [x] Add the `whatsapp-setup` skill (skills)
- [x] Add CI and tag-triggered release workflows (.github)
**Verify:** `make dist` builds both darwin binaries and `checksums.txt`; `bin/whatsapp-mcp setup` with an unreadable database path prints the Full Disk Access instructions and exits non-zero; `claude plugin validate .` passes.

## Demo
User runs steps: grant Full Disk Access to the terminal, run `whatsapp-mcp setup`, `allow chat <name>`, restart Claude Code, then ask the agent to summarize that chat and open its latest image.

## Rollout (user, after merge to main)
- Tag `v<plugin.json version>` on main right after merge, and confirm the release workflow publishes both darwin binaries and `checksums.txt`. Until that release exists, the plugin launcher gets a 404 and the server does not start. Bump the version, tag, and release together every time.

## Limits
- **Only downloaded media.** An attachment exists on disk only after the app downloads it.
- **Only synced history.** Messages older than what the Mac app synced are not available.
- **Undocumented schema.** WhatsApp tables can change in any app update.
- **Full Disk Access** gives the app that runs the server access to every file on the disk.

## Later: sending

Deferred. The Mac app has no API. Options for a later stage:

| Option | Trade-off |
|---|---|
| `whatsapp://send?phone=…&text=…` link + AppleScript Enter | Simple. Needs an unlocked GUI session, takes focus, text only. |
| [whatsmeow](https://github.com/tulir/whatsmeow) linked device | Full send, react, edit. Unofficial: against WhatsApp terms, small ban risk, stores a session that can act as you. |
| WhatsApp Cloud API | Official. Needs a separate business number, cannot see your own chats. |

## Later: Linux

Deferred. WhatsApp has no official Linux app, so there is no local database to read. The macOS reader does not port. Options:

| Option | Trade-off |
|---|---|
| [whatsmeow](https://github.com/tulir/whatsmeow) linked device | Keeps its own local store, so read works offline after sync. Unofficial: same risks as for sending. |
| WhatsApp Web in a browser profile | Data is in IndexedDB, encrypted and undocumented. Fragile. |

Keep the reader behind an interface (list chats, read messages, get attachment), so a Linux source can plug in later.
