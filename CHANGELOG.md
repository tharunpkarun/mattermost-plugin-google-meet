# Changelog

All notable changes are documented here.

## 1.0.1 - 2026-12-18

- Open the meeting link, or the Google connect page, directly instead of redirecting a placeholder tab, which left an empty window in the Mattermost desktop app.
- Cache the user's Google connection state so first-time connection opens without an extra request.

## 1.0.0 - 2026-12-18

- Create real Google Meet meetings with the Meet REST API (`spaces.create`) and post the `meet.google.com` link in the channel.
- Per-user Google OAuth with the `meetings.space.created` scope; tokens encrypted with AES-256-GCM in the plugin key-value store.
- Channel header button and `/meet` slash command with `connect` and `disconnect`.
- Configurable join policy: anyone with the link, host's organisation and invited users, or invited users only.
