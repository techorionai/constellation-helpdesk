import { useState } from 'react';
import {
  ActionIcon,
  Anchor,
  Box,
  Button,
  Card,
  EmptyState,
  Group,
  Menu,
  Skeleton,
  Stack,
  Text,
  VisuallyHidden,
} from '@mantine/core';
import { DataTable, type DataTableColumn } from 'mantine-datatable';
import { useSearchParams } from 'react-router';
import { IconDots, IconPlus, IconUsersGroup } from '@tabler/icons-react';
import {
  ICON_SM,
  ICON_STROKE_LG,
  ICON_STROKE_SM,
  ICON_XL,
  PageHeader,
  ScopeGate,
  dataTableDefaults,
  useAuth,
} from '@techorionai/constellation-ui-kit';
import { useTeams, type Team } from '../api/teams';
import { DeleteTeamModal } from '../components/DeleteTeamModal';
import { InvalidPageAlert, ListPager, isInvalidPageToken } from '../components/ListPager';
import { LoadError } from '../components/messages';
import { TeamDrawer } from '../components/TeamDrawer';
import { TeamFormModal } from '../components/TeamFormModal';
import { RelativeTime } from '../components/Time';
import { useListParams } from '../lib/paging';
import { SCOPE } from '../lib/scopes';
import { usePageTitle } from '../lib/pageTitle';
import classes from './TicketListPage.module.css';

const SORT_TEXT = 'Teams in alphabetical order.';
/** The Spotlight action "New team" opens the page with this query value. */
export const NEW_TEAM_PARAM = 'new';

const NO_DESCRIPTION_TEXT = 'No description';

/** The text of the member count: "No members", "1 member", or "3 members" (D17). */
export function memberCountText(count: number): string {
  if (count === 0) return 'No members';
  return count === 1 ? '1 member' : `${count} members`;
}

type Modal = { kind: 'new' } | { kind: 'rename'; team: Team } | { kind: 'delete'; team: Team };

/** The teams page at /teams. The page size and the page are in the URL. */
export function TeamsPage() {
  usePageTitle('Teams');
  const list = useListParams();
  const { paging } = list;
  const canWrite = useAuth().hasScope(SCOPE.teamWrite);
  const [search, setSearch] = useSearchParams();
  const [modal, setModal] = useState<Modal | null>(
    canWrite && search.get(NEW_TEAM_PARAM) === 'true' ? { kind: 'new' } : null,
  );
  const [selected, setSelected] = useState<Team | null>(null);
  const query = useTeams({
    pageSize: paging.pageSize,
    ...(paging.pageToken ? { pageToken: paging.pageToken } : {}),
  });

  function closeModal() {
    setModal(null);
    if (search.has(NEW_TEAM_PARAM)) {
      const next = new URLSearchParams(search);
      next.delete(NEW_TEAM_PARAM);
      setSearch(next, { replace: true });
    }
  }

  const columns: DataTableColumn<Team>[] = [
    {
      accessor: 'name',
      title: 'Name',
      cellsClassName: classes.subjectCell,
      render: (team) => (
        <Anchor component="button" type="button" onClick={() => setSelected(team)}>
          {team.name}
        </Anchor>
      ),
    },
    {
      accessor: 'description',
      title: 'Description',
      render: (team) =>
        team.description ?? (
          <Text size="sm" c="dimmed">
            {NO_DESCRIPTION_TEXT}
          </Text>
        ),
    },
    { accessor: 'memberCount', title: 'Members', noWrap: true, textAlign: 'right' },
    {
      accessor: 'updatedAt',
      title: 'Changed',
      noWrap: true,
      render: (team) => <RelativeTime value={team.updatedAt} />,
    },
    ...(canWrite
      ? [
          {
            accessor: 'actions',
            title: <VisuallyHidden>Actions</VisuallyHidden>,
            textAlign: 'right' as const,
            render: (team: Team) => <TeamMenu team={team} onModal={setModal} />,
          },
        ]
      : []),
  ];

  let body;
  if (query.isPending) {
    body = <TeamsSkeleton />;
  } else if (query.isError && isInvalidPageToken(query.error)) {
    body = <InvalidPageAlert problem={query.error} list={list} />;
  } else if (query.isError) {
    body = <LoadError problem={query.error} onRetry={() => void query.refetch()} />;
  } else if (query.data.items.length === 0 && paging.pageToken === undefined) {
    body = (
      <EmptyState icon={<IconUsersGroup size={ICON_XL} stroke={ICON_STROKE_LG} />}>
        <EmptyState.Title order={2}>No teams</EmptyState.Title>
        <EmptyState.Description>
          Create a team to group the people who work on tickets.
        </EmptyState.Description>
        <ScopeGate scope={SCOPE.teamWrite}>
          <EmptyState.Actions>
            <NewTeamButton onClick={() => setModal({ kind: 'new' })} />
          </EmptyState.Actions>
        </ScopeGate>
      </EmptyState>
    );
  } else {
    body = (
      <>
        <Box visibleFrom="sm">
          <DataTable
            {...dataTableDefaults}
            aria-label="Teams"
            columns={columns}
            records={query.data.items}
            fetching={query.isPlaceholderData}
          />
        </Box>
        <Stack
          component="ul"
          gap="sm"
          m={0}
          p={0}
          hiddenFrom="sm"
          aria-label="Teams"
          className={classes.cards}
        >
          {query.data.items.map((team) => (
            <TeamCard
              key={team.id}
              team={team}
              canWrite={canWrite}
              onSelect={setSelected}
              onModal={setModal}
            />
          ))}
        </Stack>
        <ListPager
          list={list}
          nextPageToken={query.data.nextPageToken}
          loading={query.isPlaceholderData}
          label="teams"
          count={query.data.items.length}
        />
      </>
    );
  }

  return (
    <>
      <PageHeader
        title="Teams"
        description={SORT_TEXT}
        actions={
          <ScopeGate scope={SCOPE.teamWrite}>
            <NewTeamButton onClick={() => setModal({ kind: 'new' })} />
          </ScopeGate>
        }
      />
      {canWrite ? null : <Text mb="sm">Your role can only read the teams.</Text>}
      {body}
      {selected ? <TeamDrawer team={selected} onClose={() => setSelected(null)} /> : null}
      {modal?.kind === 'new' ? <TeamFormModal onClose={closeModal} /> : null}
      {modal?.kind === 'rename' ? <TeamFormModal team={modal.team} onClose={closeModal} /> : null}
      {modal?.kind === 'delete' ? <DeleteTeamModal team={modal.team} onClose={closeModal} /> : null}
    </>
  );
}

