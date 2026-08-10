import { fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { describe, expect, it } from 'vitest';

import { ConsoleScopeContext, type ConsoleScope } from '../scope/ConsoleScopeContext';
import { ApiTabsBar } from './ApiTabsBar';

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

    expect(screen.getByRole('tab', { name: 'API Overview' })).toBeInTheDocument();
    fireEvent.click(screen.getByRole('tab', { name: 'Deploy' }));
    expect(screen.getByRole('tab', { name: 'Deploy' })).toHaveAttribute(
      'aria-selected',
      'true'
    );
  });
});
