import { Group, Text, Tooltip } from '@mantine/core';
import { PersonAvatar, PersonLabel, useAuth } from '@techorionai/constellation-ui-kit';

/**
 * The type of a principal. A client must accept an unknown value (contract D9a), so an unknown
 * type shows as `user`.
 */
export function principalType(type: string | undefined): 'user' | 'agent' {
  return type === 'agent' ? 'agent' : 'user';
}

const SHORT_ID_LENGTH = 8;
const WORDS = { user: 'User', agent: 'Agent' } as const;

/** The text of a principal with no name, for example "User 1a2b3c4d". */
export function principalText(id: string, type: string | undefined): string {
  return `${WORDS[principalType(type)]} ${id.slice(0, SHORT_ID_LENGTH)}`;
}

/**
 * The text of a principal for the options of a `Select`. The current user has the name and
 * "(you)". Another principal has the type and a short ID (gap G10 has the names).
 */
export function principalName(
  id: string,
  type: string | undefined,
  user: { sub: string; name?: string | undefined } | null,
): string {
  return user && user.sub === id ? `${user.name ?? 'You'} (you)` : principalText(id, type);
}

/**
 * The text of the `Person` label for a principal: the name of the current user, or the type and
 * a short ID. A button name and a notification use it, so they match the label (D6, D19).
 */
export function personText(
  id: string,
  type: string | undefined,
  user: { sub: string; name?: string | undefined } | null,
): string {
  return user && user.sub === id && user.name ? user.name : principalText(id, type);
}

/**
 * A principal of a team or an assignment, with the kit `PersonLabel` (D13). The label shows the
 * name only for the current user. For other principals it shows the type and a short ID, and a
 * tooltip with the full ID. `suffix` follows the text, for example "(not a member)".
 */
export function Person({
  id,
  type,
  size = 'md',
  suffix,
}: {
  id: string;
  type: string | undefined;
  size?: 'sm' | 'md';
  suffix?: string;
}) {
  const { user } = useAuth();
  const name = user && user.sub === id ? user.name : undefined;
  const kind = principalType(type);
  if (suffix === undefined) {
    return <PersonLabel id={id} type={kind} size={size} {...(name ? { name } : {})} />;
  }
  const text = `${name ?? principalText(id, type)} ${suffix}`;
  return (
    <Group component="span" gap="xs" wrap="nowrap" display="inline-flex">
      <PersonAvatar type={kind} size={size} {...(name ? { name } : {})} />
      <Tooltip label={id} disabled={name !== undefined}>
        <Text component="span" size={size === 'sm' ? 'sm' : 'md'}>
          {text}
        </Text>
      </Tooltip>
    </Group>
  );
}
