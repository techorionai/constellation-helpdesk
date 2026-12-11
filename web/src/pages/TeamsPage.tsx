import { useState } from 'react';
import {
  ActionIcon,
  Anchor,
  Box,
  Button,
  Group,
  Menu,
  Text,
  VisuallyHidden,
} from '@mantine/core';
import { DataTable, type DataTableColumn } from 'mantine-datatable';
import { useSearchParams } from 'react-router';
import { IconDots, IconPlus, IconUsersGroup } from '@tabler/icons-react';
import {
  ICON_MD,
  ICON_SM,
  ICON_STROKE,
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
import { Bar, ListEmpty, skeletonRows, vary } from '../components/ui';
import { useListParams } from '../lib/paging';
import { SCOPE } from '../lib/scopes';
import { usePageTitle } from '../lib/pageTitle';
import classes from '../components/hd.module.css';

const SORT_TEXT = 'Teams in alphabetical order.';
/** The Spotlight action "New team" opens the page with this query value. */
export const NEW_TEAM_PARAM = 'new';

const NO_DESCRIPTION_TEXT = 'No description';

/** The width of the number column and of the time column (UD21). */
const WIDTH = { members: 110, changed: 150 };

const fromSm = (theme: { breakpoints: { sm: string } }) => `(min-width: ${theme.breakpoints.sm})`;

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
      render: (team) => (
        <Box miw={{ base: 150, sm: 220 }} maw={520}>
          <Anchor
            component="button"
            type="button"
            className={classes.rowTitle}
            size="sm"
            ta="left"
            onClick={() => setSelected(team)}
          >
            {team.name}
          </Anchor>
          <div className={classes.meta}>{team.description ?? NO_DESCRIPTION_TEXT}</div>
        </Box>
      ),
    },
    {
      accessor: 'memberCount',
      title: 'Members',
      width: WIDTH.members,
      noWrap: true,
      textAlign: 'right',
      render: (team) => (
        <Text size="sm" className={classes.num} c={team.memberCount === 0 ? 'dimmed' : undefined}>
          {team.memberCount}
        </Text>
      ),
    },
    {
      accessor: 'updatedAt',
      title: 'Changed',
      width: WIDTH.changed,
      noWrap: true,
      visibleMediaQuery: fromSm,
      render: (team) => (
        <Text size="sm" c="dimmed" component="span">
          <RelativeTime value={team.updatedAt} />
        </Text>
      ),
    },
    ...(canWrite
      ? [
          {
            accessor: 'actions',
            title: <VisuallyHidden>Actions</VisuallyHidden>,
            textAlign: 'right' as const,
            width: 56,
            render: (team: Team) => <TeamMenu team={team} onModal={setModal} />,
          },
        ]
      : []),
  ];

  let body;
  if (query.isPending) {
    body = <TeamsSkeleton canWrite={canWrite} />;
  } else if (query.isError && isInvalidPageToken(query.error)) {
    body = (
      <Box p="md">
        <InvalidPageAlert problem={query.error} list={list} />
      </Box>
    );
  } else if (query.isError) {
    body = (
      <Box p="md">
        <LoadError problem={query.error} onRetry={() => void query.refetch()} />
      </Box>
    );
  } else if (query.data.items.length === 0 && paging.pageToken === undefined) {
    body = (
      <ListEmpty
        icon={<IconUsersGroup size={ICON_MD} stroke={ICON_STROKE} aria-hidden="true" />}
        title="No teams"
        text="Create a team to group the people who work on tickets."
        action={
          <ScopeGate scope={SCOPE.teamWrite}>
            <NewTeamButton onClick={() => setModal({ kind: 'new' })} />
          </ScopeGate>
        }
      />
    );
  } else {
    body = (
      <>
        <DataTable
          {...dataTableDefaults}
          withTableBorder={false}
          borderRadius={0}
          minHeight={0}
          aria-label="Teams"
          columns={columns}
          records={query.data.items}
          fetching={query.isPlaceholderData}
        />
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
      <div className={classes.listCard}>{body}</div>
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
      leftSection={<IconPlus size={ICON_SM} stroke={ICON_STROKE} aria-hidden="true" />}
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
        <ActionIcon variant="subtle" color="gray" aria-label={`Actions for ${team.name}`}>
          <IconDots size={ICON_MD} stroke={ICON_STROKE} aria-hidden="true" />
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

/** The first load of the list: the real column header row and 6 skeleton rows (UD21). */
function TeamsSkeleton({ canWrite }: { canWrite: boolean }) {
  return (
    <div role="status" aria-label="Loading teams">
      <DataTable
        {...dataTableDefaults}
        withTableBorder={false}
        borderRadius={0}
        minHeight={0}
        highlightOnHover={false}
        aria-hidden="true"
        records={skeletonRows(6)}
        columns={[
          {
            accessor: 'name',
            title: 'Name',
            render: (r) => (
              <Box miw={{ base: 150, sm: 220 }}>
                <Bar w={vary(r.i, 40)} h={12} lh={21} />
                <Bar w={vary(r.i, 70)} h={8} lh={21} />
              </Box>
            ),
          },
          {
            accessor: 'members',
            title: 'Members',
            textAlign: 'right',
            width: WIDTH.members,
            render: () => (
              <Group justify="flex-end">
                <Bar w={18} />
              </Group>
            ),
          },
          {
            accessor: 'changed',
            title: 'Changed',
            width: WIDTH.changed,
            visibleMediaQuery: fromSm,
            render: () => <Bar w={84} />,
          },
          ...(canWrite
            ? [
                {
                  accessor: 'actions',
                  title: <VisuallyHidden>Actions</VisuallyHidden>,
                  width: 56,
                  render: () => <Bar w={28} h={28} lh={28} />,
                },
              ]
            : []),
        ]}
      />
    </div>
  );
}
