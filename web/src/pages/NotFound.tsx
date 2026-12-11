import { Button, EmptyState } from '@mantine/core';
import { IconArrowLeft, IconCompassOff } from '@tabler/icons-react';
import { Link } from 'react-router';
import { ICON_MD, ICON_SM, ICON_STROKE } from '@techorionai/constellation-ui-kit';
import classes from '../components/hd.module.css';
import { usePageTitle } from '../lib/pageTitle';

/** The page for a path that the app does not have. It sets its own title (D4, D15). */
export function NotFound() {
  usePageTitle('Page not found');
  return (
    <EmptyState
      pt={72}
      icon={<IconCompassOff size={ICON_MD} stroke={ICON_STROKE} aria-hidden="true" />}
    >
      <EmptyState.Title order={1} className={classes.h1}>
        Page not found
      </EmptyState.Title>
      <EmptyState.Description>
        The page that you want does not exist. The link can be old, or the address can have an
        error.
      </EmptyState.Description>
      <EmptyState.Actions mt="sm">
        <Button
          component={Link}
          to="/tickets"
          variant="default"
          leftSection={<IconArrowLeft size={ICON_SM} stroke={ICON_STROKE} aria-hidden="true" />}
        >
          Go to the tickets
        </Button>
      </EmptyState.Actions>
    </EmptyState>
  );
}
