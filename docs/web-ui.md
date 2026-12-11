# Web UI

For the tasks of each role, see the [user guide](user-guide.md).

The helpdesk has a web UI. It is a single-page app (SPA) with React and Mantine. It uses `constellation-ui-kit` `v0.8.0` and Mantine `9.9.0`. The Go binary embeds the built UI and serves it on the public listener. The UI and the API use one origin. The entry file `src/main.tsx` imports `font.css` of the kit first. It gives the Inter font. The Vite build never makes a `data:` URL for a font file (`build.assetsInlineLimit`), because the CSP has no `font-src` and a `data:` font is blocked.

The UI has a page for each operation of the current API. For tickets and for customers, it has a list, a detail page, and a form for a new record. It also has the teams page and the SLA policy page. It also has one public page, the request form at `/support`.

## Pages

Each page in this table needs a login. The public page `/support` is in its own section. Each action of a page calls one REST operation. Each operation has an MCP tool with the same command (VISION sections 4 and 11.1).

| Route | Page | Operations | MCP tool of each operation |
| ----- | ---- | ---------- | -------------------------- |
| `/tickets` | Ticket list with filters, the assignee column, the SLA column, and the filters "Assignee", "Team", and "SLA breached" | `Tickets_list`, `Teams_list` | `ToolListTickets`, `ToolListTeams` |
| `/tickets/new` | New ticket form | `Tickets_create`, `Customers_list`, `Customers_lookup` | `ToolCreateTicket`, `ToolListCustomers`, `ToolLookupCustomer` |
| `/tickets/:ticketId` | Ticket page in the record detail layout: the header with the status and the priority, the description and the conversation panels, the composer, and the side panel with the properties, the SLA timers, and the details | `Tickets_get`, `Tickets_update`, `Tickets_assign`, `Teams_list`, `Teams_get`, `TeamMembers_list`, `Customers_get`, `TicketMessages_list`, `TicketMessages_reply` | `ToolGetTicket`, `ToolUpdateTicket`, `ToolAssignTicket`, `ToolListTeams`, `ToolGetTeam`, `ToolListTeamMembers`, `ToolGetCustomer`, `ToolListMessages`, `ToolReplyToTicket` |
| `/customers` | Customer list and lookup by email | `Customers_list`, `Customers_lookup` | `ToolListCustomers`, `ToolLookupCustomer` |
| `/customers/new` | New customer form | `Customers_create` | `ToolCreateCustomer` |
| `/customers/:customerId` | Customer page in the record detail layout: the identity block (avatar, name, and email) in the header, the tickets of the customer in the main column, and the side panel with the phone and the times | `Customers_get`, `Customers_update`, `Tickets_list` with `customerId` | `ToolGetCustomer`, `ToolUpdateCustomer`, `ToolListTickets` |
| `/teams` | Teams page with the team drawer and its members | `Teams_list`, `Teams_get`, `Teams_create`, `Teams_update`, `Teams_delete`, `TeamMembers_list`, `TeamMembers_add`, `TeamMembers_remove` | `ToolListTeams`, `ToolGetTeam`, `ToolCreateTeam`, `ToolUpdateTeam`, `ToolDeleteTeam`, `ToolListTeamMembers`, `ToolAddTeamMember`, `ToolRemoveTeamMember` |
| `/settings/sla` | SLA policy page | `SlaPolicies_list`, `SlaPolicies_update` | `ToolListSlaPolicies`, `ToolUpdateSlaPolicy` |

The ticket page and the customer page are at the paths of the link templates. See `docs/mcp.md`.

### Page titles

Each page and each page state sets the document title to "<page> - Helpdesk" (WCAG 2.4.2, guideline 5.2). The hook `usePageTitle` in `src/lib/pageTitle.ts` sets it. The page name is the text of the `h1`, with two exceptions that keep personal data out of the browser history and the tab list.

| Route or state | Document title |
| -------------- | -------------- |
| `/tickets` | "Tickets - Helpdesk" |
| `/tickets/new` | "New ticket - Helpdesk" |
| `/tickets/:ticketId` | "Ticket <number> - Helpdesk". It has the number and not the subject. The `h1` is "#<number> <subject>", and the title stays "Ticket <number>". While the page loads, or after a load error: "Ticket - Helpdesk". |
| `/customers` | "Customers - Helpdesk" |
| `/customers/new` | "New customer - Helpdesk" |
| `/customers/:customerId` | "Customer - Helpdesk". It has no customer name. |
| `/teams` | "Teams - Helpdesk" |
| `/settings/sla` | "SLA policies - Helpdesk" |
| Unknown path, or a record that does not exist | "Page not found - Helpdesk". `NotFound` sets it. |
| A page without its read or write scope | The title of the page. The fallback `PermissionDenied` sets it, because the page does not mount. |
| `/support` | "Contact support - Helpdesk" |
| No help desk role | "No help desk role - Helpdesk" |
| Config loading | "Helpdesk" |
| Config error page | "The app cannot start - Helpdesk" |

`useDocumentTitle` does not restore the old title, so each state sets its own title. Only one component sets the title of a state. A view that renders `NotFound` calls `usePageTitle(null)`, which does not change the title. The login page and the callback page of the kit, and the render error page of the kit `ErrorBoundary`, set no title. They keep the title of the state before them.

- A route parameter that is not a UUID shows the "Page not found" page and sends no request. The UI also ignores a `customerId` query value that is not a UUID.
- The ticket list and the customer list use `DataTable` of `mantine-datatable` `9.8.5` with `dataTableDefaults` of the kit. See "Lists".
- The ticket page has no change form. Each field saves on its own. See "The ticket page". The customer page saves each field on its own with one `PATCH` that has only that field. The SLA policy page has a table. The edit button of a row opens a drawer with "Cancel" and "Save policy". A changed drawer asks before it closes with "Leave page" and "Stay on page". The create pages ask in the same way when "Cancel" has a changed form. An update cannot remove the description or the phone number, so the field needs a value if the value exists.
- The new ticket form finds a customer by exact email, or by a list of the first page of customers.
- The forms check the length limits of `docs/api.md` before a request. The server stays the source of truth. See "Forms".
- Each data area has 4 states. The first load of a list shows a skeleton. A page change of a list shows the old rows with a loader. A detail page shows a loader. An error shows the Problem with a "Try again" button. A 403 on a page load shows "You do not have permission to see this page." with no button. A list with no data shows an empty state with a Tabler icon. The ticket list with a filter shows "No tickets match this filter." and a "Clear filters" button.

### Lists

