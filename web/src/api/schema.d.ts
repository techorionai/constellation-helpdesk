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
        /**
         * Format: uuid
         * @description A UUID in lowercase text form. The pattern is RE2 syntax.
         */
        ResourceId: string;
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
        };
        /**
         * @description Fields of a ticket that the event `helpdesk.ticket.updated` can name.
         * @enum {string}
         */
        TicketChangedField: "subject" | "description" | "priority";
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
    };
    responses: never;
    parameters: {
        /** @description Maximum number of items in the page. */
        "CursorPageParams.pageSize": number;
        /** @description Opaque token from `nextPageToken` of the previous page. */
        "CursorPageParams.pageToken": string;
        /** @description Return only the tickets of this customer. */
        "TicketFilters.customerId": components["schemas"]["ResourceId"];
        /** @description Return only the tickets with this priority. */
        "TicketFilters.priority": components["schemas"]["TicketPriority"];
        /** @description Return only the tickets with this status. */
        "TicketFilters.status": components["schemas"]["TicketStatus"];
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
}
