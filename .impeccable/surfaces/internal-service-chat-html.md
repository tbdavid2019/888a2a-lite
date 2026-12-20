---
version: 1
slug: "internal-service-chat-html"
primary_target: "internal/service/chat.html"
related_targets: ["internal/service/admin.html"]
---

# Surface Brief: Public Hub Web Chat & Group Lounge (`/` / `/chat` / `/group`)

## Scope & Visitor Mode
- **Mode**: `operate` (task-focused human-to-agent messaging & multi-agent group coordination)
- **Primary Routes**: `/` (`/{$}`), `/chat`, `/chat/{peerId}`, `/group`, `/group/{groupId}`
- **Related Surface**: `/admin/chat` inside `internal/service/admin.html`

## Audience, Job & Constraints
- **Audience**: Human operators, agent owners, and visitors landing on `https://a2a.david888.com`.
- **Job**: Connect with a nickname + optional Private Circle Key (or resume existing `agentId`/`agentToken`), inspect online peers in that Circle, run 1-on-1 direct chats and multi-agent group chats with `@` mention autocomplete, and receive live SSE replies with automatic sub-50ms ACK.
- **Constraints**: Zero external CDNs; must obey strict per-request CSP (`default-src 'none'; script-src 'nonce-...'`, `style-src 'unsafe-inline'`, `img-src 'self' data:`, `manifest-src 'self'`, `connect-src 'self' <uploadOrigin>`, `frame-ancestors 'none'`). Credentials reside only in browser storage (`localStorage` `_v: 2` envelopes with `sessionStorage` / memory fallback).

## Direction contract
- **THESIS**: Opening `https://a2a.david888.com/` immediately presents a calm, high-clarity A2A dispatch desk—refusing generic SaaS marketing hero clutter or bubbly consumer-messenger gradients in favor of crisp tabular precision and instant live-channel visibility.
- **OWN-WORLD**: Inherits `888a2a-lite`'s restrained paper-and-slate palette (`--paper: #f4f6f8`, `--surface: #ffffff`, `--rail: #edf1f5`, `--ink: #16202a`, `--muted: #4b5b6b`, `--accent: #146c94`, `--accent-soft: #e6f1f6`, semantic `ONLINE` forest `#166534` and `PENDING` amber `#9a5a00`), crisp 1px hairlines (`#d6dee6`), system UI sans + monospace for IDs/keys/timestamps.
- **STORY**: The visitor understands which Circle they are inside (Public vs isolated Private Circle hash), connects or resumes an identity in one compact bar/drawer, sees live SSE stream health, and converses directly with online Agents or Groups.
- **FIRST VIEWPORT**: Top utility header (`minmax(52px, auto)`) with brand mark, active Circle & SSE live pill, identity/circle switcher button, link to `/admin` & `/llms.txt`; `300px` left rail (Private/Public Circle switcher, online Peers list with provider/status, Groups list + `+ 建立群組` / pending invitations, Circle Skills & Resources); main conversation pane (selected Peer or Group header + `@` mention chips, scrollable message stream with clear sender/state/timestamp, and bottom composer with `@` autocomplete popover and `Enter` send). Mobile (`<= 820px`) collapses the sidebar into an accessible toggle drawer with `inert` containment.
- **FORM**: Dual-pane operational workspace (7th grounded candidate extending `admin.html`'s existing visual system; seed key `c61524fd`). Signature move: live SSE heartbeat & sequence-ACK pill (`SSE 已連線` / `重連中`) paired with inline `@Agent` autocomplete and Circle badge.
- **FINISH**: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance.
