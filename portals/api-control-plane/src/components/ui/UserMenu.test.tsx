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
