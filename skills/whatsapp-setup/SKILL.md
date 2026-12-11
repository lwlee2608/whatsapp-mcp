---
name: whatsapp-setup
description: Set up, check, or fix whatsapp-mcp - Full Disk Access to the WhatsApp database and the allowed chats. Use when the user asks, or when a WhatsApp tool fails with "Full Disk Access", "operation not permitted", "no chats allowed", or "not allowed".
---

# WhatsApp setup

The launcher is `../../scripts/whatsapp-mcp`, relative to this skill directory. Use its absolute path. It runs on macOS only; on Linux it fails with "Linux is not supported yet", so tell the user that and stop.

Tell the user each step in plain words, and wait for the user where a step says so.

1. Run `<launcher> status`. It is fast and changes nothing.
   - The user only asked to check: report the result and stop. Offer setup only for "✗ Database", and offer to allow a chat for "! No chats allowed"; act only after the user agrees.
   - "✗ Database": go to step 2.
   - "! No chats allowed", or the user wants another chat: go to step 3.
2. Run `<launcher> setup --no-register`. `--no-register` is required: the plugin already registers the server.
   - It prints "✓ Database": go to step 3.
   - It says the WhatsApp database is not there: tell the user to install the WhatsApp Mac app, sign in, and let it sync, and wait for the user. Then go to step 1.
   - It prints Full Disk Access steps: relay them. They name the app that runs Claude Code, such as Ghostty; WhatsApp itself does not need Full Disk Access. Warn that Full Disk Access lets that app read every file on the disk. The user must quit and reopen that app, so this session ends: tell the user to run this skill again after the restart.
3. Ask the user which chat to allow, unless the user already said. If the `allow_chat` tool is available, prefer it: it asks the user in a dialog and can allow for this session only. If the user declines or cancels the dialog, stop: do not allow the chat another way. Use the steps below only when `allow_chat` says the client cannot show dialogs, or the user asks to use the launcher.
   - One chat: run `<launcher> allow chat` to list chats, then `<launcher> allow chat <name or id>` with the one the user picks. If it lists several matches, show them and run it again with the id the user picks.
   - All chats: run `<launcher> allow all` only when the user asks for it. First warn that `all` sends text from every contact to the agent, so any contact can try prompt injection.
4. If `allow_chat` allowed the chat, report its result. `status` shows only chats in the config file, not chats allowed for this session. Otherwise run `<launcher> status` and report the result in one or two lines.
5. No restart is needed for chat changes: the server reads the allowlist on each call. Offer to read the chat with `read_messages`.

To remove a chat, the user edits `~/.config/whatsapp-mcp/config.json`.
