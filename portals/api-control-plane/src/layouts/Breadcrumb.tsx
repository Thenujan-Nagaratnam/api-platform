import { Breadcrumbs, Link as MuiLink, Typography } from '@mui/material';
import { useNavigate } from 'react-router-dom';

import { routes } from '../routes/paths';
import { useConsoleScope } from '../scope/ConsoleScopeProvider';

type Crumb = { key: string; label: string; onClick?: () => void };

export function Breadcrumb() {
  const navigate = useNavigate();
  const { organization, project, component, params } = useConsoleScope();

  const crumbs: Crumb[] = [];
  if (params.orgHandle) {
    crumbs.push({
      key: 'org',
      label: organization?.name || params.orgHandle,
      onClick: () => navigate(routes.organizationHome(params.orgHandle!)),
    });
  }
  if (params.orgHandle && params.projectHandler) {
    crumbs.push({
      key: 'project',
      label: project?.name || params.projectHandler,
      onClick: () =>
        navigate(routes.projectHome(params.orgHandle!, params.projectHandler!)),
    });
  }
  if (params.orgHandle && params.projectHandler && params.apiHandler) {
    crumbs.push({
      key: 'api',
      label: component?.displayName || params.apiHandler,
      onClick: () =>
        navigate(
          routes.api(params.orgHandle!, params.projectHandler!, params.apiHandler!)
        ),
    });
  }

  if (crumbs.length < 2) return null;

  return (
    <Breadcrumbs sx={{ mb: 2, fontSize: '0.8125rem' }}>
      {crumbs.map((crumb, index) =>
        index === crumbs.length - 1 ? (
          <Typography key={crumb.key} variant="body2" color="text.primary">
            {crumb.label}
          </Typography>
        ) : (
          <MuiLink
            key={crumb.key}
            component="button"
            variant="body2"
            underline="hover"
            color="text.secondary"
            onClick={crumb.onClick}
          >
            {crumb.label}
          </MuiLink>
        )
      )}
    </Breadcrumbs>
  );
}
