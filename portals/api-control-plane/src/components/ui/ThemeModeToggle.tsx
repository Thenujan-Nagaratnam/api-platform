import { IconButton, Tooltip } from '@mui/material';
import { Moon, Sun } from 'lucide-react';

import { useColorMode } from '../../theme/ThemeModeProvider';

export function ThemeModeToggle() {
  const { mode, toggle } = useColorMode();

  return (
    <Tooltip
      title={mode === 'light' ? 'Switch to dark mode' : 'Switch to light mode'}
    >
      <IconButton
        aria-label={mode === 'light' ? 'Switch to dark mode' : 'Switch to light mode'}
        size="small"
        onClick={toggle}
      >
        {mode === 'light' ? <Moon size={18} /> : <Sun size={18} />}
      </IconButton>
    </Tooltip>
  );
}
