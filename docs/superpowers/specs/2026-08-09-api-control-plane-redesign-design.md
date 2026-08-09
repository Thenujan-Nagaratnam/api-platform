# api-control-plane UI/UX Redesign — Design

**Date:** 2026-08-09
**Status:** Approved (design), pending implementation plan

## 1. Scope & Goals

**In scope:** `portals/api-control-plane` (the admin/publisher console for managing APIs, gateways, policies, orgs) — a full UI *and* UX revision.

**Out of scope (deferred to future specs):**
- `portals/api-portal` (external developer-facing portal) — untouched.
- `portals/ai-workspace` (AI Gateway/LLM proxy management) — untouched.
- Per-workflow streamlining (e.g. a faster "create + deploy an API" wizard, reducing clicks on specific flows) — explicitly deferred; this spec fixes the *shell* (visuals + navigation), not individual task flows.

**Goals:**
1. Replace the dated, generic WSO2 Oxygen UI look with a distinctive, modern, low-color design system.
2. Fix the navigation/orientation problem: today's sidebar fully swaps out at each of the three levels (Organization → Project → API), so users lose their bearings on drill-down and there's no persistent way back except browser-back.
3. Achieve both without a full rewrite — the current Oxygen UI-based implementation is functionally sound (the complaint is visual/navigational, not behavioral), so the migration should be low-risk and incremental.

## 2. Current State (for reference)

- Stack: React 19 + TypeScript + Vite, `@wso2/oxygen-ui` (which itself wraps `@mui/material` v7 + Emotion + `@mui/x-data-grid`/`@mui/x-date-pickers`/`@mui/x-tree-view`, themed via `WSO2Theme`), TanStack Query, Asgardeo auth, React Router.
- 56 files import `@wso2/oxygen-ui` directly; icons come from `@wso2/oxygen-ui-icons-react`.
- Navigation is driven by `src/navigation/navigationRegistry.tsx`, a flat list of items tagged with `level: 'organization' | 'project' | 'api'`. The active level's items fully replace the sidebar (`AppSidebar.tsx`) — org-level items (Home, Projects, API Gateways) disappear entirely once inside a project.
- Feature areas: `organizations`, `projects`, `apis`, `gateways`, `deploy`, `test`, `manage`, `logs`, `settings`, `billing`, `system`, `auth`.

## 3. Visual Design System

- **Palette:** Near-monochrome zinc grays for backgrounds, borders, and body text — no decorative color anywhere in the base UI. **One accent color (indigo)**, used only for: primary action buttons, the active nav item, links, and focus rings. Status colors (green/amber/red for Live/Draft/Error/etc.) remain small, muted semantic pills — separate from the base palette, not "more accent colors."
- **Modes:** Light and dark from day one, built as semantic design tokens from the start — `surface`, `surface-secondary`, `border`, `text-primary`, `text-secondary`, `accent`, `accent-hover`, etc. — each mapped per mode. No component may reference a hardcoded hex value; everything goes through tokens so dark mode isn't a retrofit.
- **Typography:** Keep Inter (already pulled in transitively via Oxygen UI's peer deps — no new dependency). Define a small, explicit type scale (page title, section heading, body, caption) to replace ad hoc MUI `variant` usage scattered across pages.
- **Shape & spacing:** Slightly tighter corner radii and spacing than current Oxygen UI defaults, for a more "engineered/precise" feel. Consistent 4px/8px spacing scale via the theme's `spacing()` function.
- **Density:** Card/grid-based browsing (APIs/Projects/Gateways lists) keeps its current spacious feel — this is a visual refresh of the existing card style, not a switch to dense tables.

## 4. Navigation & Information Architecture

Replace the fully-swapping sidebar with a persistent 3-tier shell:

1. **Top bar (always visible):** org switcher + global org-level nav (Home, Projects, API Gateways, Settings, Billing) + user menu.
2. **Breadcrumb (always visible, directly below top bar):** `Org / Project / API`, each segment clickable. This is the primary fix for "losing your bearings" — org and project context are never fully hidden.
3. **Left sidebar (project-scoped):** appears once inside a project — APIs, Runtime Logs, Settings. Persists while browsing that project.
4. **Horizontal tabs (API-scoped):** appears once inside an API — Overview, Deploy, Test, Manage — replacing what would otherwise be a third nested sidebar level.

This is a restructuring of how `navigationRegistry.tsx`'s existing three levels (`organization` / `project` / `api`) render — not a new data model. `AppHeader.tsx`, `AppSidebar.tsx`, and `AppLayout.tsx` are rebuilt to this shell; `navigationRegistry.tsx`'s `level` field and per-item `isVisible`/`match`/`to` logic are reused as-is.

## 5. Technical Approach & Migration Strategy

- **Drop `@wso2/oxygen-ui` as the component library.** Keep `@mui/material` and its complex sub-packages (`@mui/x-data-grid`, `@mui/x-date-pickers`, `@mui/x-tree-view`) directly as dependencies — these are what Oxygen UI wraps internally, and this app's feature areas (Gateways, Logs, etc.) rely on them. Replace `OxygenUIThemeProvider`/`WSO2Theme` in `App.tsx` with a custom `createTheme()` call backed by the token file from Section 3.
- **Build a small internal primitives layer** at `src/components/ui/` (Button, Card, StatusPill, Table wrapper, etc.) — thin, styled wrappers around `@mui/material` components, so nothing in the shipped UI reads as "default MUI" or "Oxygen UI."
- **Icons:** replace `@wso2/oxygen-ui-icons-react` with `lucide-react` (already a dependency in `ai-workspace`, tree-shakeable, modern/neutral icon set) during the same migration pass per file.
- **Migration is mechanical, not a rewrite.** The 56 files importing `@wso2/oxygen-ui` are updated to import from `@mui/material` / the new `src/components/ui/` primitives, prop-for-prop where the APIs line up. Business logic, data-fetching hooks (`api/`, `features/*`), and routing (`routes/`) are untouched.
- **Rollout order:**
  1. New theme + token file + primitives layer + rebuilt `AppLayout`/`AppHeader`/`AppSidebar` (the nav shell from Section 4) — every page depends on this, so it lands first.
  2. Migrate feature areas one at a time: `organizations` → `projects` → `apis` → `gateways` → `deploy`/`test`/`manage` → `logs` → `settings`/`billing`/`system`. Each feature area is independently shippable and testable in isolation.
  3. Remove the `@wso2/oxygen-ui` and `@wso2/oxygen-ui-icons-react` dependencies once all 56 files are migrated and nothing references them.

## 6. Testing & Verification

- Existing unit tests (`*.test.tsx`, `navigationRegistry.test.ts`, `ProtectedRoute.test.tsx`) must keep passing throughout. Since business logic is untouched, most are unaffected; any asserting on Oxygen UI-specific DOM structure/class names get updated as part of the same migration commit.
- Manual verification after each feature-area migration: walk the golden path (org home → project → API → Deploy/Test/Manage tabs) in both light and dark mode, confirm breadcrumb and sidebar persist correctly across navigation.
- No new test infrastructure required — this is a styling/structural migration, not new business logic.

## 7. Explicitly Deferred

- `api-portal` and `ai-workspace` redesigns (separate future specs, if pursued).
- Workflow-specific streamlining (fewer clicks for create/deploy/test flows) — needs its own scoping pass per feature area, once the shell/visual foundation from this spec has shipped.
- Advanced dark-mode refinements (reduced motion, high-contrast mode) beyond the initial token mapping, if raised later.
