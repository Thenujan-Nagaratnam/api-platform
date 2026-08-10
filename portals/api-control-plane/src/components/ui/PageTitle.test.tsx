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
