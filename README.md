# Google Meet for Mattermost (`com.lifology.googlemeet`)

Starts a **real** Google Meet meeting from a Mattermost channel and posts its
`https://meet.google.com/xxx-xxxx-xxx` link, so everyone who clicks it joins the same meeting.

Replaces `mattermost-google-meet-plugin` 0.2.0, which only posted `g.co/meet/<team>-<channel>`
nickname links. Google resolves those per account/organisation, so people ended up in different meetings.

## How it works

- Channel header button (video icon), or `/meet` in any channel or thread.
- The first time, each user is sent to Google to connect their account (scope
  `meetings.space.created` only, so it can create meetings and nothing else). The token is stored
  AES-GCM-encrypted in the plugin KV store.
- The meeting is created with the Meet REST API (`POST https://meet.googleapis.com/v2/spaces`) under the
  user's own account, so they are the host. Access type is configurable (default: anyone with the link).
- `/meet connect`, `/meet disconnect`.

## Google Cloud setup (once)

1. Google Cloud Console → create or pick a project → **APIs & Services → Library** → enable **Google Meet REST API**.
2. **OAuth consent screen**: User type **Internal** (only your Workspace users can connect), add scope
   `https://www.googleapis.com/auth/meetings.space.created`.
3. **Credentials → Create OAuth client ID** → *Web application* → Authorised redirect URI:
   `https://im.lifology.com/plugins/com.lifology.googlemeet/oauth/complete`
4. Mattermost **System Console → Plugins → Google Meet**: paste Client ID and Client Secret, then enable the plugin.

## Build

`./build.sh` (needs Docker; uses `golang:1.26`) → `dist/com.lifology.googlemeet-<version>.tar.gz`.
Install: System Console → Plugin Management → Upload, or `mmctl --local plugin add <file>`.
