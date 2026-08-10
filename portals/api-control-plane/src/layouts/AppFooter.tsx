import { Box, Link as MuiLink, Stack, Typography } from '@mui/material';

import { runtimeConfig } from '../config/runtime';
import { APP_FOOTER_ID } from './appLayoutConstants';

export function AppFooter() {
  return (
    <Box id={APP_FOOTER_ID} sx={{ borderTop: 1, borderColor: 'divider', px: 3, py: 1.5 }}>
      <Stack direction="row" spacing={3} alignItems="center" justifyContent="space-between">
        <Typography variant="caption" color="text.secondary">
          © {new Date().getFullYear()} WSO2 LLC. {runtimeConfig.environmentName}
        </Typography>
        <Stack direction="row" spacing={2}>
          <MuiLink
            href={runtimeConfig.termsOfUseLink}
            variant="caption"
            color="text.secondary"
            underline="hover"
          >
            Terms of Use
          </MuiLink>
          <MuiLink
            href={runtimeConfig.privacyPolicyLink}
            variant="caption"
            color="text.secondary"
            underline="hover"
          >
            Privacy Policy
          </MuiLink>
        </Stack>
      </Stack>
    </Box>
  );
}