The API lists have a cursor (`pageToken`) with no total count, no sort parameter, and no previous-page token. The order is `createdAt` descending, so each list shows the description "Newest first.". The columns have no sort control.

- The URL has the filters, `pageSize`, `pageToken`, and `page`. `page` is the page number for the range text only. A link and the back button of the browser keep the state. Each page is a new history entry, so the back button goes to the previous page.
- The page sizes are 25, 50, and 100. The default is 25. A value that is not in the list gives 25. The UI sends `pageSize` to the API.
- The pager is in the footer of the list card. It has the icon buttons "First page" and "Next page", the range text (for example "1 to 25" and "26 to 50"), and the select "Rows per page". "First page" shows only after page 1. Without `pageToken`, the pager shows the first range and ignores `page`. When `page` is not an integer of 2 or more, the pager shows no range text. While the next page loads, the list shows the old rows, and "Next page" stays with a loader.
- A change of a filter or of the page size clears `pageToken` and `page`.
- The API gives 400 `invalid_page_token` for an old bookmark or a changed URL. The list then shows "This page link is not valid." and a "First page" button. The button removes `pageToken` and `page` and keeps the filters.
- The pager is not in the DOM when the list has one page. It has the range text, for example "1 to 25", from the page number and the page size. The API gives no total, so the text has no total. With a page token and no page number in the URL, the range text does not show. "First page" shows only after the first page. "Next page" shows only when the page has a next page token. The pager has no disabled button. While the next page loads, "Next page" stays, shows a loader, sends nothing, and keeps the focus. When the loaded page is the last page, "Next page" goes away and the focus goes to "First page". The customer list and the teams list use the same pager.
- A list page is one list card: the toolbar, the table, and the pager in one surface with one outer border. Below the `sm` breakpoint, the ticket list shows a card for each ticket (a list with the name "Tickets"). A card has the subject as a link, the status, the priority, and the SLA text on one row, and the meta line "#<number> · <assignee> · <time>". From `sm` up, the table shows. The switch is a CSS switch with `hiddenFrom` and `visibleFrom`, so a hidden view is not in the accessibility tree. With no ticket and no filter value, the list has no toolbar and the page header has no "New ticket" button. The empty state has the button.
- Ticket list columns: Ticket (the subject as a link and the meta line "#<number> · Created <relative time>"), Status (the kit `StatusDot` with `statusColor` and the text of `statusLabel`, for example "Open"), Priority (the kit `PriorityLabel`), Assignee (the kit avatar and the name, or a dashed ring and the dimmed text "Unassigned"), and SLA (colored text, not a badge). The ticket list has no channel and no created column. The filters "Status", "Priority", "Assignee", "Team", and "SLA breached" are in the toolbar. Each filter has a compact visible label, the placeholder "Any", and no "All" option. A filter with a value shows a clear button in place of the chevron. "Clear filters" shows only when a filter has a value. The filter "Assignee" has the values "Assigned to me" (`assigneeId=me`) and "Unassigned" (`assigneeId=none`). The URL never has a user ID. The filter "Team" has the first 200 teams (`teamId`). The filter `customerId` from "View all tickets" is a removable pill "Customer". Below the `sm` breakpoint, the filters are in a drawer that the button "Filters (<count>)" opens.
- Customer list columns: name (the avatar and a link), email, phone (or the dimmed text "No phone number"), and created. The search field "Find a customer by email" has a visible label and no button. It runs a lookup 300 ms after the last key when the value is a valid email. A match shows as one row with the text "One customer has this email. Select the name, or push Enter in the search field, to open the customer." The customer page opens only when the user selects the name or pushes Enter. The route does not change while the user types. The teams page is one table with the columns Name (the team name as a button that opens the drawer, and the description or "No description" below it), Members (a right aligned number), Changed (from `sm`), and the actions menu "Actions for <team>" with `helpdesk:team:write`.
- The customer page is a record detail page (guideline 5.8). The breadcrumb is "Customers". The header has the avatar, the `h1` with the name, and the email below it. "More actions" has "Edit name" and "Edit email" with `helpdesk:customer:write`. The side panel (the name "Customer details") has "Contact" with the phone and an edit button, and "Details" with the created and changed times. Each save sends one `PATCH` and shows "Name changed", "Email changed", or "Phone changed". A phone number that exists cannot be removed: the error is "The phone number cannot be removed." A user without `helpdesk:customer:write` sees the read views. The main column has the `h2` "Tickets", the link "View all tickets" to `/tickets?customerId=<id>`, and a `DataTable` with the first 25 tickets: the ticket (the subject as a link and the meta line), the status, the priority, and the SLA text. With more tickets, the text "Newest first. The list shows the first 25 tickets." shows. A user without `helpdesk:ticket:read` sees "You do not have permission to see the tickets."
- The team drawer has the team name as the title, the description, the `h3` "Members" with "Add member", and a `DataTable` of the members with the avatar and the name, the relative time of "Added" (a meta line below the name under `sm`), and the icon button "Remove <name>". "Add me" shows only when the current user is not a member. While a removal runs, its button shows a loader. A team with no members shows "This team has no members."
- `src/lib/status.ts` gives the texts and the colors. `statusColor` and `statusLabel`: `open` "Open" `constellation`, `pending` "Pending" `orange`, `resolved` "Resolved" `green`, `closed` "Closed" `gray`, and `gray` and the raw value for an unknown value. The color is only for the dot of the kit `StatusDot`. `priorityLabel` gives "Low", "Normal", "High", and "Urgent". The kit `PriorityLabel` has the icon and the color of the level. `channelLabel` gives "API", "Email", and "Web form". The channel shows as text on the ticket page only.

### Spotlight

`Ctrl K` (`⌘ K` on macOS) or the "Search" button of the header opens the Spotlight.

- Actions: go to "Tickets", "Customers", and "SLA policies" (the nav rule of "Write actions and scopes"). "New ticket" and "New customer" show only with the write scope. Each action has a Tabler icon, a label, and a description.
- The search waits 300 ms after the last key. A UUID calls `Tickets_get` and `Customers_get`. An email address calls `Customers_lookup`. Each other text shows "Type a ticket ID or a customer email address." and sends no request. The search skips an operation when the user does not have its read scope.
- A 404 or a 403 gives no result for that operation. When no call finds a record, the Spotlight shows "No ticket or customer found.". A status 0, 408, 429, or 500 to 599 shows "The search failed. Try again.". When another call finds a record, the Spotlight shows the record and the failure text under it. When the user has no scope for a call of the value, the Spotlight shows "You do not have the permission to search for this value." and sends no request. The search shows at most 10 results.
- The search queries use the keys `ticketKeys.detail(id)`, `customerKeys.detail(id)`, and `customerKeys.lookup(email)`. They do not start the progress bar. The lookup result is stale at once (`staleTime: 0`), so a new search calls `Customers_lookup` again.

