import { Box, Stack } from '@mui/material';
import { Suspense } from 'react';
import { Outlet } from 'react-router-dom';

import { LoadingState } from '../components/StateViews';
import { useConsoleScope } from '../scope/ConsoleScopeProvider';
import { ApiTabsBar } from './ApiTabsBar';
import { AppFooter } from './AppFooter';
import { AppHeader } from './AppHeader';
import { AppSidebar } from './AppSidebar';
import { Breadcrumb } from './Breadcrumb';

export default function AppLayout() {
  const { isApiScope, isProjectScope } = useConsoleScope();

  return (
    <Stack sx={{ minHeight: '100vh' }}>
      <AppHeader />
      <Stack direction="row" sx={{ flex: 1, minHeight: 0 }}>
        {isProjectScope && <AppSidebar />}
        <Box component="main" sx={{ flex: 1, minWidth: 0, p: 3 }}>
          <Breadcrumb />
          {isApiScope && <ApiTabsBar />}
          <Suspense fallback={<LoadingState label="Loading" />}>
            <Outlet />
          </Suspense>
        </Box>
      </Stack>
      <AppFooter />
    </Stack>
  );
}
