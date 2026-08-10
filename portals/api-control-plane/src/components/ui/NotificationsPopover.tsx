import { Badge, IconButton, Popover, Stack, Tooltip, Typography } from '@mui/material';
import { Bell } from 'lucide-react';
import { useState, type MouseEvent } from 'react';

export function NotificationsPopover() {
  const [anchorEl, setAnchorEl] = useState<HTMLElement | null>(null);

  return (
    <>
      <Tooltip title="Notifications">
        <IconButton
          aria-label="Notifications"
          size="small"
          onClick={(event: MouseEvent<HTMLElement>) => setAnchorEl(event.currentTarget)}
        >
          <Badge color="primary" variant="dot" invisible>
            <Bell size={20} />
          </Badge>
        </IconButton>
      </Tooltip>
      <Popover
        anchorEl={anchorEl}
        open={Boolean(anchorEl)}
        onClose={() => setAnchorEl(null)}
        anchorOrigin={{ vertical: 'bottom', horizontal: 'right' }}
        transformOrigin={{ vertical: 'top', horizontal: 'right' }}
      >
        <Stack sx={{ width: 280, p: 3 }} alignItems="center" spacing={1}>
          <Typography variant="subtitle2">Notifications</Typography>
          <Typography variant="body2" color="text.secondary">
            You&apos;re all caught up.
          </Typography>
        </Stack>
      </Popover>
    </>
  );
}
