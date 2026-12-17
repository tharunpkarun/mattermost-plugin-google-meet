<p align="center">
  <img src="https://raw.githubusercontent.com/tharunpkarun/mattermost-plugin-google-meet/main/docs/images/icon.svg" width="128" height="128" alt="Google Meet for Mattermost icon">
</p>

<h1 align="center">Google Meet for Mattermost</h1>

<p align="center">
  Start a real Google Meet meeting from any Mattermost channel.<br>
  One click creates the meeting with the Meet REST API, so everyone who opens the posted link joins the same room.
</p>

<p align="center">
  <a href="https://github.com/tharunpkarun/mattermost-plugin-google-meet/releases"><img alt="Latest release" src="https://img.shields.io/github/v/release/tharunpkarun/mattermost-plugin-google-meet?include_prereleases&amp;sort=semver"></a>
  <a href="https://github.com/tharunpkarun/mattermost-plugin-google-meet/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/tharunpkarun/mattermost-plugin-google-meet/actions/workflows/ci.yml/badge.svg"></a>
  <img alt="Mattermost" src="https://img.shields.io/badge/Mattermost-9.0%2B-1E325C?logo=mattermost&amp;logoColor=white">
  <img alt="Go" src="https://img.shields.io/github/go-mod/go-version/tharunpkarun/mattermost-plugin-google-meet?filename=server%2Fgo.mod&amp;logo=go&amp;logoColor=white">
  <img alt="Google Meet REST API" src="https://img.shields.io/badge/Google%20Meet-REST%20API%20v2-00897B?logo=googlemeet&amp;logoColor=white">
  <a href="LICENSE"><img alt="MIT license" src="https://img.shields.io/github/license/tharunpkarun/mattermost-plugin-google-meet"></a>
</p>

> [!NOTE]
> Each user connects their own Google account once. Meetings are created under that account, so the person who starts a meeting is its host. The plugin asks for a single scope, `meetings.space.created`, which only lets it create meetings and read the meetings it created.

