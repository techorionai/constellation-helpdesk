# Using the help desk

This page is for the people who use the help desk web UI, and for the admin who gives roles. For the settings of the service, see [Configuration](configuration.md). For the details of each page of the UI, see [Web UI](web-ui.md).

## Sign in

1. Open the URL of the help desk in a browser. The UI sends you to the login page of identity.
2. Log in with your email and your password. Your admin sends you an invite email to set the password.
3. The help desk opens. The navigation shows only the pages that your role permits.

A user with no help desk role cannot use the help desk. After the login, the page "No help desk role" shows. The page has these parts:

- The text "You have no help desk role. Ask an admin to give you one."
- The button "Try again". After the admin gives you a role, select it. You do not need to sign out.
- The text that tells you to read the section "Sign in" of this user guide.
- The link "See your account". It opens the account page of identity in the same tab. The page shows the name of the logged-in user. You can sign out there to use a different account.

If your admin changes your role, select "Try again". You do not need to sign out. The new login gets a new token with the permissions of the new role.

## Roles

A role gives a set of permissions. The API checks the permissions on each request. The UI hides each action that your role does not permit.

| Role | Permissions | What the role can do in the UI | MCP tools |
| ---- | ----------- | ------------------------------ | --------- |
| `helpdesk:viewer` | `helpdesk:ticket:read`, `helpdesk:customer:read` | See the ticket list, the tickets, the messages, the customers, and the SLA policies. | `list_tickets`, `get_ticket`, `list_ticket_messages`, `list_customers`, `get_customer`, `lookup_customer`, `list_sla_policies`, `list_teams`, `get_team`, `list_team_members` |
| `helpdesk:support_agent` | `helpdesk:ticket:read`, `helpdesk:ticket:write`, `helpdesk:ticket:reply`, `helpdesk:customer:read`, `helpdesk:customer:write` | Do all tasks of the viewer. Also make and change tickets, close tickets, send replies, and make and change customers. | All tools of the viewer. Also `create_ticket`, `update_ticket`, `reply_to_ticket`, `create_customer`, `update_customer`, `assign_ticket` |
| `helpdesk:admin` | `helpdesk:ticket:read`, `helpdesk:ticket:write`, `helpdesk:ticket:reply`, `helpdesk:customer:read`, `helpdesk:customer:write`, `helpdesk:sla_policy:write`, `helpdesk:team:write` | Do all tasks of the support agent. Also change the SLA policies, and make, change, and delete teams and their members. | All 22 tools. Also `update_sla_policy`, `create_team`, `update_team`, `delete_team`, `add_team_member`, `remove_team_member` |

