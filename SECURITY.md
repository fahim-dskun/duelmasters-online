# Security and responsible use

Report suspected issues privately to the repository maintainer through GitHub's private vulnerability reporting feature if enabled. Do not post signing keys, tokens, private messages or exploit details in a public issue. If reporting is unavailable, ask for a private reporting channel without revealing the vulnerability publicly.

Keep `secret` server-side. Never use a production secret as a `VITE_*` value: Vite values are public browser code. Development credentials are for the loopback-only test harness. Do not expose admin commands via a tunnel. Keep `.env` files out of Git. Rotate any accidentally exposed credential and restart the host. Restarting removes active matches. Use HTTPS/WSS for public hosting. The application has basic signed tokens and origin checks, but no independent security audit, account system, comprehensive abuse controls, or capacity certification. Limit early testing to invited friends and avoid collecting personal information.
