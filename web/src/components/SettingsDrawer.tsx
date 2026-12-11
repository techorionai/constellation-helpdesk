import type { ReactNode } from 'react';
import { Drawer, Text } from '@mantine/core';
import classes from './hd.module.css';

/**
 * The drawer frame of the settings pages (UD23): 20 px padding, a divider below the title, and a
 * footer with a line across the full width. The drawer is 480 px from the right, and full width
 * below `sm`. The kit `Paper` default also pads the content of a `Drawer`, so a class sets the
 * content padding to 0 (observation O6).
 */
export function SettingsDrawer({
  title,
  onClose,
  footer,
  children,
}: {
  title: string;
  onClose: () => void;
  footer?: ReactNode;
  children: ReactNode;
}) {
  return (
    <Drawer
      opened
      onClose={onClose}
      position="right"
      size="min(480px, 100vw)"
      padding="lg"
      closeButtonProps={{ 'aria-label': 'Close' }}
      attributes={{ header: { role: 'presentation' } }}
      title={
        <Text component="span" size="lg" fw={600}>
          {title}
        </Text>
      }
      classNames={{
        content: classes.drawerPanel,
        header: classes.drawerHeader,
        body: classes.drawerBody,
      }}
    >
      <div className={classes.drawerContent}>{children}</div>
      {footer ? <div className={classes.drawerFooter}>{footer}</div> : null}
    </Drawer>
  );
}
