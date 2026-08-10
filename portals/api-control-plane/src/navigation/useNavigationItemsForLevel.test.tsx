import { renderHook } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { describe, expect, it } from 'vitest';

import { ConsoleScopeContext, type ConsoleScope } from '../scope/ConsoleScopeContext';
import { useNavigationItemsForLevel } from './useNavigationItems';

function makeScope(overrides: Partial<ConsoleScope> = {}): ConsoleScope {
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
      testMode: 'none',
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
