export interface paths {
    "/v1/customers": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description List the customers. The order is `createdAt` descending, then `id` descending.
         *     The page token is opaque. A token of another operation or with other filters gives 400 `invalid_page_token`.
         *     There is no filter. To find a customer by email address, use `Customers_lookup`.
         *     Each response, also an error response, has `Cache-Control: no-store` and `Pragma: no-cache`.
         *     Error code of `ServiceUnavailable`: `unavailable`. It has `Retry-After` when the database is not available.
         */
        get: operations["Customers_list"];
        put?: never;
        /**
         * @description Create a customer. The service writes the event `helpdesk.customer.created`.
         *     Error code of `Conflict`: `customer_email_taken`. Two customers cannot have the same email address, with no case.
         *     Error code of `UnprocessableContent`: `validation_failed`. The response lists the fields that are not valid.
         *     Each response, also an error response, has `Cache-Control: no-store` and `Pragma: no-cache`.
         *     Error code of `ServiceUnavailable`: `unavailable`. It has `Retry-After` when the database is not available.
         */
        post: operations["Customers_create"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/customers/{customerId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description Get one customer. Error code of `NotFound`: `customer_not_found`.
         *     Each response, also an error response, has `Cache-Control: no-store` and `Pragma: no-cache`.
         *     Error code of `ServiceUnavailable`: `unavailable`. It has `Retry-After` when the database is not available.
         */
        get: operations["Customers_get"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        /**
         * @description Change a customer. A field that is not in the body does not change. The service cannot delete the phone number.
         *     A body with no field gives 400 `empty_update`.
         *     An update with no real change returns 200 with the current customer. It writes no event and no audit entry.
         *     A real change writes the event `helpdesk.customer.updated`.
         *     Error code of `NotFound`: `customer_not_found`. Error code of `Conflict`: `customer_email_taken`.
         *     Error code of `UnprocessableContent`: `validation_failed`.
         *     Each response, also an error response, has `Cache-Control: no-store` and `Pragma: no-cache`.
         *     Error code of `ServiceUnavailable`: `unavailable`. It has `Retry-After` when the database is not available.
         */
        patch: operations["Customers_update"];
        trace?: never;
    };
    "/v1/customers:lookup": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Find the one customer with an email address. The address is in the body and not in the URL, because logs and traces keep a URL.
         *     The match is exact and has no case. The operation does not change data. It needs `helpdesk:customer:read`.
         *     Error code of `NotFound`: `customer_not_found`.
         *     The response has `Cache-Control: no-store` and `Pragma: no-cache`. This is also true for the error responses.
         *     Error code of `ServiceUnavailable`: `unavailable`. It has `Retry-After` when the database is not available.
         */
        post: operations["Customers_lookup"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/public/web-form/challenges": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Make a new proof-of-work challenge for the web form. The format is the ALTCHA format.
         *     The operation has no platform token. Each call gives a new challenge. The salt has the expiry time of the challenge.
         *     The helpdesk sends the algorithm `SHA-256` in this release. A client must accept an unknown algorithm, and shows an error if it cannot compute it.
         *     The service can answer a CORS preflight request. It answers only for the origins that the operator allows, and with no credentials.
         *     Error code of `NotFound`: `web_form_disabled`. Error code of `TooManyRequests`: `rate_limited`, with `Retry-After`.
         *     The limit of the 429 is for each client IP address. The client IP address is the connection peer address.
         *     The service uses a forwarded header, for example `X-Forwarded-For`, only from proxies that the operator configures.
         *     Each response, also an error response, has `Cache-Control: no-store` and `Pragma: no-cache`.
         *     Error code of `ServiceUnavailable`: `unavailable`. It has `Retry-After` when the database is not available.
         */
        post: operations["WebForm_createChallenge"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/public/web-form/submissions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Send a request from the public web form. The service makes a ticket with the channel `web`.
         *     The operation has no platform token. The response is 202 with no body. It has no ticket number.
         *     The service does the checks in this order: (1) The web form is on, else 404 `web_form_disabled`.
         *     (2) The body size, a maximum of 64 KiB, else 413 `content_too_large`. (3) The rate limit for each client IP address, else 429 `rate_limited`.
         *     The client IP address is the connection peer address. The service uses a forwarded header, for example `X-Forwarded-For`, only from proxies that the operator configures.
         *     (4) The media type `application/json`, else 415. (5) The decode and the schema, else 422 `validation_failed`.
         *     (6) The proof, else 422 `invalid_proof`. This also applies to an expired challenge and to a challenge of an earlier request. The problem does not say which.
         *     (7) The hidden field `website`. A value gives 202 with no ticket, no audit entry, and no event. The response is the same as for a valid request.
         *     (8) The limits for each email address and for all web tickets, else 429 `rate_limited`. Then the service makes the ticket.
         *     The email address is not verified. A person can type any address. The message has the kind `customer_web` and `senderVerified` `false`. A client must show a warning.
         *     A reply email to a `web` ticket does not copy the submitted `subject`. The service uses a fixed subject. The agent client shows a warning that the address is not verified.
         *     A new ticket writes the events `helpdesk.customer.created` (only for a new customer), `helpdesk.ticket.created`, and `helpdesk.message.received` (`channel` `web`, `ticketCreated` `true`). The event actor is the service actor.
         *     It writes the audit entries `helpdesk:customer:create` (only for a new customer) and `helpdesk:ticket:create`. The audit actor is `system`. The details are `channel` `web` and `messageId`.
         *     The service can answer a CORS preflight request. It answers only for the origins that the operator allows, and with no credentials.
         *     A 429 has `Retry-After`. The problem does not give the limit or the key.
         *     Each response, also an error response, has `Cache-Control: no-store` and `Pragma: no-cache`.
         *     Error code of `ServiceUnavailable`: `unavailable`. It has `Retry-After` when the database is not available.
         */
        post: operations["WebForm_submit"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/sla-policies": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description List the 4 SLA policies. The order is `urgent`, `high`, `normal`, `low`.
         *     Each response, also an error response, has `Cache-Control: no-store` and `Pragma: no-cache`.
         *     Error code of `ServiceUnavailable`: `unavailable`. It has `Retry-After` when the database is not available.
         */
        get: operations["SlaPolicies_list"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/sla-policies/{priority}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * @description Replace the SLA policy of one priority. A target that is not in the body has no timer after the change.
         *     A change of a policy applies only to new tickets and to later priority changes.
         *     An update with no real change returns 200 with the current policy. It writes no event and no audit entry.
         *     The service writes the event `helpdesk.sla_policy.updated` and the audit action `helpdesk:sla_policy:update`.
         *     Error code of `NotFound`: `sla_policy_not_found` for a priority that is not valid. Error code of `UnprocessableContent`: `validation_failed`.
         *     Each response, also an error response, has `Cache-Control: no-store` and `Pragma: no-cache`.
         *     Error code of `ServiceUnavailable`: `unavailable`. It has `Retry-After` when the database is not available.
         */
        put: operations["SlaPolicies_update"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/teams": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description List the teams. The order is `name` in lowercase, compared by Unicode code point, then `id`.
         *     The page token is opaque. A token of another operation gives 400 `invalid_page_token`.
         *     Each response, also an error response, has `Cache-Control: no-store` and `Pragma: no-cache`.
         *     Error code of `ServiceUnavailable`: `unavailable`. It has `Retry-After` when the database is not available.
         */
        get: operations["Teams_list"];
        put?: never;
        /**
         * @description Create a team. The name is unique. The service ignores case when it compares names.
         *     The service writes the audit action `helpdesk:team:create`.
         *     Error code of `Conflict`: `team_name_taken`. Error code of `UnprocessableContent`: `validation_failed`.
         *     Each response, also an error response, has `Cache-Control: no-store` and `Pragma: no-cache`.
         *     Error code of `ServiceUnavailable`: `unavailable`. It has `Retry-After` when the database is not available.
         */
        post: operations["Teams_create"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/teams/{teamId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description Get one team. Error code of `NotFound`: `team_not_found`.
         *     Each response, also an error response, has `Cache-Control: no-store` and `Pragma: no-cache`.
         *     Error code of `ServiceUnavailable`: `unavailable`. It has `Retry-After` when the database is not available.
         */
        get: operations["Teams_get"];
        put?: never;
        post?: never;
        /**
         * @description Delete a team. The response is 204.
         *     A team that is in the assignment of a ticket with a status other than `closed` gives 409 `team_in_use`.
         *     When the team is deleted, the assignment of each closed ticket of the team loses the team and the assignee.
         *     The service writes no event for these closed tickets. It does not change `assignedAt` or `updatedAt`, and it writes no audit entry for each ticket.
         *     The service writes the audit action `helpdesk:team:delete`.
         *     Error code of `NotFound`: `team_not_found`. Error code of `Conflict`: `team_in_use`.
         *     Each response, also an error response, has `Cache-Control: no-store` and `Pragma: no-cache`.
         *     Error code of `ServiceUnavailable`: `unavailable`. It has `Retry-After` when the database is not available.
         */
        delete: operations["Teams_delete"];
        options?: never;
        head?: never;
        /**
         * @description Change a team. A field that is not in the body does not change.
         *     A client cannot clear the description. To change it, send a new description of 1 to 500 characters.
         *     A body with no field gives 400 `empty_update`.
         *     An update with no real change returns 200 with the current team. It writes no event and no audit entry.
         *     The service writes the audit action `helpdesk:team:update`.
         *     Error code of `NotFound`: `team_not_found`. Error code of `Conflict`: `team_name_taken`.
         *     Error code of `UnprocessableContent`: `validation_failed`.
         *     Each response, also an error response, has `Cache-Control: no-store` and `Pragma: no-cache`.
         *     Error code of `ServiceUnavailable`: `unavailable`. It has `Retry-After` when the database is not available.
         */
        patch: operations["Teams_update"];
        trace?: never;
    };
    "/v1/teams/{teamId}/members": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description List all members of a team. The order is `addedAt`. The response has no cursor. A team has a maximum of 200 members.
         *     Error code of `NotFound`: `team_not_found`.
         *     Each response, also an error response, has `Cache-Control: no-store` and `Pragma: no-cache`.
         *     Error code of `ServiceUnavailable`: `unavailable`. It has `Retry-After` when the database is not available.
         */
        get: operations["TeamMembers_list"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/teams/{teamId}/members/{principalId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * @description Add a principal to a team. The request is idempotent.
         *     A principal that is a member already gives 200 with no change and no audit entry.
         *     A principal has the same `principalType` in all teams. A different `principalType` for a principal that is a member of this team or of any other team gives 409 `team_member_type_conflict`.
         *     A team with 200 members gives 409 `team_member_limit`.
         *     The service writes the audit action `helpdesk:team:add_member`.
         *     Error code of `NotFound`: `team_not_found`.
         *     Error code of `Conflict`: `team_member_limit` or `team_member_type_conflict`.
         *     Error code of `UnprocessableContent`: `validation_failed`.
         *     Each response, also an error response, has `Cache-Control: no-store` and `Pragma: no-cache`.
         *     Error code of `ServiceUnavailable`: `unavailable`. It has `Retry-After` when the database is not available.
         */
        put: operations["TeamMembers_add"];
        post?: never;
        /**
         * @description Remove a principal from a team. The response is 204.
         *     The open tickets of the member keep their assignee.
         *     The service writes the audit action `helpdesk:team:remove_member`.
         *     Error code of `NotFound`: `team_not_found` or `team_member_not_found`.
         *     Each response, also an error response, has `Cache-Control: no-store` and `Pragma: no-cache`.
         *     Error code of `ServiceUnavailable`: `unavailable`. It has `Retry-After` when the database is not available.
         */
        delete: operations["TeamMembers_remove"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/tickets": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description List the tickets. The order is `createdAt` descending, then `id` descending.
         *     The page token is opaque. A token of another operation or with other filters gives 400 `invalid_page_token`.
         *     A filter value that is not valid gives 400 `invalid_parameter`.
         *     The filter `assigneeId` has the value `me`, `none`, or a UUID. The value `me` is the `sub` of the token.
         *     If the `sub` is not a UUID, `me` gives an empty page. The value `none` gives the tickets that have no assignee.
         *     The page token includes the filters `teamId` and `assigneeId`.
         *     Each response, also an error response, has `Cache-Control: no-store` and `Pragma: no-cache`.
         *     Error code of `ServiceUnavailable`: `unavailable`. It has `Retry-After` when the database is not available.
         */
        get: operations["Tickets_list"];
        put?: never;
        /**
         * @description Create a ticket. The status of the new ticket is `open`. The default priority is `normal`. The service sets the number.
         *     The token needs `helpdesk:ticket:write` only. The service checks that the customer exists. It does not need `helpdesk:customer:read`.
         *     The service writes the event `helpdesk.ticket.created`.
         *     Error code of `UnprocessableContent`: `customer_unknown` when the customer does not exist, or `validation_failed`.
         *     Each response, also an error response, has `Cache-Control: no-store` and `Pragma: no-cache`.
         *     Error code of `ServiceUnavailable`: `unavailable`. It has `Retry-After` when the database is not available.
         */
        post: operations["Tickets_create"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/tickets/{ticketId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description Get one ticket. Error code of `NotFound`: `ticket_not_found`.
         *     Each response, also an error response, has `Cache-Control: no-store` and `Pragma: no-cache`.
         *     Error code of `ServiceUnavailable`: `unavailable`. It has `Retry-After` when the database is not available.
         */
        get: operations["Tickets_get"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        /**
         * @description Change a ticket. A field that is not in the body does not change. The service cannot delete the description.
         *     A body with no field gives 400 `empty_update`.
         *     An update with no real change returns 200 with the current ticket. It writes no event and no audit entry.
         *     A change of the status writes the event `helpdesk.ticket.status_changed`. A change of other fields writes `helpdesk.ticket.updated`.
         *     Error code of `NotFound`: `ticket_not_found`. Error code of `UnprocessableContent`: `validation_failed`.
         *     Each response, also an error response, has `Cache-Control: no-store` and `Pragma: no-cache`.
         *     Error code of `ServiceUnavailable`: `unavailable`. It has `Retry-After` when the database is not available.
         */
        patch: operations["Tickets_update"];
        trace?: never;
    };
    "/v1/tickets/{ticketId}/assignment": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * @description Assign a ticket to a team and to one member. The body replaces the full assignment.
         *     A field that is not in the body is cleared. The body `{}` clears the assignment. The response is the full ticket.
         *     The value `me` for `assigneeId` is the `sub` of the token. A `sub` that is not a UUID is never a team member.
         *     The checks are in this order. First, the ticket exists, else 404 `ticket_not_found`.
         *     Second, the status is not `closed`, else 409 `ticket_closed`. To assign a closed ticket, open it again with `update`.
         *     Third, the service resolves `me` and compares the request with the current assignment.
         *     If they are the same, the request has no real change. The response is 200 with no change. The service writes no event and no audit entry.
         *     Fourth, the team exists, else 422 `team_unknown`.
         *     Fifth, the assignee is a member of the team in `teamId`, or of one or more teams if `teamId` is not in the body, else 422 `assignee_not_member`.
         *     A principal has the same `principalType` in all teams, so `assigneeType` is the `principalType` of the member in all cases.
         *     The service checks the membership only when the request is not the same as the current assignment.
         *     An open ticket can keep an assignee that left the team. A repeat of the same body then gives 200 with no change.
         *     To clear such an assignee, send `{}`. To change it, send a body with a different team or assignee.
         *     The operation does not change `updatedAt` and does not write `helpdesk.ticket.updated`.
         *     A change of the team or the assignee changes `assignedAt`, writes the event `helpdesk.ticket.assigned`,
         *     and writes the audit action `helpdesk:ticket:assign`. A change of the status keeps the assignment.
         *     Error code of `NotFound`: `ticket_not_found`. Error code of `Conflict`: `ticket_closed`.
         *     Error code of `UnprocessableContent`: `validation_failed`, `team_unknown`, or `assignee_not_member`.
         *     Each response, also an error response, has `Cache-Control: no-store` and `Pragma: no-cache`.
         *     Error code of `ServiceUnavailable`: `unavailable`. It has `Retry-After` when the database is not available.
         */
        put: operations["Tickets_assign"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/tickets/{ticketId}/messages": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description List the messages of a ticket. The order is `createdAt` ascending, then `id` ascending.
         *     `pageSize` has a maximum of 50 and a default of 20, because each `text` can have 262144 characters.
         *     The page token is opaque. A token of another operation gives 400 `invalid_page_token`.
         *     A parameter value that is not valid gives 400 `invalid_parameter`.
         *     Error code of `NotFound`: `ticket_not_found`.
         *     Each response, also an error response, has `Cache-Control: no-store` and `Pragma: no-cache`.
         *     The 429 response has `Retry-After`.
         *     Error code of `ServiceUnavailable`: `unavailable`. It has `Retry-After` when the database is not available.
         */
        get: operations["TicketMessages_list"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/tickets/{ticketId}/replies": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Send a reply to the customer of a ticket. The service sends the email in the background, with retries, and does not wait for the email service.
         *     The response is 202 with the new message. The `deliveryStatus` is `pending`.
         *     The header `Idempotency-Key` is optional. The service keeps a key for each caller principal (the `sub` of the token) for 24 hours.
         *     The same key with the same request (path parameters and body) returns the first 202 response.
         *     The same key with a different request, for example a different `ticketId` or a different body, gives 422 `idempotency_key_reused`.
         *     A retry with the same key while the first request is in progress gives 409 `idempotency_request_in_progress`. This 409 response has `Retry-After`. The 409 response `ticket_closed` has none.
         *     A ticket with the status `closed` gives 409 `ticket_closed`.
         *     Error code of `NotFound`: `ticket_not_found`. Error code of `UnprocessableContent`: `validation_failed` or `idempotency_key_reused`.
         *     The audit action is `helpdesk:ticket:reply`.
         *     A reply email to a ticket with the channel `web` does not copy the subject that the customer submitted. The service uses a fixed subject.
         *     The email address of a `web` ticket is not verified. The agent client must show a warning that the address is not verified.
         *     Each response, also an error response, has `Cache-Control: no-store` and `Pragma: no-cache`.
         *     The 429 response has `Retry-After`.
         *     Error code of `ServiceUnavailable`: `unavailable`. It has `Retry-After` when the database is not available.
         */
        post: operations["TicketMessages_reply"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
}
export type webhooks = Record<string, never>;
export interface components {
    schemas: {
        /** @description A customer of the helpdesk. */
        Customer: {
            /** @description ID of the customer. A UUID in lowercase text form. */
            id: components["schemas"]["ResourceId"];
            /** @description Name of the customer. */
            name: string;
            /** @description Email address of the customer. It is unique without case. */
            email: string;
            /** @description Phone number of the customer. */
            phone?: string;
            /**
             * Format: date-time
             * @description Time when the customer was created.
             */
            createdAt: string;
            /**
             * Format: date-time
             * @description Time when the customer was changed.
             */
            updatedAt: string;
        };
        /**
         * @description Fields of a customer that the event `helpdesk.customer.updated` can name.
         * @enum {string}
         */
        CustomerChangedField: "name" | "email" | "phone";
        /** @description Request to create a customer. */
        CustomerCreate: {
            /** @description Name of the customer. */
            name: string;
            /** @description Email address of the customer. It is unique without case. */
            email: string;
            /** @description Phone number of the customer. */
            phone?: string;
        };
        /** @description Data of the event `helpdesk.customer.created`. It has no personal data. */
        CustomerCreatedData: {
            /** @description ID of the customer. */
            customerId: components["schemas"]["EventResourceId"];
        };
        /** @description The event `helpdesk.customer.created`. The `subject` is `customers/<id>`. */
        CustomerCreatedEvent: {
            /**
             * @description CloudEvents version.
             * @enum {string}
             */
            specversion: "1.0";
            /** @description ID of the event. Unique for each `source`. */
            id: string;
            /**
             * Format: uri-reference
             * @description URI reference of the service that made the event, for example `/helpdesk`.
             */
            source: string;
            /** @description Type of the event. */
            type: components["schemas"]["EventType"];
            /**
             * Format: date-time
             * @description Time when the event happened.
             */
            time: string;
            /** @description ID of the resource, for example the ticket ID. */
            subject?: string;
            /**
             * @description Media type of `data`.
             * @enum {string}
             */
            datacontenttype: "application/json";
            /**
             * Format: uri
             * @description URI of the schema of `data`.
             */
            dataschema?: string;
            /** @description Data of the event. */
            data: components["schemas"]["CustomerCreatedData"];
            /** @description The `sub` of the token: the ID of the principal. */
            actor: string;
            /** @description Type of the principal in `actor`. */
            actortype: components["schemas"]["PrincipalType"];
            /** @description The `act` of the token: the agent that acts for the user. */
            act?: string;
            /** @description Type of the principal in `act`. Set `act` and `acttype` together, or set neither. */
            acttype?: components["schemas"]["PrincipalType"];
            /** @description W3C trace context (CloudEvents distributed tracing extension). */
            traceparent?: string;
        };
        /**
         * @description Request to find one customer by email address. The address is in the body and not in the URL,
         *     because logs and traces keep a URL.
         */
        CustomerLookup: {
            /** @description Email address of the customer. The match is exact and has no case. */
            email: string;
        };
        /** @description One page of customers. */
        CustomerPage: {
            /** @description Items of the page. */
            items: components["schemas"]["Customer"][];
            /** @description Token for the next page. No value means that this is the last page. */
            nextPageToken?: string;
        };
        /** @description Request to change a customer. A field that is not present does not change. The request needs at least one field. */
        CustomerUpdate: {
            /** @description Name of the customer. */
            name?: string;
            /** @description Email address of the customer. It is unique without case. */
            email?: string;
            /** @description Phone number of the customer. */
            phone?: string;
        };
        /** @description Data of the event `helpdesk.customer.updated`. It names the changed fields. It does not give their values. */
        CustomerUpdatedData: {
            /** @description ID of the customer. */
            customerId: components["schemas"]["EventResourceId"];
            /** @description Names of the fields that changed. */
            changedFields: components["schemas"]["CustomerChangedField"][];
        };
        /** @description The event `helpdesk.customer.updated`. The `subject` is `customers/<id>`. */
        CustomerUpdatedEvent: {
            /**
             * @description CloudEvents version.
             * @enum {string}
             */
            specversion: "1.0";
            /** @description ID of the event. Unique for each `source`. */
            id: string;
            /**
             * Format: uri-reference
             * @description URI reference of the service that made the event, for example `/helpdesk`.
             */
            source: string;
            /** @description Type of the event. */
            type: components["schemas"]["EventType"];
            /**
             * Format: date-time
             * @description Time when the event happened.
             */
            time: string;
            /** @description ID of the resource, for example the ticket ID. */
            subject?: string;
            /**
             * @description Media type of `data`.
             * @enum {string}
             */
            datacontenttype: "application/json";
            /**
             * Format: uri
             * @description URI of the schema of `data`.
             */
            dataschema?: string;
            /** @description Data of the event. */
            data: components["schemas"]["CustomerUpdatedData"];
            /** @description The `sub` of the token: the ID of the principal. */
            actor: string;
            /** @description Type of the principal in `actor`. */
            actortype: components["schemas"]["PrincipalType"];
            /** @description The `act` of the token: the agent that acts for the user. */
            act?: string;
            /** @description Type of the principal in `act`. Set `act` and `acttype` together, or set neither. */
            acttype?: components["schemas"]["PrincipalType"];
            /** @description W3C trace context (CloudEvents distributed tracing extension). */
            traceparent?: string;
        };
        /**
         * Format: uuid
         * @description A UUID in lowercase text form. The pattern is RE2 syntax.
         */
        EventResourceId: string;
        /** @description Type of an event, for example `helpdesk.ticket.created`. */
        EventType: string;
        /** @description One incorrect field of a request. */
        FieldError: {
            /** @description JSON Pointer to the incorrect value. */
            field: string;
            /** @description Stable code that a machine can read. */
            code: string;
            /** @description Message for a person. */
            message: string;
        };
        /** @description The request is not valid. The response has the no-store headers. */
        HelpdeskBadRequest: {
            /**
             * Format: uri
             * @description URI reference that identifies the problem type.
             * @default about:blank
             */
            type: string;
            /** @description Short summary of the problem. It contains no internal data. */
            title: string;
            /**
             * Format: int32
             * @description HTTP status code.
             */
            status: number;
            /** @description Explanation of this occurrence of the problem. It contains no internal data. */
            detail?: string;
            /** @description URI reference of this occurrence. It contains no personal data and no secret. */
            instance?: string;
            /** @description Stable code that a machine can read, for example `ticket_not_found`. */
            code: string;
            /** @description ID of the request. An operator uses it to find the error in the logs. */
            requestId?: string;
            /** @description ID of the trace. An operator uses it to find the error in the traces. */
            traceId?: string;
            /** @description Field errors. Only for validation errors. */
            errors?: components["schemas"]["FieldError"][];
        };
        /** @description The request conflicts with the state of the resource. The response has the no-store headers. */
        HelpdeskConflict: {
            /**
             * Format: uri
             * @description URI reference that identifies the problem type.
             * @default about:blank
             */
            type: string;
            /** @description Short summary of the problem. It contains no internal data. */
            title: string;
            /**
             * Format: int32
             * @description HTTP status code.
             */
            status: number;
            /** @description Explanation of this occurrence of the problem. It contains no internal data. */
            detail?: string;
            /** @description URI reference of this occurrence. It contains no personal data and no secret. */
            instance?: string;
            /** @description Stable code that a machine can read, for example `ticket_not_found`. */
            code: string;
            /** @description ID of the request. An operator uses it to find the error in the logs. */
            requestId?: string;
            /** @description ID of the trace. An operator uses it to find the error in the traces. */
            traceId?: string;
            /** @description Field errors. Only for validation errors. */
            errors?: components["schemas"]["FieldError"][];
        };
        /** @description The request body is too large. The response has the no-store headers. */
        HelpdeskContentTooLarge: {
            /**
             * Format: uri
             * @description URI reference that identifies the problem type.
             * @default about:blank
             */
            type: string;
            /** @description Short summary of the problem. It contains no internal data. */
            title: string;
            /**
             * Format: int32
             * @description HTTP status code.
             */
            status: number;
            /** @description Explanation of this occurrence of the problem. It contains no internal data. */
            detail?: string;
            /** @description URI reference of this occurrence. It contains no personal data and no secret. */
            instance?: string;
            /** @description Stable code that a machine can read, for example `ticket_not_found`. */
            code: string;
            /** @description ID of the request. An operator uses it to find the error in the logs. */
            requestId?: string;
            /** @description ID of the trace. An operator uses it to find the error in the traces. */
            traceId?: string;
            /** @description Field errors. Only for validation errors. */
            errors?: components["schemas"]["FieldError"][];
        };
        /** @description The principal does not have the permission. The response has the no-store headers. */
        HelpdeskForbidden: {
            /** @description Permissions that the principal lacks. An agent uses them to ask the user for approval. */
            missingScopes?: components["schemas"]["PermissionKey"][];
            /**
             * Format: uri
             * @description URI reference that identifies the problem type.
             * @default about:blank
             */
            type: string;
            /** @description Short summary of the problem. It contains no internal data. */
            title: string;
            /**
             * Format: int32
             * @description HTTP status code.
             */
            status: number;
            /** @description Explanation of this occurrence of the problem. It contains no internal data. */
            detail?: string;
            /** @description URI reference of this occurrence. It contains no personal data and no secret. */
            instance?: string;
            /** @description Stable code that a machine can read, for example `ticket_not_found`. */
            code: string;
            /** @description ID of the request. An operator uses it to find the error in the logs. */
            requestId?: string;
            /** @description ID of the trace. An operator uses it to find the error in the traces. */
            traceId?: string;
            /** @description Field errors. Only for validation errors. */
            errors?: components["schemas"]["FieldError"][];
        };
        /** @description The service has an internal error. The response has the no-store headers. */
        HelpdeskInternalServerError: {
            /**
             * Format: uri
             * @description URI reference that identifies the problem type.
             * @default about:blank
             */
            type: string;
            /** @description Short summary of the problem. It contains no internal data. */
            title: string;
            /**
             * Format: int32
             * @description HTTP status code.
             */
            status: number;
            /** @description Explanation of this occurrence of the problem. It contains no internal data. */
            detail?: string;
            /** @description URI reference of this occurrence. It contains no personal data and no secret. */
            instance?: string;
            /** @description Stable code that a machine can read, for example `ticket_not_found`. */
            code: string;
            /** @description ID of the request. An operator uses it to find the error in the logs. */
            requestId?: string;
            /** @description ID of the trace. An operator uses it to find the error in the traces. */
            traceId?: string;
            /** @description Field errors. Only for validation errors. */
            errors?: components["schemas"]["FieldError"][];
        };
        /** @description The resource does not exist. The response has the no-store headers. */
        HelpdeskNotFound: {
            /**
             * Format: uri
             * @description URI reference that identifies the problem type.
             * @default about:blank
             */
            type: string;
            /** @description Short summary of the problem. It contains no internal data. */
            title: string;
            /**
             * Format: int32
             * @description HTTP status code.
             */
            status: number;
            /** @description Explanation of this occurrence of the problem. It contains no internal data. */
            detail?: string;
            /** @description URI reference of this occurrence. It contains no personal data and no secret. */
            instance?: string;
            /** @description Stable code that a machine can read, for example `ticket_not_found`. */
            code: string;
            /** @description ID of the request. An operator uses it to find the error in the logs. */
            requestId?: string;
            /** @description ID of the trace. An operator uses it to find the error in the traces. */
            traceId?: string;
            /** @description Field errors. Only for validation errors. */
            errors?: components["schemas"]["FieldError"][];
        };
        /** @description A request with the same idempotency key is in progress. The response has the no-store headers. It has the Retry-After header. */
        HelpdeskRequestInProgress: {
            /**
             * Format: uri
             * @description URI reference that identifies the problem type.
             * @default about:blank
             */
            type: string;
            /** @description Short summary of the problem. It contains no internal data. */
            title: string;
            /**
             * Format: int32
             * @description HTTP status code.
             */
            status: number;
            /** @description Explanation of this occurrence of the problem. It contains no internal data. */
            detail?: string;
            /** @description URI reference of this occurrence. It contains no personal data and no secret. */
            instance?: string;
            /** @description Stable code that a machine can read, for example `ticket_not_found`. */
            code: string;
            /** @description ID of the request. An operator uses it to find the error in the logs. */
            requestId?: string;
            /** @description ID of the trace. An operator uses it to find the error in the traces. */
            traceId?: string;
            /** @description Field errors. Only for validation errors. */
            errors?: components["schemas"]["FieldError"][];
        };
        /** @description The service is not available. The response has the no-store headers. */
        HelpdeskServiceUnavailable: {
            /**
             * Format: uri
             * @description URI reference that identifies the problem type.
             * @default about:blank
             */
            type: string;
            /** @description Short summary of the problem. It contains no internal data. */
            title: string;
            /**
             * Format: int32
             * @description HTTP status code.
             */
            status: number;
            /** @description Explanation of this occurrence of the problem. It contains no internal data. */
            detail?: string;
            /** @description URI reference of this occurrence. It contains no personal data and no secret. */
            instance?: string;
            /** @description Stable code that a machine can read, for example `ticket_not_found`. */
            code: string;
            /** @description ID of the request. An operator uses it to find the error in the logs. */
            requestId?: string;
            /** @description ID of the trace. An operator uses it to find the error in the traces. */
            traceId?: string;
            /** @description Field errors. Only for validation errors. */
            errors?: components["schemas"]["FieldError"][];
        };
        /** @description The client sent too many requests. The response has the no-store headers. */
        HelpdeskTooManyRequests: {
            /**
             * Format: uri
             * @description URI reference that identifies the problem type.
             * @default about:blank
             */
            type: string;
            /** @description Short summary of the problem. It contains no internal data. */
            title: string;
            /**
             * Format: int32
             * @description HTTP status code.
             */
            status: number;
            /** @description Explanation of this occurrence of the problem. It contains no internal data. */
            detail?: string;
            /** @description URI reference of this occurrence. It contains no personal data and no secret. */
            instance?: string;
            /** @description Stable code that a machine can read, for example `ticket_not_found`. */
            code: string;
            /** @description ID of the request. An operator uses it to find the error in the logs. */
            requestId?: string;
            /** @description ID of the trace. An operator uses it to find the error in the traces. */
            traceId?: string;
            /** @description Field errors. Only for validation errors. */
            errors?: components["schemas"]["FieldError"][];
        };
        /** @description The request has no valid credentials. The response has the no-store headers. */
        HelpdeskUnauthorized: {
            /**
             * Format: uri
             * @description URI reference that identifies the problem type.
             * @default about:blank
             */
            type: string;
            /** @description Short summary of the problem. It contains no internal data. */
            title: string;
            /**
             * Format: int32
             * @description HTTP status code.
             */
            status: number;
            /** @description Explanation of this occurrence of the problem. It contains no internal data. */
            detail?: string;
            /** @description URI reference of this occurrence. It contains no personal data and no secret. */
            instance?: string;
            /** @description Stable code that a machine can read, for example `ticket_not_found`. */
            code: string;
            /** @description ID of the request. An operator uses it to find the error in the logs. */
            requestId?: string;
            /** @description ID of the trace. An operator uses it to find the error in the traces. */
            traceId?: string;
            /** @description Field errors. Only for validation errors. */
            errors?: components["schemas"]["FieldError"][];
        };
        /** @description The request is well formed, but the service cannot process its content. The response has the no-store headers. */
        HelpdeskUnprocessableContent: {
            /**
             * Format: uri
             * @description URI reference that identifies the problem type.
             * @default about:blank
             */
            type: string;
            /** @description Short summary of the problem. It contains no internal data. */
            title: string;
            /**
             * Format: int32
             * @description HTTP status code.
             */
            status: number;
            /** @description Explanation of this occurrence of the problem. It contains no internal data. */
            detail?: string;
            /** @description URI reference of this occurrence. It contains no personal data and no secret. */
            instance?: string;
            /** @description Stable code that a machine can read, for example `ticket_not_found`. */
            code: string;
            /** @description ID of the request. An operator uses it to find the error in the logs. */
            requestId?: string;
            /** @description ID of the trace. An operator uses it to find the error in the traces. */
            traceId?: string;
            /** @description Field errors. Only for validation errors. */
            errors?: components["schemas"]["FieldError"][];
        };
        /** @description The media type of the request is not supported. The response has the no-store headers. */
        HelpdeskUnsupportedMediaType: {
            /**
             * Format: uri
             * @description URI reference that identifies the problem type.
             * @default about:blank
             */
            type: string;
            /** @description Short summary of the problem. It contains no internal data. */
            title: string;
            /**
             * Format: int32
             * @description HTTP status code.
             */
            status: number;
            /** @description Explanation of this occurrence of the problem. It contains no internal data. */
            detail?: string;
            /** @description URI reference of this occurrence. It contains no personal data and no secret. */
            instance?: string;
            /** @description Stable code that a machine can read, for example `ticket_not_found`. */
            code: string;
            /** @description ID of the request. An operator uses it to find the error in the logs. */
            requestId?: string;
            /** @description ID of the trace. An operator uses it to find the error in the traces. */
            traceId?: string;
            /** @description Field errors. Only for validation errors. */
            errors?: components["schemas"]["FieldError"][];
        };
        /**
         * @description Channel of the event `helpdesk.message.received`.
         *     The helpdesk sends `web` only after it registers the registration file of the release that adds `web`.
         *     A later release can add a value with a new registration file. A consumer must not refuse an event because of an unknown channel.
         * @enum {string}
         */
        MessageReceivedChannel: "email" | "web";
        /** @description Data of the event `helpdesk.message.received`. It has no text, no address, and no subject. */
        MessageReceivedData: {
            /** @description ID of the ticket. */
            ticketId: components["schemas"]["EventResourceId"];
            /**
             * Format: int64
             * @description Number of the ticket.
             */
            number: number;
            /** @description ID of the message. */
            messageId: components["schemas"]["EventResourceId"];
            /** @description Channel of the message. */
            channel: components["schemas"]["MessageReceivedChannel"];
            /** @description True if this message created the ticket. */
            ticketCreated: boolean;
        };
        /** @description The event `helpdesk.message.received`. The `subject` is `tickets/<id>`. */
        MessageReceivedEvent: {
            /**
             * @description CloudEvents version.
             * @enum {string}
             */
            specversion: "1.0";
            /** @description ID of the event. Unique for each `source`. */
            id: string;
            /**
             * Format: uri-reference
             * @description URI reference of the service that made the event, for example `/helpdesk`.
             */
            source: string;
            /** @description Type of the event. */
            type: components["schemas"]["EventType"];
            /**
             * Format: date-time
             * @description Time when the event happened.
             */
            time: string;
            /** @description ID of the resource, for example the ticket ID. */
            subject?: string;
            /**
             * @description Media type of `data`.
             * @enum {string}
             */
            datacontenttype: "application/json";
            /**
             * Format: uri
             * @description URI of the schema of `data`.
             */
            dataschema?: string;
            /** @description Data of the event. */
            data: components["schemas"]["MessageReceivedData"];
            /** @description The `sub` of the token: the ID of the principal. */
            actor: string;
            /** @description Type of the principal in `actor`. */
            actortype: components["schemas"]["PrincipalType"];
            /** @description The `act` of the token: the agent that acts for the user. */
            act?: string;
            /** @description Type of the principal in `act`. Set `act` and `acttype` together, or set neither. */
            acttype?: components["schemas"]["PrincipalType"];
            /** @description W3C trace context (CloudEvents distributed tracing extension). */
            traceparent?: string;
        };
        /**
         * @description Key of a permission in the form `<app>:<resource>:<action>`, for example `helpdesk:ticket:write`.
         *     The only exception is `identity:admin`, the permission of full administration of the identity service.
         */
        PermissionKey: string;
        /**
         * @description Type of a principal.
         * @enum {string}
         */
        PrincipalType: "user" | "agent" | "service" | "workflow";
        /** @description Data of the event `helpdesk.reply.created`. It has no text and no address. */
        ReplyCreatedData: {
            /** @description ID of the ticket. */
            ticketId: components["schemas"]["EventResourceId"];
            /**
             * Format: int64
             * @description Number of the ticket.
             */
            number: number;
            /** @description ID of the reply message. */
            messageId: components["schemas"]["EventResourceId"];
        };
        /** @description The event `helpdesk.reply.created`. The `subject` is `tickets/<id>`. */
        ReplyCreatedEvent: {
            /**
             * @description CloudEvents version.
             * @enum {string}
             */
            specversion: "1.0";
            /** @description ID of the event. Unique for each `source`. */
            id: string;
            /**
             * Format: uri-reference
             * @description URI reference of the service that made the event, for example `/helpdesk`.
             */
            source: string;
            /** @description Type of the event. */
            type: components["schemas"]["EventType"];
            /**
             * Format: date-time
             * @description Time when the event happened.
             */
            time: string;
            /** @description ID of the resource, for example the ticket ID. */
            subject?: string;
            /**
             * @description Media type of `data`.
             * @enum {string}
             */
            datacontenttype: "application/json";
            /**
             * Format: uri
             * @description URI of the schema of `data`.
             */
            dataschema?: string;
            /** @description Data of the event. */
            data: components["schemas"]["ReplyCreatedData"];
            /** @description The `sub` of the token: the ID of the principal. */
            actor: string;
            /** @description Type of the principal in `actor`. */
            actortype: components["schemas"]["PrincipalType"];
            /** @description The `act` of the token: the agent that acts for the user. */
            act?: string;
            /** @description Type of the principal in `act`. Set `act` and `acttype` together, or set neither. */
            acttype?: components["schemas"]["PrincipalType"];
            /** @description W3C trace context (CloudEvents distributed tracing extension). */
            traceparent?: string;
        };
        /**
         * Format: uuid
         * @description A UUID in lowercase text form. The pattern is RE2 syntax.
         */
        ResourceId: string;
        /** @description Data of the event `helpdesk.sla.breached`. It has no free text. */
        SlaBreachedData: {
            /** @description ID of the ticket. */
            ticketId: components["schemas"]["EventResourceId"];
            /**
             * Format: int64
             * @description Number of the ticket.
             */
            number: number;
            /** @description The target that breached. */
            target: components["schemas"]["SlaTargetName"];
            /** @description Priority of the ticket. */
            priority: components["schemas"]["TicketPriority"];
            /**
             * Format: date-time
             * @description Time when the target was due.
             */
            dueAt: string;
        };
        /** @description The event `helpdesk.sla.breached`. The `subject` is `tickets/<id>`. */
        SlaBreachedEvent: {
            /**
             * @description CloudEvents version.
             * @enum {string}
             */
            specversion: "1.0";
            /** @description ID of the event. Unique for each `source`. */
            id: string;
            /**
             * Format: uri-reference
             * @description URI reference of the service that made the event, for example `/helpdesk`.
             */
            source: string;
            /** @description Type of the event. */
            type: components["schemas"]["EventType"];
            /**
             * Format: date-time
             * @description Time when the event happened.
             */
            time: string;
            /** @description ID of the resource, for example the ticket ID. */
            subject?: string;
            /**
             * @description Media type of `data`.
             * @enum {string}
             */
            datacontenttype: "application/json";
            /**
             * Format: uri
             * @description URI of the schema of `data`.
             */
            dataschema?: string;
            /** @description Data of the event. */
            data: components["schemas"]["SlaBreachedData"];
            /** @description The `sub` of the token: the ID of the principal. */
            actor: string;
            /** @description Type of the principal in `actor`. */
            actortype: components["schemas"]["PrincipalType"];
            /** @description The `act` of the token: the agent that acts for the user. */
            act?: string;
            /** @description Type of the principal in `act`. Set `act` and `acttype` together, or set neither. */
            acttype?: components["schemas"]["PrincipalType"];
            /** @description W3C trace context (CloudEvents distributed tracing extension). */
            traceparent?: string;
        };
        /** @description The SLA policy of one ticket priority. A target that is not present has no timer. */
        SlaPolicy: {
            /** @description Priority that the policy applies to. */
            priority: components["schemas"]["TicketPriority"];
            /**
             * Format: int32
             * @description Target time of the first response, in minutes.
             */
            firstResponseMinutes?: number;
            /**
             * Format: int32
             * @description Target time of the resolution, in minutes.
             */
            resolutionMinutes?: number;
            /**
             * Format: date-time
             * @description Time when the policy was changed.
             */
            updatedAt: string;
        };
        /**
         * @description Fields of an SLA policy that the event `helpdesk.sla_policy.updated` can name.
         * @enum {string}
         */
        SlaPolicyChangedField: "first_response_minutes" | "resolution_minutes";
        /** @description The 4 SLA policies. The order is `urgent`, `high`, `normal`, `low`. It is not a cursor page. */
        SlaPolicyList: {
            /** @description The policies. */
            items: components["schemas"]["SlaPolicy"][];
        };
        /** @description Request to replace an SLA policy. A target that is not in the body has no timer after the change. */
        SlaPolicyUpdate: {
            /**
             * Format: int32
             * @description Target time of the first response, in minutes.
             */
            firstResponseMinutes?: number;
            /**
             * Format: int32
             * @description Target time of the resolution, in minutes.
             */
            resolutionMinutes?: number;
        };
        /** @description Data of the event `helpdesk.sla_policy.updated`. It names the changed fields. It does not give their values. */
        SlaPolicyUpdatedData: {
            /** @description Priority of the policy. */
            priority: components["schemas"]["TicketPriority"];
            /** @description Names of the fields that changed. */
            changedFields: components["schemas"]["SlaPolicyChangedField"][];
        };
        /** @description The event `helpdesk.sla_policy.updated`. The `subject` is `sla-policies/<priority>`. */
        SlaPolicyUpdatedEvent: {
            /**
             * @description CloudEvents version.
             * @enum {string}
             */
            specversion: "1.0";
            /** @description ID of the event. Unique for each `source`. */
            id: string;
            /**
             * Format: uri-reference
             * @description URI reference of the service that made the event, for example `/helpdesk`.
             */
            source: string;
            /** @description Type of the event. */
            type: components["schemas"]["EventType"];
            /**
             * Format: date-time
             * @description Time when the event happened.
             */
            time: string;
            /** @description ID of the resource, for example the ticket ID. */
            subject?: string;
            /**
             * @description Media type of `data`.
             * @enum {string}
             */
            datacontenttype: "application/json";
            /**
             * Format: uri
             * @description URI of the schema of `data`.
             */
            dataschema?: string;
            /** @description Data of the event. */
            data: components["schemas"]["SlaPolicyUpdatedData"];
            /** @description The `sub` of the token: the ID of the principal. */
            actor: string;
            /** @description Type of the principal in `actor`. */
            actortype: components["schemas"]["PrincipalType"];
            /** @description The `act` of the token: the agent that acts for the user. */
            act?: string;
            /** @description Type of the principal in `act`. Set `act` and `acttype` together, or set neither. */
            acttype?: components["schemas"]["PrincipalType"];
            /** @description W3C trace context (CloudEvents distributed tracing extension). */
            traceparent?: string;
        };
        /**
         * @description The state of one SLA timer of a ticket.
         *     A timer runs only if `completedAt`, `stoppedAt`, and `pausedAt` are not present and `breached` is `false`.
         *     `completedAt` is the time when the target was met.
         *     `stoppedAt` is the time when the timer stopped with no completion. It is only for `firstResponse`.
         *     `paused` is `true` only for `resolution` while the status of the ticket is `pending`.
         *     `pausedAt` is present only while `paused` is `true`. It is the start of the current pause.
         *     While `paused` is `true`, `dueAt` is the due time from before the pause, and the time left is `dueAt - pausedAt`.
         */
        SlaTarget: {
            /**
             * Format: date-time
             * @description Time when the target is due.
             */
            dueAt: string;
            /**
             * Format: date-time
             * @description Time when the target was met.
             */
            completedAt?: string;
            /**
             * Format: date-time
             * @description Time when the timer stopped with no completion.
             */
            stoppedAt?: string;
            /** @description True if the target breached. A breach is final. */
            breached: boolean;
            /** @description True while the timer pauses. */
            paused: boolean;
            /**
             * Format: date-time
             * @description Start of the current pause. Only while `paused` is `true`.
             */
            pausedAt?: string;
        };
        /**
         * @description Name of an SLA target.
         * @enum {string}
         */
        SlaTargetName: "first_response" | "resolution";
        /** @description A team of the helpdesk. A team has members. A ticket can have a team. */
        Team: {
            /** @description ID of the team. A UUID in lowercase text form. */
            id: components["schemas"]["ResourceId"];
            /** @description Name of the team. The name is unique. The service ignores case when it compares names. */
            name: string;
            /** @description Description of the team. */
            description?: string;
            /**
             * Format: int32
             * @description Number of members of the team. A team has a maximum of 200 members.
             */
            memberCount: number;
            /**
             * Format: date-time
             * @description Time when the team was created.
             */
            createdAt: string;
            /**
             * Format: date-time
             * @description Time when the team was changed.
             */
            updatedAt: string;
        };
        /** @description Request to create a team. */
        TeamCreate: {
            /** @description Name of the team. The name is unique. The service ignores case when it compares names. */
            name: string;
            /** @description Description of the team. */
            description?: string;
        };
        /** @description A member of a team. */
        TeamMember: {
            /** @description ID of the principal. A UUID in lowercase text form. */
            principalId: components["schemas"]["ResourceId"];
            /** @description Type of the principal. */
            principalType: components["schemas"]["TeamPrincipalType"];
            /**
             * Format: date-time
             * @description Time when the principal became a member.
             */
            addedAt: string;
        };
        /** @description Request to add a member to a team. */
        TeamMemberAdd: {
            /** @description Type of the principal. */
            principalType: components["schemas"]["TeamPrincipalType"];
        };
        /** @description All members of a team. The order is `addedAt`. It is not a cursor page. A team has a maximum of 200 members. */
        TeamMemberList: {
            /** @description The members. */
            items: components["schemas"]["TeamMember"][];
        };
        /** @description One page of teams. The order is `name` in lowercase, compared by Unicode code point, then `id`. */
        TeamPage: {
            /** @description Items of the page. */
            items: components["schemas"]["Team"][];
            /** @description Token for the next page. No value means that this is the last page. */
            nextPageToken?: string;
        };
        /**
         * @description Type of the principal of a team member.
         *     A client must accept an unknown value in a response. A later release can add a value as a MINOR change.
         *     The closed schema of the event data `TicketAssignedData` applies to the producer only. A consumer must accept an unknown `assigneeType`.
         * @enum {string}
         */
        TeamPrincipalType: "user" | "agent";
        /**
         * @description Request to change a team. A field that is not present does not change. The request needs at least one field.
         *     A client cannot clear the description. To change it, send a new description of 1 to 500 characters.
         */
        TeamUpdate: {
            /** @description Name of the team. The name is unique. The service ignores case when it compares names. */
            name?: string;
            /** @description Description of the team. */
            description?: string;
        };
        /** @description A ticket of the helpdesk. */
        Ticket: {
            /** @description ID of the ticket. A UUID in lowercase text form. */
            id: components["schemas"]["ResourceId"];
            /**
             * Format: int64
             * @description Number of the ticket. The service sets it. A person can read it more easily than the ID.
             */
            number: number;
            /** @description Subject of the ticket. */
            subject: string;
            /** @description Description of the ticket. */
            description?: string;
            /** @description Status of the ticket. */
            status: components["schemas"]["TicketStatus"];
            /** @description Priority of the ticket. */
            priority: components["schemas"]["TicketPriority"];
            /** @description ID of the customer of the ticket. */
            customerId: components["schemas"]["ResourceId"];
            /** @description Channel of the ticket. A ticket that the API creates has the channel `api`. */
            channel: components["schemas"]["TicketChannel"];
            /**
             * Format: date-time
             * @description Time when the ticket was created.
             */
            createdAt: string;
            /**
             * Format: date-time
             * @description Time when the ticket was changed.
             */
            updatedAt: string;
            /** @description SLA state of the ticket. Present when the ticket has a timer. */
            sla?: components["schemas"]["TicketSla"];
            /** @description Team and assignee of the ticket. Present only when the ticket has a team or an assignee. */
            assignment?: components["schemas"]["TicketAssignment"];
        };
        /**
         * @description Data of the event `helpdesk.ticket.assigned`. It has IDs only.
         *     An assignment with no team and no assignee has no `teamId` and no `assigneeId`.
         */
        TicketAssignedData: {
            /** @description ID of the ticket. */
            ticketId: components["schemas"]["EventResourceId"];
            /**
             * Format: int64
             * @description Number of the ticket.
             */
            number: number;
            /** @description ID of the team after the change. */
            teamId?: components["schemas"]["EventResourceId"];
            /** @description ID of the assignee after the change. */
            assigneeId?: components["schemas"]["EventResourceId"];
            /** @description Type of the assignee after the change. */
            assigneeType?: components["schemas"]["TeamPrincipalType"];
            /** @description ID of the team before the change. */
            previousTeamId?: components["schemas"]["EventResourceId"];
            /** @description ID of the assignee before the change. */
            previousAssigneeId?: components["schemas"]["EventResourceId"];
        };
        /** @description The event `helpdesk.ticket.assigned`. The `subject` is `tickets/<id>`. */
        TicketAssignedEvent: {
            /**
             * @description CloudEvents version.
             * @enum {string}
             */
            specversion: "1.0";
            /** @description ID of the event. Unique for each `source`. */
            id: string;
            /**
             * Format: uri-reference
             * @description URI reference of the service that made the event, for example `/helpdesk`.
             */
            source: string;
            /** @description Type of the event. */
            type: components["schemas"]["EventType"];
            /**
             * Format: date-time
             * @description Time when the event happened.
             */
            time: string;
            /** @description ID of the resource, for example the ticket ID. */
            subject?: string;
            /**
             * @description Media type of `data`.
             * @enum {string}
             */
            datacontenttype: "application/json";
            /**
             * Format: uri
             * @description URI of the schema of `data`.
             */
            dataschema?: string;
            /** @description Data of the event. */
            data: components["schemas"]["TicketAssignedData"];
            /** @description The `sub` of the token: the ID of the principal. */
            actor: string;
            /** @description Type of the principal in `actor`. */
            actortype: components["schemas"]["PrincipalType"];
            /** @description The `act` of the token: the agent that acts for the user. */
            act?: string;
            /** @description Type of the principal in `act`. Set `act` and `acttype` together, or set neither. */
            acttype?: components["schemas"]["PrincipalType"];
            /** @description W3C trace context (CloudEvents distributed tracing extension). */
            traceparent?: string;
        };
        /**
         * @description The assignment of a ticket. It is present only when the ticket has a team or an assignee.
         *     The service always writes `assigneeType` with `assigneeId`, and never writes one without the other.
         *     The service never writes an assignment that has only `assignedAt`. The schema does not enforce these rules.
         */
        TicketAssignment: {
            /** @description ID of the team of the ticket. */
            teamId?: components["schemas"]["ResourceId"];
            /** @description ID of the principal that owns the ticket. */
            assigneeId?: components["schemas"]["ResourceId"];
            /** @description Type of the principal that owns the ticket. */
            assigneeType?: components["schemas"]["TeamPrincipalType"];
            /**
             * Format: date-time
             * @description Time when the team or the assignee changed last.
             */
            assignedAt: string;
        };
        /**
         * @description Request to assign a ticket. The body replaces the full assignment.
         *     A field that is not present is cleared. The body `{}` clears the assignment.
         */
        TicketAssignmentUpdate: {
            /** @description ID of the team. */
            teamId?: components["schemas"]["ResourceId"];
            /** @description ID of the assignee, or `me`. The value `me` is the `sub` of the token. */
            assigneeId?: string;
        };
        /**
         * @description Fields of a ticket that the event `helpdesk.ticket.updated` can name.
         * @enum {string}
         */
        TicketChangedField: "subject" | "description" | "priority";
        /**
         * @description Channel through which the helpdesk got a ticket.
         *     A client must accept an unknown value. A later release can add a value as a MINOR change.
         * @enum {string}
         */
        TicketChannel: "api" | "email" | "web";
        /** @description Request to create a ticket. The status of a new ticket is `open`. */
        TicketCreate: {
            /** @description Subject of the ticket. */
            subject: string;
            /** @description Description of the ticket. */
            description?: string;
            /** @description Priority of the ticket. The default is `normal`. */
            priority?: components["schemas"]["TicketPriority"];
            /** @description ID of the customer of the ticket. */
            customerId: components["schemas"]["ResourceId"];
        };
        /** @description Data of the event `helpdesk.ticket.created`. It has no free text and no personal data. */
        TicketCreatedData: {
            /** @description ID of the ticket. */
            ticketId: components["schemas"]["EventResourceId"];
            /**
             * Format: int64
             * @description Number of the ticket.
             */
            number: number;
            /** @description Status of the ticket. */
            status: components["schemas"]["TicketStatus"];
            /** @description Priority of the ticket. */
            priority: components["schemas"]["TicketPriority"];
            /** @description ID of the customer of the ticket. */
            customerId: components["schemas"]["EventResourceId"];
        };
        /** @description The event `helpdesk.ticket.created`. The `subject` is `tickets/<id>`. */
        TicketCreatedEvent: {
            /**
             * @description CloudEvents version.
             * @enum {string}
             */
            specversion: "1.0";
            /** @description ID of the event. Unique for each `source`. */
            id: string;
            /**
             * Format: uri-reference
             * @description URI reference of the service that made the event, for example `/helpdesk`.
             */
            source: string;
            /** @description Type of the event. */
            type: components["schemas"]["EventType"];
            /**
             * Format: date-time
             * @description Time when the event happened.
             */
            time: string;
            /** @description ID of the resource, for example the ticket ID. */
            subject?: string;
            /**
             * @description Media type of `data`.
             * @enum {string}
             */
            datacontenttype: "application/json";
            /**
             * Format: uri
             * @description URI of the schema of `data`.
             */
            dataschema?: string;
            /** @description Data of the event. */
            data: components["schemas"]["TicketCreatedData"];
            /** @description The `sub` of the token: the ID of the principal. */
            actor: string;
            /** @description Type of the principal in `actor`. */
            actortype: components["schemas"]["PrincipalType"];
            /** @description The `act` of the token: the agent that acts for the user. */
            act?: string;
            /** @description Type of the principal in `act`. Set `act` and `acttype` together, or set neither. */
            acttype?: components["schemas"]["PrincipalType"];
            /** @description W3C trace context (CloudEvents distributed tracing extension). */
            traceparent?: string;
        };
        /**
         * @description A message of a ticket: a message from the customer by email or by the web form, or a reply of an agent.
         *     The email address of a web form message is not verified. A person can type any address.
         *     The model has no email address and no header value.
         */
        TicketMessage: {
            /** @description ID of the message. */
            id: components["schemas"]["ResourceId"];
            /** @description ID of the ticket. */
            ticketId: components["schemas"]["ResourceId"];
            /** @description Kind of the message. */
            kind: components["schemas"]["TicketMessageKind"];
            /** @description ID of the customer. Only for the kinds `customer_email` and `customer_web`. */
            customerId?: components["schemas"]["ResourceId"];
            /**
             * @description True if the email checks of the helpdesk verified the sender. Only for the kinds `customer_email` and `customer_web`.
             *     For these kinds, the service always sends `senderVerified`. For the kind `customer_web`, the value is always `false`. A client must show a warning unless the value is `true`.
             */
            senderVerified?: boolean;
            /** @description The `sub` of the principal that wrote the reply. Only for the kind `agent_reply`. */
            authorId?: string;
            /**
             * @description Type of the principal that wrote the reply. Only for the kind `agent_reply`.
             *     It is `agent` if the principal is an agent or if an agent acts for the user.
             *     A reply from before this release has no `authorType`.
             */
            authorType?: components["schemas"]["TicketMessageAuthorType"];
            /** @description The `sub` of the agent that acted for the user. Only for the kind `agent_reply`. */
            actId?: string;
            /**
             * @description Text of the message. It is content from an unknown sender for the kinds `customer_email` and `customer_web`.
             *     If an inbound email has no text body, for example an email with only attachments, the service sets `text` to `(no text)`.
             */
            text: string;
            /** @description True if the service cut the text. */
            textTruncated: boolean;
            /** @description Metadata of the attachments. */
            attachments: components["schemas"]["TicketMessageAttachment"][];
            /** @description Delivery status of the reply. Only for the kind `agent_reply`. */
            deliveryStatus?: components["schemas"]["TicketMessageDeliveryStatus"];
            /** @description Reason of the failure. Only for the delivery status `failed`. */
            failureCode?: components["schemas"]["TicketReplyFailureCode"];
            /**
             * Format: date-time
             * @description Time when the message was created.
             */
            createdAt: string;
        };
        /** @description Metadata of a file that came with a message. The helpdesk does not keep the content. */
        TicketMessageAttachment: {
            /** @description Safe file name. */
            filename?: components["schemas"]["TicketMessageFileName"];
            /**
             * @description The content type that the sender declared, in lower case and with no parameter.
             *     The value is from an unknown sender. A client must not use it as the content type of a response.
             */
            contentType: string;
            /**
             * Format: int64
             * @description Size of the file in bytes.
             */
            sizeBytes: number;
        };
        /**
         * @description Type of the principal that wrote a reply.
         *     A client must accept an unknown value. A later release can add a value as a MINOR change.
         * @enum {string}
         */
        TicketMessageAuthorType: "user" | "agent" | "service" | "workflow";
        /**
         * @description Delivery status of a reply.
         *     A client must accept an unknown value. A later release can add a value as a MINOR change.
         * @enum {string}
         */
        TicketMessageDeliveryStatus: "pending" | "accepted" | "sent" | "failed";
        /**
         * @description Safe file name of an attachment.
         *     It has no slash, no backslash, no double quote, no control character, no format character, and no line or paragraph separator.
         *     It does not start with a dot. It does not end with a dot or a space.
         *     The pattern uses Unicode property classes. A client must use it in Unicode mode (the `u` flag in ECMAScript).
         */
        TicketMessageFileName: string;
        /**
         * @description Kind of a ticket message.
         *     A client must accept an unknown value. A later release can add a value as a MINOR change.
         * @enum {string}
         */
        TicketMessageKind: "customer_email" | "customer_web" | "agent_reply";
        /** @description One page of ticket messages. */
        TicketMessagePage: {
            /** @description Items of the page. */
            items: components["schemas"]["TicketMessage"][];
            /** @description Token for the next page. No value means that this is the last page. */
            nextPageToken?: string;
        };
        /** @description One page of tickets. */
        TicketPage: {
            /** @description Items of the page. */
            items: components["schemas"]["Ticket"][];
            /** @description Token for the next page. No value means that this is the last page. */
            nextPageToken?: string;
        };
        /**
         * @description Priority of a ticket.
         * @enum {string}
         */
        TicketPriority: "low" | "normal" | "high" | "urgent";
        /** @description Request to send a reply to the customer of a ticket. */
        TicketReplyCreate: {
            /** @description Text of the reply. */
            text: string;
        };
        /**
         * @description Reason why the delivery of a reply failed.
         *     A client must accept an unknown value. A later release can add a value as a MINOR change.
         * @enum {string}
         */
        TicketReplyFailureCode: "sender_not_allowed" | "recipient_suppressed" | "rejected" | "expired";
        /**
         * @description The SLA state of a ticket. It is present when the ticket has a timer.
         *     A ticket of a priority with no target, or a ticket from before the release with SLA timers, has no `sla`.
         *
         *     Rules of the timers:
         *     The timers count calendar time.
         *     The first response completes at the first `agent_reply` of the ticket.
         *     The resolution completes at the first change to `resolved` or `closed`.
         *     Stop rule: a change to `resolved` or `closed` before the first reply stops the first response timer.
         *     `stoppedAt` is the time of the change, and `completedAt` is not present. A later reply does not complete a stopped target.
         *     Pause rule: the resolution timer pauses while the status is `pending`. While it pauses, `dueAt` does not change.
         *     At the end of the pause, `dueAt` moves by the time of the pause.
         *     Priority change: a change of the priority applies the new policy to each target that is not complete, not stopped, and not breached.
         *     Case 1: the new policy has no target. `sla` does not show the target, and the target has no timer.
         *     Case 2: the ticket has no target and the new policy has one. A new target starts with `dueAt = createdAt + new target`, plus the paused time for the resolution.
         *     This applies to the first response only if the ticket has no `agent_reply` and is not resolved or closed.
         *     It applies to the resolution only if the ticket is not resolved or closed.
         *     Case 3: the new `dueAt` is in the past. The target breaches at once. The service marks it and writes `helpdesk.sla.breached`.
         *     A change of a policy applies only to new tickets and to later priority changes.
         *     A breach is final. A ticket that opens again gets no new timer.
         */
        TicketSla: {
            /** @description Timer of the first response. */
            firstResponse?: components["schemas"]["SlaTarget"];
            /** @description Timer of the resolution. */
            resolution?: components["schemas"]["SlaTarget"];
        };
        /**
         * @description Status of a ticket.
         * @enum {string}
         */
        TicketStatus: "open" | "pending" | "resolved" | "closed";
        /** @description Data of the event `helpdesk.ticket.status_changed`. */
        TicketStatusChangedData: {
            /** @description ID of the ticket. */
            ticketId: components["schemas"]["EventResourceId"];
            /**
             * Format: int64
             * @description Number of the ticket.
             */
            number: number;
            /** @description Status before the change. */
            from: components["schemas"]["TicketStatus"];
            /** @description Status after the change. */
            to: components["schemas"]["TicketStatus"];
        };
        /** @description The event `helpdesk.ticket.status_changed`. The `subject` is `tickets/<id>`. */
        TicketStatusChangedEvent: {
            /**
             * @description CloudEvents version.
             * @enum {string}
             */
            specversion: "1.0";
            /** @description ID of the event. Unique for each `source`. */
            id: string;
            /**
             * Format: uri-reference
             * @description URI reference of the service that made the event, for example `/helpdesk`.
             */
            source: string;
            /** @description Type of the event. */
            type: components["schemas"]["EventType"];
            /**
             * Format: date-time
             * @description Time when the event happened.
             */
            time: string;
            /** @description ID of the resource, for example the ticket ID. */
            subject?: string;
            /**
             * @description Media type of `data`.
             * @enum {string}
             */
            datacontenttype: "application/json";
            /**
             * Format: uri
             * @description URI of the schema of `data`.
             */
            dataschema?: string;
            /** @description Data of the event. */
            data: components["schemas"]["TicketStatusChangedData"];
            /** @description The `sub` of the token: the ID of the principal. */
            actor: string;
            /** @description Type of the principal in `actor`. */
            actortype: components["schemas"]["PrincipalType"];
            /** @description The `act` of the token: the agent that acts for the user. */
            act?: string;
            /** @description Type of the principal in `act`. Set `act` and `acttype` together, or set neither. */
            acttype?: components["schemas"]["PrincipalType"];
            /** @description W3C trace context (CloudEvents distributed tracing extension). */
            traceparent?: string;
        };
        /** @description Request to change a ticket. A field that is not present does not change. The request needs at least one field. */
        TicketUpdate: {
            /** @description Subject of the ticket. */
            subject?: string;
            /** @description Description of the ticket. */
            description?: string;
            /** @description Priority of the ticket. */
            priority?: components["schemas"]["TicketPriority"];
            /** @description Status of the ticket. */
            status?: components["schemas"]["TicketStatus"];
        };
        /** @description Data of the event `helpdesk.ticket.updated`. It names the changed fields. It does not give their values. */
        TicketUpdatedData: {
            /** @description ID of the ticket. */
            ticketId: components["schemas"]["EventResourceId"];
            /**
             * Format: int64
             * @description Number of the ticket.
             */
            number: number;
            /** @description Names of the fields that changed. */
            changedFields: components["schemas"]["TicketChangedField"][];
        };
        /** @description The event `helpdesk.ticket.updated`. The `subject` is `tickets/<id>`. */
        TicketUpdatedEvent: {
            /**
             * @description CloudEvents version.
             * @enum {string}
             */
            specversion: "1.0";
            /** @description ID of the event. Unique for each `source`. */
            id: string;
            /**
             * Format: uri-reference
             * @description URI reference of the service that made the event, for example `/helpdesk`.
             */
            source: string;
            /** @description Type of the event. */
            type: components["schemas"]["EventType"];
            /**
             * Format: date-time
             * @description Time when the event happened.
             */
            time: string;
            /** @description ID of the resource, for example the ticket ID. */
            subject?: string;
            /**
             * @description Media type of `data`.
             * @enum {string}
             */
            datacontenttype: "application/json";
            /**
             * Format: uri
             * @description URI of the schema of `data`.
             */
            dataschema?: string;
            /** @description Data of the event. */
            data: components["schemas"]["TicketUpdatedData"];
            /** @description The `sub` of the token: the ID of the principal. */
            actor: string;
            /** @description Type of the principal in `actor`. */
            actortype: components["schemas"]["PrincipalType"];
            /** @description The `act` of the token: the agent that acts for the user. */
            act?: string;
            /** @description Type of the principal in `act`. Set `act` and `acttype` together, or set neither. */
            acttype?: components["schemas"]["PrincipalType"];
            /** @description W3C trace context (CloudEvents distributed tracing extension). */
            traceparent?: string;
        };
        /**
         * @description A proof-of-work challenge in the ALTCHA format. The client finds the integer `number` from 0 to `maxnumber`
         *     with `SHA-256(salt + number) = challenge`. The `salt` has the expiry time of the challenge.
         */
        WebFormChallenge: {
            /** @description Algorithm of the challenge. */
            algorithm: components["schemas"]["WebFormChallengeAlgorithm"];
            /** @description The hash that the client must find, as 64 lowercase hexadecimal characters. */
            challenge: string;
            /**
             * Format: int32
             * @description The highest value of `number` that the client tries.
             *     The minimum is only for tests. A production deployment must use a much higher value.
             */
            maxnumber: number;
            /** @description The salt of the challenge. It has the expiry time of the challenge. */
            salt: string;
            /** @description The signature of the helpdesk, as 64 lowercase hexadecimal characters. */
            signature: string;
        };
        /**
         * @description Algorithm of a web form challenge.
         *     The helpdesk sends `SHA-256` in this release.
         *     A client must accept an unknown value. A client that cannot compute the value cannot solve the challenge and shows an error.
         *     A later release can add a value as a MINOR change.
         */
        WebFormChallengeAlgorithm: "SHA-256" | string;
        /**
         * @description A request from the public web form.
         *     The email address is not verified. A person can type any address.
         */
        WebFormSubmission: {
            /** @description Name of the person. */
            name: string;
            /** @description Email address that the person typed. The helpdesk does not verify it. */
            email: string;
            /** @description Subject of the request. */
            subject: string;
            /** @description Text of the request. It is content from an unknown sender. */
            text: string;
            /**
             * @description The solved challenge. It is the base64 of the JSON object with the fields
             *     `algorithm`, `challenge`, `number`, `salt`, and `signature`.
             */
            proof: string;
            /** @description Hidden field of the form. A person leaves it empty. A bot fills it. */
            website?: string;
        };
    };
    responses: never;
    parameters: {
        /** @description Maximum number of items in the page. */
        "CursorPageParams.pageSize": number;
        /** @description Opaque token from `nextPageToken` of the previous page. */
        "CursorPageParams.pageToken": string;
        /** @description Key of the request. The same key with the same body returns the first result. */
        IdempotencyKeyHeader: string;
        /**
         * @description Return only the tickets of this assignee. The value `me` is the `sub` of the token.
         *     If the `sub` is not a UUID, `me` gives an empty page. The value `none` gives the tickets that have no assignee.
         */
        "TicketFilters.assigneeId": string;
        /** @description Return only the tickets of this customer. */
        "TicketFilters.customerId": components["schemas"]["ResourceId"];
        /** @description Return only the tickets with this priority. */
        "TicketFilters.priority": components["schemas"]["TicketPriority"];
        /** @description `true` returns the tickets with a breached SLA target. `false` returns the tickets with no breached target. */
        "TicketFilters.slaBreached": boolean;
        /** @description Return only the tickets with this status. */
        "TicketFilters.status": components["schemas"]["TicketStatus"];
        /** @description Return only the tickets of this team. */
        "TicketFilters.teamId": components["schemas"]["ResourceId"];
        /** @description Maximum number of items in the page. */
        "TicketMessagePageParams.pageSize": number;
        /** @description Opaque token from `nextPageToken` of the previous page. */
        "TicketMessagePageParams.pageToken": string;
    };
    requestBodies: never;
    headers: never;
    pathItems: never;
}
export type $defs = Record<string, never>;
export interface operations {
    Customers_list: {
        parameters: {
            query?: {
                /** @description Opaque token from `nextPageToken` of the previous page. */
                pageToken?: components["parameters"]["CursorPageParams.pageToken"];
                /** @description Maximum number of items in the page. */
                pageSize?: components["parameters"]["CursorPageParams.pageSize"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page response with the no-store headers. */
            200: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CustomerPage"];
                };
            };
            /** @description The request is not valid. The response has the no-store headers. */
            400: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskBadRequest"];
                };
            };
            /** @description The request has no valid credentials. The response has the no-store headers. */
            401: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnauthorized"];
                };
            };
            /** @description The principal does not have the permission. The response has the no-store headers. */
            403: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskForbidden"];
                };
            };
            /** @description The service has an internal error. The response has the no-store headers. */
            500: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskInternalServerError"];
                };
            };
            /** @description The service is not available. The response has the no-store headers. */
            503: {
                headers: {
                    /** @description Seconds to wait before the next request. Optional. */
                    "Retry-After"?: number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskServiceUnavailable"];
                };
            };
        };
    };
    Customers_create: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CustomerCreate"];
            };
        };
        responses: {
            /** @description A created Customer response with the no-store headers. */
            201: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Customer"];
                };
            };
            /** @description The request is not valid. The response has the no-store headers. */
            400: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskBadRequest"];
                };
            };
            /** @description The request has no valid credentials. The response has the no-store headers. */
            401: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnauthorized"];
                };
            };
            /** @description The principal does not have the permission. The response has the no-store headers. */
            403: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskForbidden"];
                };
            };
            /** @description The request conflicts with the state of the resource. The response has the no-store headers. */
            409: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskConflict"];
                };
            };
            /** @description The request is well formed, but the service cannot process its content. The response has the no-store headers. */
            422: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnprocessableContent"];
                };
            };
            /** @description The service has an internal error. The response has the no-store headers. */
            500: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskInternalServerError"];
                };
            };
            /** @description The service is not available. The response has the no-store headers. */
            503: {
                headers: {
                    /** @description Seconds to wait before the next request. Optional. */
                    "Retry-After"?: number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskServiceUnavailable"];
                };
            };
        };
    };
    Customers_get: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description ID of the customer. */
                customerId: components["schemas"]["ResourceId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A Customer response with the no-store headers. */
            200: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Customer"];
                };
            };
            /** @description The request is not valid. The response has the no-store headers. */
            400: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskBadRequest"];
                };
            };
            /** @description The request has no valid credentials. The response has the no-store headers. */
            401: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnauthorized"];
                };
            };
            /** @description The principal does not have the permission. The response has the no-store headers. */
            403: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskForbidden"];
                };
            };
            /** @description The resource does not exist. The response has the no-store headers. */
            404: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskNotFound"];
                };
            };
            /** @description The service has an internal error. The response has the no-store headers. */
            500: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskInternalServerError"];
                };
            };
            /** @description The service is not available. The response has the no-store headers. */
            503: {
                headers: {
                    /** @description Seconds to wait before the next request. Optional. */
                    "Retry-After"?: number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskServiceUnavailable"];
                };
            };
        };
    };
    Customers_update: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description ID of the customer. */
                customerId: components["schemas"]["ResourceId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CustomerUpdate"];
            };
        };
        responses: {
            /** @description A Customer response with the no-store headers. */
            200: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Customer"];
                };
            };
            /** @description The request is not valid. The response has the no-store headers. */
            400: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskBadRequest"];
                };
            };
            /** @description The request has no valid credentials. The response has the no-store headers. */
            401: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnauthorized"];
                };
            };
            /** @description The principal does not have the permission. The response has the no-store headers. */
            403: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskForbidden"];
                };
            };
            /** @description The resource does not exist. The response has the no-store headers. */
            404: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskNotFound"];
                };
            };
            /** @description The request conflicts with the state of the resource. The response has the no-store headers. */
            409: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskConflict"];
                };
            };
            /** @description The request is well formed, but the service cannot process its content. The response has the no-store headers. */
            422: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnprocessableContent"];
                };
            };
            /** @description The service has an internal error. The response has the no-store headers. */
            500: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskInternalServerError"];
                };
            };
            /** @description The service is not available. The response has the no-store headers. */
            503: {
                headers: {
                    /** @description Seconds to wait before the next request. Optional. */
                    "Retry-After"?: number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskServiceUnavailable"];
                };
            };
        };
    };
    Customers_lookup: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CustomerLookup"];
            };
        };
        responses: {
            /** @description A Customer response with the no-store headers. */
            200: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Customer"];
                };
            };
            /** @description The request is not valid. The response has the no-store headers. */
            400: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskBadRequest"];
                };
            };
            /** @description The request has no valid credentials. The response has the no-store headers. */
            401: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnauthorized"];
                };
            };
            /** @description The principal does not have the permission. The response has the no-store headers. */
            403: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskForbidden"];
                };
            };
            /** @description The resource does not exist. The response has the no-store headers. */
            404: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskNotFound"];
                };
            };
            /** @description The service has an internal error. The response has the no-store headers. */
            500: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskInternalServerError"];
                };
            };
            /** @description The service is not available. The response has the no-store headers. */
            503: {
                headers: {
                    /** @description Seconds to wait before the next request. Optional. */
                    "Retry-After"?: number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskServiceUnavailable"];
                };
            };
        };
    };
    WebForm_createChallenge: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A web form challenge response with the no-store headers. */
            200: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["WebFormChallenge"];
                };
            };
            /** @description The resource does not exist. The response has the no-store headers. */
            404: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskNotFound"];
                };
            };
            /** @description The client sent too many requests. The response has the no-store headers. */
            429: {
                headers: {
                    /** @description Seconds to wait before the next request. */
                    "Retry-After": number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskTooManyRequests"];
                };
            };
            /** @description The service has an internal error. The response has the no-store headers. */
            500: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskInternalServerError"];
                };
            };
            /** @description The service is not available. The response has the no-store headers. */
            503: {
                headers: {
                    /** @description Seconds to wait before the next request. Optional. */
                    "Retry-After"?: number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskServiceUnavailable"];
                };
            };
        };
    };
    WebForm_submit: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["WebFormSubmission"];
            };
        };
        responses: {
            /** @description A web form submission was accepted. The response has no body and has the no-store headers. */
            202: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description The resource does not exist. The response has the no-store headers. */
            404: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskNotFound"];
                };
            };
            /** @description The request body is too large. The response has the no-store headers. */
            413: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskContentTooLarge"];
                };
            };
            /** @description The media type of the request is not supported. The response has the no-store headers. */
            415: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnsupportedMediaType"];
                };
            };
            /** @description The request is well formed, but the service cannot process its content. The response has the no-store headers. */
            422: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnprocessableContent"];
                };
            };
            /** @description The client sent too many requests. The response has the no-store headers. */
            429: {
                headers: {
                    /** @description Seconds to wait before the next request. */
                    "Retry-After": number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskTooManyRequests"];
                };
            };
            /** @description The service has an internal error. The response has the no-store headers. */
            500: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskInternalServerError"];
                };
            };
            /** @description The service is not available. The response has the no-store headers. */
            503: {
                headers: {
                    /** @description Seconds to wait before the next request. Optional. */
                    "Retry-After"?: number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskServiceUnavailable"];
                };
            };
        };
    };
    SlaPolicies_list: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description An SLA policy list response with the no-store headers. */
            200: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SlaPolicyList"];
                };
            };
            /** @description The request is not valid. The response has the no-store headers. */
            400: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskBadRequest"];
                };
            };
            /** @description The request has no valid credentials. The response has the no-store headers. */
            401: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnauthorized"];
                };
            };
            /** @description The principal does not have the permission. The response has the no-store headers. */
            403: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskForbidden"];
                };
            };
            /** @description The service has an internal error. The response has the no-store headers. */
            500: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskInternalServerError"];
                };
            };
            /** @description The service is not available. The response has the no-store headers. */
            503: {
                headers: {
                    /** @description Seconds to wait before the next request. Optional. */
                    "Retry-After"?: number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskServiceUnavailable"];
                };
            };
        };
    };
    SlaPolicies_update: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description Priority of the policy. */
                priority: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SlaPolicyUpdate"];
            };
        };
        responses: {
            /** @description An SLA policy response with the no-store headers. */
            200: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SlaPolicy"];
                };
            };
            /** @description The request is not valid. The response has the no-store headers. */
            400: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskBadRequest"];
                };
            };
            /** @description The request has no valid credentials. The response has the no-store headers. */
            401: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnauthorized"];
                };
            };
            /** @description The principal does not have the permission. The response has the no-store headers. */
            403: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskForbidden"];
                };
            };
            /** @description The resource does not exist. The response has the no-store headers. */
            404: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskNotFound"];
                };
            };
            /** @description The request is well formed, but the service cannot process its content. The response has the no-store headers. */
            422: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnprocessableContent"];
                };
            };
            /** @description The service has an internal error. The response has the no-store headers. */
            500: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskInternalServerError"];
                };
            };
            /** @description The service is not available. The response has the no-store headers. */
            503: {
                headers: {
                    /** @description Seconds to wait before the next request. Optional. */
                    "Retry-After"?: number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskServiceUnavailable"];
                };
            };
        };
    };
    Teams_list: {
        parameters: {
            query?: {
                /** @description Opaque token from `nextPageToken` of the previous page. */
                pageToken?: components["parameters"]["CursorPageParams.pageToken"];
                /** @description Maximum number of items in the page. */
                pageSize?: components["parameters"]["CursorPageParams.pageSize"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page response with the no-store headers. */
            200: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TeamPage"];
                };
            };
            /** @description The request is not valid. The response has the no-store headers. */
            400: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskBadRequest"];
                };
            };
            /** @description The request has no valid credentials. The response has the no-store headers. */
            401: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnauthorized"];
                };
            };
            /** @description The principal does not have the permission. The response has the no-store headers. */
            403: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskForbidden"];
                };
            };
            /** @description The service has an internal error. The response has the no-store headers. */
            500: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskInternalServerError"];
                };
            };
            /** @description The service is not available. The response has the no-store headers. */
            503: {
                headers: {
                    /** @description Seconds to wait before the next request. Optional. */
                    "Retry-After"?: number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskServiceUnavailable"];
                };
            };
        };
    };
    Teams_create: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["TeamCreate"];
            };
        };
        responses: {
            /** @description A created Team response with the no-store headers. */
            201: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Team"];
                };
            };
            /** @description The request is not valid. The response has the no-store headers. */
            400: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskBadRequest"];
                };
            };
            /** @description The request has no valid credentials. The response has the no-store headers. */
            401: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnauthorized"];
                };
            };
            /** @description The principal does not have the permission. The response has the no-store headers. */
            403: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskForbidden"];
                };
            };
            /** @description The request conflicts with the state of the resource. The response has the no-store headers. */
            409: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskConflict"];
                };
            };
            /** @description The request is well formed, but the service cannot process its content. The response has the no-store headers. */
            422: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnprocessableContent"];
                };
            };
            /** @description The service has an internal error. The response has the no-store headers. */
            500: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskInternalServerError"];
                };
            };
            /** @description The service is not available. The response has the no-store headers. */
            503: {
                headers: {
                    /** @description Seconds to wait before the next request. Optional. */
                    "Retry-After"?: number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskServiceUnavailable"];
                };
            };
        };
    };
    Teams_get: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description ID of the team. */
                teamId: components["schemas"]["ResourceId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A Team response with the no-store headers. */
            200: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Team"];
                };
            };
            /** @description The request is not valid. The response has the no-store headers. */
            400: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskBadRequest"];
                };
            };
            /** @description The request has no valid credentials. The response has the no-store headers. */
            401: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnauthorized"];
                };
            };
            /** @description The principal does not have the permission. The response has the no-store headers. */
            403: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskForbidden"];
                };
            };
            /** @description The resource does not exist. The response has the no-store headers. */
            404: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskNotFound"];
                };
            };
            /** @description The service has an internal error. The response has the no-store headers. */
            500: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskInternalServerError"];
                };
            };
            /** @description The service is not available. The response has the no-store headers. */
            503: {
                headers: {
                    /** @description Seconds to wait before the next request. Optional. */
                    "Retry-After"?: number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskServiceUnavailable"];
                };
            };
        };
    };
    Teams_delete: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description ID of the team. */
                teamId: components["schemas"]["ResourceId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A 204 response with the no-store headers. */
            204: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description The request is not valid. The response has the no-store headers. */
            400: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskBadRequest"];
                };
            };
            /** @description The request has no valid credentials. The response has the no-store headers. */
            401: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnauthorized"];
                };
            };
            /** @description The principal does not have the permission. The response has the no-store headers. */
            403: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskForbidden"];
                };
            };
            /** @description The resource does not exist. The response has the no-store headers. */
            404: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskNotFound"];
                };
            };
            /** @description The request conflicts with the state of the resource. The response has the no-store headers. */
            409: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskConflict"];
                };
            };
            /** @description The service has an internal error. The response has the no-store headers. */
            500: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskInternalServerError"];
                };
            };
            /** @description The service is not available. The response has the no-store headers. */
            503: {
                headers: {
                    /** @description Seconds to wait before the next request. Optional. */
                    "Retry-After"?: number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskServiceUnavailable"];
                };
            };
        };
    };
    Teams_update: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description ID of the team. */
                teamId: components["schemas"]["ResourceId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["TeamUpdate"];
            };
        };
        responses: {
            /** @description A Team response with the no-store headers. */
            200: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Team"];
                };
            };
            /** @description The request is not valid. The response has the no-store headers. */
            400: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskBadRequest"];
                };
            };
            /** @description The request has no valid credentials. The response has the no-store headers. */
            401: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnauthorized"];
                };
            };
            /** @description The principal does not have the permission. The response has the no-store headers. */
            403: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskForbidden"];
                };
            };
            /** @description The resource does not exist. The response has the no-store headers. */
            404: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskNotFound"];
                };
            };
            /** @description The request conflicts with the state of the resource. The response has the no-store headers. */
            409: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskConflict"];
                };
            };
            /** @description The request is well formed, but the service cannot process its content. The response has the no-store headers. */
            422: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnprocessableContent"];
                };
            };
            /** @description The service has an internal error. The response has the no-store headers. */
            500: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskInternalServerError"];
                };
            };
            /** @description The service is not available. The response has the no-store headers. */
            503: {
                headers: {
                    /** @description Seconds to wait before the next request. Optional. */
                    "Retry-After"?: number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskServiceUnavailable"];
                };
            };
        };
    };
    TeamMembers_list: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description ID of the team. */
                teamId: components["schemas"]["ResourceId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A member list response with the no-store headers. */
            200: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TeamMemberList"];
                };
            };
            /** @description The request is not valid. The response has the no-store headers. */
            400: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskBadRequest"];
                };
            };
            /** @description The request has no valid credentials. The response has the no-store headers. */
            401: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnauthorized"];
                };
            };
            /** @description The principal does not have the permission. The response has the no-store headers. */
            403: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskForbidden"];
                };
            };
            /** @description The resource does not exist. The response has the no-store headers. */
            404: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskNotFound"];
                };
            };
            /** @description The service has an internal error. The response has the no-store headers. */
            500: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskInternalServerError"];
                };
            };
            /** @description The service is not available. The response has the no-store headers. */
            503: {
                headers: {
                    /** @description Seconds to wait before the next request. Optional. */
                    "Retry-After"?: number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskServiceUnavailable"];
                };
            };
        };
    };
    TeamMembers_add: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description ID of the team. */
                teamId: components["schemas"]["ResourceId"];
                /** @description ID of the principal. */
                principalId: components["schemas"]["ResourceId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["TeamMemberAdd"];
            };
        };
        responses: {
            /** @description A TeamMember response with the no-store headers. */
            200: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TeamMember"];
                };
            };
            /** @description The request is not valid. The response has the no-store headers. */
            400: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskBadRequest"];
                };
            };
            /** @description The request has no valid credentials. The response has the no-store headers. */
            401: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnauthorized"];
                };
            };
            /** @description The principal does not have the permission. The response has the no-store headers. */
            403: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskForbidden"];
                };
            };
            /** @description The resource does not exist. The response has the no-store headers. */
            404: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskNotFound"];
                };
            };
            /** @description The request conflicts with the state of the resource. The response has the no-store headers. */
            409: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskConflict"];
                };
            };
            /** @description The request is well formed, but the service cannot process its content. The response has the no-store headers. */
            422: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnprocessableContent"];
                };
            };
            /** @description The service has an internal error. The response has the no-store headers. */
            500: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskInternalServerError"];
                };
            };
            /** @description The service is not available. The response has the no-store headers. */
            503: {
                headers: {
                    /** @description Seconds to wait before the next request. Optional. */
                    "Retry-After"?: number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskServiceUnavailable"];
                };
            };
        };
    };
    TeamMembers_remove: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description ID of the team. */
                teamId: components["schemas"]["ResourceId"];
                /** @description ID of the principal. */
                principalId: components["schemas"]["ResourceId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A 204 response with the no-store headers. */
            204: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description The request is not valid. The response has the no-store headers. */
            400: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskBadRequest"];
                };
            };
            /** @description The request has no valid credentials. The response has the no-store headers. */
            401: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnauthorized"];
                };
            };
            /** @description The principal does not have the permission. The response has the no-store headers. */
            403: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskForbidden"];
                };
            };
            /** @description The resource does not exist. The response has the no-store headers. */
            404: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskNotFound"];
                };
            };
            /** @description The service has an internal error. The response has the no-store headers. */
            500: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskInternalServerError"];
                };
            };
            /** @description The service is not available. The response has the no-store headers. */
            503: {
                headers: {
                    /** @description Seconds to wait before the next request. Optional. */
                    "Retry-After"?: number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskServiceUnavailable"];
                };
            };
        };
    };
    Tickets_list: {
        parameters: {
            query?: {
                /** @description Opaque token from `nextPageToken` of the previous page. */
                pageToken?: components["parameters"]["CursorPageParams.pageToken"];
                /** @description Maximum number of items in the page. */
                pageSize?: components["parameters"]["CursorPageParams.pageSize"];
                /** @description Return only the tickets with this status. */
                status?: components["parameters"]["TicketFilters.status"];
                /** @description Return only the tickets with this priority. */
                priority?: components["parameters"]["TicketFilters.priority"];
                /** @description Return only the tickets of this customer. */
                customerId?: components["parameters"]["TicketFilters.customerId"];
                /** @description `true` returns the tickets with a breached SLA target. `false` returns the tickets with no breached target. */
                slaBreached?: components["parameters"]["TicketFilters.slaBreached"];
                /** @description Return only the tickets of this team. */
                teamId?: components["parameters"]["TicketFilters.teamId"];
                /**
                 * @description Return only the tickets of this assignee. The value `me` is the `sub` of the token.
                 *     If the `sub` is not a UUID, `me` gives an empty page. The value `none` gives the tickets that have no assignee.
                 */
                assigneeId?: components["parameters"]["TicketFilters.assigneeId"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page response with the no-store headers. */
            200: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TicketPage"];
                };
            };
            /** @description The request is not valid. The response has the no-store headers. */
            400: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskBadRequest"];
                };
            };
            /** @description The request has no valid credentials. The response has the no-store headers. */
            401: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnauthorized"];
                };
            };
            /** @description The principal does not have the permission. The response has the no-store headers. */
            403: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskForbidden"];
                };
            };
            /** @description The service has an internal error. The response has the no-store headers. */
            500: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskInternalServerError"];
                };
            };
            /** @description The service is not available. The response has the no-store headers. */
            503: {
                headers: {
                    /** @description Seconds to wait before the next request. Optional. */
                    "Retry-After"?: number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskServiceUnavailable"];
                };
            };
        };
    };
    Tickets_create: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["TicketCreate"];
            };
        };
        responses: {
            /** @description A created Ticket response with the no-store headers. */
            201: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Ticket"];
                };
            };
            /** @description The request is not valid. The response has the no-store headers. */
            400: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskBadRequest"];
                };
            };
            /** @description The request has no valid credentials. The response has the no-store headers. */
            401: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnauthorized"];
                };
            };
            /** @description The principal does not have the permission. The response has the no-store headers. */
            403: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskForbidden"];
                };
            };
            /** @description The request is well formed, but the service cannot process its content. The response has the no-store headers. */
            422: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnprocessableContent"];
                };
            };
            /** @description The service has an internal error. The response has the no-store headers. */
            500: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskInternalServerError"];
                };
            };
            /** @description The service is not available. The response has the no-store headers. */
            503: {
                headers: {
                    /** @description Seconds to wait before the next request. Optional. */
                    "Retry-After"?: number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskServiceUnavailable"];
                };
            };
        };
    };
    Tickets_get: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description ID of the ticket. */
                ticketId: components["schemas"]["ResourceId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A Ticket response with the no-store headers. */
            200: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Ticket"];
                };
            };
            /** @description The request is not valid. The response has the no-store headers. */
            400: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskBadRequest"];
                };
            };
            /** @description The request has no valid credentials. The response has the no-store headers. */
            401: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnauthorized"];
                };
            };
            /** @description The principal does not have the permission. The response has the no-store headers. */
            403: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskForbidden"];
                };
            };
            /** @description The resource does not exist. The response has the no-store headers. */
            404: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskNotFound"];
                };
            };
            /** @description The service has an internal error. The response has the no-store headers. */
            500: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskInternalServerError"];
                };
            };
            /** @description The service is not available. The response has the no-store headers. */
            503: {
                headers: {
                    /** @description Seconds to wait before the next request. Optional. */
                    "Retry-After"?: number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskServiceUnavailable"];
                };
            };
        };
    };
    Tickets_update: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description ID of the ticket. */
                ticketId: components["schemas"]["ResourceId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["TicketUpdate"];
            };
        };
        responses: {
            /** @description A Ticket response with the no-store headers. */
            200: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Ticket"];
                };
            };
            /** @description The request is not valid. The response has the no-store headers. */
            400: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskBadRequest"];
                };
            };
            /** @description The request has no valid credentials. The response has the no-store headers. */
            401: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnauthorized"];
                };
            };
            /** @description The principal does not have the permission. The response has the no-store headers. */
            403: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskForbidden"];
                };
            };
            /** @description The resource does not exist. The response has the no-store headers. */
            404: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskNotFound"];
                };
            };
            /** @description The request is well formed, but the service cannot process its content. The response has the no-store headers. */
            422: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnprocessableContent"];
                };
            };
            /** @description The service has an internal error. The response has the no-store headers. */
            500: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskInternalServerError"];
                };
            };
            /** @description The service is not available. The response has the no-store headers. */
            503: {
                headers: {
                    /** @description Seconds to wait before the next request. Optional. */
                    "Retry-After"?: number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskServiceUnavailable"];
                };
            };
        };
    };
    Tickets_assign: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description ID of the ticket. */
                ticketId: components["schemas"]["ResourceId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["TicketAssignmentUpdate"];
            };
        };
        responses: {
            /** @description A Ticket response with the no-store headers. */
            200: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Ticket"];
                };
            };
            /** @description The request is not valid. The response has the no-store headers. */
            400: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskBadRequest"];
                };
            };
            /** @description The request has no valid credentials. The response has the no-store headers. */
            401: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnauthorized"];
                };
            };
            /** @description The principal does not have the permission. The response has the no-store headers. */
            403: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskForbidden"];
                };
            };
            /** @description The resource does not exist. The response has the no-store headers. */
            404: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskNotFound"];
                };
            };
            /** @description The request conflicts with the state of the resource. The response has the no-store headers. */
            409: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskConflict"];
                };
            };
            /** @description The request is well formed, but the service cannot process its content. The response has the no-store headers. */
            422: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnprocessableContent"];
                };
            };
            /** @description The service has an internal error. The response has the no-store headers. */
            500: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskInternalServerError"];
                };
            };
            /** @description The service is not available. The response has the no-store headers. */
            503: {
                headers: {
                    /** @description Seconds to wait before the next request. Optional. */
                    "Retry-After"?: number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskServiceUnavailable"];
                };
            };
        };
    };
    TicketMessages_list: {
        parameters: {
            query?: {
                /** @description Opaque token from `nextPageToken` of the previous page. */
                pageToken?: components["parameters"]["TicketMessagePageParams.pageToken"];
                /** @description Maximum number of items in the page. */
                pageSize?: components["parameters"]["TicketMessagePageParams.pageSize"];
            };
            header?: never;
            path: {
                /** @description ID of the ticket. */
                ticketId: components["schemas"]["ResourceId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page response with the no-store headers. */
            200: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TicketMessagePage"];
                };
            };
            /** @description The request is not valid. The response has the no-store headers. */
            400: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskBadRequest"];
                };
            };
            /** @description The request has no valid credentials. The response has the no-store headers. */
            401: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnauthorized"];
                };
            };
            /** @description The principal does not have the permission. The response has the no-store headers. */
            403: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskForbidden"];
                };
            };
            /** @description The resource does not exist. The response has the no-store headers. */
            404: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskNotFound"];
                };
            };
            /** @description The client sent too many requests. The response has the no-store headers. */
            429: {
                headers: {
                    /** @description Seconds to wait before the next request. */
                    "Retry-After": number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskTooManyRequests"];
                };
            };
            /** @description The service has an internal error. The response has the no-store headers. */
            500: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskInternalServerError"];
                };
            };
            /** @description The service is not available. The response has the no-store headers. */
            503: {
                headers: {
                    /** @description Seconds to wait before the next request. Optional. */
                    "Retry-After"?: number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskServiceUnavailable"];
                };
            };
        };
    };
    TicketMessages_reply: {
        parameters: {
            query?: never;
            header?: {
                /** @description Key of the request. The same key with the same body returns the first result. */
                "Idempotency-Key"?: components["parameters"]["IdempotencyKeyHeader"];
            };
            path: {
                /** @description ID of the ticket. */
                ticketId: components["schemas"]["ResourceId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["TicketReplyCreate"];
            };
        };
        responses: {
            /** @description An accepted reply with the no-store headers. The delivery status is `pending`. */
            202: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TicketMessage"];
                };
            };
            /** @description The request is not valid. The response has the no-store headers. */
            400: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskBadRequest"];
                };
            };
            /** @description The request has no valid credentials. The response has the no-store headers. */
            401: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnauthorized"];
                };
            };
            /** @description The principal does not have the permission. The response has the no-store headers. */
            403: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskForbidden"];
                };
            };
            /** @description The resource does not exist. The response has the no-store headers. */
            404: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskNotFound"];
                };
            };
            /** @description The request conflicts with the state of the resource. The response has the no-store headers. */
            409: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    /** @description Seconds to wait before the next request. */
                    "Retry-After"?: number;
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskConflict"] | components["schemas"]["HelpdeskRequestInProgress"];
                };
            };
            /** @description The request is well formed, but the service cannot process its content. The response has the no-store headers. */
            422: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskUnprocessableContent"];
                };
            };
            /** @description The client sent too many requests. The response has the no-store headers. */
            429: {
                headers: {
                    /** @description Seconds to wait before the next request. */
                    "Retry-After": number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskTooManyRequests"];
                };
            };
            /** @description The service has an internal error. The response has the no-store headers. */
            500: {
                headers: {
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskInternalServerError"];
                };
            };
            /** @description The service is not available. The response has the no-store headers. */
            503: {
                headers: {
                    /** @description Seconds to wait before the next request. Optional. */
                    "Retry-After"?: number;
                    /** @description Cache rule. */
                    "Cache-Control": "no-store";
                    /** @description Cache rule for old HTTP/1.0 caches. */
                    Pragma: "no-cache";
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["HelpdeskServiceUnavailable"];
                };
            };
        };
    };
}
