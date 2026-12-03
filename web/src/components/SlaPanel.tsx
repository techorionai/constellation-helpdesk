import { Paper, Table, Title } from '@mantine/core';
import { slaTargetState, type TicketSla } from './sla';
import { useNow } from './useNow';

/** The SLA panel of the ticket page (D3). It shows nothing if the ticket has no `sla`. */
export function SlaPanel({ sla, now }: { sla: TicketSla | undefined; now?: number }) {
  const clock = useNow();
  if (!sla) return null;
  const at = now ?? clock;
  const rows = [
    { label: 'First response', state: slaTargetState(sla.firstResponse, at, 'first_response') },
    { label: 'Resolution', state: slaTargetState(sla.resolution, at, 'resolution') },
  ];
  return (
    <Paper withBorder p="sm" mb="lg" component="section" aria-labelledby="sla-heading">
      <Title order={2} size="h4" id="sla-heading" mb="xs">
        SLA
      </Title>
      <Table>
        <Table.Tbody>
          {rows.map((row) => (
            <Table.Tr key={row.label}>
              <Table.Th scope="row">{row.label}</Table.Th>
              <Table.Td>{row.state.text}</Table.Td>
              <Table.Td>{row.state.detail ?? ''}</Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
    </Paper>
  );
}