### Progress bar

The kit `AppLayout` renders the navigation progress bar. The hook `useFetchProgress` of `src/lib/progress.ts` starts the bar when the first load of a query starts. A first load is a query with no data yet. The hook completes the bar when no first load runs. A background refetch, a page change of a list, and a Spotlight search do not start the bar. A query that shows placeholder data (`keepPreviousData`) is not a first load.

### The public request form

The route `/support` is a public page. It needs no login. It is the page of the web form channel (see `web-form.md`).

| Route | Page | Operations | MCP tool |
| ----- | ---- | ---------- | -------- |
| `/support` | Request form with the fields name, email, subject, and request | `WebForm_createChallenge`, `WebForm_submit` | None. A visitor is not a principal of the application (VISION 11.1). |

- `Root` selects `/support` by the path of the browser before it reads `/config.json`. For this path, the page does not read `/config.json`, does not start a login, does not read a token, and sends no request to the issuer. The page sends no `Authorization` header. A failure of `/config.json` does not stop the page. The login code is in the bundle but does not run.
- The page asks for a challenge when it opens. It solves the challenge in a Web Worker (`web/src/workers/solveChallenge.ts`) with `crypto.subtle.digest('SHA-256', ...)`, while the visitor types. "Send" waits for the result and shows a progress text. The worker file is a file of the same origin, so the CSP `script-src 'self'` allows it (`worker-src` falls back to `script-src`). The CSP refuses a `blob:` worker, so the page does not use an inline worker.
- A challenge is for one request. The page asks for a new challenge after each 202, after each `invalid_proof`, and before a send with an `expires` value in `salt` that is in the past. After an `invalid_proof` the page tries one more time with a new challenge, then it shows "The check failed. Try again."
- `crypto.subtle` exists only in a secure context (HTTPS or a loopback address). On plain HTTP to another host, the page shows "The service is not available. Try again later."
- If the algorithm of the challenge is not `SHA-256`, the page starts no worker and shows "The request form is not available. Try again later."
- The hidden field `website` is outside the visible area, is out of the tab order, and has `aria-hidden="true"`. The class `honeypot` of `SupportFormPage.module.css` moves it. It has no inline `style`. A person does not fill it. A bot fills it.
- The page has its own query client and no `AuthProvider`. It sends the challenge and the submission with `useMutation`. It shows the result on the page and shows no notification.
- The page shows the organization name above the `h1`. The Go handler puts the name in `<meta name="helpdesk-org-name" content="...">` of the `index.html` that it serves for `/support` and `/support/` (the other paths get the original file). The value is `HELPDESK_WEBFORM__ORG_NAME`, or `HELPDESK_EMAIL__FROM_NAME` when the first is empty. The name is escaped. With no meta element, the page shows no organization line. Below the `h1`, the text "Send us your request. We reply by email to the address that you give." shows. Each field has a required mark. The button is "Send request".
- Until the challenge request answers, the page shows a skeleton with the name "Loading the request form". A 404 of the challenge request or of the send shows the closed state: the organization name, the `h1`, and "The request form is not available." with no form.
- A 202 has no body and no ticket number. The page replaces the form with the confirmation: the `h2` "Request sent" (it gets the focus), the text "We received your request. We reply by email to <email>.", and the button "Send another request". That button shows an empty form and puts the focus on "Name". The page asks for a new challenge after the 202.
- The page has no third-party script and sends no request to a third party.

| Answer | Text on the page |
| ------ | ---------------- |
| 404 `web_form_disabled` | "The request form is not available." The page shows no form and no next-step text. |
| 429 | "Too many requests. Try again later." |
| 422 `validation_failed` | The error on the field. An error of a field that is not visible (`/proof`, `/website`) goes to the general text. |
| 422 `invalid_proof` | One new try with a new challenge, then "The check failed. Try again." |
| 413 | "The text is too long." |
| A solver that finds no number | "The check failed. Try again." |
| 500, 503, 415, other codes, and network errors | "The service is not available. Try again later." |

### The web channel in the agent pages

A ticket of the web form has the channel "Web form" in the properties of the side panel. Its first message has the kind `customer_web`. The conversation shows the name of the customer and one orange warning text with an icon: "The sender address is not verified." The message has no delivery state. The text of the email channel ("The email checks found no proof of the sender address.") is only for `customer_email`.

### Problem map

The function `problemToForm` maps a Problem of the API to the form. The function `applyProblem` puts the field errors on the Mantine form with `form.setErrors` and gives the general text to `FormMessage`.

| Problem `code` | Result in the UI |
| -------------- | ---------------- |
| `validation_failed` | Each `errors[].field` pointer (for example `/subject`) goes to the error of that field. A pointer with no field shows as a general text. |
| `customer_email_taken` | Error on the email field: "Another customer has this email address." |
| `customer_unknown` | Error on the customer field: "This customer does not exist." |
| `ticket_closed` of a reply | "This ticket is closed." |
| `idempotency_request_in_progress` of a reply | "The reply is in progress. Try again." The form keeps the text and the key. |
| `idempotency_key_reused` of a reply | The Problem with its title. The form makes a new key. |
| `empty_update` | The UI sends no empty update. If it comes, the form shows the Problem. |
| `sla_policy_not_found` of `SlaPolicies_update` | "This SLA policy does not exist." in the section of the policy. |
| `validation_failed` of `SlaPolicies_update` | The error of the pointer `/firstResponseMinutes` or `/resolutionMinutes` goes to the input of that field. |
| `insufficient_scope` of a change | "Your role does not permit this action." |
| A 403 on a page load | "You do not have permission to see this page." |
| `invalid_request` of `Customers_lookup` | Error on the email field of the lookup: "Enter a valid email address." |
| `ticket_not_found`, `customer_not_found` on a page load | The "Page not found" page. |
| Other codes | The Problem with its title. |

The UI shows no value of the request in an error, the same as the API. A lookup with no customer shows "No customer has this email address."

### The ticket page

The ticket page follows the record detail template of the UI guidelines (section 5.8). It uses the kit `RecordDetailLayout`.