function NewTeamButton({ onClick }: { onClick: () => void }) {
  return (
    <Button
      onClick={onClick}
      leftSection={<IconPlus size={ICON_SM} stroke={ICON_STROKE_SM} aria-hidden="true" />}
    >
      New team
    </Button>
  );
}

/** The actions menu of a team: "Rename" and "Delete team". */
function TeamMenu({ team, onModal }: { team: Team; onModal: (modal: Modal) => void }) {
  return (
    <Menu position="bottom-end" withinPortal>
      <Menu.Target>
        <ActionIcon variant="subtle" aria-label={`Actions for team ${team.name}`}>
          <IconDots size={ICON_SM} stroke={ICON_STROKE_SM} aria-hidden="true" />
        </ActionIcon>
      </Menu.Target>
      <Menu.Dropdown>
        <Menu.Item onClick={() => onModal({ kind: 'rename', team })}>Rename</Menu.Item>
        <Menu.Item color="red" onClick={() => onModal({ kind: 'delete', team })}>
          Delete team
        </Menu.Item>
      </Menu.Dropdown>
    </Menu>
  );
}

/** A team below `sm`: the name, the member count, the description, and the menu (D17). */
function TeamCard({
  team,
  canWrite,
  onSelect,
  onModal,
}: {
  team: Team;
  canWrite: boolean;
  onSelect: (team: Team) => void;
  onModal: (modal: Modal) => void;
}) {
  return (
    <Card withBorder padding="sm" component="li" className={classes.card}>
      <Stack gap="xs">
        <Group justify="space-between" wrap="nowrap" align="flex-start">
          <Anchor
            component="button"
            type="button"
            ta="left"
            className={classes.cardLink}
            onClick={() => onSelect(team)}
          >
            {team.name}
          </Anchor>
          {canWrite ? <TeamMenu team={team} onModal={onModal} /> : null}
        </Group>
        <Text size="sm">{memberCountText(team.memberCount)}</Text>
        <Text size="sm" c={team.description ? undefined : 'dimmed'} className={classes.cardText}>
          {team.description ?? NO_DESCRIPTION_TEXT}
        </Text>
      </Stack>
    </Card>
  );
}

/** The first load of the list: bars for the table, or cards below `sm` (guideline 8.3). */
function TeamsSkeleton() {
  return (
    <div role="status" aria-label="Loading teams">
      <Stack gap="xs" visibleFrom="sm">
        {Array.from({ length: 5 }, (_, index) => (
          <Skeleton key={index} h="xl" />
        ))}
      </Stack>
      <Stack gap="sm" hiddenFrom="sm">
        {Array.from({ length: 4 }, (_, index) => (
          <Skeleton key={index} h="6rem" />
        ))}
      </Stack>
    </div>
  );
}