The admin gives a role with the `assign-role` command of identity. The admin adds a new user with the `invite` command. The commands, with the Git Bash form for Windows, are in [step 8](https://github.com/techorionai/constellation-deploy/blob/v0.21.2/docs/install.md#step-8-give-the-admin-a-helpdesk-role) and [step 10](https://github.com/techorionai/constellation-deploy/blob/v0.21.2/docs/install.md#step-10-add-users-and-agents) of the install procedure of [constellation-deploy](https://github.com/techorionai/constellation-deploy/blob/v0.21.2/docs/install.md). Use the full role name, for example `helpdesk:support_agent`.

## Tickets

The page "Tickets" shows the tickets, with the newest first. Use the filters "Status", "Priority", "Assignee", "Team", and "SLA breached" to find tickets. A filter with no value shows "Any". The filter "Assignee" has "Assigned to me" and "Unassigned". On a small screen, each ticket is a card with the subject, the status, the priority, the SLA text, and the assignee. The list shows the assignee of each ticket. For a person other than you, it shows the type and the first 8 characters of the ID, for example "User 0190f0e0". The UI does not show names of other people yet. The list shows the range of the page, for example "1 to 25". When the list has more than one page, use "Next page" to see older tickets.

A ticket has a subject, a description, a priority (`urgent`, `high`, `normal`, or `low`), and a status (`open`, `pending`, `resolved`, or `closed`). The channel of a ticket shows how it started, for example `API`, `Email`, or `Web form`.

- **Open a ticket.** Select the subject in the list. The ticket page shows the conversation first. The header has the status and the priority. The side panel has the customer, the assignee, the team, the channel, the SLA timers, and the times. On a phone, the assignee, the team, and the next timer are in a card above the tabs "Conversation" and "Details".
- **Create a ticket.** Select "New ticket". Find the customer by exact email, or select one from the list. Write a subject and select a priority. This needs the permission `helpdesk:ticket:write`.
- **Change a ticket.** Each change saves at once. Select the status or the priority in the header and select a new value. To change the subject, select "More actions" and then "Edit subject". To change the description, select "Edit description". Then select "Save". This needs `helpdesk:ticket:write`.
- **Undo a change.** After a change of the status, the priority, the team, or the assignee, the notification has an "Undo" button. "Undo" puts back the old value.
- **Close a ticket.** Set the status to "Closed" with the status in the header. There is no confirmation, and you can use "Undo". A closed ticket takes no new reply. "Undo" of a change to "Resolved" or "Closed" changes only the status. The SLA timers stay stopped, because the ticket was resolved. The notification says this for a ticket with an SLA.
- **Assign a ticket.** The side panel has the rows "Assignee" and "Team". Choose a team first. "Assignee" then shows the members of that team. A change of the team clears the assignee. Only a member of a team can own a ticket. If you are a member of the team, select "Assign to me" in the header. This needs `helpdesk:ticket:write`. A closed ticket cannot be assigned. Change the status to assign it.
- **Unassign a ticket.** Select the field "Assignee" and then "Unassigned". The ticket keeps its team and loses its assignee. The notification has an "Undo" button.
- **Reply.** Write the text under the conversation and select "Send". This needs `helpdesk:ticket:reply`. The service sends the reply to the customer by email. To send a reply and set the status in one step, select the arrow after "Send" and then "Send and set Resolved", for example. This needs `helpdesk:ticket:write` also. "Undo" of this action changes only the status. A closed ticket shows no composer. Change the status first.

Each reply shows its name and a tag: "Staff" for a person, or "Agent" for an agent. It shows its delivery state: "Pending", "Accepted", "Sent", or "Failed". A "Failed" reply shows the reason, for example that the customer address is on the suppression list. A message of the web form or of an email shows a warning when the service has no proof of the sender address. Do not trust the sender of such a message.

The SLA timers show the first response and the resolution, for example "Due in 20 minutes". The text is orange when little time is left and red when the target is late. See [SLA timers](sla.md) for the rules. The list and the ticket page show the same text and color. The settings page "SLA policies" shows a table. An admin selects the edit button of a row to change the targets of a priority in a drawer.

## Customers

The page "Customers" shows the customers. Find a customer by exact email in the search field. The list shows the match after you stop typing. Select the name, or push Enter, to open the customer. The customer page has the name and the email in the header, and the tickets of the customer in the main column. The side panel shows the phone and the times. To change the name or the email, select "More actions".

- **Create a customer.** Select "New customer", write the name and the email, and save. This needs `helpdesk:customer:write`.
- **Change a customer.** To change the name or the email, select "More actions" and then "Edit name" or "Edit email". To change the phone, select the pencil next to it. Change the text and select "Save". Each field saves on its own. You cannot remove a phone number. This needs `helpdesk:customer:write`.

## Search

Press Ctrl K to open the search. Enter the UUID of a ticket, or the exact email of a customer. The search shows the record. It does not search the text of tickets.

## Teams

The page "Teams" shows the teams. Select the name of a team to see its members. A change of an assignment does not change the time "Changed" of a ticket.

- **Create a team.** Select "New team", write the name and the description, and save. This needs `helpdesk:team:write`.
- **Rename a team.** Open the menu of the row and select "Rename". You can change the description, but you cannot remove it.
- **Delete a team.** Open the menu of the row and select "Delete team". A team that open tickets use cannot be deleted. Assign the tickets to another team first.
- **Add a member.** Select the name of the team and then "Add member". Choose "User" or "Agent" and write the ID of the user or of the agent. The admin finds the ID of a user in identity. To add yourself, select "Add me".
- **Remove a member.** Select "Remove" in the row of the member. The row shows the name of a user that you know, or the type and a short ID. The notification has an "Undo" button. The open tickets of the removed member keep the member as the assignee until someone changes them.

A person has one type in all teams. If an ID is a member of another team with a different type, the UI shows an error.

## SLA policies

The page "SLA policies" shows the targets for each priority, in days, hours, or minutes. An admin can change a number or a unit. Then "Save" and "Cancel" show in that priority section. An empty target means no timer. A target can be from 1 minute to 365 days. A change applies to new tickets and to later priority changes. Other roles see the targets and cannot change them.

## Agents and MCP tools

An agent that uses the MCP server does the same tasks as a user, with the same roles. Each tool needs the permission of its operation. See [MCP server](mcp.md) for the tools and their scopes.

## Not available yet

The help desk does not have these features:

- A free-text search of tickets and customers.
- A download of an attachment. The UI shows the file name and the size only.
- A merge of tickets.
- Internal notes and a list of events in the conversation. The service has no note kind and no event list yet.

## How customers reach you

A customer can send an email, use the web form, or use the API. The setup is in the install of [constellation-deploy](https://github.com/techorionai/constellation-deploy/blob/v0.21.2/docs/helpdesk.md). See [How customers reach you](https://github.com/techorionai/constellation-deploy/blob/v0.21.2/docs/customers.md). For the settings of the service, see [Inbound email](inbound-email.md) and [Web form](web-form.md).