- The header is the kit `PageHeader`. It has the breadcrumb "Tickets / #<number>" and the `h1` "#<number> <subject>". "Assign to me" and "More actions" are on the title row. The status (the kit `StatusDot` `lg`) and the priority (the kit `PriorityLabel` tag) are on a row below the `h1`. "More actions" has "Edit subject" (and "Assign to me" below `sm`).
- The main column has the "Description" panel (the `h2`, the "Edit description" button, and a read view with a maximum of 3 lines, "Show all", and "Show less"), the "Conversation" panel with the message count, and the composer. The side panel (the name "Details") has "Properties" (the customer with an avatar and the email on one line, the assignee, the team, and the channel as text), "SLA" (the timers), and "Details" (the created and changed times). No value shows two times. The side panel sticks below the header from `md` up. Below `md`, the layout has the tabs "Conversation" and "Details", and a triage card above the tabs with the assignee, the team, and the resolution timer. The values of the card do not show again in the "Details" tab. The customer page keeps the stack layout.
- Each field saves at once with `Tickets_update` or `Tickets_assign` and shows a notification. There is no "Save" button for the ticket. The status and the priority are the kit `InlineSelect` with `variant="badge"` and `display="dot"` or `display="priority"`. A select sends one `PATCH` with the changed field only. The assignee and the team are the kit `InlineSelect` with `variant="property"` in a `PropertyList`. The assignee list has a search field. The team list has a search field above 10 options. The empty option "Unassigned" or "No team" clears the field.
- A success of a status, priority, team, or assignee change shows a notification with an "Undo" button. "Undo" sends the old value again. A change to `closed` has no confirmation. Undo of a change from `open` or `pending` to `resolved` or `closed` puts back the status only. The SLA effects stay: `resolved_at` is set, and a first response timer with no reply stops (`sla.md`). The notification text says "Undo changes only the status. The SLA timers stay stopped." for a ticket with an SLA.
- While a save runs, the field is read only and shows a loader. A failed save keeps the old value and shows the error text below the field: "The change was not saved. Try again." A change of the team sends only `{teamId}`, so the assignee is cleared. The clear button of the team sends `{}`. The clear button of the assignee sends `{teamId}`. With no team, the assignee shows "Unassigned" and "Select a team first." The options of "Assignee" are the members of the team. The current user is "<name> (you)". Another member is "User 1a2b3c4d" (gap G10).
- "Assign to me" shows only when all these are true: the user has the write scope, the ticket is not closed, the ticket has a team, the user is a member of the team, and the user is not the assignee. In all other cases it is not in the DOM. It shows a loader while the request runs.
- "Edit subject" is an item of the menu "More actions". It opens an edit view below the header with "Save" and "Cancel". The description has the "Edit description" button in its panel title. The edit views use the app component `TextFieldEdit`, which follows the rules of the kit `InlineText`: "Save" is never disabled and shows a loader, `Escape` cancels, the focus returns to the opener, and a failed save keeps the text and shows the error below the input. An empty description of a ticket that has one gives the error "The description cannot be removed." The API cannot remove a description. An empty text of a ticket with no description closes the edit view and sends no request.
- A user with no `helpdesk:ticket:write` scope sees the read views. The status and the priority are plain, with no button and no chevron. A user with no `helpdesk:customer:read` scope sees "You do not have permission to see the customer." in place of the customer. A user with no reply scope sees "Your role can read this ticket. To reply, ask an admin for the reply permission." below the title of the conversation.
- A closed ticket shows the team and the assignee as read views and the text "A closed ticket cannot be assigned. Change the status to assign it." The status stays editable, so the user can open the ticket again.
- The page shows skeletons in the header, main column, and side panel while the ticket loads (`role="status"` and the name "Loading the ticket"). A load error shows the breadcrumb "Tickets" and the error with "Try again".
- Limits of this version: the composer has no "Note" tab (the API has no note kind), the conversation has no inline events (the API has no ticket event list), and the list range text has no total (the list API gives no total). The names of other users and agents are not available (product gap G10).

### Conversation and reply form

The conversation is in the main column of the ticket page, after the description. The composer is under the conversation. The ticket list shows no channel. The ticket page shows the channel as text in the properties of the side panel.

- The conversation loads the first page of `TicketMessages_list` with `pageSize` 50 with `useInfiniteQuery`. The order is the API order (oldest first). The "Load more" button loads the next page (`fetchNextPage`). The "Refresh" button and a sent reply load the loaded pages again (`refetch` and the invalidation of the messages). The old messages stay on screen while a refresh runs. A refresh stops a "Load more" request that runs, so the page of that request does not come into the list. The page has no live updates.
- Each message shows its time as a relative time, for example "5 minutes ago", with the absolute time in a tooltip.
- The UI shows the text of a message as plain text in a `pre-wrap` block. It never makes HTML or a link from the text, because the text of a customer message is from an unknown sender.
- A text of more than 2000 characters shows the first 2000 characters and a "Show all" button. A message with `textTruncated` shows "The message is longer. The full message is not stored."
- A message of the kind `customer_email` shows one orange warning text with an icon: "The email checks found no proof of the sender address." The warning shows unless `senderVerified` is `true`. A message has one warning at most, and no "Sender not verified" badge.
- A customer message has no surface and no role tag. The author is the customer avatar and the name in weight 500. With no customer data (no `helpdesk:customer:read` scope, or a failed load), the message has the text "Customer". A reply has the raised surface (`--constellation-surface-raised`). The author name has weight 500 and a role tag follows it, by the API field `authorType`: a person of the help desk (`user`, or no `authorType`) has the gray tag "Staff", an agent actor has the violet tag "Agent" with the robot icon and a violet avatar, a service has the gray tag "Service", and a workflow has the gray tag "Workflow". A reply that an agent sent for a user (`actId`) has the text "for <user>" after the tag (guideline 13.3). An unknown kind has the raised surface and the gray tag "Message".
- An attachment shows its file name and its size. The UI has no download.
- The composer has one text area (1 to 65536 characters) and the button "Send". An empty text shows the error "Enter a reply." and sends nothing. While the request runs, "Send" shows a loader, the text area is read only, and a second select of "Send" sends nothing. The page keeps the text, so a change of the status and an "Undo" do not lose it. The text of the composer and an open edit view are unsaved changes (see "Change forms and unsaved changes").
- "Send and set status" is the menu button after "Send". It has one item for each status that is not the current status, for example "Send and set Resolved". It sends the reply, then the status change. If the reply fails, the UI sends no status change. If the status change fails, the reply stays sent and the notification "Status not changed" says so. On success, one notification "Reply sent and status changed" has an "Undo" button. Undo changes only the status. The menu needs `helpdesk:ticket:write` and the reply scope.
- A closed ticket shows no composer. A user with the write scope sees "This ticket is closed. Change the status to reply." A user with the reply scope and no write scope sees "This ticket is closed." The composer sticks to the bottom of the main column from the `md` breakpoint. Below `md`, the side panel is after the main column and the composer is not sticky.
- The API has no note kind and no ticket event list, so the composer has no "Note" tab and the conversation has no inline events. A later roadmap item adds them.
- The UI accepts an unknown value of each response union. An unknown `kind` shows the tag "Message". An unknown `channel` shows its raw value in the properties of the ticket page. An unknown delivery state shows the dimmed text "Unknown". An unknown failure code shows "The email was not sent."

