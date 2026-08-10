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
 * by `level`. Unlike `useNavigationItems` (gated by `isLevelAvailable`, i.e.
 * "is level X the current exact scope"), this returns items for whichever
 * level is requested regardless of the *current* scope depth, so
 * organization/project/api items can all render at once in their own region.
 * `definition.to()` still returns `undefined` (filtered out below) when the
 * route params that level needs aren't present.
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
