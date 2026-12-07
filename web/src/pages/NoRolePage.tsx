import { useEffect, useRef } from 'react';
import { Anchor, Box, Button, Center, Group, Stack, Text, Title } from '@mantine/core';
import { useAuth } from '@techorionai/constellation-ui-kit';
import { NO_ROLE_TEXT } from '../components/messages';
import { USER_GUIDE_SIGN_IN_URL } from '../lib/docs';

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
  useEffect(() => {
    document.title = `${TITLE} - Helpdesk`;
    heading.current?.focus();
  }, []);
  return (
    <Box component="main">
      <Center py="xl">
        <Stack align="center" gap="xs">
          <Title order={1} ref={heading} tabIndex={-1}>
            {TITLE}
          </Title>
          <Text>{NO_ROLE_TEXT}</Text>
          <Text>After the admin gives you a role, select Try again.</Text>
          {description ? <Text c="dimmed">{`Details: ${description}`}</Text> : null}
          <Button onClick={() => void login('/tickets')}>Try again</Button>
          <Group gap="md">
            <Anchor href={USER_GUIDE_SIGN_IN_URL} target="_blank" rel="noopener noreferrer">
              Read the user guide
            </Anchor>
            <Anchor
              href={`${issuer.replace(/\/+$/, '')}/login/done`}
              target="_blank"
              rel="noopener noreferrer"
            >
              See your account
            </Anchor>
          </Group>
        </Stack>
      </Center>
    </Box>
  );
}
