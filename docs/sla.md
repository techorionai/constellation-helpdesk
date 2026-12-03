# SLA timers

The helpdesk has two SLA timers for each ticket: the first response and the resolution. A policy for each priority gives the targets. A worker marks a target that is late and writes the event `helpdesk.sla.breached`. The contract gives the models of the policies and of the timers. This page gives the rules that the service follows.

## Limits

- The timers count calendar time. There are no business hours.
- The first response is the first reply of an agent to the ticket. The resolution is the first change of the ticket to `resolved` or `closed`. A later reply or a later resolution has no timer.
- A change of a policy does not change a ticket that exists. It applies to new tickets and to later priority changes of tickets with timers.
- A breach is final. The service has no escalation action on a breach.

## The policies

The table `sla_policies` has one row for each priority. A row has the target of the first response and the target of the resolution, in minutes (1 to 525600). A target that has no value has no timer. The migration `0005_sla` adds these default policies:

| Priority | First response | Resolution |
| -------- | -------------- | ---------- |
| `urgent` | 60 minutes | 480 minutes |
| `high` | 240 minutes | 1440 minutes |
| `normal` | 480 minutes | 4320 minutes |
| `low` | 1440 minutes | 10080 minutes |

`SlaPolicies_list` and the tool `list_sla_policies` give the 4 policies in the order `urgent`, `high`, `normal`, `low`. `SlaPolicies_update` and the tool `update_sla_policy` replace the policy of one priority. A target that is not in the request has no timer after the change. The permission `helpdesk:sla_policy:write` is only in the role `admin`.

## The timer rules

- **New ticket.** A new ticket reads the policy of its priority in the create transaction. The ticket gets `sla_tracked = true`. The due time is the creation time plus the target. This applies to the API, to the MCP tools, and to the inbound email path. A ticket from before the release has `sla_tracked = false`, so it has no timer. A ticket that the previous version creates during a rolling update has no timer too.
- **First response.** A reply sets `first_responded_at` if the ticket has a timer, has no first response, and has no resolution. The time is the time of the reply command, not of the delivery. A change to `resolved` or `closed` before the first reply stops the timer. `stoppedAt` is the resolution time. A later reply does not complete a stopped target.
- **Resolution.** The first change to `resolved` or `closed` sets `resolved_at`. A ticket that opens again keeps `resolved_at` and gets no new timer.
- **Pause.** The resolution timer pauses while the status is `pending`. A change to `pending` sets `sla_paused_at`. A change to another status adds the length of the pause to `sla_paused_seconds` and moves `resolution_due_at` later by the same time. The end of a pause does not read the policy. The first response timer does not pause. If the resolution is due when the ticket changes to `pending`, the target breaches at once and does not pause.
- **Priority change.** A change of the priority of a ticket with timers reads the new policy. It applies to each target that is not complete, not stopped, and not breached. A policy with no target removes the timer. A policy with a target sets the due time to the creation time plus the new target (plus the paused time for the resolution). This also starts a target that the ticket did not have. A due time that is not later than now breaches the target at once. A paused resolution cannot breach. In one update, the status change acts first and the priority change acts second.
- **Breach marking.** A command that completes, stops, or pauses a target after its due time also marks the breach in its own transaction and writes the event. This applies to a reply, to a change to `resolved` or `closed`, to a change to `pending`, and to a priority change. The column `*_breached_at` stops a second event.

## The SLA worker

The worker claims the due targets with `SELECT ... FOR UPDATE SKIP LOCKED` in batches of `HELPDESK_SLA__BATCH_SIZE` rows. It runs each `HELPDESK_SLA__POLL_INTERVAL`. More instances can run, and each target gets one mark and one event. A first response target is due if its due time is not later than now, the ticket has no first response, no resolution, and no mark, the status is not `resolved` or `closed`, and no `agent_reply` of the ticket exists. The last check keeps a ticket that the previous version replied to from a false breach during a rolling update. A resolution target is due if its due time is not later than now, the ticket has no resolution, no pause, and no mark, and the status is not `pending`, `resolved`, or `closed`. For each due target, the worker sets the mark, writes the event `helpdesk.sla.breached`, and counts the metric. The marks and the events of one batch are in one transaction.

The breach marking and the pause bookkeeping write no audit entry. A breach is a state of the time, and not a change by a principal. The event has the service actor. A log record has the ticket ID and the target. The record has no text of the customer.

## The API

`Ticket.sla` has `firstResponse` and `resolution`. A target has `dueAt`, `completedAt`, `stoppedAt`, `breached`, `paused`, and `pausedAt`. While the resolution pauses, `dueAt` is the due time from before the pause. A target with no due time is not present. `sla` is not present if the ticket has no target. The filter `slaBreached` of `Tickets_list` and of `list_tickets` returns the tickets with a breached target (`true`) or with no breached target (`false`). A page token has the value of the filter.

A reply has `authorType` (`user`, `agent`, `service`, or `workflow`) and `actId`. `authorType` is `agent` if the principal is an agent or if an agent acts for the user. Else it is the type of the principal. `actId` is the `sub` of the agent that acts. A reply from before the release has neither field.

## Web tickets

A ticket that the web form creates gets the timers of the policy `normal` at the create, in the same transaction. `sla_tracked` is `true`, and the due times count from `created_at`. A priority change or a first reply then works as for an API ticket or an email ticket. The metrics of the SLA data have the `channel` value `web` for such a ticket.

## Metrics

| Metric | Type | Attributes |
| ------ | ---- | ---------- |
| `constellation.helpdesk.tickets.first_response_time` | Histogram, unit `s` | `priority`, `channel` (the channel of the ticket), `author_type` |
| `constellation.helpdesk.tickets.resolution_time` | Histogram, unit `s` | `priority`, `channel` |
| `constellation.helpdesk.sla.breaches` | Counter | `target`, `priority` |

The histograms record the time from `created_at` and do not subtract a pause. They have the bucket limits 60, 300, 900, 1800, 3600, 7200, 14400, 28800, 86400, 172800, 259200, and 604800 seconds. The counters `tickets.created` and `replies.created` give the other business metrics. `replies.created` has the attribute `author_type` (`unknown` for a principal that has no known type).
