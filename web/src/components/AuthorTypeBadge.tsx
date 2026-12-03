import { Badge } from '@mantine/core';

const LABELS: Record<string, string> = {
  agent: 'Agent',
  user: 'Person',
  service: 'Service',
  workflow: 'Workflow',
};

/**
 * The author type badge of a reply (D4). A reply with `actId` shows "Agent for a person". An
 * unknown value or no value shows no badge.
 */
export function AuthorTypeBadge({
  authorType,
  actId,
}: {
  authorType: string | undefined;
  actId?: string | undefined;
}) {
  if (authorType === undefined) return null;
  const label = Object.hasOwn(LABELS, authorType) ? LABELS[authorType] : undefined;
  if (label === undefined) return null;
  const text = authorType === 'agent' && actId !== undefined ? 'Agent for a person' : label;
  return (
    <Badge variant="outline" color="grape">
      {text}
    </Badge>
  );
}
