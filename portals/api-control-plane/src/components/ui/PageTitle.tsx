import { Button, Stack, Typography } from '@mui/material';
import { ArrowLeft } from 'lucide-react';
import {
  Children,
  isValidElement,
  type ReactElement,
  type ReactNode,
} from 'react';
import { Link as RouterLink } from 'react-router-dom';

type SlotName = 'backButton' | 'header' | 'subHeader' | 'actions';

function slotOf(child: ReactNode): SlotName | undefined {
  if (!isValidElement(child)) return undefined;
  return (child.type as { slot?: SlotName }).slot;
}

const Header = Object.assign(
  ({ children }: { children: ReactNode }): ReactElement => (
    <Typography variant="h4">{children}</Typography>
  ),
  { slot: 'header' as const }
);

const SubHeader = Object.assign(
  ({ children }: { children: ReactNode }): ReactElement => (
    <Typography variant="body2" color="text.secondary">
      {children}
    </Typography>
  ),
  { slot: 'subHeader' as const }
);

const Actions = Object.assign(
  ({ children }: { children: ReactNode }): ReactElement => (
    <Stack direction="row" spacing={1}>
      {children}
    </Stack>
  ),
  { slot: 'actions' as const }
);

const BackButton = Object.assign(
  ({ to, children }: { to: string; children: ReactNode }): ReactElement => (
    <Button
      component={RouterLink}
      to={to}
      size="small"
      startIcon={<ArrowLeft size={16} />}
      sx={{ alignSelf: 'flex-start' }}
    >
      {children}
    </Button>
  ),
  { slot: 'backButton' as const }
);

export function PageTitle({ children }: { children: ReactNode }) {
  const items = Children.toArray(children);
  const backButton = items.find((item) => slotOf(item) === 'backButton');
  const header = items.find((item) => slotOf(item) === 'header');
  const subHeader = items.find((item) => slotOf(item) === 'subHeader');
  const actions = items.find((item) => slotOf(item) === 'actions');

  return (
    <Stack spacing={1}>
      {backButton}
      <Stack
        alignItems="flex-start"
        direction="row"
        justifyContent="space-between"
        spacing={2}
      >
        <Stack spacing={0.5}>
          {header}
          {subHeader}
        </Stack>
        {actions}
      </Stack>
    </Stack>
  );
}

PageTitle.Header = Header;
PageTitle.SubHeader = SubHeader;
PageTitle.Actions = Actions;
PageTitle.BackButton = BackButton;
