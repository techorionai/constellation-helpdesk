import { useState } from 'react';
import { ActionIcon, Anchor, Button, EmptyState, Menu, Text, VisuallyHidden } from '@mantine/core';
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
import { TableSkeleton } from '../components/TableSkeleton';
import { TeamDrawer } from '../components/TeamDrawer';
import { TeamFormModal } from '../components/TeamFormModal';
import { RelativeTime } from '../components/Time';
import { useListParams } from '../lib/paging';
import { SCOPE } from '../lib/scopes';
import { usePageTitle } from '../lib/pageTitle';

const SORT_TEXT = 'Teams in alphabetical order.';
/** The Spotlight action "New team" opens the page with this query value. */
export const NEW_TEAM_PARAM = 'new';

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
        <Anchor component="button" type="button" onClick={() => setSelected(team)}>
          {team.name}
        </Anchor>
      ),
    },
    {
      accessor: 'description',
      title: 'Description',
      render: (team) => team.description ?? '',
    },
    { accessor: 'memberCount', title: 'Members', noWrap: true },
    {
      accessor: 'updatedAt',
      title: 'Updated',
      noWrap: true,
      render: (team) => <RelativeTime value={team.updatedAt} />,
    },
    ...(canWrite
      ? [
          {
            accessor: 'actions',
            title: <VisuallyHidden>Actions</VisuallyHidden>,
            textAlign: 'right' as const,
            render: (team: Team) => (
              <Menu position="bottom-end" withinPortal>
                <Menu.Target>
                  <ActionIcon variant="subtle" aria-label={`Actions for team ${team.name}`}>
                    <IconDots size={ICON_SM} stroke={ICON_STROKE_SM} aria-hidden="true" />
                  </ActionIcon>
                </Menu.Target>
                <Menu.Dropdown>
                  <Menu.Item onClick={() => setModal({ kind: 'rename', team })}>Rename</Menu.Item>
                  <Menu.Item color="red" onClick={() => setModal({ kind: 'delete', team })}>
                    Delete team
                  </Menu.Item>
                </Menu.Dropdown>
              </Menu>
            ),
          },
        ]
      : []),
  ];

  let body;
  if (query.isPending) {
    body = <TableSkeleton label="Loading teams" />;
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
        <DataTable
          {...dataTableDefaults}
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