Each reply shows its delivery state. "Accepted" and "Sent" are dimmed text with a check icon. Only a state that needs action is a badge: "Pending" is orange and "Failed" is red. An unknown state is dimmed text. A `failed` reply shows the text of its failure code:

| Failure code | Text |
| ------------ | ---- |
| `sender_not_allowed` | "The email service does not permit the sender address." |
| `recipient_suppressed` | "The customer address is on the suppression list." |
| `rejected` | "The email service refused the email." |
| `expired` | "The email was not sent in time." |
| Another code | "The email was not sent." |

The form makes a random `Idempotency-Key` (a UUID) at the first send of a text. It keeps the key until a 202 or a change of the text. A retry after a network error, 429, 500, 503, or 409 `idempotency_request_in_progress` sends the same key and keeps the text. After a 202, the form makes a new key for the next send. After 422 `idempotency_key_reused`, the form makes a new key. The form has no request time-out.

### SLA column, SLA timers, and SLA policies

Only a ticket with an `sla` value shows SLA data. A ticket from before `v0.9.0` has no `sla` and shows no badge and no panel. The times use the clock of the browser and update every 60 seconds. A paused target does not use the clock.

- The list and the ticket page use one helper, `src/components/sla.ts`, on the kit `timerState`. The text and the color come from `timerState` (guideline 12.5): "Due in 20 minutes" (orange when less than 1 hour or 25% of the target time remains, else gray), "Breached 2 hours ago" (red), "Paused, 2 hours left" and "Paused, breached", "Met" (green) and "Met, breached", "Stopped" and "Stopped, breached", and "No target". The text comes from `dueAt`, so it is always correct.
- The total of a target is the target minutes of the current SLA policy for the priority of the ticket (`GET /v1/sla-policies`). `SlaTarget` has no start time. The total gives the progress bar and the 25% rule. With no policy target, or while the policy query loads or after it fails, the helper uses only the 1-hour rule and shows no progress bar. A policy change after the start of a target can make the bar wrong by the size of the change. The text stays correct.
- The ticket list and the cards show one SLA text for each ticket (colored text, not a badge): the target with no completion and no stop that is due first. With no such target, they show the state of the resolution target, for example "Met". The text has a tooltip and an accessible name with the target name, for example "First response: Due in 20 minutes". A ticket with no `sla` shows "No SLA" in dimmed text.
- The filter "SLA breached" has the values all (no `slaBreached`), "Breached" (`slaBreached=true`), and "Not breached" (`slaBreached=false`). The value is in the query string. A change clears the page token.
- The side panel of the ticket page shows a kit `TimerProgress` for "First response" and for "Resolution". A target with no value shows "No target" and no bar. A stopped first response target shows the dimmed text "The ticket was resolved before the first reply." below its timer. A ticket with no `sla` shows one dimmed text "No SLA" in place of the 2 timers. The panel shows no absolute time of a target. The durations are in words (guideline 12.5), for example "20 minutes" and "1 day 3 hours".

- After a priority change, the panel and the list text show the `sla` of the `Tickets_update` response. A target that goes away shows "No target". A new target shows its due time. A target that breaches at once shows "Breached".
- A reply of the kind `agent_reply` shows its author name and a role tag (see "Conversation and reply form"). With `actId`, the name is the agent `actId` and the text "for <user>" names the user `authorId`. A reply with no `authorType` comes from before that field, and only users made replies then, so the tag is "Staff". A reply with no `authorId` shows the text "Unknown". The API gives no names (product gap G10). When an ID is the `sub` of the current user, the name is the name of that user. Else it shows the type and the first 8 characters of the ID, for example "User 0190f0e0".
- The side panel of the ticket page has the fields "Team" and "Assignee" (see "The ticket page"). `Tickets_assign` does not change `updatedAt`, so "Changed" on the ticket page does not show an assignment change.
- The page `/teams` lists the teams with the columns name, description, members (aligned right), and changed. Below `sm`, the page shows cards in place of the table. A name opens a drawer with the members (the kit `PersonLabel` and the time of the add in the column "Added"). A user with `helpdesk:team:write` has the button "New team", the row menu with "Rename" and "Delete team", and in the drawer "Add member", "Add me", and `Remove`. "Rename" sends only the fields that changed, and the description cannot be cleared. "Add member" has the type "User" or "Agent" and the ID, because no identity search exists. "Add me" shows only when the `sub` is a UUID. `Remove` has no confirmation and shows an "Undo" notification. The Spotlight action "New team" opens `/teams?new=true`.
- The page `/settings/sla` shows a table with one row for each priority: Priority (the kit `PriorityLabel`), First response, Resolution, and Changed (from `sm`). The text of a target is the long duration text of the kit, for example "15 minutes", "1 day 1 hour", or "7 days", and the dimmed text "No target". With `helpdesk:sla_policy:write`, the edit button "Edit the <Priority> policy" opens a drawer with the title "Edit the <Priority> policy", 2 kit `DurationInput` fields ("First response" and "Resolution"), the note "An empty field means no target.", and the buttons "Cancel" and "Save policy". The page never shows raw minutes such as "10080". The range is 1 minute to 365 days, and a value out of range shows "Enter a value from 1 minute to 365 days." "Save policy" sends one `PUT` with both targets in minutes, sends no request while a field has a range error, and closes the drawer after a save. A failed save shows a `ProblemAlert` above the buttons. With a changed value, the close button, `Escape`, the overlay, and "Cancel" ask with "Leave page" and "Stay on page". A user without `helpdesk:sla_policy:write` sees the table with no edit button and the text "Your role can only read the SLA policies." The navigation has the link "SLA policies".

### Write actions and scopes

The UI hides each action when the user does not have its scope (guideline section 13.2). The UI reads the granted scopes with `ScopeGate` and `hasScope` of the kit. Pages use the constants of `src/lib/scopes.ts` and do not compare scope strings. The API is still the only security check (VISION section 6.7). A 403 of a change shows "Your role does not permit this action."

