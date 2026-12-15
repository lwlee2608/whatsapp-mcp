# whatsapp-mcp

Local stdio MCP server that lets Claude Code, or any MCP client, read your WhatsApp messages and attachments from the WhatsApp app on your Mac. You do not copy and paste chats into the agent.

The server only reads. It does not send, react, or change WhatsApp data.

## Requirements

- macOS with the WhatsApp Mac app, signed in and synced.
- Full Disk Access for the app that runs Claude Code (your terminal, or the Claude app), not for WhatsApp: System Settings → Privacy & Security → Full Disk Access. Quit and reopen that app after. macOS blocks the WhatsApp data folder without it.

## Install

As a Claude Code plugin (macOS only):

```
/plugin marketplace add lwlee2608/whatsapp-mcp
/plugin install whatsapp-mcp@whatsapp-mcp
/whatsapp-mcp:whatsapp-setup
```

The plugin downloads the release binary for your Mac and checks its checksum. The setup skill checks Full Disk Access and helps you allow chats.

Or with Go:

```sh
go install github.com/lwlee2608/whatsapp-mcp/cmd/whatsapp-mcp@latest
whatsapp-mcp setup
```

Setup checks that it can open the WhatsApp database, then registers the server with `claude mcp add -s user whatsapp`. Restart Claude Code, then run `/mcp` to check.

## Choose chats

The server reads only the chats you allow. It reads nothing while the list is empty.

Ask the agent to read a chat. If the chat is not allowed, the agent calls `allow_chat`, and Claude Code shows a dialog. If the name matches several chats, the user picks one or more there. The user can allow for this session, allow always, or decline. The agent cannot answer the dialog. A session allow ends when the Claude Code session ends. An "always" allow goes into the config file.

Or allow chats from the shell:

```sh
whatsapp-mcp allow chat            # list chats
whatsapp-mcp allow chat <name|id>  # allow one chat
whatsapp-mcp status                # show the allowed chats and whether each can be read
```

The list is in `~/.config/whatsapp-mcp/config.json`. Edit the file to remove a chat. No restart is needed.

Set `WHATSAPP_MCP_DB` to read a WhatsApp database at another path.

## Tools

`list_chats(query?, count?)` returns allowed chats, newest first: chat id, name, group or direct, and time of the last message.

`read_messages(chat?, count?, since?, before?)` returns messages from allowed chats, oldest first: message id, sender, time, text, one line for each attachment (type, file name, size), and a `kind` for messages without text (`deleted`, `call`, or `type N` for types the server does not know). Omit `chat` to read all allowed chats; when every message comes from one chat, the chat is named once at the top instead of on every message. A reply carries `reply_to` (id of the quoted message) and `quote` (its text), linked only within the same chat. Attachment names and quotes are cut at 120 characters. Pass the time of the oldest message as `before` to page back.

`search_messages(query, chat?, count?, since?, before?)` returns the latest messages from allowed chats whose text or attachment title contains `query`, ignoring case (umlauts included), oldest first.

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
