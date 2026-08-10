import { Box, List, ListItemButton, ListItemIcon, ListItemText } from '@mui/material';
import { NavLink } from 'react-router-dom';

import { useNavigationItemsForLevel } from '../navigation/useNavigationItems';

const SIDEBAR_WIDTH = 220;

export function AppSidebar() {
  const items = useNavigationItemsForLevel('project');

  if (items.length === 0) return null;

  return (
    <Box
      component="nav"
      aria-label="Project navigation"
      sx={{
        width: SIDEBAR_WIDTH,
        flexShrink: 0,
        borderRight: 1,
        borderColor: 'divider',
        py: 2,
      }}
    >
      <List sx={{ px: 1 }}>
        {items.map((item) => (
          <ListItemButton
            key={item.id}
            component={NavLink}
            to={item.to}
            selected={item.isActive}
            sx={{ borderRadius: 1, mb: 0.5 }}
          >
            <ListItemIcon
              sx={{
                minWidth: 32,
                color: item.isActive ? 'primary.main' : 'text.secondary',
              }}
            >
              {item.icon}
            </ListItemIcon>
            <ListItemText
              primary={item.label}
              slotProps={{
                primary: {
                  fontSize: '0.875rem',
                  fontWeight: item.isActive ? 600 : 500,
                },
              }}
            />
          </ListItemButton>
        ))}
      </List>
    </Box>
  );
}