| Start here | Learn more | Get help |
| :---: | :---: | :---: |
| [🚀 Quick start](#quick-start) | [✨ Capabilities](#capabilities) | [🧰 Troubleshooting](#troubleshooting) |
| [☁️ Google Cloud setup](#google-cloud-setup) | [⚙️ Configuration](#configuration) | [🔐 Security](#security-and-privacy) |
| [📦 Installation](#installation) | [🧭 How it works](#how-it-works) | [🤝 Contribute](#development-and-contributing) |

## Why this plugin?

Most Google Meet integrations for Mattermost post a **nickname link** such as `g.co/meet/team-channel` and leave it to Google to turn that nickname into a meeting. Google resolves nicknames separately for every account and organisation, and no longer supports them for personal accounts. Two people who click the same message can therefore end up in two different meetings.

This plugin asks Google to create the meeting first and then posts its real address, for example `https://meet.google.com/abc-mnop-xyz`. There is one meeting, and everyone who clicks the link joins it, whichever Google account they use.

## Quick start

1. Create a Google OAuth client with the Google Meet REST API enabled ([Google Cloud setup](#google-cloud-setup)).
2. Upload the plugin bundle in **System Console → Plugins → Plugin Management** ([Installation](#installation)).
3. Paste the client ID and client secret in **System Console → Plugins → Google Meet**, then enable the plugin.
4. In any channel, select the **Google Meet** button in the channel header, or type `/meet`.
5. The first time, approve the Google consent screen. The meeting opens and its link is posted in the channel.

## Capabilities

| Capability | Status | Notes |
| --- | :---: | --- |
| Real Meet meeting per click | ✅ | `POST https://meet.googleapis.com/v2/spaces` |
| Same meeting for every participant | ✅ | The posted link is the meeting itself, not a nickname |
| Channel header button | ✅ | Opens the new meeting in a browser tab |
| `/meet` slash command | ✅ | Works in channels, direct messages, and threads |
| Per-user Google connection | ✅ | One-time consent; the starter becomes the meeting host |
| Encrypted token storage | ✅ | AES-256-GCM in the plugin key-value store |
| Automatic token refresh | ✅ | Revoked or expired grants prompt the user to reconnect |
| Join policy | ✅ | Anyone with the link, organisation and invited users, or invited users only |
| Mobile and desktop apps | 🟡 | The posted link works everywhere; the header button needs the web or desktop app |
| Calendar events, recording, transcripts | ➖ | Out of scope |
| Shared service account as host | ➖ | Not supported; meetings belong to the user who starts them |

### Commands

| Command | Description |
| --- | --- |
| `/meet` or `/meet start` | Create a meeting and post its link in the current channel or thread |
| `/meet connect` | Show a link to connect your Google account |
| `/meet disconnect` | Delete your stored Google token from Mattermost |

## How it works

```mermaid
sequenceDiagram
    actor U as User
    participant W as Mattermost webapp
    participant P as Plugin (server)
    participant G as Google

    U->>W: Select Google Meet (or /meet)
    W->>P: POST /api/v1/meetings
    alt Google account not connected
        P-->>W: 401 + connect URL
        W->>G: OAuth consent (meetings.space.created)
        G-->>P: /oauth/complete with code
        P->>P: Exchange code, encrypt and store token
    else Connected
        P->>G: Refresh token if needed
        P->>G: POST /v2/spaces {accessType}
        G-->>P: meetingUri
        P->>P: Create post with the meeting link
        P-->>W: meeting_link
        W->>U: Open meet.google.com/xxx-xxxx-xxx
    end
```

## Google Cloud setup

You need one OAuth client for your Mattermost site. It is free and takes about ten minutes.

1. In [Google Cloud Console](https://console.cloud.google.com/), create a project or select an existing one.
2. **APIs & Services → Library**: enable **Google Meet REST API**.
3. **Google Auth Platform → Branding / Audience**:
   - **Internal** if everyone who starts meetings has an account in your Google Workspace. No user cap and no Google verification.
   - **External** for any Google account. Sensitive scopes then require [Google verification](https://support.google.com/cloud/answer/13463073) beyond 100 users.
4. **Data Access → Add or remove scopes**: add `https://www.googleapis.com/auth/meetings.space.created`.
5. **Clients → Create client → Web application**, with this authorised redirect URI:

   ```text
   https://<your-mattermost-site>/plugins/com.lifology.googlemeet/oauth/complete
   ```

6. Keep the client ID and client secret for the plugin settings. Google shows the secret only once.

> [!IMPORTANT]
> The redirect URI must match your Mattermost **Site URL** exactly, including `https://` and any subpath.

## Installation

### System Console

1. Download `com.lifology.googlemeet-<version>.tar.gz` from [Releases](https://github.com/tharunpkarun/mattermost-plugin-google-meet/releases), or [build it](#building-from-source).
2. **System Console → Plugins → Plugin Management → Upload Plugin**.
3. Open **System Console → Plugins → Google Meet**, enter the client ID and secret, and save.
4. Enable the plugin.

Plugin uploads require `PluginSettings.EnableUploads`. The bundle is not signed, so `PluginSettings.RequirePluginSignature` must be off.

### mmctl

```bash
mmctl plugin add com.lifology.googlemeet-1.0.1.tar.gz
mmctl plugin enable com.lifology.googlemeet
```

For a Docker deployment, copy the bundle into a mounted volume first (for example `/mattermost/data`) and use `mmctl --local`.

### Replacing a nickname-based Meet plugin

Disable the old plugin after the new one is configured, so users see only one Google Meet button. Existing posts are unaffected.

## Configuration

| Setting | Default | Description |
| --- | :---: | --- |
| Google OAuth Client ID | — | From **Google Cloud Console → Clients** |
| Google OAuth Client Secret | — | Stored in the Mattermost configuration like other plugin secrets |
| Who can join without knocking | Anyone with the link | Meet `accessType`: `OPEN`, `TRUSTED` (host's organisation and invited users), or `RESTRICTED` (invited users only) |

If the Workspace policy does not allow the selected join policy, the plugin logs a warning and creates the meeting with the account's default settings.

## Troubleshooting

### Selecting the button does nothing in Safari

Safari blocks tabs opened after a network request. The meeting is still created and the link is posted in the channel. Allow pop-ups for your Mattermost site, or select the posted link.

### "The Google Meet plugin is not configured yet"

The client ID or secret is empty. Save both in **System Console → Plugins → Google Meet**.

### Google shows `redirect_uri_mismatch`

The redirect URI in Google Cloud does not match `<Site URL>/plugins/com.lifology.googlemeet/oauth/complete`. Check **System Console → Web Server → Site URL** and the client's **Authorised redirect URIs**.

### Google shows "Access blocked" or "This app is restricted to users within its organisation"

The consent screen is **Internal** and the user's Google account belongs to another organisation. Use an account in your Workspace, or switch the audience to **External**.

### Users are asked to connect again

Google revoked or expired the refresh token. This happens after a password change, after removing access in [Google account permissions](https://myaccount.google.com/permissions), or after seven days for **External** apps in *Testing* mode. Connecting again fixes it.

### Meet API returns 403

Check that the **Google Meet REST API** is enabled in the same project as the OAuth client, and that the user's Workspace allows Google Meet.

## Security and privacy

- **Minimal scope.** Only `meetings.space.created` is requested. The plugin cannot read calendars, mail, contacts, or meetings it did not create.
- **Encrypted tokens.** OAuth tokens are encrypted with AES-256-GCM before they are written to the plugin key-value store. The key is generated per installation and kept in the same store.
- **CSRF-safe OAuth.** Each connect request uses a random single-use `state` bound to the Mattermost user, which expires after ten minutes.
- **Channel membership.** Meetings are posted only in channels the requesting user belongs to.
- **No third parties.** The plugin talks only to Mattermost and Google. There is no analytics or telemetry.
- `/meet disconnect` deletes the stored token. To revoke the grant itself, remove the app in [Google account permissions](https://myaccount.google.com/permissions).

Report vulnerabilities privately as described in [SECURITY.md](SECURITY.md).

## Development and contributing

```text
.
├── plugin.json            # manifest and System Console settings
├── server/plugin.go       # OAuth flow, token storage, Meet API, slash command, HTTP routes
├── webapp/dist/main.js    # channel header button (hand-written, no build step)
└── build.sh               # builds the bundle with the official Go image
```

### Building from source

Docker is the only requirement:

```bash
./build.sh
# → dist/com.lifology.googlemeet-<version>.tar.gz
```

With a local Go toolchain:

```bash
cd server
go vet ./...
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o dist/plugin-linux-amd64 .
```

Issues and pull requests are welcome. Please describe the Mattermost version, the browser or app, and include plugin log lines from **System Console → Server Logs** with tokens removed.

## Author

<table>
  <tr>
    <td width="150" align="center" valign="top">
      <a href="https://www.tharunpkarun.com">
        <img src="https://avatars.githubusercontent.com/u/38854729?v=4" width="120" alt="Tharun P Karun">
      </a>
      <br>
      <a href="https://github.com/tharunpkarun"><code>@tharunpkarun</code></a>
    </td>
    <td valign="top">
      <h3>Tharun P Karun</h3>
      <p><strong>Founding Engineer &amp; AI Architect · Engineering Leader · Systems Builder</strong></p>
      <p>
        I build AI-first products and scalable, human-centered systems. My work spans engineering leadership,
        system architecture, and career-tech platforms adopted by more than one million users.
      </p>
      <p>Kerala, India</p>
    </td>
  </tr>
</table>

<p align="center">
  <a href="https://www.tharunpkarun.com"><img alt="Website" src="https://img.shields.io/badge/Website-Visit-7C3AED?style=for-the-badge&amp;logo=safari&amp;logoColor=white"></a>
  <a href="https://github.com/tharunpkarun"><img alt="GitHub" src="https://img.shields.io/badge/GitHub-Follow-181717?style=for-the-badge&amp;logo=github&amp;logoColor=white"></a>
  <a href="https://linkedin.com/in/tharunpkarun"><img alt="LinkedIn" src="https://img.shields.io/badge/LinkedIn-Connect-0A66C2?style=for-the-badge&amp;logo=linkedin&amp;logoColor=white"></a>
</p>

| Discover more | Read and explore | Connect |
| :---: | :---: | :---: |
| [About me](https://www.tharunpkarun.com/about) | [Blog](https://www.tharunpkarun.com/blog) | [Contact](https://www.tharunpkarun.com/contact) |
| [Projects](https://www.tharunpkarun.com/projects) | [Home Lab](https://www.tharunpkarun.com/homelab) | [X / Twitter](https://twitter.com/tharunpkarun) |

<p align="center">
  <img alt="Engineering Leadership" src="https://img.shields.io/badge/Engineering-Leadership-111827?style=flat-square">
  <img alt="System Architecture" src="https://img.shields.io/badge/System-Architecture-2563EB?style=flat-square">
  <img alt="AI Architecture" src="https://img.shields.io/badge/AI-Architecture-7C3AED?style=flat-square">
  <img alt="Human-Centric AI" src="https://img.shields.io/badge/Human--Centric-AI-DB2777?style=flat-square">
</p>

## License

This project is available under the [MIT License](LICENSE). © 2026 Tharun P Karun.

Google Meet is a trademark of Google LLC and Mattermost is a trademark of Mattermost, Inc. This project is not affiliated with or endorsed by either company.

<p align="center">
  <a href="https://github.com/tharunpkarun/mattermost-plugin-google-meet/releases">Releases</a> ·
  <a href="https://github.com/tharunpkarun/mattermost-plugin-google-meet/issues">Issues</a> ·
  <a href="https://github.com/tharunpkarun/mattermost-plugin-google-meet/pulls">Pull requests</a>
</p>
