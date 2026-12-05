# RecipeBox UI Redesign Plan

## Design Baseline & Invariants

- **Brand & Visual Direction**: Preserve RecipeBox's warm-white and tomato-red family cookbook identity while elevating typographic hierarchy, surface craft, breathing room, and tactile interaction smoothness. Zero external font or image requests (all assets self-hosted under `/recipebox/`).
- **Visual System / Tokens**:
  - Layered CSS architecture established in Module 1:
    - `web/src/styles/tokens.css`: Semantic surface/ink/border/accent tokens (`--rb-bg`, `--rb-surface`, `--rb-surface-warm`, `--rb-sidebar`, `--rb-red`, `--rb-sage`, `--rb-amber`, `--rb-danger`), radii, shadows, motion (`--rb-ease`, `--rb-dur-*`), layout metrics (`--rb-sidebar-w`, `--rb-header-h`, `--rb-mobile-nav-h`), explicit z-index scale (`--z-sticky`..`--z-skip`), and `--nav` bottom-nav offset (legacy color aliases removed after Module 4 migration).
    - `web/src/styles/base.css`: Reset, typography (`rb-serif`, `rb-num` / `tabular-nums`), shared button/input/chip/notice/empty primitives, focus-suppression invariant, `prefers-reduced-motion`.
    - `web/src/styles/shell.css`: Context-aware desktop sticky header (hidden on `meta.workbench` list pages, shown on Detail/Editor/Trash/Pantry), responsive overflow popover / mobile bottom sheet, mobile bottom navigation with elevated smart center `+` FAB (`<= 760px`), and pill toast.
    - `web/src/styles/modal.css`: Native `<dialog>` modal with `sheet` mobile bottom-sheet mode (drag handle pill + slide-up transition), `compact`/`wide` variants, and stacked scroll-lock safety.
    - `web/src/styles/library.css`: Kitchen Workbench layout (left warm directory sidebar, sticky command bar, custom sort popover, grid/list toggle, category-tinted index-card placeholders, interactive "今天吃什么" picker).
    - `web/src/styles/detail.css`: Module 2 Stovetop Focus Deck & Cooking Theater styles (floating/sticky glass top bar, hero gallery & index-card hero, tactile prep tiles, in-place focus step cards, cook log timeline, multi-photo lightbox, and dual-theme fullscreen cooking theater).
    - `web/src/styles/editor.css`: Module 3 Concept C WYSIWYG Cookbook Sheet & Pantry Storage Tag Card styles (focused glass top bar, hero photo theater + filmstrip, overlapping editorial header card, 2-column paper body, pantry freshness ribbon & stock dial, floating pill save dock, smart bulk paste & conflict diff modal).
    - `web/src/styles/pantry.css`: Module 4 Concept C Freshness Timeline, Left Photo Preview Window, Responsive Inspector (docked >= 1200px / slide-over drawer 761–1199px / bottom sheet <= 760px), and Quick Restock modal/sheet styles.
    - `web/src/styles/trash.css`: Module 4 Trash Workbench 30-day recovery list, kind filter tabs, and retention countdown bar styles.
    - `web/src/style.css`: Pure modular `@import` entry (`tokens`, `base`, `shell`, `modal`, `library`, `detail`, `editor`, `pantry`, `trash`), with all legacy page CSS removed.
