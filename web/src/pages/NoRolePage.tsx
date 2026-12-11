import { useEffect, useRef } from 'react';
import { Anchor, Box, Button, Group, Stack, Text, ThemeIcon, Title } from '@mantine/core';
import { IconLock } from '@tabler/icons-react';
import { ICON_STROKE, useAuth } from '@techorionai/constellation-ui-kit';
import classes from '../components/hd.module.css';
import { BrandMark } from '../components/ui';
import { NO_ROLE_TEXT } from '../components/messages';
import { usePageTitle } from '../lib/pageTitle';

const TITLE = 'No help desk role';

/**
 * The page for a user with no help desk role. Identity answers the login with `invalid_scope`
 * when the user has no permission of the app. The page replaces the app shell (decision 2).
 */
export function NoRolePage({
  issuer,
  description,
}: {
  issuer: string;
  description?: string | undefined;
}) {
  const { login } = useAuth();
  const heading = useRef<HTMLHeadingElement>(null);
  usePageTitle(TITLE);
  useEffect(() => {
    heading.current?.focus();
  }, []);
  return (
    <Box component="main" className={classes.public}>
      <div className={classes.publicColumn}>
        <BrandMark />
        <Box className={classes.panel} p="xl">
          <Stack gap="sm" align="flex-start">
            <ThemeIcon variant="light" color="gray" size={40} radius="md" aria-hidden="true">
              <IconLock size={22} stroke={ICON_STROKE} />
            </ThemeIcon>
            <Title order={1} ref={heading} tabIndex={-1}>
              {TITLE}
            </Title>
            <Text size="sm">{NO_ROLE_TEXT}</Text>
            <Text size="sm">After the admin gives you a role, select Try again.</Text>
            {description ? (
              <Text size="xs" c="dimmed">{`Details: ${description}`}</Text>
            ) : null}
            <Group gap="md" mt="xs">
              <Button onClick={() => void login('/tickets')}>Try again</Button>
              <Anchor href={`${issuer.replace(/\/+$/, '')}/login/done`} size="sm">
                See your account
              </Anchor>
            </Group>
          </Stack>
        </Box>
        <Text size="xs" c="dimmed" mt="md">
          For more help, see the section "Sign in" of the user guide.
        </Text>
      </div>
    </Box>
  );
}
