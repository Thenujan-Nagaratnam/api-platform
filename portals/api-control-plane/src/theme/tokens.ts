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