| Action | MCP tool | Scope | Without the scope |
| ------ | -------- | ----- | ----------------- |
| "New ticket" (ticket list, customer page, Spotlight), page `/tickets/new` | `create_ticket` | `helpdesk:ticket:write` | Hidden. The page shows the permission text. |
| Subject, description, status, priority (in-place edits) | `update_ticket` | `helpdesk:ticket:write` | The values show as text. The status and the priority are plain, with no button. |
| "Send" | `reply_to_ticket` | `helpdesk:ticket:reply` | No composer |
| "Send and set status" | `reply_to_ticket`, `update_ticket` | `helpdesk:ticket:reply` and `helpdesk:ticket:write` | The menu is not shown. "Send" stays. |
| "New customer" (customer list, Spotlight), page `/customers/new` | `create_customer` | `helpdesk:customer:write` | Hidden. The page shows the permission text. |
| Save customer | `update_customer` | `helpdesk:customer:write` | The customer values show in a read-only list |
| Save SLA policy | `update_sla_policy` | `helpdesk:sla_policy:write` | The policies show as read views |
| Team, assignee, "Assign to me" | `assign_ticket` | `helpdesk:ticket:write` | The assignment shows as text |
| "New team" (teams page, Spotlight) | `create_team` | `helpdesk:team:write` | Hidden |
| "Rename" | `update_team` | `helpdesk:team:write` | Hidden |
| "Delete team" | `delete_team` | `helpdesk:team:write` | Hidden |
| "Add member", "Add me" | `add_team_member` | `helpdesk:team:write` | Hidden |
| `Remove` | `remove_team_member` | `helpdesk:team:write` | Hidden |
| Ticket list, filters, pager, teams page and drawer, SLA policy page | `list_tickets`, `list_teams`, `get_team`, `list_team_members`, `list_sla_policies` | `helpdesk:ticket:read` | The nav items "Tickets", "Teams", and "SLA policies" are not shown. The page shows the permission text. |
| Customer list, pager | `list_customers` | `helpdesk:customer:read` | The nav item "Customers" is not shown. The page shows the permission text. |
| Spotlight search | `get_ticket`, `get_customer`, `lookup_customer` | `helpdesk:ticket:read`, `helpdesk:customer:read` | The search skips the operation |

A page without its read scope shows "You do not have permission to see this page." and sends no request. The ticket page and the customer page need the read scope of their record. A closed ticket shows the text "This ticket is closed. Change the status to reply." in place of the composer to a user with the reply scope. The API refuses a reply and an assignment on a closed ticket.

## Providers

`App.tsx` has the providers in this order. The outer provider is first.

1. `ConstellationProvider` of the kit. It has the theme and `Notifications`.
2. `QueryClientProvider` with the query client of `src/api/queryClient.ts`.
3. `DatesProvider` with `constellationDatesSettings` of the kit.
4. `ModalsProvider`.
5. `RouterProvider` with a data router of `createBrowserRouter`.
6. `AuthProvider` of the kit, with `navigate={(path) => navigate(path, { replace: true })}`.
7. `ApiProvider` with the API client of the login.
8. `AppSpotlight`, then `AppLayout` of the kit with the app name "Help desk" (the kit mark tile and no `appIcon`), `withSpotlight`, the nav items of the scopes of the user, `renderLink` with `rightSection`, and `userMenu={<UserMenu />}`. The nav items have the sections "Directory" (Customers and Teams) and "Settings" (SLA policies). The header has the mark, the app name, the "Search" button, and `ColorSchemeToggle`. The user menu is in the navbar footer. `AppLayout` gives the skip link "Skip to main content" (guideline 5.1). It is the first stop of the Tab key. A click or Enter on it moves the focus to `main` and does not change the URL or the router location. The app has no own skip link. `NoRolePage` and `SupportFormPage` have no header and no navigation, so they have no skip link. They show the mark tile and the name "Help desk" at the top. Each nav item has a Tabler icon with `ICON_MD` and `ICON_STROKE`.
9. `ErrorBoundary` and the `Outlet` with the page of the route.

The root route of the router is a layout route. Its element has the items 6 to 9 and calls `useFetchProgress`, and the pages are its child routes. The error element of the root route gives a render error to the `ErrorBoundary` outside the router. The router is a data router, because the `useBlocker` hook of the unsaved changes guard works only in a data router.

The router is outside `AuthProvider`, so the kit goes to the return path of the login with the router and with no page load. This order is different from guideline 2.4 of the planner repository. The app does not mount `NavigationProgress`, because `AppLayout` renders it.

The page `/support` has `ConstellationProvider`, its own `QueryClientProvider`, and `ApiProvider`. It has no `AuthProvider`.

`src/main.tsx` imports the styles in this order: `@mantine/core`, `@mantine/dates`, `@mantine/notifications`, `@mantine/spotlight`, `@mantine/nprogress`, `mantine-datatable`, and the kit. The app installs `mantine-datatable` `9.8.5` and `clsx` `2.1.1` with exact versions, as `docs/components.md` of the kit asks. `postcss.config.cjs` has the breakpoint variables of the kit theme.

## Forms

Each form uses `useForm` of `@mantine/form` with `mode: 'uncontrolled'`, one Zod schema of `src/forms/schemas.ts`, `schemaResolver(schema, { sync: true })`, and `validateInputOnBlur: true`. The lookup field of the new ticket page checks on "Find customer" only, so an empty lookup field shows no error on blur. The search field of the customer list checks on Enter. The error texts are the texts of the table "Problem map" and of the field rules. A length counts code points, not UTF-16 units.

The CSP has no `'unsafe-eval'`. Zod v4 tests `new Function('')` to turn on its compiler, and the browser reports a CSP violation for this test. Thus `src/lib/zod.ts` calls `z.config({ jitless: true })`, and `src/main.tsx` imports it before all other modules. `src/forms/schemas.ts` also imports it.

## Data

All server data uses TanStack Query. The pages call the hooks of `src/api/`. They do not call `fetch` and do not write query keys.

The query client has these defaults: `staleTime` 30 seconds, `refetchOnWindowFocus`, one retry of a query (never for a 4xx status), and no retry of a mutation. `unwrap` in `src/api/client.ts` throws the Problem of a response that is not a success. A network error gives a Problem with the status 0.

