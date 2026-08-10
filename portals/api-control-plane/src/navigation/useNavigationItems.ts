import { useMemo } from 'react';
import { useLocation } from 'react-router-dom';

import { runtimeConfig } from '../config/runtime';
import { useConsoleScope } from '../scope/ConsoleScopeProvider';
import { navigationRegistry } from './navigationRegistry';
import {
  NAVIGATION_GROUP_BY_LEVEL,
  type NavigationDefinition,
  type NavigationItem,
  type NavigationLevel,
} from './navigationTypes';

const isFeatureEnabled = (definition: NavigationDefinition) =>
  !definition.featureKey ||
  runtimeConfig.featureFlags.includes(definition.featureKey);

/**
 * Nav items for a single shell region — top bar, sidebar, or tabs — selected
 * by the requested `level`. Returns items for that specific level regardless
 * of the current scope depth, enabling organization/project/api items to all
 * render simultaneously in their own dedicated regions. Feature flags and
 * visibility conditions are applied; `definition.to()` returns `undefined`
 * (filtered out) when the required route params for that level aren't present.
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
      .filter(isFeatureEnabled)
      .filter((definition) => definition.isVisible?.(scope) ?? true)
      .map((definition) => {
        const to = definition.to(scope);
        if (!to) return undefined;
        return {
          group: definition.group ?? NAVIGATION_GROUP_BY_LEVEL[level],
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
