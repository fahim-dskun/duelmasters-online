# Privacy and browser storage

This unofficial simulator has no player accounts or persistent player-profile database.

- `dm.nickname.v1`: your display name, stored in your browser's `localStorage`.
- `dm.avatar.v1`: your selected original avatar ID (`default` by default), stored in your browser's `localStorage`.
- `dm.decks.v1`: your saved deck library (deck names, IDs and card IDs).
- `dm.activeDeck.v1`: the selected saved deck ID.
- `dm.session.v1.<roomId>`: a signed room-seat token used to reconnect after refreshing. Treat it as a credential; do not share it.
- `dm.lastResult`: a short-lived match result in browser `sessionStorage`.

These are browser Web Storage entries, not HTTP cookies, HTTP cache or files written by the host. They are scoped to the website origin (scheme, hostname and port) and browser profile. Tabs on the same origin in the same profile share them; another profile/browser/device normally does not. Clearing site data removes them; private browsing or storage restrictions may prevent persistence. A new temporary Cloudflare URL has a different origin. There is no account sync or server recovery of a lost saved deck library.

When you create/join a room or ready a deck, your display name and the selected card list are transmitted to the server. The server holds these room/match copies in RAM to validate decks, manage seats and run games; it does not persist your deck library or nickname as a profile. Restarting the host clears rooms and matches. Public directory responses contain room names (including the host's nickname), room IDs, mode, occupancy and creation time, not decks or tokens. Players with the room link can see room seat names; private means unlisted, not password-protected. Use a game nickname, not identifying personal information.

The existing engine also supports an optional `duel_result_webhook_url` configuration that sends completed-match metadata, including participating nicknames and selected deck lists, to another service. It is unset in the supplied Render configuration. Leave it unset to keep match copies in RAM only; if enabled, the receiving service may retain this data.

Hosting and network providers may retain connection metadata such as IP addresses and request paths. The site loads external fonts and, by default, card artwork from a third-party host, which may receive standard web request metadata. Discord is an external service with its own rules and privacy policy. This document describes the application code, not a promise about every deployment's logs or third-party services. Operators should review their providers' retention settings and applicable privacy requirements before publishing.

To remove your saved profile from a browser, open its site settings for this site's origin and clear site data. This also removes room tokens and may prevent rejoining an active seat. Leaving a room is separate from deleting your browser data.