- **Shared Reusable Components & Conventions**:
  - `web/src/scrollLock.ts`: Shared stacked open-dialog body scroll-lock counter (`lockBodyScroll` / `unlockBodyScroll`) used by `Modal.vue`, `CookingTheater.vue`, and `PhotoLightbox.vue`.
  - `web/src/components/PantryRestockModal.vue`: Compact modal / mobile bottom-sheet for quick pantry restocking (`+N` stepper + quick chips + optional `SHELF_LIFE_PRESETS` expiry update) backed by `pantry_adjust`.
  - `web/src/categoryStyle.ts`: Shared category-tinted index-card palette (`indexCardStyle`) used by `Library.vue`, `Detail.vue`, `Pantry.vue`, and `Trash.vue` (extended with pantry categories).
  - `web/src/cookingUtils.ts`: Step duration parser (`parseStepDuration`), countdown formatter, Web Audio timer chime, and per-recipe `sessionStorage` cooking session persistence (`loadCookSession` / `saveCookSession` / `clearCookSession`).
  - `web/src/editorUtils.ts`: Curated presets, smart bulk ingredient/step parsers (`parseBulkIngredients`, `parseBulkSteps`), shelf-life calculator (`addDaysISO`, `pantryFreshnessInfo`), family tag/location extractors, canonical dirty comparison (`canonicalEntry`), and field-level conflict diff builder (`buildConflictDiffs`).
  - `web/src/components/Photos.vue`: Polymorphic photo studio supporting `variant="hero" | "card" | "compact"` (Recipe Hero + filmstrip, Pantry Tag Card, CookLogModal compact grid), desktop drag-and-drop, serial `Idempotency-Key` upload with progress/retry, cover/order controls, and `PhotoLightbox` integration.
  - `web/src/components/ConflictDiffModal.vue`: Side-by-side field-level conflict diff modal/sheet for 409 and stale draft recovery (supporting both Recipe and Pantry).
  - `web/src/components/Modal.vue`: Supports `title`, `subtitle`, `wide`, `compact`, `sheet`, stacked open-modal body scroll-lock counter, `Esc` and backdrop dismissal.
  - `web/src/components/CookingTheater.vue`: Fullscreen native `<dialog>` cooking mode with Wake Lock toggle, Warm Paper / Dark Stovetop dual theme, auto-detected + manual countdown timer, slide-over ingredient drawer, keyboard `←/→/Esc` & touch swipe.
  - `web/src/components/PhotoLightbox.vue`: Multi-photo fullscreen lightbox with `←/→`, touch swipe, caption, and thumbnail strip.
  - `web/src/components/CookLogModal.vue`: Bottom-sheet cook log form with 5-star rating, quick flavor prompt chips, `>= 16px` mobile inputs, and `<Photos cooking />`.
  - `web/src/components/Icon.vue`: Unified 24×24 stroke SVG icon set (extended with `grid`, `list`, `sparkle`, `arrowRight`, `sun`, `moon`, `expand`, `play`, `pause`).
  - `web/src/shell.ts`: Shared `moreSheetOpen` ref so compact page headers (e.g. mobile Library) open the single shared App Shell overflow bottom sheet.
  - `web/src/api.ts`: Composes caller `AbortSignal` with request timeout via `AbortSignal.any` without masking intentional aborts, and supports interactive `ToastAction` (`notify(text, action?, duration?)` for Undo & post-restore navigation).
  - `web/src/main.ts` & `web/src/App.vue`: Supports `meta.workbench`, `meta.hideHeader`, and `meta.hideMobileNav` (`rb-no-mobile-nav` body class) to hide `.site-header` and `.mobile-nav` on focused detail/editor pages.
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
| 2 | Recipe Detail, Cooking Mode & Cook Logs | `web/src/pages/Detail.vue`, `web/src/styles/detail.css`, `web/src/components/CookingTheater.vue`, `web/src/components/PhotoLightbox.vue`, `web/src/components/CookLogModal.vue`, `web/src/cookingUtils.ts`, `web/src/categoryStyle.ts`, `web/src/scrollLock.ts` | L3 | `completed` | Concept C (Stovetop Focus Deck & Cooking Theater) implemented & verified on `1440×900`, `1100×800`, and `390×844` (0 console/network errors, 0 horizontal overflow, 21/21 mobile touch targets `>= 44px`, `>= 16px` mobile inputs, floating/sticky glass top bar, Index-Card Hero for photo-less recipes, tactile prep tiles with `sessionStorage` persistence, in-place focus step cards, dual-theme Cooking Theater with Wake Lock + countdown timer + ingredient drawer, multi-photo Lightbox, timeline Cook Logs + bottom-sheet modal). |
| 3 | Recipe & Pantry Editor + Photo Uploader | `web/src/pages/Editor.vue`, `web/src/components/Photos.vue`, `web/src/components/ConflictDiffModal.vue`, `web/src/editorUtils.ts`, `web/src/styles/editor.css` | L2 | `completed` | Concept C (WYSIWYG Cookbook Sheet & Pantry Tag Card) implemented & verified on `1440×900`, `1100×800`, and `390×844` (0 console/network errors, 0 horizontal overflow, 0 sub-44px mobile hit targets across Recipe Editor 82/82, Pantry Editor 41/41, and CookLogModal 17/17; focused dual-end shell hiding header & mobile nav; zero ghost drafts; polymorphic `Photos.vue` with Hero+filmstrip, drag-drop, reorder, and `PhotoLightbox`; smart bulk paste for ingredients & steps; field-level `ConflictDiffModal`; pantry stock dial & shelf-life calculator). |
| 4 | Pantry Dashboard & Trash | `web/src/pages/Pantry.vue`, `web/src/pages/Trash.vue`, `web/src/components/PantryRestockModal.vue`, `web/src/styles/pantry.css`, `web/src/styles/trash.css`, `internal/app/model.go`, `internal/app/store.go` | L2 | `completed` | Concept C (Freshness Timeline & Responsive Inspector) + left photo preview window (`PhotoLightbox` integration, category-tinted tag fallback) + `pantry_adjust` partial update API + `PantryRestockModal` + 5.5s Toast Undo + Trash Workbench (kind filter, local 30-day countdown bar, post-restore jump), plus `style.css` & `tokens.css` legacy cleanup. Verified on `1440×900`, `1100×800`, and `390×844` (0 console/network errors, 0 overflow, 29/29 Pantry & 12/12 Trash mobile touch targets `>= 44×44px`, `16px` mobile inputs). |

Status lifecycle: `pending` -> `auditing` -> `prototyping` -> `aligned` -> `verified` -> `completed`
