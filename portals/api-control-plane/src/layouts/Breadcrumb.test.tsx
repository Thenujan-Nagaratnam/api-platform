import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { describe, expect, it } from 'vitest';

import { ConsoleScopeContext, type ConsoleScope } from '../scope/ConsoleScopeContext';
import { Breadcrumb } from './Breadcrumb';

function makeScope(overrides: Partial<ConsoleScope>): ConsoleScope {
  return {
    activeScope: {},
    capabilities: {
      canBuild: true,
      canDeploy: true,
      canDevelop: true,
      canManage: true,
      canTest: true,
      hasRuntimeLogs: true,
      hasUsageInsights: true,
      testMode: 'curl',
    },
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
