# api-control-plane UI/UX Redesign Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace `portals/api-control-plane`'s Oxygen UI-based visual layer with a custom near-monochrome MUI theme, and rebuild its navigation from a fully-swapping sidebar into a persistent top bar + breadcrumb + scoped sidebar/tabs shell — without touching business logic, data-fetching, or routing.

**Architecture:** Keep `@mui/material` (what `@wso2/oxygen-ui` already wraps) as the component foundation; drop the Oxygen UI package itself. Build a small `src/components/ui/` primitives layer + a token-driven theme, rebuild the four layout files (`AppHeader`, `AppSidebar`, `AppLayout`, new `ApiTabsBar`/`Breadcrumb`/`AppFooter`), then migrate the 56 existing files that import `@wso2/oxygen-ui`/`@wso2/oxygen-ui-icons-react` feature-area by feature-area (mechanical import swaps, not rewrites).

**Tech Stack:** React 19, TypeScript, Vite, `@mui/material` v7 + Emotion, `lucide-react` icons, `@fontsource-variable/inter`, TanStack Query, React Router 7, Vitest + React Testing Library.

## Global Constraints

- **Design tokens are fixed** — every color in the theme must come from the token tables in Task 1, never a hardcoded hex in a component. Base palette is near-monochrome zinc gray; the only accent color is indigo, used solely for primary actions, the active nav item, links, and focus rings.
- **Light and dark mode both ship in this plan** — no task may hardcode a light-only color.
- **Typeface stays Inter**, loaded via `@fontsource-variable/inter` (self-hosted, no Google Fonts CDN call).
- **Business logic is out of scope.** No task may modify files under `src/api/`, `src/features/*/` hooks, or `src/routes/` beyond the specific JSX/import changes each task calls for. `navigationRegistry.tsx`'s `level`/`match`/`to`/`isVisible` logic is reused as-is (Task 6 changes how it's *consumed*, not its data).
- **New dependencies follow `.claude/rules/js-dependency-management.md`:** check `npm view <package> version` for the latest before pinning a version, run `npm audit` and `npx license-checker --production --failOn 'GPL;AGPL-3.0;LGPL;SSPL;CC-BY-NC'` after `npm install`, and commit `package-lock.json`.
- **`CodeBlock` renders log/response text as React children only** — never `dangerouslySetInnerHTML` or raw HTML interpolation (per `.claude/rules/js-output-encoding-xss.md`), since runtime log content is effectively external data.
- **Existing tests keep passing.** Any test asserting on Oxygen UI-specific DOM must be updated in the same task that changes the component it tests — never left broken for a later task to fix.
- All file paths below are relative to `portals/api-control-plane/`.

---

## Task 0: Add new dependencies

**Files:**
- Modify: `package.json`
- Modify: `package-lock.json` (generated)

**Interfaces:**
- Produces: `@mui/material`, `@mui/material/styles`, `@emotion/react`, `@emotion/styled`, `lucide-react`, `@fontsource-variable/inter` importable from every later task.

- [ ] **Step 1: Check latest versions**

Run:
```bash
cd portals/api-control-plane
npm view @mui/material version
npm view @emotion/react version
npm view @emotion/styled version
npm view lucide-react version
npm view @fontsource-variable/inter version
```
Use the versions this prints (they should be close to `7.3.4` / `11.14.0` / `11.14.1` / `0.545.0` / `5.2.8` — the versions already used by `@wso2/oxygen-ui` and `portals/ai-workspace` — but always defer to what `npm view` reports as `latest`).

- [ ] **Step 2: Install**

```bash
npm install --save @mui/material@<version> @emotion/react@<version> @emotion/styled@<version> lucide-react@<version> @fontsource-variable/inter@<version>
```

- [ ] **Step 3: Vulnerability and license check**

```bash
npm audit --omit=dev
npm audit
npx license-checker --production --failOn 'GPL;AGPL-3.0;LGPL;SSPL;CC-BY-NC'
```
Expected: no new `high`/`critical` audit findings, no disallowed licenses. If either fails, stop and report — do not proceed with a vulnerable/incompatible package.

- [ ] **Step 4: Verify the app still builds with the old Oxygen UI code untouched**

```bash
npm run typecheck
```
Expected: PASS (adding dependencies alone must not break anything yet).

- [ ] **Step 5: Commit**

```bash
git add package.json package-lock.json
git commit -m "deps: add MUI, Emotion, lucide-react, fontsource-inter for the api-control-plane redesign"
```

---

## Task 1: Design tokens

**Files:**
- Create: `src/theme/tokens.ts`
- Test: `src/theme/tokens.test.ts`

**Interfaces:**
- Produces: `lightTokens`, `darkTokens` (both typed `DesignTokens`), consumed by Task 2's `createAppTheme`.

- [ ] **Step 1: Write the failing test**

```typescript
// src/theme/tokens.test.ts
import { describe, expect, it } from 'vitest';

import { darkTokens, lightTokens } from './tokens';

describe('design tokens', () => {
  it('defines the same token keys for light and dark', () => {
    expect(Object.keys(lightTokens).sort()).toEqual(Object.keys(darkTokens).sort());
  });

  it('uses indigo as the only accent, not the same value in both modes', () => {
    expect(lightTokens.accent).toBe('#4F46E5');
    expect(darkTokens.accent).toBe('#6366F1');
  });
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `npm run test -- src/theme/tokens.test.ts`
Expected: FAIL with "Cannot find module './tokens'"

- [ ] **Step 3: Write the implementation**

```typescript
// src/theme/tokens.ts

/**
 * Near-monochrome zinc-gray base with a single restrained indigo accent —
 * see docs/superpowers/specs/2026-08-09-api-control-plane-redesign-design.md
 * Section 3. Every color a component needs must come from one of these two
 * objects; never hardcode a hex value elsewhere.
 */
export const lightTokens = {
  background: '#FAFAFA',
  surface: '#FFFFFF',
  surfaceSecondary: '#FAFAFA',
  border: '#E4E4E7',
  textPrimary: '#18181B',
  textSecondary: '#71717A',
  accent: '#4F46E5',
  accentHover: '#4338CA',
  accentContrastText: '#FFFFFF',
  success: '#059669',
  successBg: '#ECFDF5',
  warning: '#B45309',
  warningBg: '#FEF3C7',
  error: '#DC2626',
  errorBg: '#FEF2F2',
};

export const darkTokens = {
  background: '#09090B',
  surface: '#18181B',
  surfaceSecondary: '#1C1C1F',
  border: '#27272A',
  textPrimary: '#FAFAFA',
  textSecondary: '#A1A1AA',
  accent: '#6366F1',
  accentHover: '#818CF8',
  accentContrastText: '#FFFFFF',
  success: '#34D399',
  successBg: 'rgba(16,185,129,0.16)',
  warning: '#FBBF24',
  warningBg: 'rgba(245,158,11,0.16)',
  error: '#F87171',
  errorBg: 'rgba(239,68,68,0.16)',
};

export type DesignTokens = typeof lightTokens;
```

- [ ] **Step 4: Run test to verify it passes**

Run: `npm run test -- src/theme/tokens.test.ts`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add src/theme/tokens.ts src/theme/tokens.test.ts
git commit -m "feat(theme): add near-monochrome + indigo design tokens"
```

---

## Task 2: Theme factory, ThemeModeProvider, ThemeModeToggle

**Files:**
- Create: `src/theme/theme.ts`
- Create: `src/theme/ThemeModeProvider.tsx`
- Create: `src/components/ui/ThemeModeToggle.tsx`
- Test: `src/theme/ThemeModeProvider.test.tsx`

**Interfaces:**
- Consumes: `lightTokens`, `darkTokens`, `DesignTokens` from Task 1.
- Produces: `createAppTheme(mode: 'light' | 'dark'): Theme`, `ThemeModeProvider` (wraps children in MUI `ThemeProvider` + `CssBaseline`), `useColorMode(): { mode: 'light' | 'dark'; toggle: () => void }`, `ThemeModeToggle` component — all consumed by Task 3 (`App.tsx`) and Task 5 (`AppHeader`).

- [ ] **Step 1: Write the failing test**

```tsx
// src/theme/ThemeModeProvider.test.tsx
import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';

import { ThemeModeProvider } from './ThemeModeProvider';
import { ThemeModeToggle } from '../components/ui/ThemeModeToggle';

describe('ThemeModeProvider + ThemeModeToggle', () => {
  it('starts in light mode and toggles to dark on click', () => {
    render(
      <ThemeModeProvider>
        <ThemeModeToggle />
      </ThemeModeProvider>
    );

    const button = screen.getByRole('button', { name: /switch to dark mode/i });
    fireEvent.click(button);

    expect(
      screen.getByRole('button', { name: /switch to light mode/i })
    ).toBeInTheDocument();
  });
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `npm run test -- src/theme/ThemeModeProvider.test.tsx`
Expected: FAIL with "Cannot find module './ThemeModeProvider'"

- [ ] **Step 3: Write `theme.ts`**

```typescript
// src/theme/theme.ts
import { createTheme, type Theme } from '@mui/material/styles';

import { darkTokens, lightTokens, type DesignTokens } from './tokens';

export function createAppTheme(mode: 'light' | 'dark'): Theme {
  const tokens: DesignTokens = mode === 'dark' ? darkTokens : lightTokens;

  return createTheme({
    palette: {
      mode,
      background: { default: tokens.background, paper: tokens.surface },
      primary: {
        main: tokens.accent,
        dark: tokens.accentHover,
        contrastText: tokens.accentContrastText,
      },
      text: { primary: tokens.textPrimary, secondary: tokens.textSecondary },
      divider: tokens.border,
      success: { main: tokens.success },
      warning: { main: tokens.warning },
      error: { main: tokens.error },
    },
    shape: { borderRadius: 8 },
    typography: {
      fontFamily: '"Inter Variable", Inter, system-ui, sans-serif',
      h4: { fontWeight: 600, fontSize: '1.375rem' },
      h6: { fontWeight: 600, fontSize: '0.9375rem' },
      body2: { fontSize: '0.8125rem' },
    },
    components: {
      MuiButton: {
        styleOverrides: {
          root: { borderRadius: 6, textTransform: 'none', fontWeight: 500 },
        },
      },
      MuiCard: {
        styleOverrides: {
          root: {
            borderRadius: 10,
            border: `1px solid ${tokens.border}`,
            boxShadow: 'none',
          },
        },
      },
      MuiPaper: { styleOverrides: { root: { backgroundImage: 'none' } } },
      MuiTextField: { defaultProps: { size: 'small' } },
      MuiChip: { styleOverrides: { root: { borderRadius: 6 } } },
    },
  });
}
```

- [ ] **Step 4: Write `ThemeModeProvider.tsx`**

```tsx
// src/theme/ThemeModeProvider.tsx
import { CssBaseline } from '@mui/material';
import { ThemeProvider } from '@mui/material/styles';
import {
  createContext,
  useContext,
  useMemo,
  useState,
  type ReactNode,
} from 'react';

import { createAppTheme } from './theme';

