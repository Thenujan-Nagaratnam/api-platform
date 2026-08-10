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
