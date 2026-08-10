import { AppBar, Box, Stack, Toolbar } from '@mui/material';
import { Boxes, Building2 } from 'lucide-react';
import { NavLink, useNavigate } from 'react-router-dom';

import { Logo } from '../components/ui/Logo';
import { NotificationsPopover } from '../components/ui/NotificationsPopover';
import { ScopeSwitcher } from '../components/ui/ScopeSwitcher';
import { ThemeModeToggle } from '../components/ui/ThemeModeToggle';
import { UserMenu } from '../components/ui/UserMenu';
import { useAuth } from '../features/auth/AuthProvider';
import { useNavigationItemsForLevel } from '../navigation/useNavigationItems';
import { routes } from '../routes/paths';
import { useConsoleScope } from '../scope/ConsoleScopeProvider';

export function AppHeader() {
  const navigate = useNavigate();
  const { organization, organizations, params, project, projects } =
    useConsoleScope();
  const auth = useAuth();
  const globalNavItems = useNavigationItemsForLevel('organization');

  const userName = auth.user?.name || 'User';
  const userEmail = auth.user?.email || '';

  const changeOrganization = (orgHandle: string) => {
    if (!orgHandle || orgHandle === params.orgHandle) return;
    navigate(routes.organizationHome(orgHandle));
  };

  const changeProject = (projectHandler: string) => {
    if (!params.orgHandle || !projectHandler) return;
    navigate(routes.projectHome(params.orgHandle, projectHandler));
  };

  const orgOptions =
    organizations.length > 0
      ? organizations.map((item) => ({ handle: item.handle, name: item.name }))
      : params.orgHandle
        ? [{ handle: params.orgHandle, name: organization?.name || params.orgHandle }]
        : [];
  const projectOptions =
    projects.length > 0
      ? projects.map((item) => ({ handle: item.handler, name: item.name }))
      : project
        ? [{ handle: project.handler, name: project.name }]
        : [];

  return (
    <AppBar
      position="sticky"
      color="default"
      elevation={0}
      sx={{ borderBottom: 1, borderColor: 'divider', bgcolor: 'background.paper' }}
    >
      <Toolbar sx={{ gap: 3 }}>
        <Logo />

        {params.orgHandle && (
          <Stack direction="row" spacing={1.5}>
            <ScopeSwitcher
              label="Organization"
              icon={<Building2 size={16} />}
              value={params.orgHandle}
              options={orgOptions}
              onChange={changeOrganization}
            />
            {params.projectHandler && (
              <ScopeSwitcher
                label="Project"
                icon={<Boxes size={16} />}
                value={params.projectHandler}
                options={projectOptions}
                onChange={changeProject}
              />
            )}
          </Stack>
        )}

        <Stack direction="row" spacing={0.5} sx={{ ml: 2 }}>
          {globalNavItems.map((item) => (
            <Box
              key={item.id}
              component={NavLink}
              to={item.to}
              sx={{
                px: 1.5,
                py: 0.75,
                borderRadius: 1,
                fontSize: '0.875rem',
                fontWeight: 500,
                textDecoration: 'none',
                color: item.isActive ? 'primary.main' : 'text.secondary',
                '&:hover': { color: 'text.primary' },
              }}
            >
              {item.label}
            </Box>
          ))}
        </Stack>

        <Box sx={{ flex: 1 }} />

        <Stack direction="row" spacing={0.5} alignItems="center">
          <ThemeModeToggle />
          <NotificationsPopover />
          <UserMenu name={userName} email={userEmail} onLogout={auth.logout} />
        </Stack>
      </Toolbar>
    </AppBar>
  );
}
