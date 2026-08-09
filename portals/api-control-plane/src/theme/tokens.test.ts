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
