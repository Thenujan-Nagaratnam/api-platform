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