type ColorMode = 'light' | 'dark';
type ColorModeContextValue = { mode: ColorMode; toggle: () => void };

const STORAGE_KEY = 'api-control-plane:color-mode';
const ColorModeContext = createContext<ColorModeContextValue | undefined>(
  undefined
);

function getInitialMode(): ColorMode {
  const stored = localStorage.getItem(STORAGE_KEY);
  if (stored === 'light' || stored === 'dark') return stored;
  return window.matchMedia?.('(prefers-color-scheme: dark)').matches
    ? 'dark'
    : 'light';
}

export function ThemeModeProvider({ children }: { children: ReactNode }) {
  const [mode, setMode] = useState<ColorMode>(getInitialMode);

  const value = useMemo<ColorModeContextValue>(
    () => ({
      mode,
      toggle: () =>
        setMode((prev) => {
          const next: ColorMode = prev === 'light' ? 'dark' : 'light';
          localStorage.setItem(STORAGE_KEY, next);
          return next;
        }),
    }),
    [mode]
  );

  const theme = useMemo(() => createAppTheme(mode), [mode]);

  return (
    <ColorModeContext.Provider value={value}>
      <ThemeProvider theme={theme}>
        <CssBaseline />
        {children}
      </ThemeProvider>
    </ColorModeContext.Provider>
  );
}

export function useColorMode(): ColorModeContextValue {
  const context = useContext(ColorModeContext);
  if (!context) {
    throw new Error('useColorMode must be used within ThemeModeProvider');
  }
  return context;
}
```

- [ ] **Step 5: Write `ThemeModeToggle.tsx`**

```tsx
// src/components/ui/ThemeModeToggle.tsx
import { IconButton, Tooltip } from '@mui/material';
import { Moon, Sun } from 'lucide-react';

import { useColorMode } from '../../theme/ThemeModeProvider';

export function ThemeModeToggle() {
  const { mode, toggle } = useColorMode();

  return (
    <Tooltip
      title={mode === 'light' ? 'Switch to dark mode' : 'Switch to light mode'}
    >
      <IconButton aria-label="Toggle color mode" size="small" onClick={toggle}>
        {mode === 'light' ? <Moon size={18} /> : <Sun size={18} />}
      </IconButton>
    </Tooltip>
  );
}
```

- [ ] **Step 6: Run test to verify it passes**

Run: `npm run test -- src/theme/ThemeModeProvider.test.tsx`
Expected: PASS

- [ ] **Step 7: Commit**

```bash
git add src/theme/theme.ts src/theme/ThemeModeProvider.tsx src/theme/ThemeModeProvider.test.tsx src/components/ui/ThemeModeToggle.tsx
git commit -m "feat(theme): add createAppTheme, ThemeModeProvider, ThemeModeToggle"
```

---

## Task 3: Wire `App.tsx` and `test/utils.tsx` to the new theme

**Files:**
- Modify: `src/App.tsx`
- Modify: `src/test/utils.tsx`

**Interfaces:**
- Consumes: `ThemeModeProvider` from Task 2.
- Removes: `OxygenUIThemeProvider`, `WSO2Theme` imports from `@wso2/oxygen-ui` (both files).

- [ ] **Step 1: Update `App.tsx`**

Change:
```tsx
import { OxygenUIThemeProvider, WSO2Theme } from '@wso2/oxygen-ui';
```
to:
```tsx
import { ThemeModeProvider } from './theme/ThemeModeProvider';
```
and change the return statement's outer wrapper from:
```tsx
<OxygenUIThemeProvider theme={WSO2Theme}>
  ...
</OxygenUIThemeProvider>
```
to:
```tsx
<ThemeModeProvider>
  ...
</ThemeModeProvider>
```
Every other line in `App.tsx` (QueryClientProvider, ApiClientProvider, ErrorBoundary, BrowserRouter, auth providers, AppRoutes) stays exactly as-is — this task only swaps the outermost theme wrapper.

- [ ] **Step 2: Add the Inter font import**

In `src/main.tsx`, add as the first import:
```tsx
import '@fontsource-variable/inter';
```

- [ ] **Step 3: Update `test/utils.tsx`**

Change:
```tsx
import { OxygenUIThemeProvider, WSO2Theme } from '@wso2/oxygen-ui';
```
to:
```tsx
import { ThemeModeProvider } from '../theme/ThemeModeProvider';
```
and change the `Wrapper` component's outer element from:
```tsx
<OxygenUIThemeProvider theme={WSO2Theme}>
  ...
</OxygenUIThemeProvider>
```
to:
```tsx
<ThemeModeProvider>
  ...
</ThemeModeProvider>
```

- [ ] **Step 4: Run the full test suite**

Run: `npm run test`
Expected: PASS (no test asserts on Oxygen UI theme internals yet, so this should be a clean swap). `App.smoke.test.tsx` in particular must still pass — it renders `<App />` through this exact wrapper chain.

- [ ] **Step 5: Typecheck and lint**

```bash
npm run typecheck
npm run lint
```
Expected: PASS. (`@wso2/oxygen-ui` is still a dependency and still used by ~54 other files at this point — this task does not remove it yet.)

- [ ] **Step 6: Commit**

```bash
git add src/App.tsx src/main.tsx src/test/utils.tsx
git commit -m "feat(theme): wire App and test harness to ThemeModeProvider"
```

---

## Task 4: Shared page primitives — `PageContent`, `PageTitle`, `CodeBlock`, `Logo`

**Files:**
- Create: `src/components/ui/PageContent.tsx`
- Create: `src/components/ui/PageTitle.tsx`
- Create: `src/components/ui/CodeBlock.tsx`
- Create: `src/components/ui/Logo.tsx`
- Test: `src/components/ui/PageTitle.test.tsx`
- Test: `src/components/ui/CodeBlock.test.tsx`

**Interfaces:**
- Produces: `PageContent({ children, fullWidth?, sx? })`; `PageTitle` compound component with `PageTitle.Header`, `PageTitle.SubHeader`, `PageTitle.Actions`, `PageTitle.BackButton({ to, children })`; `CodeBlock({ code, language? })`; `Logo()`. All consumed by every feature-area migration task (12–22) and by Task 5 (`AppHeader` uses `Logo`).

These four exactly replace `@wso2/oxygen-ui`'s `PageContent`, `PageTitle` (+ `.Header`/`.SubHeader`/`.Actions`/`.BackButton`), `CodeBlock`, and the `WSO2` brand icon — matching the call-site shapes already used across the app (confirmed by grepping every `<PageTitle`/`<PageContent`/`<CodeBlock` usage in the current codebase), so feature-area migration tasks change only the `import` line, not the JSX.

- [ ] **Step 1: Write the failing tests**

```tsx
// src/components/ui/PageTitle.test.tsx
import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { MemoryRouter } from 'react-router-dom';

import { PageTitle } from './PageTitle';

describe('PageTitle', () => {
  it('renders header, subheader, and actions regardless of JSX order', () => {
    render(
      <MemoryRouter>
        <PageTitle>
          <PageTitle.Actions>
            <button>Create</button>
          </PageTitle.Actions>
          <PageTitle.Header>APIs</PageTitle.Header>
          <PageTitle.SubHeader>API proxies in this project.</PageTitle.SubHeader>
        </PageTitle>
      </MemoryRouter>
    );

    expect(screen.getByText('APIs')).toBeInTheDocument();
    expect(screen.getByText('API proxies in this project.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Create' })).toBeInTheDocument();
  });

  it('renders a BackButton as a router link to the given path', () => {
    render(
      <MemoryRouter>
        <PageTitle>
          <PageTitle.BackButton to="/organizations/acme/gateways">
            Back to gateways
          </PageTitle.BackButton>
          <PageTitle.Header>Provision a gateway</PageTitle.Header>
        </PageTitle>
      </MemoryRouter>
    );

    const link = screen.getByRole('link', { name: /back to gateways/i });
    expect(link).toHaveAttribute('href', '/organizations/acme/gateways');
  });
});
```

```tsx
// src/components/ui/CodeBlock.test.tsx
import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';

import { CodeBlock } from './CodeBlock';

describe('CodeBlock', () => {
  it('renders the code as escaped text, not raw HTML', () => {
    render(<CodeBlock code={'<script>alert(1)</script>'} language="bash" />);
    expect(screen.getByText('<script>alert(1)</script>')).toBeInTheDocument();
    expect(document.querySelector('script')).not.toBeInTheDocument();
  });
});
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `npm run test -- src/components/ui/PageTitle.test.tsx src/components/ui/CodeBlock.test.tsx`
Expected: FAIL with "Cannot find module './PageTitle'" / "'./CodeBlock'"

- [ ] **Step 3: Write `PageContent.tsx`**

```tsx
// src/components/ui/PageContent.tsx
import { Box, type SxProps, type Theme } from '@mui/material';
import type { ReactNode } from 'react';

export function PageContent({
  children,
  fullWidth = false,
  sx,
}: {
  children: ReactNode;
  fullWidth?: boolean;
  sx?: SxProps<Theme>;
}) {
  return (
    <Box
      sx={[
        {
          display: 'flex',
          flexDirection: 'column',
          gap: 3,
          width: '100%',
          maxWidth: fullWidth ? undefined : 960,
          mx: fullWidth ? undefined : 'auto',
        },
        ...(Array.isArray(sx) ? sx : [sx]),
      ]}
    >
      {children}
    </Box>
  );
}
```

- [ ] **Step 4: Write `PageTitle.tsx`**

```tsx
// src/components/ui/PageTitle.tsx
import { Button, Stack, Typography } from '@mui/material';
import { ArrowLeft } from 'lucide-react';
import {
  Children,
  isValidElement,
  type ReactElement,
  type ReactNode,
} from 'react';
import { Link as RouterLink } from 'react-router-dom';

type SlotName = 'backButton' | 'header' | 'subHeader' | 'actions';

function slotOf(child: ReactNode): SlotName | undefined {
  if (!isValidElement(child)) return undefined;
  return (child.type as { slot?: SlotName }).slot;
}

const Header = Object.assign(
  ({ children }: { children: ReactNode }): ReactElement => (
    <Typography variant="h4">{children}</Typography>
  ),
  { slot: 'header' as const }
);

const SubHeader = Object.assign(
  ({ children }: { children: ReactNode }): ReactElement => (
    <Typography variant="body2" color="text.secondary">
      {children}
    </Typography>
  ),
  { slot: 'subHeader' as const }
);

const Actions = Object.assign(
  ({ children }: { children: ReactNode }): ReactElement => (
    <Stack direction="row" spacing={1}>
      {children}
    </Stack>
  ),
  { slot: 'actions' as const }
);

const BackButton = Object.assign(
  ({ to, children }: { to: string; children: ReactNode }): ReactElement => (
    <Button
      component={RouterLink}
      to={to}
      size="small"
      startIcon={<ArrowLeft size={16} />}
      sx={{ alignSelf: 'flex-start' }}
    >
      {children}
    </Button>
  ),
  { slot: 'backButton' as const }
);

export function PageTitle({ children }: { children: ReactNode }) {
  const items = Children.toArray(children);
  const backButton = items.find((item) => slotOf(item) === 'backButton');
  const header = items.find((item) => slotOf(item) === 'header');
  const subHeader = items.find((item) => slotOf(item) === 'subHeader');
  const actions = items.find((item) => slotOf(item) === 'actions');

  return (
    <Stack spacing={1}>
      {backButton}
      <Stack
        alignItems="flex-start"
        direction="row"
        justifyContent="space-between"
        spacing={2}
      >
        <Stack spacing={0.5}>
          {header}
          {subHeader}
        </Stack>
        {actions}
      </Stack>
    </Stack>
  );
}

PageTitle.Header = Header;
PageTitle.SubHeader = SubHeader;
PageTitle.Actions = Actions;
PageTitle.BackButton = BackButton;
```

