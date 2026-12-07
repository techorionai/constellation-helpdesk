import { useEffect, useRef } from 'react';
import { Anchor, Box, Button, Center, Stack, Text, Title } from '@mantine/core';
import { useAuth } from '@techorionai/constellation-ui-kit';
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
    <Box component="main">
      <Center py="xl" px="md">
        <Stack align="center" gap="xs">
          <Title order={1} ref={heading} tabIndex={-1}>
            {TITLE}
          </Title>
          <Text ta="center">{NO_ROLE_TEXT}</Text>
          <Text ta="center">After the admin gives you a role, select Try again.</Text>
          {description ? <Text c="dimmed" ta="center">{`Details: ${description}`}</Text> : null}
          <Button onClick={() => void login('/tickets')}>Try again</Button>
          <Text ta="center">For more help, see the section "Sign in" of the user guide.</Text>
          <Anchor href={`${issuer.replace(/\/+$/, '')}/login/done`}>See your account</Anchor>
        </Stack>
      </Center>
    </Box>
  );
}
