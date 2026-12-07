// The scopes of the permission manifest (`api/openapi/helpdesk-manifest.json`). Pages give these
// constants to `ScopeGate` or `hasScope`. Pages do not compare scope strings (guideline 13.2).

export const SCOPE = {
  ticketRead: 'helpdesk:ticket:read',
  ticketWrite: 'helpdesk:ticket:write',
  ticketReply: 'helpdesk:ticket:reply',
  customerRead: 'helpdesk:customer:read',
  customerWrite: 'helpdesk:customer:write',
  slaPolicyWrite: 'helpdesk:sla_policy:write',
  teamWrite: 'helpdesk:team:write',
} as const;
