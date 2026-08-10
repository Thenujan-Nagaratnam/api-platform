import { Tab, Tabs } from '@mui/material';
import { useNavigate } from 'react-router-dom';

import { useNavigationItemsForLevel } from '../navigation/useNavigationItems';

export function ApiTabsBar() {
  const items = useNavigationItemsForLevel('api');
  const navigate = useNavigate();

  if (items.length === 0) return null;

  const activeId = items.find((item) => item.isActive)?.id ?? false;

  return (
    <Tabs
      value={activeId}
      onChange={(_event, value) => {
        const target = items.find((item) => item.id === value);
        if (target) navigate(target.to);
      }}
      sx={{ borderBottom: 1, borderColor: 'divider', mb: 3, minHeight: 40 }}
    >
      {items.map((item) => (
        <Tab
          key={item.id}
          value={item.id}
          label={item.label}
          sx={{ minHeight: 40, textTransform: 'none' }}
        />
      ))}
    </Tabs>
  );
}