| Mutation | Change of the cache |
| -------- | ------------------- |
| `Tickets_create` | Invalidate `ticketKeys.lists()`. |
| `Tickets_update` | `setQueryData(ticketKeys.detail(id), response)`. Invalidate `ticketKeys.lists()`. |
| `Tickets_assign` | `setQueryData(ticketKeys.detail(id), response)`. Invalidate `ticketKeys.lists()`. There is no optimistic update. |
| `Teams_create`, `Teams_update`, `Teams_delete` | Invalidate `teamKeys.all`. |
| `TeamMembers_add`, `TeamMembers_remove` | Invalidate `teamKeys.members(id)`, `teamKeys.detail(id)`, and `teamKeys.lists()`. |
| `TicketMessages_reply` | Invalidate `messageKeys.list(ticketId)` and `ticketKeys.detail(ticketId)`. |
| `Customers_create` | Invalidate `customerKeys.lists()`. |
| `Customers_update` | `setQueryData(customerKeys.detail(id), response)`. Invalidate `customerKeys.lists()`. |
| `SlaPolicies_update` | `setQueryData` of the changed policy in `slaPolicyKeys.list()`. |
| `Customers_lookup` | `setQueryData(customerKeys.detail(id), customer)` for a found customer. |

The ticket list and the customer list use `placeholderData: keepPreviousData`, so the rows of the previous page stay on the screen while the next page loads.

## Change forms and unsaved changes

Each SLA policy section stays mounted for one priority. New data of the policy can come after a save or after a refetch on window focus. The section keeps the values of the user, so a refetch does not remove a change that is not saved. The customer page keeps the open state of the name, email, and phone edit views, and each edit view keeps its text. An open edit view makes the page guard ask before the user leaves the page.

When the user goes to another page with a changed form, the page asks a question with `modals.openConfirmModal` (`src/forms/useUnsavedChangesGuard.tsx`, guideline 7.4). The title is "Unsaved changes". The buttons are "Leave page" and "Stay on page". A router has one blocker, so the SLA policies page has one guard for the sections of all priorities (a section with a change, or with a range error only, counts). The customer page has one guard for an open name edit. The ticket page has one guard for the text of the composer, an open subject edit, and an open description edit. A saved field has no unsaved state, because each field saves at once. The guard does not stop a full page load.

## Notifications

Each successful change shows a green notification for 4 seconds. A change that the user can undo shows the notification for 8 seconds, with an "Undo" button. The notification has no personal data. The kit theme gives each notification the close button name "Close notification" and a description color with enough contrast. The app uses `notifySuccess`, `notifyUndo`, and `notifyError` of the kit. The kit sets the times, the close button, and the color. An error stays in the form and shows no notification. An action that has no form, for example "Assign to me", "Unassign", "Add me", `Remove`, and "Undo", shows a red notification for an error.

| Action | Title | Message |
| ------ | ----- | ------- |
| New ticket | "Ticket created" | "The ticket is created." |
| Change of the subject | "Subject changed" | "The subject is changed." |
| Change of the description | "Description changed" | "The description is changed." |
| Change of the status (with "Undo") | "Status changed" | "The status is Pending." For a change from `open` or `pending` to `resolved` or `closed` on a ticket with an SLA: "The status is Closed. Undo changes only the status. The SLA timers stay stopped." |
| Change of the priority (with "Undo") | "Priority changed" | "The priority is High." |
| Reply and status (with "Undo") | "Reply sent and status changed" | "The status is Resolved." and the same SLA sentence for `resolved` and `closed`. |
| Reply sent and the status did not change (red) | "Status not changed" | "The reply is sent. The status did not change." |
| Reply | "Reply sent" | "The email to the customer is in the send queue." |
| New customer | "Customer created" | "The customer is created." |
| Change of an SLA policy | "SLA policy saved" | "The targets of the High priority are saved." |
| Change of a customer field | "Name changed", "Email changed", or "Phone changed" | "The name is changed.", "The email is changed.", or "The phone is changed." |
| Change of the team (with "Undo") | "Team changed" | "The ticket has no assignee now." or "The ticket has no team now." |
| Change of the assignee, "Assign to me" (with "Undo") | "Assignee changed" | "The ticket has a new assignee." or "The ticket is assigned to you." |
| Undo of an assignment | "Change undone" | "The old assignment is back." |
| New team | "Team created" | "The team is created." |
| Change of a team | "Team saved" | "The changes to the team are saved." |
| Delete a team | "Team deleted" | "The team is deleted." |
| Add a member | "Member added" | "The member is added to the team." |
| Remove a member (with "Undo") | "Member removed" | "The principal is not a member of the team now." |

## Dates

`src/lib/dayjs.ts` loads the dayjs plugins `utc`, `timezone`, and `relativeTime` one time. `src/lib/format.ts` has the format helpers. The times show in the time zone of the browser.

| Helper | Use | Example |
| ------ | --- | ------- |
| `formatRelative` | Lists and the conversation. The absolute time is in a tooltip. | "5 minutes ago" |
| `formatDateTime` | Detail pages and the details text | "4 Dec 2026, 14:05" |
| `formatDate` | A date with no time | "4 Dec 2026" |
| `formatDuration` | Other durations | "45 min", "2 h 15 min", "1 d 3 h" |

Each time that a page shows is in a `<time>` element with the `dateTime` attribute. The details text of the ticket page shows the times with the `DateTime` component. The SLA timers show durations in words and no time.

## Folders

| Path | Content |
| ---- | ------- |
| `web/` | The npm project of the SPA. It has its own `package.json` and `package-lock.json`. |
| `web/src/` | The source code of the app. |
| `web/src/api/` | The API client, the query client, and one file for each resource with its key factory and its query and mutation hooks: `tickets.ts`, `customers.ts`, `messages.ts`, `slaPolicies.ts`, and `teams.ts`. |
| `web/src/forms/` | `schemas.ts` with one Zod schema for each form, and the reply form. |
| `web/src/lib/` | The helpers. `zod.ts` (the Zod config), `dayjs.ts` (the dayjs plugins), `format.ts` (the format helpers), `ids.ts` (the checks of IDs and addresses), and `scopes.ts` (the scope constants), `status.ts` (the texts and colors of the status and the priority), `paging.ts` (the URL state of a list), and `progress.ts` (`useFetchProgress`). |
| `web/src/components/` | The shared parts of the pages, for example `ListPager.tsx`, `AppSpotlight.tsx`, `navItems.tsx`, `MessageItem.tsx`, `AssignmentSection.tsx`, `TextFieldEdit.tsx`, `DescriptionField.tsx`, `Person.tsx`, `sla.ts`, `TeamDrawer.tsx`, `TeamFormModal.tsx`, `AddMemberModal.tsx`, and `DeleteTeamModal.tsx`. |
| `web/src/api/schema.d.ts` | The API types. `openapi-typescript` generates this file from `api/openapi/Constellation.Helpdesk.openapi.yaml`. It is in git. |
| `web/embed.go`, `web/embed_none.go` | The embed of `web/dist` with the build tag `webui`, and the empty source without the tag. |
| `internal/handlers/web/` | The handler that serves the UI. |

