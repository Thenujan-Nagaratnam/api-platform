import { Typography } from '@mui/material';

export function Logo() {
  return (
    <Typography
      variant="subtitle1"
      fontWeight={700}
      sx={{ letterSpacing: '-0.01em', whiteSpace: 'nowrap' }}
    >
      API Platform
    </Typography>
  );
}
