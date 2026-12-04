# RecipeBox UI Redesign Plan

## Design Baseline & Invariants

- **Brand & Visual Direction**: Preserve RecipeBox's warm-white and tomato-red family cookbook identity while elevating typographic hierarchy, surface craft, breathing room, and tactile interaction smoothness. Zero external font or image requests (all assets self-hosted under `/recipebox/`).
- **Visual System / Tokens**:
  - Layered CSS architecture established in Module 1:
    - `web/src/styles/tokens.css`: Semantic surface/ink/border/accent tokens (`--rb-bg`, `--rb-surface`, `--rb-surface-warm`, `--rb-sidebar`, `--rb-red`, `--rb-sage`, `--rb-amber`, `--rb-danger`), radii, shadows, motion (`--rb-ease`, `--rb-dur-*`), layout metrics (`--rb-sidebar-w`, `--rb-header-h`, `--rb-mobile-nav-h`), explicit z-index scale (`--z-sticky`..`--z-skip`), plus legacy aliases (`--red`, `--cream`, `--line`, `--muted`, `--green`, `--nav`) for un-migrated pages.
    - `web/src/styles/base.css`: Reset, typography (`rb-serif`, `rb-num` / `tabular-nums`), shared button/input/chip/notice/empty primitives, focus-suppression invariant, `prefers-reduced-motion`.
    - `web/src/styles/shell.css`: Context-aware desktop sticky header (hidden on `meta.workbench` list pages, shown on Detail/Editor/Trash/Pantry), responsive overflow popover / mobile bottom sheet, mobile bottom navigation with elevated smart center `+` FAB (`<= 760px`), and pill toast.
    - `web/src/styles/modal.css`: Native `<dialog>` modal with `sheet` mobile bottom-sheet mode (drag handle pill + slide-up transition), `compact`/`wide` variants, and stacked scroll-lock safety.
    - `web/src/styles/library.css`: Kitchen Workbench layout (left warm directory sidebar, sticky command bar, custom sort popover, grid/list toggle, category-tinted index-card placeholders, interactive "今天吃什么" picker).
    - `web/src/style.css`: Entry point importing the modular stylesheets and retaining legacy page styles for Modules 2–4 until migrated.
- **Shared Reusable Components & Conventions**:
  - `web/src/components/Modal.vue`: Supports `title`, `subtitle`, `wide`, `compact`, `sheet`, stacked open-modal body scroll-lock counter, `Esc` and backdrop dismissal.
  - `web/src/components/Icon.vue`: Unified 24×24 stroke SVG icon set (extended with `grid`, `list`, `sparkle`, `arrowRight`).
  - `web/src/shell.ts`: Shared `moreSheetOpen` ref so compact page headers (e.g. mobile Library) open the single shared App Shell overflow bottom sheet.
  - `web/src/api.ts`: Composes caller `AbortSignal` with request timeout via `AbortSignal.any` without masking intentional aborts.
- **Shared Interaction Invariants**:
  - Preserve `BASE_URL = "/recipebox/"` and Go embedded SPA fallback behavior.
  - Keep `web/src/keyboard.ts` global interception of ordinary `Tab` / `Shift+Tab` and suppress default focus rings/shadows/focus-only color shifts per `AGENTS.md` and server-operations web keyboard/focus conventions.
  - Keep default mobile viewport safe-area behavior (never add `viewport-fit=cover`).
  - Enforce `>= 44×44px` touch targets on mobile controls and `>= 16px` mobile input font sizes.
  - Preserve optimistic/non-blocking single-item mutations where safe, while strictly honoring `revision` + `Idempotency-Key` write protocol, `sessionStorage` draft recovery, and multi-device conflict protection.
  - Sync meaningful list filters, search queries, and sort state to the URL via `replaceState` so detail navigation and back/refresh preserve context.
- **Verification Environment**:
  - Build: `make build` (`npm --prefix web run build` runs `vue-tsc --noEmit && vite build`, then `go build -trimpath -o bin/recipebox ./cmd/recipebox`).
  - Local isolated preview: `bin/recipebox serve -data .local/redesign-preview -listen 127.0.0.1:18089 -with-prefix` (`http://127.0.0.1:18089/recipebox/`).
  - Never mutate live production data; do not execute production deployment unless explicitly instructed.
  - Visual & functional verification across desktop (`1440×900`, `1100×800`) and mobile (`390×844`) viewports with manual screenshot inspection via `read_file`.

## Module Backlog

| Order | Module | Scope / Key Files | Tier | Status | Notes |
|---|---|---|---|---|---|
| 1 | Global Design System, App Shell & Recipe Library | `web/src/styles/*`, `web/src/style.css`, `web/src/shell.ts`, `web/src/api.ts`, `web/src/main.ts`, `web/src/App.vue`, `web/src/components/Modal.vue`, `web/src/components/Icon.vue`, `web/src/pages/Library.vue` | L3 | `completed` | Concept B (Kitchen Workbench) implemented & verified on `1440×900`, `1100×800`, and `390×844` (zero console/network errors, zero overflow, all mobile touch targets `>= 44px`, URL sync + Back preservation, optimistic favorites, `/` shortcut, card/list toggle, index-card placeholders, interactive "今天吃什么" modal/sheet, smart mobile `+` FAB). |
| 2 | Recipe Detail, Cooking Mode & Cook Logs | `web/src/pages/Detail.vue` (and extracted detail/cooking/log components + `web/src/styles/detail.css`) | L3 | `next` | Immersive kitchen-ready cooking mode, interactive ingredient checklist, photo gallery/lightbox, cooking diary timeline & bottom-sheet log entry |
| 3 | Recipe & Pantry Editor + Photo Uploader | `web/src/pages/Editor.vue`, `web/src/components/Photos.vue` | L2 | `pending` | Separate/clarify recipe vs pantry mental models, streamlined ingredient/step editing & reordering, upgraded photo management and sticky save/conflict UX |
| 4 | Pantry Dashboard & Trash | `web/src/pages/Pantry.vue`, `web/src/pages/Trash.vue` | L2 | `pending` | Plug Pantry into Kitchen Workbench sidebar pattern, expiry urgency hierarchy, linked stat filters, frictionless consume/undo & quick restock ergonomics, refined trash recovery view |

Status lifecycle: `pending` -> `auditing` -> `prototyping` -> `aligned` -> `verified` -> `completed`