## The build tag

`go:embed` needs the files at compile time. The Go CI jobs do not build the UI and need no Node.js. Thus the embed is behind the build tag `webui`.

- A build with `-tags webui` embeds `web/dist`. Build the UI first with `npm run build` in `web/`.
- A build with no tag has no UI. At start the service writes the log record `the binary has no web UI`. Each UI path gives 404 with the text `The web UI is not in this build.` The path `/config.json` still works.
- The `Dockerfile` builds the UI in the stage `ui` and builds the binary with `-tags webui`. The `Dockerfile` is the only release build.

## Routes of the public listener

| Pattern | Handler |
| ------- | ------- |
| `/v1/` and `/v1` | The REST handler. The path `/v1` with no slash goes to the REST handler and gets its Problem 404. |
| `/mcp` and `/.well-known/oauth-protected-resource/mcp` | The MCP server. |
| `/` | The UI handler. |

A path outside `/v1/` gives HTML (or a 404 of the UI handler), not a Problem 404.

## The UI handler

| Request | Response |
| ------- | -------- |
| A method that is not `GET` or `HEAD` | 405 with `Allow: GET, HEAD`. |
| `GET /config.json` | 200 JSON with `issuer` and `clientId`. `Cache-Control: no-store`. |
| `GET /assets/<file>` that exists | 200. `Cache-Control: public, max-age=31536000, immutable`. Vite puts a content hash in each file name. |
| A file in the root of `dist` that exists, for example `color-scheme.js` | 200. `Cache-Control: no-cache`. |
| A missing file under `/assets/`, and a missing path whose last segment has a dot | 404 plain text. No fallback. |
| A path under `/.well-known/` | 404 plain text. An OAuth client or an MCP client probes these paths and uses its fallback on a 404. |
| Any other path, for example `/`, `/support`, `/tickets`, `/tickets/<id>`, and `/auth/callback` | 200 with `index.html`. `Cache-Control: no-cache`. |

The handler does not list a folder. It refuses a path that is not clean, for example a path with `..`.

### Headers

Each response of the UI handler has these headers:

- `Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self' <issuer origin>; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'`. The issuer origin is the scheme, the host, and the port of `HELPDESK_AUTH__ISSUER`.
- `X-Content-Type-Options: nosniff`.
- `Referrer-Policy: no-referrer`. The callback URL has the `code` and the `state`.
- `Cross-Origin-Opener-Policy: same-origin`.

`style-src` has `'unsafe-inline'` because Mantine sets inline styles. Scripts stay strict.

## Runtime config

The image is the same for each install. The SPA reads `/config.json` at start, before it renders the login provider. The public page `/support` does not read it.

```json
{ "issuer": "https://id.example.com", "clientId": "helpdesk-ui" }
```

The issuer is `HELPDESK_AUTH__ISSUER`. The client ID is `HELPDESK_UI__CLIENT_ID` (default `helpdesk-ui`). If the request fails, the app shows an error page with a "Try again" button.

## The public client in identity

The UI is a public client of the code flow with PKCE. Add it to the clients file of identity:

```yaml
clients:
  - id: helpdesk-ui
    app: helpdesk
    type: public
    name: Helpdesk UI
    redirect_uris:
      - https://helpdesk.example.com/auth/callback
    post_logout_redirect_uris:
      - https://helpdesk.example.com/
```

The match of a redirect URI is exact. The value of `HELPDESK_PUBLIC_BASE_URL` gives the origin. For a local test, a registered `http://127.0.0.1/auth/callback` with no port matches any port.

## Login and scopes

The user goes to the hosted login of identity with a full-page redirect, and comes back to `/auth/callback`. The kit keeps the tokens in the memory of the tab. See `docs/login.md` of `constellation-ui-kit`.

The UI requests the 7 permission keys: `helpdesk:ticket:read`, `helpdesk:ticket:write`, `helpdesk:customer:read`, `helpdesk:customer:write`, `helpdesk:ticket:reply`, `helpdesk:sla_policy:write`, and `helpdesk:team:write`. Identity gives the intersection with the permissions of the user. A `support_agent` gets the reply key. Only an `admin` gets the keys `helpdesk:sla_policy:write` and `helpdesk:team:write`. A `viewer` gets the 2 read permissions and does not get the reply key. A user with no helpdesk role gets `invalid_scope`. The UI then shows the page "No help desk role" in place of the app shell, so the page has no navigation. The page has one `main` landmark and the h1 "No help desk role". It shows the text "You have no help desk role. Ask an admin to give you one." and the details from identity. It has the button "Try again", which starts a new login with the return path `/tickets`. It has the text that tells the user to read the section "Sign in" of the user guide. The document title is "No help desk role - Helpdesk". It has one link, "See your account" (the identity page `/login/done`), which opens in the same tab. The page has no external link. The content has horizontal padding and is centered, so it fits at 375 px. When the page shows on `/auth/callback`, the UI replaces the address with `/tickets`. A reload then starts a silent login and shows the kit login page, not the error `invalid_state`. Other login errors keep the kit error page.

The UI reads the granted scopes from the `scope` field of the token response through the kit (`useAuth().scopes`). It does not read the claims of the access token. The UI hides the actions that the user does not have the scope for. See "Write actions and scopes". The API still checks the scopes on each request, and it is the only security check. A 403 shows "Your role does not permit this action."

## Local development

1. Start the helpdesk service and its dependencies, for example with the Compose install of [constellation-deploy](https://github.com/techorionai/constellation-deploy/blob/v0.21.2/docs/install.md).
2. Add a public client with the redirect URI `http://127.0.0.1/auth/callback` to the clients file of identity.
3. In `web/`, run `npm ci` and then `npm run dev`. The dev server proxies `/v1` and `/config.json` to `http://127.0.0.1:8080`. Set `HELPDESK_DEV_TARGET` to use another address.
4. Open `http://127.0.0.1:5173`. The issuer in `/config.json` must be an issuer that the browser can reach. The kit accepts `http` only for `localhost`, `127.0.0.1`, and `[::1]`.

## The API types

After a change of the OpenAPI file, run `npm run generate:api` in `web/` and commit `src/api/schema.d.ts`. The script `npm run lint` fails if the file is not current.
