import {
  ListItemIcon,
  ListItemText,
  MenuItem,
  TextField,
  type SxProps,
  type Theme,
} from '@mui/material';
import type { ReactNode } from 'react';

export type ScopeSwitcherOption = { handle: string; name: string };

export function ScopeSwitcher({
  label,
  value,
  options,
  icon,
  onChange,
  sx,
}: {
  label: string;
  value: string;
  options: ScopeSwitcherOption[];
  icon: ReactNode;
  onChange: (handle: string) => void;
  sx?: SxProps<Theme>;
}) {
  return (
    <TextField
      select
      label={label}
      size="small"
      value={value}
      onChange={(event) => onChange(event.target.value)}
      sx={{ minWidth: 200, ...sx }}
      slotProps={{
        select: {
          renderValue: (selected) =>
            options.find((option) => option.handle === selected)?.name ??
            String(selected),
        },
      }}
    >
      {options.map((option) => (
        <MenuItem key={option.handle} value={option.handle}>
          <ListItemIcon>{icon}</ListItemIcon>
          <ListItemText primary={option.name} secondary={option.handle} />
        </MenuItem>
      ))}
    </TextField>
  );
}
