# CLAUDE.md

## Deploy

```bash
fly deploy --ha=false
```

Always use `--ha=false` to keep it to 1 machine.

## Dev

```bash
go build -o ssh-portfolio . && ./ssh-portfolio
# Runs locally on port 23234
# Test with: ssh -p 23234 localhost
```

## Architecture

Single-screen SSH portfolio using Wish + Bubble Tea. One Go binary, no database.

- `main.go` — SSH server setup, session limits, timeouts
- `model.go` — TUI model: glitch reveal intro, typewriter text, idle shimmer
- `styles.go` — Lip Gloss styles
- `portrait.ans` — Embedded ANSI art (generated with ascii-view)

## Regenerate ASCII art

Use ascii-view with `-mw 50 -mh 25` on the source photo, output to `portrait.ans`.

## Hosting

- Fly.io, 1 machine, 256MB RAM, dedicated IPv4
- Host key persists on a Fly volume mounted at `/data`
- Domain: `ssh.salasana.xyz` (A record in Vercel DNS → Fly IP)
