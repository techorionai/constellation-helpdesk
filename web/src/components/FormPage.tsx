import type { ReactNode } from 'react';
import { Anchor, Box, Breadcrumbs, Button, Stack, Text } from '@mantine/core';
import { IconChevronRight } from '@tabler/icons-react';
import { Link, useNavigate } from 'react-router';
import { ICON_STROKE, ICON_XS, PageHeader } from '@techorionai/constellation-ui-kit';
import { askLeave } from '../forms/useUnsavedChangesGuard';
import classes from './hd.module.css';

/**
 * The settings form pattern (UD19): the breadcrumb, a description line, one panel with the
 * fields, and an action row at the end. The page column is 640 px or less. "Cancel" goes back to
 * the list. A changed form asks first with "Leave page" and "Stay on page" (D18).
 */
export function FormPage({
  parent,
  parentPath,
  title,
  description,
  submitLabel,
  loading,
  dirty,
  onSubmit,
  children,
}: {
  parent: string;
  parentPath: string;
  title: string;
  description: string;
  submitLabel: string;
  loading: boolean;
  /** Reads the state of the form at the time of the click on "Cancel". */
  dirty: () => boolean;
  onSubmit: (event: React.FormEvent<HTMLFormElement>) => void;
  children: ReactNode;
}) {
  const navigate = useNavigate();
  return (
    <Box maw={640}>
      <PageHeader
        title={title}
        description={description}
        breadcrumbs={
          <Breadcrumbs
            separator={<IconChevronRight size={ICON_XS} stroke={ICON_STROKE} aria-hidden="true" />}
            separatorMargin={6}
          >
            <Anchor component={Link} to={parentPath} size="sm">
              {parent}
            </Anchor>
            <Text size="sm" c="dimmed">
              {title}
            </Text>
          </Breadcrumbs>
        }
      />
      <form onSubmit={onSubmit} noValidate aria-label={title} className={classes.panel}>
        <Stack gap="md" p="lg">
          {children}
        </Stack>
        <div className={classes.formActions}>
          <Button
            variant="default"
            onClick={() => {
              if (dirty()) askLeave(() => navigate(parentPath));
              else navigate(parentPath);
            }}
          >
            Cancel
          </Button>
          <Button type="submit" loading={loading}>
            {submitLabel}
          </Button>
        </div>
      </form>
    </Box>
  );
}
