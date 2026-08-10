import { Box, type SxProps, type Theme } from '@mui/material';
import type { ReactNode } from 'react';

export function PageContent({
  children,
  fullWidth = false,
  sx,
}: {
  children: ReactNode;
  fullWidth?: boolean;
  sx?: SxProps<Theme>;
}) {
  return (
    <Box
      sx={[
        {
          display: 'flex',
          flexDirection: 'column',
          gap: 3,
          width: '100%',
          maxWidth: fullWidth ? undefined : 960,
          mx: fullWidth ? undefined : 'auto',
        },
        ...(Array.isArray(sx) ? sx : [sx]),
      ]}
    >
      {children}
    </Box>
  );
}
