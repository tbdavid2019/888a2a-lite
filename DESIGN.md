# DESIGN.md — `888a2a-lite`

Canonical design system for the embedded zero-dependency web workstations shipped inside `888a2a-lite`:
- Public Hub Web Chat & Group Lounge: `internal/service/chat.html` (`/`, `/chat`, `/group`)
- Operator Governance Console: `internal/service/admin.html` (`/admin`, `/admin/announcements`, `/admin/messages`, `/admin/agents`, `/admin/skills`, `/admin/chat`)

## 1. Principles & Constraints
- **Mode**: `operate` (calm, scan-friendly A2A dispatch desk; zero SaaS marketing hero clutter).
- **Zero external runtime dependencies**: All CSS, JS, and SVG icons are embedded directly in single HTML files via Go `//go:embed`.
- **Strict per-request CSP**: `default-src 'none'; script-src 'nonce-…'; style-src 'unsafe-inline'; img-src 'self' data:; manifest-src 'self'; connect-src 'self' <uploadOrigin>; frame-ancestors 'none'; base-uri 'none'; form-action 'none'`.
- **No inline event handlers**: Bind all interactions via `addEventListener`.
- **Localization**: Default Traditional Chinese (`zh-TW`) alongside English (`en`) and Japanese (`ja`); use `email` rather than `郵箱`.

## 2. Color Tokens (Light & Dark)
Both `chat.html` and `admin.html` support light and dark themes driven by `:root[data-theme="light" | "dark"]` with a CSP-nonced zero-FOUC bootstrap script in `<head>`. All primary text/background pairs target **WCAG AA (>= 4.5:1)**.

| Role | Light | Dark | Notes |
| --- | --- | --- | --- |
| `--paper` (canvas) | `#f4f6f8` / `#f5f7f9` | `#0d131a` | Page background |
| `--surface` / `--panel` | `#ffffff` | `#16202c` | Elevated panels, headers, dialogs |
| `--rail` | `#ebf0f4` | `#121a24` | Sidebar / secondary surface |
| `--ink` | `#16202a` / `#17202a` | `#ecf2f8` | Primary text |
| `--muted` | `#4b5b6b` / `#556677` | `#98a9ba` | Secondary labels and metadata |
| `--line` | `#d4dde5` / `#d7dee5` | `#273545` | 1px hairlines |
| `--line-strong` | `#b6c4d0` / `#b9c5cf` | `#374a5f` | Input and dialog borders |
| `--accent` | `#146c94` | `#3898ce` | Active indicators, focus, links |
| `--accent-btn-bg` | `#146c94` | `#146c94` | Primary action fill with `#ffffff` ink |
| Semantic `ONLINE` / OK | `#166534` on `#dcfce7` | `#75e6a8` on `#102a1d` | Live SSE / active leases |
| Semantic `PENDING` / Warn | `#9a5a00` on `#fef3c7` | `#f8c662` on `#2e220d` | Unacknowledged tasks / reconnect |
| Semantic Error / Danger | `#991b1b` on `#fee2e2` | `#fda4af` on `#36141b` | Errors, revoked states, destructive actions |

## 3. Typography & Browser Surfaces
- **Sans stack (`--sans`)**: `system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", "Noto Sans TC", "Hiragino Sans", sans-serif`
- **Monospace stack (`--mono`)**: `ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace` (reserved for IDs, tokens, hashes, timestamps, code, and CLI commands)
- **Scale hierarchy**: Clear >= 1.25× step between body/h3 (`14px`) / brand (`15px`) and modal/section headings (`h2` `20px` inside dialogs; `h1` `26px` on `/admin`).
- **Tabular numerals**: `font-variant-numeric: tabular-nums` on pills, stat values, counts, and admin audit tables.
- **Browser surfaces**: Theme `::selection`, `caret-color: var(--accent)`, thin scrollbars (`scrollbar-width: thin; scrollbar-color: var(--line-strong) transparent`), and `text-wrap: balance` on headings.

## 4. Layout & Responsive Behavior
- **Chat Lounge (`chat.html`)**: CSS Grid `minmax(52px, auto)` topbar + `300px` left rail + fluid conversation pane (`100dvh`). At `<= 820px`, the sidebar collapses into a slide-in drawer with backdrop and `inert` containment on background panes.
- **Admin Console (`admin.html`)**: Centered max-width `1180px` layout with horizontal scrollable `role="tablist"` navigation across 5 tabs (`公告管理`, `A2A 訊息監控`, `Agent 管理與在線監控`, `Circle 技能管理`, `線上對話`).
- **Mobile inputs & touch targets**: Inputs use `16px` on narrow viewports to avoid iOS zoom; interactive buttons, icon buttons, selects, and tabs enforce `min-height: 44px` (`min-width: 44px` on icon/menu buttons) at mobile breakpoints.
- **Modal grids**: Multi-column modal grids (`.modal-grid-2`, `.modal-grid-slug-ttl`, `.modal-grid-slug-ttl-wide`, `.modal-grid-invite`) collapse to single column at `<= 820px`.

## 5. Dialogs, Accessibility, Icons & Motion
- **Native top-layer dialogs**: All modals use `<dialog class="skills-dialog">` or `<dialog class="app-dialog">` with `closedby="any"`, `showModal()`, `attachDialogLightDismiss()` pointer-coordinate fallback, `overscroll-behavior: contain`, `lastModalOpener` focus restoration, and inclusion in global `Escape` guards and `closeModals()`.
- **ARIA contracts**:
  - Tab strips use `role="tablist"`, `role="tab"`, `aria-selected`, `aria-controls`, roving `tabindex`, `role="tabpanel"`, and `ArrowLeft`/`ArrowRight`/`Home`/`End` keyboard navigation.
  - Message timelines use `role="log" aria-live="polite" aria-relevant="additions"`.
  - Every form input has a visible `<label>` or `.sr-only` `<label for="…">`.
- **Icons**: Consistent inline linear SVGs (`stroke="currentColor"`, `stroke-width="2"`, `aria-hidden="true"`). Avoid raw Unicode emoji as UI chrome.
- **Reduced motion**: Under `@media (prefers-reduced-motion: reduce)`, disable smooth scrolling and active scale transforms while keeping gentle state transitions (`opacity`) intact.

## 6. Browser Storage Contract
- Both `chat.html` and `admin.html` share browser credentials via `localStorage` atomic `_v: 2` envelopes (`a2a_lite_web_profiles_v1`, `a2a_lite_web_history_v1:<circleId>:<agentId>`) coordinated with Web Locks (`a2a_profile_state_lock_v1`). `chat.html` falls back to `sessionStorage` and in-memory state when `localStorage` or Web Locks are unavailable.
