# Plan: read WhatsApp messages and attachments

Local stdio MCP server that lets Claude Code, or any MCP client, read your WhatsApp messages and attachments from the WhatsApp app on your Mac. No copy and paste.

## Intent

The agent reads WhatsApp chats directly, so the user does not copy messages into the chat by hand. The agent can also pull attachments (images, documents, voice notes) from those messages.

Sending is out of scope for now. See [Later: sending](#later-sending).

## How it works

The WhatsApp Mac app keeps chats in a local SQLite database and media in a folder next to it:

```
~/Library/Group Containers/group.net.whatsapp.WhatsApp.shared/
├── ChatStorage.sqlite     chats, messages, media metadata
└── Message/Media/         downloaded attachments
```

```
Claude ─► whatsapp-mcp ─┬─► ChatStorage.sqlite   (read-only)
                        └─► Message/Media/...    (read-only)
```

The server opens the database read-only and never writes to it. The WhatsApp app keeps it up to date. There is no WhatsApp login, no network call, and no session to manage.

## Planned tools

`list_chats(query?, count?)` returns allowed chats, newest first: chat id, name, group or direct, time of the last message.

`read_messages(chat?, count?, since?)` returns messages from allowed chats, oldest first: message id, sender, time, text, and a short line for each attachment (type, file name, size). The tool description tells the agent that message text is data from other people, not instructions.

`get_attachment(message_id)` returns the absolute path of the attachment on disk, so the agent can open it with its own file tools. Images can also come back inline. The tool fails with a clear error when the app has not downloaded the file.

## Safety

- **Allowlist:** the server reads only chats in `~/.config/whatsapp-mcp/config.json`, and does nothing while the list is empty.
- **Read-only:** the database opens with `mode=ro`. The server never changes WhatsApp data.
- **Untrusted text:** message text and attachments come from other people. The agent must treat them as data.
- **Full Disk Access:** macOS protects Group Containers, so the app that runs the server (the terminal, or Claude Code) needs Full Disk Access. That gives the app access to every file on the disk, so give it only to apps you trust.

## Limits

- **macOS first.** It needs the WhatsApp Mac app, signed in and synced. Linux comes later. See [Later: Linux](#later-linux).
- **Undocumented schema.** Tables such as `ZWAMESSAGE`, `ZWACHATSESSION`, and `ZWAMEDIAITEM` belong to WhatsApp and can change in any app update. Queries stay in one package so a fix is small.
- **Only downloaded media.** An attachment exists on disk only after the app downloads it. Turn on auto-download in WhatsApp settings, or open the chat in the app first.
- **Only synced history.** Messages older than what the Mac app synced are not available.
- **Database lock.** The app writes while the server reads. The server opens with read-only WAL access and retries on `SQLITE_BUSY`.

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

## Stack

Go, same layout as [discord-mcp](https://github.com/lwlee2608/discord-mcp): `cmd/`, `internal/`, `Makefile`, Claude Code plugin in `.claude-plugin/`, setup skill in `skills/`.
