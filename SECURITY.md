# Security policy

Please report vulnerabilities privately through GitHub's security advisory feature for this repository. Do not open a public issue containing OAuth client secrets, access or refresh tokens, Mattermost configuration files, or server logs that include them.

The plugin stores each user's Google OAuth token encrypted with AES-256-GCM in the Mattermost plugin key-value store. The OAuth client secret is stored in the Mattermost configuration and should be protected like other System Console secrets.

Supported security fixes target the latest released version.