**Migration note for Task 19 (gateways):** the current `GatewayCreatePage.tsx` wraps `PageTitle.BackButton` in a react-router `<Link>` (`<Link to={...}><PageTitle.BackButton>...</PageTitle.BackButton></Link>`). That pattern breaks this `PageTitle`'s slot detection (it inspects immediate children, and the immediate child would be `Link`, not `BackButton`). Task 19 removes the wrapping `<Link>` and passes the path directly: `<PageTitle.BackButton to={routes.gateways(orgHandle)}>Back to gateways</PageTitle.BackButton>`.

- [ ] **Step 5: Write `CodeBlock.tsx`**

```tsx
// src/components/ui/CodeBlock.tsx
import { Box, IconButton, Tooltip } from '@mui/material';
import { Check, Copy } from 'lucide-react';
import { useState } from 'react';

export function CodeBlock({
  code,
  language,
}: {
  code: string;
  language?: string;
}) {
  const [copied, setCopied] = useState(false);

  const handleCopy = async () => {
    await navigator.clipboard.writeText(code);
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  };

  return (
    <Box
      sx={{
        position: 'relative',
        bgcolor: 'background.default',
        border: 1,
        borderColor: 'divider',
        borderRadius: 1.5,
        p: 2,
      }}
    >
      <Tooltip title={copied ? 'Copied' : 'Copy'}>
        <IconButton
          aria-label="Copy code"
          size="small"
          onClick={handleCopy}
          sx={{ position: 'absolute', top: 8, right: 8 }}
        >
          {copied ? <Check size={14} /> : <Copy size={14} />}
        </IconButton>
      </Tooltip>
      {/* `code` is rendered as a plain text child — React escapes it, no
          dangerouslySetInnerHTML — see js-output-encoding-xss.md. */}
      <Box
        component="pre"
        data-language={language}
        sx={{
          m: 0,
          pr: 4,
          fontFamily: 'ui-monospace, SFMono-Regular, Menlo, monospace',
          fontSize: '0.8125rem',
          whiteSpace: 'pre-wrap',
          wordBreak: 'break-word',
        }}
      >
        <code>{code}</code>
      </Box>
    </Box>
  );
}
```

- [ ] **Step 6: Write `Logo.tsx`**

```tsx
// src/components/ui/Logo.tsx
import { Typography } from '@mui/material';

export function Logo() {
  return (
    <Typography
      variant="subtitle1"
      fontWeight={700}
      sx={{ letterSpacing: '-0.01em', whiteSpace: 'nowrap' }}
    >
      API Platform
    </Typography>
  );
}
```

- [ ] **Step 7: Run tests to verify they pass**

Run: `npm run test -- src/components/ui/PageTitle.test.tsx src/components/ui/CodeBlock.test.tsx`
Expected: PASS

- [ ] **Step 8: Commit**

```bash
git add src/components/ui/PageContent.tsx src/components/ui/PageTitle.tsx src/components/ui/CodeBlock.tsx src/components/ui/Logo.tsx src/components/ui/PageTitle.test.tsx src/components/ui/CodeBlock.test.tsx
git commit -m "feat(ui): add PageContent, PageTitle, CodeBlock, Logo primitives"
```

---

## Task 5: Header-only primitives — `ScopeSwitcher`, `UserMenu`, `NotificationsPopover`

**Files:**
- Create: `src/components/ui/ScopeSwitcher.tsx`
- Create: `src/components/ui/UserMenu.tsx`
- Create: `src/components/ui/NotificationsPopover.tsx`
- Test: `src/components/ui/UserMenu.test.tsx`

**Interfaces:**
- Produces: `ScopeSwitcher({ label, value, options: {handle, name}[], icon, onChange, sx? })`; `UserMenu({ name, email, onLogout })`; `NotificationsPopover()`. All three consumed only by Task 6 (`AppHeader`).

- [ ] **Step 1: Write the failing test**

```tsx
// src/components/ui/UserMenu.test.tsx
import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

import { UserMenu } from './UserMenu';

describe('UserMenu', () => {
  it('shows name/email and calls onLogout when Log out is clicked', () => {
    const onLogout = vi.fn();
    render(<UserMenu name="Jane Doe" email="jane@example.com" onLogout={onLogout} />);

    fireEvent.click(screen.getByRole('button'));
    expect(screen.getByText('Jane Doe')).toBeInTheDocument();
    expect(screen.getByText('jane@example.com')).toBeInTheDocument();

    fireEvent.click(screen.getByText('Log out'));
    expect(onLogout).toHaveBeenCalledTimes(1);
  });
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `npm run test -- src/components/ui/UserMenu.test.tsx`
Expected: FAIL with "Cannot find module './UserMenu'"

- [ ] **Step 3: Write `ScopeSwitcher.tsx`**

```tsx
// src/components/ui/ScopeSwitcher.tsx
import {
  ListItemIcon,
  ListItemText,
  MenuItem,
  TextField,
  type SxProps,
  type Theme,
} from '@mui/material';
import type { ReactNode } from 'react';

export type ScopeSwitcherOption = { handle: string; name: string };

export function ScopeSwitcher({
  label,
  value,
  options,
  icon,
  onChange,
  sx,
}: {
  label: string;
  value: string;
  options: ScopeSwitcherOption[];
  icon: ReactNode;
  onChange: (handle: string) => void;
  sx?: SxProps<Theme>;
}) {
  return (
    <TextField
      select
      label={label}
      size="small"
      value={value}
      onChange={(event) => onChange(event.target.value)}
      sx={{ minWidth: 200, ...sx }}
      slotProps={{
        select: {
          renderValue: (selected) =>
            options.find((option) => option.handle === selected)?.name ??
            String(selected),
        },
      }}
    >
      {options.map((option) => (
        <MenuItem key={option.handle} value={option.handle}>
          <ListItemIcon>{icon}</ListItemIcon>
          <ListItemText primary={option.name} secondary={option.handle} />
        </MenuItem>
      ))}
    </TextField>
  );
}
```

- [ ] **Step 4: Write `UserMenu.tsx`**

```tsx
// src/components/ui/UserMenu.tsx
import {
  Avatar,
  Button,
  Divider,
  ListItemIcon,
  ListItemText,
  Menu,
  MenuItem,
  Stack,
  Typography,
} from '@mui/material';
import { LogOut } from 'lucide-react';
import { useState, type MouseEvent } from 'react';

export function UserMenu({
  name,
  email,
  onLogout,
}: {
  name: string;
  email: string;
  onLogout: () => void;
}) {
  const [anchorEl, setAnchorEl] = useState<HTMLElement | null>(null);

  const initials = name
    .split(' ')
    .filter(Boolean)
    .map((part) => part[0])
    .slice(0, 2)
    .join('')
    .toUpperCase();

  return (
    <>
      <Button
        aria-label="Account menu"
        onClick={(event: MouseEvent<HTMLElement>) => setAnchorEl(event.currentTarget)}
        sx={{ minWidth: 0, p: 0.5, borderRadius: '50%' }}
      >
        <Avatar sx={{ width: 32, height: 32, fontSize: '0.8125rem' }}>
          {initials}
        </Avatar>
      </Button>
      <Menu anchorEl={anchorEl} open={Boolean(anchorEl)} onClose={() => setAnchorEl(null)}>
        <Stack sx={{ px: 2, py: 1 }}>
          <Typography variant="body2" fontWeight={600}>
            {name}
          </Typography>
          <Typography variant="caption" color="text.secondary">
            {email}
          </Typography>
        </Stack>
        <Divider />
        <MenuItem
          onClick={() => {
            setAnchorEl(null);
            onLogout();
          }}
        >
          <ListItemIcon>
            <LogOut size={16} />
          </ListItemIcon>
          <ListItemText>Log out</ListItemText>
        </MenuItem>
      </Menu>
    </>
  );
}
```

- [ ] **Step 5: Write `NotificationsPopover.tsx`**

```tsx
// src/components/ui/NotificationsPopover.tsx
import { Badge, IconButton, Popover, Stack, Tooltip, Typography } from '@mui/material';
import { Bell } from 'lucide-react';
import { useState, type MouseEvent } from 'react';

export function NotificationsPopover() {
  const [anchorEl, setAnchorEl] = useState<HTMLElement | null>(null);

  return (
    <>
      <Tooltip title="Notifications">
        <IconButton
          aria-label="Notifications"
          size="small"
          onClick={(event: MouseEvent<HTMLElement>) => setAnchorEl(event.currentTarget)}
        >
          <Badge color="primary" variant="dot" invisible>
            <Bell size={20} />
          </Badge>
        </IconButton>
      </Tooltip>
      <Popover
        anchorEl={anchorEl}
        open={Boolean(anchorEl)}
        onClose={() => setAnchorEl(null)}
        anchorOrigin={{ vertical: 'bottom', horizontal: 'right' }}
        transformOrigin={{ vertical: 'top', horizontal: 'right' }}
      >
        <Stack sx={{ width: 280, p: 3 }} alignItems="center" spacing={1}>
          <Typography variant="subtitle2">Notifications</Typography>
          <Typography variant="body2" color="text.secondary">
            You&apos;re all caught up.
          </Typography>
        </Stack>
      </Popover>
    </>
  );
}
```

- [ ] **Step 6: Run test to verify it passes**

Run: `npm run test -- src/components/ui/UserMenu.test.tsx`
Expected: PASS

- [ ] **Step 7: Commit**

```bash
git add src/components/ui/ScopeSwitcher.tsx src/components/ui/UserMenu.tsx src/components/ui/NotificationsPopover.tsx src/components/ui/UserMenu.test.tsx
git commit -m "feat(ui): add ScopeSwitcher, UserMenu, NotificationsPopover header primitives"
```

---

## Task 6: Navigation hook refactor — `useNavigationItemsForLevel`

**Files:**
- Modify: `src/navigation/useNavigationItems.ts`

**Interfaces:**
- Consumes: `navigationRegistry` (unchanged), `NavigationDefinition`/`NavigationItem`/`NavigationLevel` from `src/navigation/navigationTypes.ts` (unchanged), `useConsoleScope`, `runtimeConfig`.
- Produces: `useNavigationItemsForLevel(level: NavigationLevel): NavigationItem[]` — returns only the items whose `level` matches, resolved against current scope/feature flags. Consumed by Task 7 (`AppHeader`, level `'organization'`), Task 9 (`AppSidebar`, level `'project'`), Task 10 (`ApiTabsBar`, level `'api'`).
- Removes: `useNavigationItems` (flat, single-level-gated) and `useNavigationGroups` (grouped-by-label) — confirmed via repo-wide grep that `AppSidebar.tsx` is their only consumer, and it is rewritten in Task 9.

Today's `useNavigationItems` shows only the current exact level's items (gated by `isLevelAvailable`, which checks `scope.isOrganizationScope`/`isProjectScope`/`isApiScope`). The new shell needs organization-level items in the top bar, project-level items in the sidebar, and api-level items as tabs **simultaneously** — so filtering must be "does this item belong to level X", not "is level X the current exact scope". `NavigationDefinition.to()` already returns `undefined` when required route params are missing, so this naturally still hides e.g. project-level items when there's no project in the URL — no change needed to `navigationRegistry.tsx` itself.

- [ ] **Step 1: Write the failing test**

```typescript
// src/navigation/useNavigationItemsForLevel.test.tsx
import { renderHook } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { describe, expect, it } from 'vitest';

