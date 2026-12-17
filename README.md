# whatsapp-mcp

Local stdio MCP server that lets Pi, Claude Code, and other MCP clients read messages and attachments from the WhatsApp app on your Mac.

The server only reads. It does not send, react, or change WhatsApp data.

## Requirements

- macOS with the WhatsApp Mac app, signed in and synced.
- In System Settings → Privacy & Security → Full Disk Access, grant access to the app that runs Pi or Claude Code (your terminal or the Claude app), not to WhatsApp. Quit and reopen that app.

## Install

**Pi** (includes Telegram and Discord): `pi install git:github.com/lwlee2608/agent-plugins`

### Claude Code

Run these commands in Claude Code to install only WhatsApp:

```
/plugin marketplace add lwlee2608/agent-plugins
/plugin install whatsapp-mcp@lwlee2608
```

Restart Claude Code, then run `/whatsapp-mcp:whatsapp-setup` to check Full Disk Access and choose chats. Run `/mcp` to check the connection.

### Go (standalone binary)

```sh
go install github.com/lwlee2608/whatsapp-mcp/cmd/whatsapp-mcp@latest
whatsapp-mcp setup
```

Setup checks that it can open the WhatsApp database, then registers the server with `claude mcp add -s user whatsapp`. Restart Claude Code, then run `/mcp` to check.

## Choose chats

The server reads only the chats you allow. It reads nothing while the list is empty.

- **Pi:** Run `/whatsapp-allow` or `/whatsapp-allow <name>` to filter the list. Select a chat and confirm permanent access.
- **Claude Code:** Ask Claude to read a chat. If the chat is not allowed, Claude calls `allow_chat`. In the dialog, choose one or more chats and allow access for this session, allow always, or decline.

Pi and Claude Code share permanent approvals. With the standalone binary, you can also manage chats from the shell:

```sh
whatsapp-mcp allow chat            # list chats
whatsapp-mcp allow chat <name|id>  # allow one chat
whatsapp-mcp status                # show the allowed chats and whether each can be read
```

The list is in `~/.config/whatsapp-mcp/config.json`. Edit the file to remove a chat. No restart is needed.

Set `WHATSAPP_MCP_DB` to read a WhatsApp database at another path.

## Tools

`list_chats(query?, count?)` returns allowed chats, newest first: chat id, name, group or direct, and time of the last message.

`read_messages(chat?, count?, since?)` returns messages from allowed chats, oldest first: message id, sender, time, text, and one line for each attachment (type, file name, size). Omit `chat` to read all allowed chats.

`allow_chat(chat)` asks the user to allow a chat for this session or always. It needs a client that supports MCP elicitation, such as Claude Code.

`get_attachment(message_id)` returns the path of the attachment on disk, so the agent can open it. Images can also come back inline.

## Limits

- **Only downloaded media.** An attachment is on disk only after the WhatsApp app downloads it. Turn on auto-download in WhatsApp settings, or open the chat in the app first.
- **Only synced history.** The server sees only the messages that the Mac app has.
- **App updates.** WhatsApp does not document its database. An app update can break the server until a new release fixes it.

## Safety

- **Read-only:** the server opens the WhatsApp database in read-only mode.
- **Untrusted text:** messages and attachments come from other people. The tool description tells the agent to treat them as data, not instructions.
- **Full Disk Access** lets the app read every file on your disk. Give it only to apps you trust.

## License

MIT