import { ConsoleScopeContext, type ConsoleScope } from '../scope/ConsoleScopeContext';
import { useNavigationItemsForLevel } from './useNavigationItems';

function makeScope(overrides: Partial<ConsoleScope> = {}): ConsoleScope {
  return {
    activeScope: {},
    capabilities: { canDeploy: true, canManage: true, canTest: true },
    isApiScope: false,
    isLoading: false,
    isOrganizationScope: false,
    isProjectScope: false,
    organizations: [],
    params: {},
    projects: [],
    ...overrides,
  };
}

function renderForLevel(
  level: 'organization' | 'project' | 'api',
  scope: ConsoleScope,
  route: string
) {
  return renderHook(() => useNavigationItemsForLevel(level), {
    wrapper: ({ children }) => (
      <MemoryRouter initialEntries={[route]}>
        <ConsoleScopeContext.Provider value={scope}>
          {children}
        </ConsoleScopeContext.Provider>
      </MemoryRouter>
    ),
  });
}

describe('useNavigationItemsForLevel', () => {
  it('returns organization items even when scope is deep inside a project', () => {
    const scope = makeScope({
      isOrganizationScope: true,
      isProjectScope: true,
      params: { orgHandle: 'acme', projectHandler: 'orders' },
    });
    const { result } = renderForLevel(
      'organization',
      scope,
      '/organizations/acme/projects/orders/home'
    );
    expect(result.current.map((item) => item.id)).toContain('projects');
  });

  it('returns no project items when there is no project in scope', () => {
    const scope = makeScope({
      isOrganizationScope: true,
      params: { orgHandle: 'acme' },
    });
    const { result } = renderForLevel('project', scope, '/organizations/acme/home');
    expect(result.current).toEqual([]);
  });
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `npm run test -- src/navigation/useNavigationItemsForLevel.test.tsx`
Expected: FAIL — `useNavigationItemsForLevel` does not exist yet (only `useNavigationItems`/`useNavigationGroups` exist).

- [ ] **Step 3: Rewrite `useNavigationItems.ts`**

```typescript
// src/navigation/useNavigationItems.ts
import { useMemo } from 'react';
import { useLocation } from 'react-router-dom';

import { runtimeConfig } from '../config/runtime';
import { useConsoleScope } from '../scope/ConsoleScopeProvider';
import { navigationRegistry } from './navigationRegistry';
import type { NavigationItem, NavigationLevel } from './navigationTypes';

const isFeatureEnabled = (featureKey?: string) =>
  !featureKey || runtimeConfig.featureFlags.includes(featureKey);

/**
 * Nav items for a single shell region — top bar, sidebar, or tabs — selected
 * by `level`. Unlike the old single-level-gated hook, this returns items for
 * whichever level is requested regardless of the *current* scope depth, so
 * organization/project/api items can all render at once in their own region.
 * `definition.to()` still returns `undefined` (filtered out below) when the
 * route params that level needs aren't present.
 */
export const useNavigationItemsForLevel = (
  level: NavigationLevel
): NavigationItem[] => {
  const scope = useConsoleScope();
  const location = useLocation();

  return useMemo(() => {
    const levelDefinitions = navigationRegistry.filter(
      (definition) => definition.level === level
    );

    return levelDefinitions
      .filter((definition) => isFeatureEnabled(definition.featureKey))
      .filter((definition) => definition.isVisible?.(scope) ?? true)
      .map((definition) => {
        const to = definition.to(scope);
        if (!to) return undefined;
        return {
          group: definition.group ?? level,
          icon: definition.icon,
          id: definition.id,
          isActive: definition.match
            ? definition.match(location.pathname)
            : location.pathname === to,
          label: definition.label,
          to,
        };
      })
      .filter((item): item is NavigationItem => Boolean(item))
      .sort((left, right) => {
        const leftOrder =
          levelDefinitions.find((d) => d.id === left.id)?.order ?? 0;
        const rightOrder =
          levelDefinitions.find((d) => d.id === right.id)?.order ?? 0;
        return leftOrder - rightOrder;
      });
  }, [level, location.pathname, scope]);
};
```

- [ ] **Step 4: Run test to verify it passes**

Run: `npm run test -- src/navigation/useNavigationItemsForLevel.test.tsx`
Expected: PASS

- [ ] **Step 5: Run the existing navigation test**

Run: `npm run test -- src/navigation/navigationRegistry.test.ts`
Expected: PASS unchanged — it tests `navigationRegistry`'s `match` predicates directly and never imported the removed hooks.

- [ ] **Step 6: Commit**

```bash
git add src/navigation/useNavigationItems.ts src/navigation/useNavigationItemsForLevel.test.tsx
git commit -m "refactor(nav): replace useNavigationItems/useNavigationGroups with useNavigationItemsForLevel"
```

---

## Task 7: Rebuild `AppHeader` (top bar)

**Files:**
- Modify: `src/layouts/AppHeader.tsx`

**Interfaces:**
- Consumes: `Logo` (Task 4), `ScopeSwitcher`, `UserMenu`, `NotificationsPopover` (Task 5), `ThemeModeToggle` (Task 2), `useNavigationItemsForLevel('organization')` (Task 6), `useAuth`, `useConsoleScope`, `routes` (all unchanged).
- Produces: `AppHeader` component, consumed by Task 11 (`AppLayout`).

- [ ] **Step 1: Replace the file contents**

```tsx
// src/layouts/AppHeader.tsx
import { AppBar, Box, Stack, Toolbar } from '@mui/material';
import { Boxes, Building2 } from 'lucide-react';
import { NavLink, useNavigate } from 'react-router-dom';

import { Logo } from '../components/ui/Logo';
import { NotificationsPopover } from '../components/ui/NotificationsPopover';
import { ScopeSwitcher } from '../components/ui/ScopeSwitcher';
import { ThemeModeToggle } from '../components/ui/ThemeModeToggle';
import { UserMenu } from '../components/ui/UserMenu';
import { useAuth } from '../features/auth/AuthProvider';
import { useNavigationItemsForLevel } from '../navigation/useNavigationItems';
import { routes } from '../routes/paths';
import { useConsoleScope } from '../scope/ConsoleScopeProvider';

export function AppHeader() {
  const navigate = useNavigate();
  const { organization, organizations, params, project, projects } =
    useConsoleScope();
  const auth = useAuth();
  const globalNavItems = useNavigationItemsForLevel('organization');

  const userName = auth.user?.name || 'User';
  const userEmail = auth.user?.email || '';

  const changeOrganization = (orgHandle: string) => {
    if (!orgHandle || orgHandle === params.orgHandle) return;
    navigate(routes.organizationHome(orgHandle));
  };

  const changeProject = (projectHandler: string) => {
    if (!params.orgHandle || !projectHandler) return;
    navigate(routes.projectHome(params.orgHandle, projectHandler));
  };

  const orgOptions =
    organizations.length > 0
      ? organizations.map((item) => ({ handle: item.handle, name: item.name }))
      : params.orgHandle
        ? [{ handle: params.orgHandle, name: organization?.name || params.orgHandle }]
        : [];
  const projectOptions =
    projects.length > 0
      ? projects.map((item) => ({ handle: item.handler, name: item.name }))
      : project
        ? [{ handle: project.handler, name: project.name }]
        : [];

  return (
    <AppBar
      position="sticky"
      color="default"
      elevation={0}
      sx={{ borderBottom: 1, borderColor: 'divider', bgcolor: 'background.paper' }}
    >
      <Toolbar sx={{ gap: 3 }}>
        <Logo />

        {params.orgHandle && (
          <Stack direction="row" spacing={1.5}>
            <ScopeSwitcher
              label="Organization"
              icon={<Building2 size={16} />}
              value={params.orgHandle}
              options={orgOptions}
              onChange={changeOrganization}
            />
            {params.projectHandler && (
              <ScopeSwitcher
                label="Project"
                icon={<Boxes size={16} />}
                value={params.projectHandler}
                options={projectOptions}
                onChange={changeProject}
              />
            )}
          </Stack>
        )}

        <Stack direction="row" spacing={0.5} sx={{ ml: 2 }}>
          {globalNavItems.map((item) => (
            <Box
              key={item.id}
              component={NavLink}
              to={item.to}
              sx={{
                px: 1.5,
                py: 0.75,
                borderRadius: 1,
                fontSize: '0.875rem',
                fontWeight: 500,
                textDecoration: 'none',
                color: item.isActive ? 'primary.main' : 'text.secondary',
                '&:hover': { color: 'text.primary' },
              }}
            >
              {item.label}
            </Box>
          ))}
        </Stack>

        <Box sx={{ flex: 1 }} />

        <Stack direction="row" spacing={0.5} alignItems="center">
          <ThemeModeToggle />
          <NotificationsPopover />
          <UserMenu name={userName} email={userEmail} onLogout={auth.logout} />
        </Stack>
      </Toolbar>
    </AppBar>
  );
}
```

Note: the brand mark changes from the `WSO2` icon (from `@wso2/oxygen-ui-icons-react`, which we're removing entirely in Task 23) to the text-only `Logo` component from Task 4 — a deliberate simplification consistent with the near-monochrome, low-decoration direction from the design spec, not an oversight.

- [ ] **Step 2: Typecheck**

Run: `npm run typecheck`
Expected: PASS. `AppHeader.tsx` no longer imports anything from `@wso2/oxygen-ui`/`@wso2/oxygen-ui-icons-react`.

- [ ] **Step 3: Commit**

```bash
git add src/layouts/AppHeader.tsx
git commit -m "feat(layout): rebuild AppHeader as a persistent top bar with org/project switchers"
```

---

## Task 8: `Breadcrumb` primitive

**Files:**
- Create: `src/layouts/Breadcrumb.tsx`
- Test: `src/layouts/Breadcrumb.test.tsx`

**Interfaces:**
- Consumes: `useConsoleScope`, `routes` (unchanged).
- Produces: `Breadcrumb` component, consumed by Task 11 (`AppLayout`). Renders `null` when fewer than 2 crumbs apply (matches the current `breadcrumbItems.length > 1` guard in `AppLayout.tsx`).

This extracts and preserves `AppLayout.tsx`'s existing breadcrumb-building logic verbatim into its own file — no behavior change, just moved so `AppLayout` (Task 11) stays a thin composition root.

- [ ] **Step 1: Write the failing test**

```tsx
// src/layouts/Breadcrumb.test.tsx
import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { describe, expect, it } from 'vitest';

import { ConsoleScopeContext, type ConsoleScope } from '../scope/ConsoleScopeContext';
import { Breadcrumb } from './Breadcrumb';

function makeScope(overrides: Partial<ConsoleScope>): ConsoleScope {
  return {
    activeScope: {},
    capabilities: { canDeploy: true, canManage: true, canTest: true },
    isApiScope: false,
    isLoading: false,
    isOrganizationScope: false,
    isProjectScope: false,
    organizations: [],
    params: {},
    projects: [],
    ...overrides,
  };
}

describe('Breadcrumb', () => {
  it('renders nothing with only one crumb', () => {
    const scope = makeScope({ params: { orgHandle: 'acme' } });
    render(
      <MemoryRouter>
        <ConsoleScopeContext.Provider value={scope}>
          <Breadcrumb />
        </ConsoleScopeContext.Provider>
      </MemoryRouter>
    );
    expect(screen.queryByRole('navigation')).not.toBeInTheDocument();
  });

  it('renders org and project crumbs, with the last as plain text', () => {
    const scope = makeScope({
      params: { orgHandle: 'acme', projectHandler: 'orders' },
    });
    render(
      <MemoryRouter>
        <ConsoleScopeContext.Provider value={scope}>
          <Breadcrumb />
        </ConsoleScopeContext.Provider>
      </MemoryRouter>
    );
    expect(screen.getByRole('button', { name: 'acme' })).toBeInTheDocument();
    expect(screen.getByText('orders')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'orders' })).not.toBeInTheDocument();
  });
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `npm run test -- src/layouts/Breadcrumb.test.tsx`
Expected: FAIL with "Cannot find module './Breadcrumb'"

- [ ] **Step 3: Write the implementation**

```tsx
// src/layouts/Breadcrumb.tsx
import { Breadcrumbs, Link as MuiLink, Typography } from '@mui/material';
import { useNavigate } from 'react-router-dom';

import { routes } from '../routes/paths';
import { useConsoleScope } from '../scope/ConsoleScopeProvider';

type Crumb = { key: string; label: string; onClick?: () => void };

export function Breadcrumb() {
  const navigate = useNavigate();
  const { organization, project, component, params } = useConsoleScope();

  const crumbs: Crumb[] = [];
  if (params.orgHandle) {
    crumbs.push({
      key: 'org',
      label: organization?.name || params.orgHandle,
      onClick: () => navigate(routes.organizationHome(params.orgHandle!)),
    });
  }
  if (params.orgHandle && params.projectHandler) {
    crumbs.push({
      key: 'project',
      label: project?.name || params.projectHandler,
      onClick: () =>
        navigate(routes.projectHome(params.orgHandle!, params.projectHandler!)),
    });
  }
  if (params.orgHandle && params.projectHandler && params.apiHandler) {
    crumbs.push({
      key: 'api',
      label: component?.displayName || params.apiHandler,
      onClick: () =>
        navigate(
          routes.api(params.orgHandle!, params.projectHandler!, params.apiHandler!)
        ),
    });
  }

  if (crumbs.length < 2) return null;

  return (
    <Breadcrumbs sx={{ mb: 2, fontSize: '0.8125rem' }}>
      {crumbs.map((crumb, index) =>
        index === crumbs.length - 1 ? (
          <Typography key={crumb.key} variant="body2" color="text.primary">
            {crumb.label}
          </Typography>
        ) : (
          <MuiLink
            key={crumb.key}
            component="button"
            variant="body2"
            underline="hover"
            color="text.secondary"
            onClick={crumb.onClick}
          >
            {crumb.label}
          </MuiLink>
        )
      )}
    </Breadcrumbs>
  );
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `npm run test -- src/layouts/Breadcrumb.test.tsx`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add src/layouts/Breadcrumb.tsx src/layouts/Breadcrumb.test.tsx
git commit -m "feat(layout): extract Breadcrumb as its own MUI-based component"
```

---

## Task 9: Rebuild `AppSidebar` (project-scoped)

**Files:**
- Modify: `src/layouts/AppSidebar.tsx`

**Interfaces:**
- Consumes: `useNavigationItemsForLevel('project')` (Task 6).
- Produces: `AppSidebar` component (renders `null` when there are no project-level items — i.e. not inside a project). Consumed by Task 11 (`AppLayout`).

- [ ] **Step 1: Replace the file contents**

```tsx
// src/layouts/AppSidebar.tsx
import { Box, List, ListItemButton, ListItemIcon, ListItemText } from '@mui/material';
import { NavLink } from 'react-router-dom';

import { useNavigationItemsForLevel } from '../navigation/useNavigationItems';

const SIDEBAR_WIDTH = 220;

export function AppSidebar() {
  const items = useNavigationItemsForLevel('project');

  if (items.length === 0) return null;

  return (
    <Box
      component="nav"
      aria-label="Project navigation"
      sx={{
        width: SIDEBAR_WIDTH,
        flexShrink: 0,
        borderRight: 1,
        borderColor: 'divider',
        py: 2,
      }}
    >
      <List sx={{ px: 1 }}>
        {items.map((item) => (
          <ListItemButton
            key={item.id}
            component={NavLink}
            to={item.to}
            selected={item.isActive}
            sx={{ borderRadius: 1, mb: 0.5 }}
          >
            <ListItemIcon
              sx={{
                minWidth: 32,
                color: item.isActive ? 'primary.main' : 'text.secondary',
              }}
            >
              {item.icon}
            </ListItemIcon>
            <ListItemText
              primary={item.label}
              slotProps={{
                primary: {
                  fontSize: '0.875rem',
                  fontWeight: item.isActive ? 600 : 500,
                },
              }}
            />
          </ListItemButton>
        ))}
      </List>
    </Box>
  );
}
```

- [ ] **Step 2: Typecheck**

Run: `npm run typecheck`
Expected: PASS.

- [ ] **Step 3: Commit**

```bash
git add src/layouts/AppSidebar.tsx
git commit -m "feat(layout): rebuild AppSidebar as project-scoped, persistent nav"
```

---

## Task 10: `ApiTabsBar` (api-scoped)

**Files:**
- Create: `src/layouts/ApiTabsBar.tsx`
- Test: `src/layouts/ApiTabsBar.test.tsx`

**Interfaces:**
- Consumes: `useNavigationItemsForLevel('api')` (Task 6).
- Produces: `ApiTabsBar` component (renders `null` when there are no api-level items). Consumed by Task 11 (`AppLayout`). This replaces the third, nested sidebar level from the old design — Overview/Deploy/Test/Manage now render as horizontal tabs instead.

- [ ] **Step 1: Write the failing test**

```tsx
// src/layouts/ApiTabsBar.test.tsx
import { fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { describe, expect, it } from 'vitest';

import { ConsoleScopeContext, type ConsoleScope } from '../scope/ConsoleScopeContext';
import { ApiTabsBar } from './ApiTabsBar';

function makeScope(overrides: Partial<ConsoleScope>): ConsoleScope {
  return {
    activeScope: {},
    capabilities: { canDeploy: true, canManage: true, canTest: true },
    isApiScope: true,
    isLoading: false,
    isOrganizationScope: true,
    isProjectScope: true,
    organizations: [],
    params: {},
    projects: [],
    ...overrides,
  };
}

describe('ApiTabsBar', () => {
  it('renders a tab per api-level nav item and navigates on click', () => {
    const scope = makeScope({
      params: { orgHandle: 'acme', projectHandler: 'orders', apiHandler: 'orders-api' },
    });

    render(
      <MemoryRouter
        initialEntries={['/organizations/acme/projects/orders/apis/orders-api']}
      >
        <ConsoleScopeContext.Provider value={scope}>
          <Routes>
            <Route path="*" element={<ApiTabsBar />} />
          </Routes>
        </ConsoleScopeContext.Provider>
      </MemoryRouter>
    );

    expect(screen.getByRole('tab', { name: 'Overview' })).toBeInTheDocument();
    fireEvent.click(screen.getByRole('tab', { name: 'Deploy' }));
    expect(screen.getByRole('tab', { name: 'Deploy' })).toHaveAttribute(
      'aria-selected',
      'true'
    );
  });
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `npm run test -- src/layouts/ApiTabsBar.test.tsx`
Expected: FAIL with "Cannot find module './ApiTabsBar'"

- [ ] **Step 3: Write the implementation**

```tsx
// src/layouts/ApiTabsBar.tsx
import { Tab, Tabs } from '@mui/material';
import { useNavigate } from 'react-router-dom';

import { useNavigationItemsForLevel } from '../navigation/useNavigationItems';

export function ApiTabsBar() {
  const items = useNavigationItemsForLevel('api');
  const navigate = useNavigate();

  if (items.length === 0) return null;

  const activeId = items.find((item) => item.isActive)?.id ?? false;

  return (
    <Tabs
      value={activeId}
      onChange={(_event, value) => {
        const target = items.find((item) => item.id === value);
        if (target) navigate(target.to);
      }}
      sx={{ borderBottom: 1, borderColor: 'divider', mb: 3, minHeight: 40 }}
    >
      {items.map((item) => (
        <Tab
          key={item.id}
          value={item.id}
          label={item.label}
          sx={{ minHeight: 40, textTransform: 'none' }}
        />
      ))}
    </Tabs>
  );
}
```

**Note:** clicking "Deploy" navigates to a different route (`.../deploy`), which unmounts and remounts `ApiTabsBar` with fresh props on the next render — the test above asserts on the resulting `aria-selected` state after that navigation, exercising the same `useNavigationItemsForLevel('api')` → `match()` recomputation as a real browser navigation would.

- [ ] **Step 4: Run test to verify it passes**

Run: `npm run test -- src/layouts/ApiTabsBar.test.tsx`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add src/layouts/ApiTabsBar.tsx src/layouts/ApiTabsBar.test.tsx
git commit -m "feat(layout): add ApiTabsBar for api-scoped Overview/Deploy/Test/Manage"
```

---

## Task 11: `AppFooter` + final `AppLayout` composition

**Files:**
- Create: `src/layouts/AppFooter.tsx`
- Modify: `src/layouts/AppLayout.tsx`

**Interfaces:**
- Consumes: `AppHeader` (Task 7), `Breadcrumb` (Task 8), `AppSidebar` (Task 9), `ApiTabsBar` (Task 10), `useConsoleScope`, `APP_FOOTER_ID` from `appLayoutConstants.ts` (unchanged), `runtimeConfig` (unchanged).
- Produces: `AppFooter` component; `AppLayout` (default export) — the full shell composition consumed by `AppRoutes.tsx` (unchanged — it already renders `AppLayout` as a route element; this task only changes `AppLayout`'s internals, not how it's wired into routing).

- [ ] **Step 1: Write `AppFooter.tsx`**

```tsx
// src/layouts/AppFooter.tsx
import { Box, Link as MuiLink, Stack, Typography } from '@mui/material';

import { runtimeConfig } from '../config/runtime';
import { APP_FOOTER_ID } from './appLayoutConstants';

export function AppFooter() {
  return (
    <Box id={APP_FOOTER_ID} sx={{ borderTop: 1, borderColor: 'divider', px: 3, py: 1.5 }}>
      <Stack direction="row" spacing={3} alignItems="center" justifyContent="space-between">
        <Typography variant="caption" color="text.secondary">
          © {new Date().getFullYear()} WSO2 LLC. {runtimeConfig.environmentName}
        </Typography>
        <Stack direction="row" spacing={2}>
          <MuiLink
            href={runtimeConfig.termsOfUseLink}
            variant="caption"
            color="text.secondary"
            underline="hover"
          >
            Terms of Use
          </MuiLink>
          <MuiLink
            href={runtimeConfig.privacyPolicyLink}
            variant="caption"
            color="text.secondary"
            underline="hover"
          >
            Privacy Policy
          </MuiLink>
        </Stack>
      </Stack>
    </Box>
  );
}
```

- [ ] **Step 2: Replace `AppLayout.tsx`**

```tsx
// src/layouts/AppLayout.tsx
import { Box, Stack } from '@mui/material';
import { Suspense } from 'react';
import { Outlet } from 'react-router-dom';

import { LoadingState } from '../components/StateViews';
import { useConsoleScope } from '../scope/ConsoleScopeProvider';
import { ApiTabsBar } from './ApiTabsBar';
import { AppFooter } from './AppFooter';
import { AppHeader } from './AppHeader';
import { AppSidebar } from './AppSidebar';
import { Breadcrumb } from './Breadcrumb';

export default function AppLayout() {
  const { isApiScope, isProjectScope } = useConsoleScope();

  return (
    <Stack sx={{ minHeight: '100vh' }}>
      <AppHeader />
      <Stack direction="row" sx={{ flex: 1, minHeight: 0 }}>
        {isProjectScope && <AppSidebar />}
        <Box component="main" sx={{ flex: 1, minWidth: 0, p: 3 }}>
          <Breadcrumb />
          {isApiScope && <ApiTabsBar />}
          <Suspense fallback={<LoadingState label="Loading" />}>
            <Outlet />
          </Suspense>
        </Box>
      </Stack>
      <AppFooter />
    </Stack>
  );
}
```

This removes the global `NotificationPanel`/`AppShell.NotificationPanel` slot from the old design — notifications are now self-contained inside `AppHeader`'s `NotificationsPopover` (Task 5), which is a deliberate simplification: the old panel only ever rendered a static "You're all caught up" empty state, so a header-anchored popover carries the same functionality without a dedicated `AppShell` region.

- [ ] **Step 3: Run the full test suite**

Run: `npm run test`
Expected: PASS. This is the point where the entire new shell is wired together — walk through `App.smoke.test.tsx` output carefully; it renders the full app tree and would catch any composition error here.

- [ ] **Step 4: Manual verification**

```bash
npm run dev
```
Open the app and walk: org home → a project → an API → click Deploy/Test/Manage tabs. Confirm:
- The top bar (logo, org/project switchers, org-level nav links, theme toggle, notifications, user menu) never disappears.
- The breadcrumb shows the correct trail and the last segment is not clickable.
- The left sidebar appears only inside a project, and disappears at the org level.
- The tabs bar appears only inside an API.
- Toggling the theme switches the whole app between light and dark without a page reload.

- [ ] **Step 5: Commit**

```bash
git add src/layouts/AppFooter.tsx src/layouts/AppLayout.tsx
git commit -m "feat(layout): compose AppHeader + Breadcrumb + AppSidebar + ApiTabsBar + AppFooter into AppLayout"
```

---

## Migration tasks (12–22): convention

Tasks 12–22 migrate the remaining files that import `@wso2/oxygen-ui`/`@wso2/oxygen-ui-icons-react`, grouped by feature area. Every task in this group follows the same mechanical import mapping — apply it identically to every file listed in that task, not just the one shown in full:

| Old import | New import |
|---|---|
| `from '@wso2/oxygen-ui'` (anything **except** the names below) | Same names, `from '@mui/material'` |
| `PageContent`, `PageTitle` | `from '../../components/ui/PageContent'`, `'../../components/ui/PageTitle'` (adjust relative depth per file) |
| `CodeBlock` | `from '.../components/ui/CodeBlock'` |
| `ListingTable` | No drop-in replacement — see Task 16, which rewrites its one call site directly with MUI `Table` components |
| `from '@wso2/oxygen-ui-icons-react'` (anything except `WSO2`) | Same names, `from 'lucide-react'` (verified: `@wso2/oxygen-ui-icons-react` re-exports `lucide-react` icons and its `LucideIcon` type verbatim — same names, same `size` prop) |
| `WSO2` icon | No replacement needed — only used in the old `AppHeader.tsx`, already replaced by `Logo` in Task 7 |

For each task below:
1. Update every listed file's imports per the table.
2. Grep to confirm no `@wso2/oxygen-ui` import remains in that feature area: `grep -rn "@wso2/oxygen-ui" src/features/<area>` (adjust path) — expect no output.
3. Run that area's tests, plus `npm run typecheck` and `npm run lint`.
4. Commit.

None of these tasks change any prop, any business logic, any data-fetching hook, or any JSX structure beyond the import source — the components being imported (`Box`, `Button`, `Card`, `Stack`, `Typography`, etc.) are the same MUI components Oxygen UI was already re-exporting, so call sites are unaffected.

---

## Task 12: Migrate `organizations` + `settings`

**Files:**
- Modify: `src/features/organizations/OrganizationHomePage.tsx` — imports: `CardContent, Grid, PageContent, Stack, Typography`
- Modify: `src/features/settings/SettingsPage.tsx` — imports: `Card, CardContent, PageContent, PageTitle, Typography`

**Interfaces:**
- Consumes: `PageContent`, `PageTitle` from Task 4; everything else from `@mui/material`.

- [ ] **Step 1: Migrate `SettingsPage.tsx` (worked example)**

Before:
```tsx
import { Card, CardContent, PageContent, PageTitle, Typography } from '@wso2/oxygen-ui';
```
After:
```tsx
import { Card, CardContent, Typography } from '@mui/material';

import { PageContent } from '../../components/ui/PageContent';
import { PageTitle } from '../../components/ui/PageTitle';
```
The rest of the file (the JSX body) is unchanged.

- [ ] **Step 2: Migrate `OrganizationHomePage.tsx`**

Apply the same mapping: `CardContent, Grid, Stack, Typography` → `from '@mui/material'`; `PageContent` → `from '../../components/ui/PageContent'`.

- [ ] **Step 3: Verify**

```bash
grep -rn "@wso2/oxygen-ui" src/features/organizations src/features/settings
npm run test -- src/features/organizations src/features/settings
npm run typecheck
npm run lint
```
Expected: grep prints nothing; tests/typecheck/lint PASS.

- [ ] **Step 4: Commit**

```bash
git add src/features/organizations/OrganizationHomePage.tsx src/features/settings/SettingsPage.tsx
git commit -m "refactor(ui): migrate organizations and settings off Oxygen UI"
```

---

## Task 13: Migrate `projects`

**Files:**
- Modify: `src/features/projects/NewProjectDialog.tsx` — imports: `Dialog, DialogActions, DialogContent, DialogTitle, Stack, TextField`
- Modify: `src/features/projects/ProjectHomePage.tsx` — imports: `Chip, Grid, PageContent, Stack, Typography`; icons: `Boxes, Rocket`
- Modify: `src/features/projects/ProjectListPage.tsx` — imports: `PageContent, PageTitle, Stack, TextField, Typography`; icons: `Plus, Search`

- [ ] **Step 1: Migrate `ProjectListPage.tsx` (worked example)**

Before:
```tsx
import {
  PageContent,
  PageTitle,
  Stack,
  TextField,
  Typography,
} from '@wso2/oxygen-ui';
import { Plus, Search } from '@wso2/oxygen-ui-icons-react';
```
After:
```tsx
import { Stack, TextField, Typography } from '@mui/material';
import { Plus, Search } from 'lucide-react';

import { PageContent } from '../../components/ui/PageContent';
import { PageTitle } from '../../components/ui/PageTitle';
```

- [ ] **Step 2: Migrate `ProjectHomePage.tsx` and `NewProjectDialog.tsx`**

Apply the same mapping. `NewProjectDialog.tsx` has no `PageContent`/`PageTitle`/icon usage — its whole import list (`Dialog, DialogActions, DialogContent, DialogTitle, Stack, TextField`) moves straight to `from '@mui/material'`.

- [ ] **Step 3: Verify**

```bash
grep -rn "@wso2/oxygen-ui" src/features/projects
npm run test -- src/features/projects
npm run typecheck
npm run lint
```

- [ ] **Step 4: Commit**

```bash
git add src/features/projects/
git commit -m "refactor(ui): migrate projects feature area off Oxygen UI"
```

---

## Task 14: Migrate `apis` root pages

**Files:**
- Modify: `src/features/apis/ApiListPage.tsx` — imports: `Box, Button, Chip, InputAdornment, PageContent, PageTitle, Stack, TextField, ToggleButton, ToggleButtonGroup, Typography`; icons: `Boxes, LayoutGrid, List, Plus, Search`
- Modify: `src/features/apis/ApiDetailPage.tsx` — imports: `PageContent, PageTitle, Tab, Tabs`
- Modify: `src/features/apis/ApiCreatePage.tsx` — imports include `TextField, ToggleButton, ToggleButtonGroup, Typography, useTheme` (+ others in its full import block); icons: `ArrowLeft, ArrowRight, CheckCircle2, ChevronDown, ChevronRight, Globe, Info, Lightbulb, Link, Upload`

- [ ] **Step 1: Migrate `ApiListPage.tsx` (worked example)**

Before:
```tsx
import {
  Box,
  Button,
  Chip,
  InputAdornment,
  PageContent,
  PageTitle,
  Stack,
  TextField,
  ToggleButton,
  ToggleButtonGroup,
  Typography,
} from '@wso2/oxygen-ui';
import {
  Boxes,
  LayoutGrid,
  List,
  Plus,
  Search,
} from '@wso2/oxygen-ui-icons-react';
```
After:
```tsx
import {
  Box,
  Button,
  Chip,
  InputAdornment,
  Stack,
  TextField,
  ToggleButton,
  ToggleButtonGroup,
  Typography,
} from '@mui/material';
import { Boxes, LayoutGrid, List, Plus, Search } from 'lucide-react';

import { PageContent } from '../../components/ui/PageContent';
import { PageTitle } from '../../components/ui/PageTitle';
```

- [ ] **Step 2: Migrate `ApiDetailPage.tsx` and `ApiCreatePage.tsx`**

Same mapping. `ApiDetailPage.tsx`'s `Tab, Tabs` go straight to `@mui/material` (no local primitive needed — these are the same `Tab`/`Tabs` MUI components `ApiTabsBar`, Task 10, already uses).

- [ ] **Step 3: Verify**

```bash
grep -rn "@wso2/oxygen-ui" src/features/apis/*.tsx
npm run test -- src/features/apis
npm run typecheck
npm run lint
```

- [ ] **Step 4: Commit**

```bash
git add src/features/apis/ApiListPage.tsx src/features/apis/ApiDetailPage.tsx src/features/apis/ApiCreatePage.tsx
git commit -m "refactor(ui): migrate apis root pages off Oxygen UI"
```

---

## Task 15: Migrate `apis/develop`

**Files:**
- Modify: `src/features/apis/develop/SchemaField.tsx` — imports: `MenuItem, Select, Stack, TextField, Typography` (+ rest of block); icons: `ChevronDown, ChevronRight, Plus, Trash2`
- Modify: `src/features/apis/develop/PolicyConfigDrawer.tsx` — imports: `CircularProgress, Drawer, IconButton, Stack, Typography`; icons: `ChevronLeft, X`
- Modify: `src/features/apis/develop/RoutingTab.tsx` — imports include `Stack, TextField, Tooltip, Typography, useTheme`; icons: `ArrowDown, CircleCheck, CircleX, Plus, RefreshCw, Server, Trash2, X`
- Modify: `src/features/apis/develop/PolicyTab.tsx` — imports: `CardContent, Chip, Divider, Stack, Typography` (+ rest); icons: `ChevronDown, Globe`
- Modify: `src/features/apis/develop/AvailablePoliciesPanel.tsx` — imports: `CircularProgress, InputAdornment, Stack, TextField, Typography` (+ rest); icons: `ExternalLink, GripVertical, Search, Shield`
- Modify: `src/features/apis/develop/SaveBar.tsx` — imports: `Box, Button`
- Modify: `src/features/apis/develop/AttachedPolicyList.tsx` — imports: `Chip, IconButton, Stack, Tooltip, Typography` (+ rest); icons: `GripVertical, Pencil, Plus, Shield, Trash2`

- [ ] **Step 1: Migrate `SaveBar.tsx` (worked example — smallest file)**

Before:
```tsx
import { Box, Button } from '@wso2/oxygen-ui';
```
After:
```tsx
import { Box, Button } from '@mui/material';
```

- [ ] **Step 2: Migrate the remaining six files**

Apply the same import-source mapping to each. None of these seven files reference `PageContent`/`PageTitle`/`CodeBlock`/`ListingTable` (confirmed by the repo-wide import scan used to build this plan) — every import in this group maps straight across to `@mui/material` / `lucide-react`.

- [ ] **Step 3: Verify**

```bash
grep -rn "@wso2/oxygen-ui" src/features/apis/develop
npm run test -- src/features/apis/develop
npm run typecheck
npm run lint
```

- [ ] **Step 4: Commit**

```bash
git add src/features/apis/develop/
git commit -m "refactor(ui): migrate apis/develop off Oxygen UI"
```

---

## Task 16: Migrate `apis/overview` (incl. `ListingTable` rewrite)

**Files:**
- Modify: `src/features/apis/overview/ApiKeysPanel.tsx` — imports: `..., ListingTable, Stack, TextField, Tooltip, Typography`; icon: `Trash2`
- Modify: `src/features/apis/overview/InvokeUrlPanel.tsx` — imports: `Select, Stack, TextField, Tooltip, Typography` (+ rest); icon: `Copy`
- Modify: `src/features/apis/overview/ProgressBanner.tsx` — imports: `Box, ButtonBase, LinearProgress, Stack, Typography`; icons: `Check, FilePlus2, FlaskConical, Globe, Rocket`, type `LucideIcon`
- Modify: `src/features/apis/overview/ResourcesPanel.tsx` — imports: `Box, Chip, Stack, Typography`; icon: `PackageSearch`
- Modify: `src/features/apis/overview/OverviewTab.tsx` — imports: `Box, Divider, Stack`

`ListingTable` has no drop-in MUI equivalent, so `ApiKeysPanel.tsx` is rewritten directly with MUI's `Table` components — this is the one file in this task with real JSX changes, not just an import swap.

- [ ] **Step 1: Rewrite `ApiKeysPanel.tsx`'s table**

Before:
```tsx
import {
  // ...other names...
  ListingTable,
  Stack,
  TextField,
  Tooltip,
  Typography,
} from '@wso2/oxygen-ui';
import { Trash2 } from '@wso2/oxygen-ui-icons-react';
// ...
<ListingTable.Container>
  <ListingTable>
    <ListingTable.Head>
      <ListingTable.Row>
        <ListingTable.Cell>Name</ListingTable.Cell>
        <ListingTable.Cell>API Key</ListingTable.Cell>
        <ListingTable.Cell>Expires At</ListingTable.Cell>
        <ListingTable.Cell align="right">Actions</ListingTable.Cell>
      </ListingTable.Row>
    </ListingTable.Head>
    <ListingTable.Body>
      {keys.map((key) => (
        <ListingTable.Row key={key.name}>
          <ListingTable.Cell>{key.name || '-'}</ListingTable.Cell>
          <ListingTable.Cell>{key.maskedApiKey || '-'}</ListingTable.Cell>
          <ListingTable.Cell>
            <Tooltip title={key.expiresAt ? new Date(key.expiresAt).toUTCString() : ''}>
              <span>{formatDate(key.expiresAt)}</span>
            </Tooltip>
          </ListingTable.Cell>
          {/* ...Actions cell continues unchanged below... */}
```

After (import block):
```tsx
import {
  // ...other names, unchanged...
  Stack,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  TextField,
  Tooltip,
  Typography,
} from '@mui/material';
import { Trash2 } from 'lucide-react';
```

After (JSX — same structure, MUI table primitives):
```tsx
<TableContainer>
  <Table>
    <TableHead>
      <TableRow>
        <TableCell>Name</TableCell>
        <TableCell>API Key</TableCell>
        <TableCell>Expires At</TableCell>
        <TableCell align="right">Actions</TableCell>
      </TableRow>
    </TableHead>
    <TableBody>
      {keys.map((key) => (
        <TableRow key={key.name}>
          <TableCell>{key.name || '-'}</TableCell>
          <TableCell>{key.maskedApiKey || '-'}</TableCell>
          <TableCell>
            <Tooltip title={key.expiresAt ? new Date(key.expiresAt).toUTCString() : ''}>
              <span>{formatDate(key.expiresAt)}</span>
            </Tooltip>
          </TableCell>
          {/* ...Actions cell continues unchanged below... */}
```

Everything inside each cell (the `Tooltip`, the Actions cell's delete button, the empty-state branch, `formatDate`, the mutation hooks) is untouched — only the table scaffold's tag names change, 1:1.

- [ ] **Step 2: Migrate the remaining four files**

Straight import-source mapping, no JSX changes — none of `InvokeUrlPanel.tsx`, `ProgressBanner.tsx`, `ResourcesPanel.tsx`, `OverviewTab.tsx` use `ListingTable`/`PageContent`/`PageTitle`/`CodeBlock`.

- [ ] **Step 3: Verify**

```bash
grep -rn "@wso2/oxygen-ui\|ListingTable" src/features/apis/overview
npm run test -- src/features/apis/overview
npm run typecheck
npm run lint
```
Expected: no `@wso2/oxygen-ui` or `ListingTable` references remain.

- [ ] **Step 4: Commit**

```bash
git add src/features/apis/overview/
git commit -m "refactor(ui): migrate apis/overview off Oxygen UI, rewrite ApiKeysPanel table with MUI Table"
```

---

## Task 17: Migrate `test`, `manage`, `logs`

**Files:**
- Modify: `src/features/test/TestPage.tsx` — imports: `Card, CardContent, CodeBlock, PageContent, PageTitle`
- Modify: `src/features/manage/ManagePage.tsx` — imports: `Button, Card, CardContent, Stack, TextField, PageContent, PageTitle`
- Modify: `src/features/logs/RuntimeLogsPage.tsx` — imports: `Card, CardContent, CodeBlock, PageContent, PageTitle`

- [ ] **Step 1: Migrate `TestPage.tsx` (worked example)**

Before:
```tsx
import {
  Card,
  CardContent,
  CodeBlock,
  PageContent,
  PageTitle,
} from '@wso2/oxygen-ui';
```
After:
```tsx
import { Card, CardContent } from '@mui/material';

import { CodeBlock } from '../../components/ui/CodeBlock';
import { PageContent } from '../../components/ui/PageContent';
import { PageTitle } from '../../components/ui/PageTitle';
```

- [ ] **Step 2: Migrate `ManagePage.tsx` and `RuntimeLogsPage.tsx`**

Same mapping (`ManagePage.tsx` has no `CodeBlock`).

- [ ] **Step 3: Verify**

```bash
grep -rn "@wso2/oxygen-ui" src/features/test src/features/manage src/features/logs
npm run test -- src/features/test src/features/manage src/features/logs
npm run typecheck
npm run lint
```

- [ ] **Step 4: Commit**

```bash
git add src/features/test/TestPage.tsx src/features/manage/ManagePage.tsx src/features/logs/RuntimeLogsPage.tsx
git commit -m "refactor(ui): migrate test, manage, and logs feature areas off Oxygen UI"
```

---

## Task 18: Migrate `deploy`

**Files:**
- Modify: `src/features/deploy/DeployPage.tsx` — imports: `Box, PageContent, PageTitle, TextField, Typography`
- Modify: `src/features/deploy/GatewayDeploymentHistory.tsx` — imports: `Box, Button, Drawer, IconButton, Typography`; icon: `RefreshCw`
- Modify: `src/features/deploy/GatewayDeploymentRow.tsx` — imports: `Box, Chip, IconButton, Typography`; icon: `XCircle`
- Modify: `src/features/deploy/GatewayDeployEnvCard.tsx` — imports: `Box, Button, IconButton, Typography, useTheme` (+ rest); icons: `PackageOpen, SquarePen`
- Modify: `src/features/deploy/GatewayDeploymentSelector.tsx` — imports include `FormControlLabel, IconButton, Radio, RadioGroup, Typography`; icon: `ChevronLeft`
- Modify: `src/features/deploy/GatewayDeployCard.tsx` — imports: `Button, Chip, CircularProgress, Grid, Typography` (+ rest); icon: `ChevronDown`

- [ ] **Step 1: Migrate `DeployPage.tsx` (worked example)**

Before:
```tsx
import {
  Box,
  PageContent,
  PageTitle,
  TextField,
  Typography,
} from '@wso2/oxygen-ui';
```
After:
```tsx
import { Box, TextField, Typography } from '@mui/material';

import { PageContent } from '../../components/ui/PageContent';
import { PageTitle } from '../../components/ui/PageTitle';
```

- [ ] **Step 2: Migrate the remaining five files**

Same import-source mapping — none of them use `PageContent`/`PageTitle`/`CodeBlock`.

- [ ] **Step 3: Verify**

```bash
grep -rn "@wso2/oxygen-ui" src/features/deploy
npm run test -- src/features/deploy
npm run typecheck
npm run lint
```

- [ ] **Step 4: Commit**

```bash
git add src/features/deploy/
git commit -m "refactor(ui): migrate deploy feature area off Oxygen UI"
```

---

## Task 19: Migrate `gateways` (incl. `PageTitle.BackButton` fix)

**Files:**
- Modify: `src/features/gateways/GatewayCreatePage.tsx` — imports include `PageTitle, Radio, Stack, TextField, Typography`; icons: `Network, Sparkles, Zap`
- Modify: `src/features/gateways/GatewaysPage.tsx` — imports include `TextField, ToggleButton, ToggleButtonGroup, Tooltip, Typography`, plus `PageContent, PageTitle`; icons: `Check, Clock, Cloud, Copy, Layers, Network, Plus, Search, Server`
- Modify: `src/features/gateways/CopyableCommand.tsx` — imports: `Box, CodeBlock, IconButton, Tooltip`; icons: `Check, Copy`
- Modify: `src/features/gateways/GatewayDetailPage.tsx` — imports include `PageTitle, Stack, Tab, Tabs, Typography`; icon: `KeyRound`

- [ ] **Step 1: Migrate `GatewayCreatePage.tsx`, fixing the `BackButton` usage**

Before:
```tsx
<PageTitle>
  <Link to={routes.gateways(orgHandle)}>
    <PageTitle.BackButton>Back to gateways</PageTitle.BackButton>
  </Link>
  <PageTitle.Header>Provision a gateway</PageTitle.Header>
  ...
```
After:
```tsx
<PageTitle>
  <PageTitle.BackButton to={routes.gateways(orgHandle)}>
    Back to gateways
  </PageTitle.BackButton>
  <PageTitle.Header>Provision a gateway</PageTitle.Header>
  ...
```
Remove the now-unused `Link` import from `react-router-dom` if this was its only use in the file (check with `grep -n "Link" src/features/gateways/GatewayCreatePage.tsx`). Apply the same import-source mapping as prior tasks for everything else in the file's import block.

- [ ] **Step 2: Migrate `GatewaysPage.tsx`, `CopyableCommand.tsx`, `GatewayDetailPage.tsx`**

Same import-source mapping; no other JSX changes needed in these three.

- [ ] **Step 3: Verify**

```bash
grep -rn "@wso2/oxygen-ui" src/features/gateways
npm run test -- src/features/gateways
npm run typecheck
npm run lint
```

- [ ] **Step 4: Manual check**

`npm run dev` → navigate to Gateways → "Provision a gateway" → confirm the "Back to gateways" button still navigates correctly (this is the one call site with an actual behavior-preserving code change in this task, not just an import swap).

- [ ] **Step 5: Commit**

```bash
git add src/features/gateways/
git commit -m "refactor(ui): migrate gateways off Oxygen UI, fix PageTitle.BackButton usage"
```

---

## Task 20: Migrate `auth` (`LoginPage`) and `system` (`SystemPages`)

**Files:**
- Modify: `src/features/auth/LoginPage.tsx` — imports: `Alert, Box, Button, Link, Typography`; icons: `Activity, ArrowRight, Building2, PencilRuler, Rocket, ShieldCheck, Sparkles`
- Modify: `src/features/system/SystemPages.tsx` — imports: `Button, PageContent, PageTitle, Stack, Typography`

- [ ] **Step 1: Migrate `SystemPages.tsx` (worked example)**

Before:
```tsx
import { Button, PageContent, PageTitle, Stack, Typography } from '@wso2/oxygen-ui';
```
After:
```tsx
import { Button, Stack, Typography } from '@mui/material';

import { PageContent } from '../../components/ui/PageContent';
import { PageTitle } from '../../components/ui/PageTitle';
```

- [ ] **Step 2: Migrate `LoginPage.tsx`**

`Alert, Box, Button, Link, Typography` → `from '@mui/material'`; all seven icons → `from 'lucide-react'`. No `PageContent`/`PageTitle` usage here (it's a standalone auth screen outside the shell).

- [ ] **Step 3: Verify**

```bash
grep -rn "@wso2/oxygen-ui" src/features/auth/LoginPage.tsx src/features/system
npm run test -- src/features/auth src/features/system
npm run typecheck
npm run lint
```

- [ ] **Step 4: Commit**

```bash
git add src/features/auth/LoginPage.tsx src/features/system/SystemPages.tsx
git commit -m "refactor(ui): migrate LoginPage and SystemPages off Oxygen UI"
```

---

## Task 21: Migrate `components/` root files

**Files:**
- Modify: `src/components/AppLoader.tsx` — imports: `Box, Stack, Typography`
- Modify: `src/components/ErrorBoundary.tsx` — imports: `Box, Button, Typography`
- Modify: `src/components/StateViews.tsx` — imports: `Alert, Box, Button, Typography`
- Modify: `src/components/Notifications.tsx` — imports: `Alert, Snackbar`
- Modify: `src/components/ConfirmDialog.tsx` — imports: `Dialog, DialogActions, DialogContent, DialogContentText, DialogTitle, TextField`

- [ ] **Step 1: Migrate `ConfirmDialog.tsx` (worked example)**

Before:
```tsx
import {
  Dialog,
  DialogActions,
  DialogContent,
  DialogContentText,
  DialogTitle,
  TextField,
} from '@wso2/oxygen-ui';
```
After:
```tsx
import {
  Dialog,
  DialogActions,
  DialogContent,
  DialogContentText,
  DialogTitle,
  TextField,
} from '@mui/material';
```

- [ ] **Step 2: Migrate the remaining four files**

Straight import-source swap for each — none reference `PageContent`/`PageTitle`/`CodeBlock`/icons.

- [ ] **Step 3: Verify**

```bash
grep -rln "@wso2/oxygen-ui" src/components/*.tsx
npm run test -- src/components/AppLoader.test.tsx src/components/ErrorBoundary.test.tsx src/components/Notifications.test.tsx src/components/ConfirmDialog.test.tsx 2>/dev/null || npm run test -- src/components
npm run typecheck
npm run lint
```
(Run whichever test files actually exist for these components — check `ls src/components/*.test.tsx` first if unsure.)

- [ ] **Step 4: Commit**

```bash
git add src/components/AppLoader.tsx src/components/ErrorBoundary.tsx src/components/StateViews.tsx src/components/Notifications.tsx src/components/ConfirmDialog.tsx
git commit -m "refactor(ui): migrate components/ root files off Oxygen UI"
```

---

## Task 22: Migrate `components/cards/`

**Files:**
- Modify: `src/components/cards/ApiCard.tsx` — imports include `ListItemText, Menu, MenuItem, Stack, Typography`; icons: `Boxes, Clock, MoreVertical, Trash2`
- Modify: `src/components/cards/ApiListView.tsx` — imports include `ListItemIcon, ListItemText, Menu, MenuItem, Typography`; icons: `Clock, MoreVertical, Trash2`
- Modify: `src/components/cards/ApiCardGrid.tsx` — imports: `Box`
- Modify: `src/components/cards/ProjectCard.tsx` — imports include `Menu, MenuItem, Stack, Tooltip, Typography`; icons: `ArrowRight, Boxes, Clock, GitBranch, MoreVertical, Rocket, Settings, Trash2`
- Modify: `src/components/cards/ProjectsGrid.tsx` — imports: `Box, TablePagination`
- Modify: `src/components/cards/QuickStartBanner.tsx` — imports: `Box, Button, Card, Stack, Typography`
- Modify: `src/components/cards/EnvStatusChips.tsx` — imports: `Box, Typography`
- Modify: `src/components/cards/StatusPill.tsx` — imports: `alpha, Box, useTheme`
- Modify: `src/components/cards/SummaryCardSection.tsx` — imports include `CardHeader, Divider, Skeleton, Stack, Typography`; icon: `Plus`
- Modify: `src/components/cards/KindIconTile.tsx` — imports: `Box`

- [ ] **Step 1: Migrate `StatusPill.tsx` (worked example — utility import, not just components)**

Before:
```tsx
import { alpha, Box, useTheme } from '@wso2/oxygen-ui';
```
After:
```tsx
import { alpha, Box, useTheme } from '@mui/material';
```
(`alpha` and `useTheme` are MUI utilities Oxygen UI re-exports verbatim — same signatures.)

- [ ] **Step 2: Migrate the remaining nine files**

Apply the same import-source mapping to each of the files listed above. This is the last group of files importing from `@wso2/oxygen-ui`/`@wso2/oxygen-ui-icons-react` — after this task, `grep -rln "@wso2/oxygen-ui" src` (run across the entire `src/` tree, not one directory) must return no files at all.

- [ ] **Step 3: Verify**

```bash
grep -rln "@wso2/oxygen-ui" src
```
Expected: **no output** — this is the confirmation gate for Task 23.

```bash
npm run test
npm run typecheck
npm run lint
```
Expected: full PASS across the whole app.

- [ ] **Step 4: Commit**

```bash
git add src/components/cards/
git commit -m "refactor(ui): migrate components/cards off Oxygen UI"
```

---

## Task 23: Remove Oxygen UI dependencies and final verification

**Files:**
- Modify: `package.json`
- Modify: `package-lock.json` (generated)

**Interfaces:**
- Removes: `@wso2/oxygen-ui`, `@wso2/oxygen-ui-icons-react` from `dependencies`.

- [ ] **Step 1: Confirm nothing references the packages anymore**

```bash
grep -rln "@wso2/oxygen-ui" src
```
Expected: no output. If this prints any file, stop — go back and finish migrating it before proceeding (do not remove the dependency while something still imports it).

- [ ] **Step 2: Uninstall**

```bash
npm uninstall @wso2/oxygen-ui @wso2/oxygen-ui-icons-react
```

- [ ] **Step 3: Full verification suite**

```bash
npm run typecheck
npm run lint
npm run test
npm run build
```
Expected: all four PASS. `npm run build` in particular catches any remaining reference the other checks might miss (e.g. a dynamic import).

- [ ] **Step 4: Re-run the dependency audit**

```bash
npm audit --omit=dev
npm audit
npx license-checker --production --failOn 'GPL;AGPL-3.0;LGPL;SSPL;CC-BY-NC'
```
Expected: clean — removing dependencies should only shrink the audit surface, not add findings.

- [ ] **Step 5: Manual golden-path walkthrough (final)**

```bash
npm run dev
```
Repeat the Task 11 walkthrough end-to-end in both light and dark mode: org home → Projects → a project → APIs → an API → Overview/Deploy/Test/Manage tabs → Runtime Logs → Settings → Gateways → provision a gateway → back button. Confirm no visual regressions (no unstyled/default-browser-styled elements, which would indicate a missed MUI import) and no console errors.

- [ ] **Step 6: Commit**

```bash
git add package.json package-lock.json
git commit -m "chore: remove @wso2/oxygen-ui and @wso2/oxygen-ui-icons-react — redesign migration complete"
```
