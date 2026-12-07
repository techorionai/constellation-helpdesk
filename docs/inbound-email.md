# Inbound email

The helpdesk turns an inbound email into a ticket, or into a message on a ticket. The email service receives the email and publishes the event `email.inbound.received`. The helpdesk reads the event, reads the message with `InboundMessages_get`, and does the work of this page. Customer text is untrusted input. The text of a message goes to the ticket and to the agents. It never goes in an event, in an audit entry, in a log record, or in a metric.

## Set up

1. In the email service, use the SES provider, turn the inbound path on, and add the support address as a recipient that the service accepts. SES receives the email and sends an SNS notice to a public HTTPS endpoint of the email service. The email service receives for the whole install, so the helpdesk filters by address. The setup is in [How customers reach you](https://github.com/techorionai/constellation-deploy/blob/v0.21.2/docs/customers.md) and in [Inbound email in the helpdesk](https://github.com/techorionai/constellation-deploy/blob/v0.21.2/docs/helpdesk.md#inbound-email-in-the-helpdesk) of [constellation-deploy](https://github.com/techorionai/constellation-deploy/blob/v0.21.2/docs/install.md). The Compose install uses other variable names. See [Names in the Compose install](configuration.md#names-in-the-compose-install).
2. Give the role `email:inbound_reader` to the client `helpdesk` in the clients file of identity. Give the Valkey user the consumer selector for `events.stream:email`. See `configuration.md`.
3. Set `HELPDESK_INBOUND__ADDRESSES` to the support addresses. An empty list turns the path off. The consumer does not start, and the service makes no consumer group.
4. Check the limits `HELPDESK_INBOUND__MAX_NEW_TICKETS_PER_SENDER_PER_HOUR` and `HELPDESK_INBOUND__MAX_NEW_UNVERIFIED_TICKETS_PER_HOUR`. Lower the first value if a flood from many addresses of one domain is a risk.
5. Look at the metrics `constellation.helpdesk.inbound.messages` (by outcome) and `constellation.helpdesk.inbound.read_errors` (by kind). A read error of the kind `denied`, `rejected`, `invalid`, or `conflict` is a problem of the config or of the role. The event stays pending, and the service tries again at each claim. Fix the cause. No email is lost.

## Outcomes

Each message has one outcome. The outcome is in the column `outcome` of the table `inbound_emails` and in the attribute `outcome` of the metric `constellation.helpdesk.inbound.messages`.

| Outcome | Meaning | Ticket |
| ------- | ------- | ------ |
| `ticket_created` | The message made a new ticket with the channel `email`. | Yes |
| `message_added` | The message went to a ticket of the same customer. | Yes |
| `duplicate` | A customer message with the same `Message-ID` header and the same customer exists. | No |
| `expired` | The email service gave 404. It deletes a message 72 hours after it received it. | No |
| `limited` | The message is over a limit for new tickets. | No |
| `ignored_recipient` | No envelope recipient is in `HELPDESK_INBOUND__ADDRESSES`. | No |
| `ignored_no_sender` | The `From` header has no address. | No |
| `ignored_invalid_sender` | The address of the sender does not pass the rule for the email of a customer. | No |
| `ignored_own_sender` | The sender is a support address or `HELPDESK_EMAIL__FROM`. This stops a mail loop. | No |
| `ignored_auto_submitted` | The email is an auto reply (RFC 3834) and no ticket matches. | No |
| `rejected_spam` | The spam verdict is `fail`. | No |
| `rejected_dmarc` | The DMARC verdict is `fail`. | No |

The order of the checks is: the recipient, the sender, the spam verdict, and the DMARC verdict. Then the work in one transaction follows. The checks with no ticket make no customer.

## The sender

The sender is the first address of the `From` header. The service does not trust the `From` header if the DMARC verdict is not `pass`.

- The sender is verified only if the DMARC verdict is `pass`. An SPF `pass` or a DKIM `pass` alone does not make the sender verified. The SPF verdict is for the domain of the envelope sender, and the DKIM verdict is for the domain of the signature. Only DMARC checks that the domain of the `From` header is the same.
- The message row has `senderVerified`. The API and the web UI show a warning for a customer message that is not verified.
- A sender that is not verified can make a new ticket. It can never add a message to an existing ticket.
- A virus verdict other than `pass` and `none` drops the metadata of the attachments.

A legitimate customer with a domain that has no DMARC `pass` gets a new ticket for each reply. Domains with no DMARC policy are in this group. The flag `senderVerified` shows the risk to the agent. An agent can merge such tickets in a later version.

## The thread

A message goes to an existing ticket only if all of these are true:

1. The sender is verified.
2. The ticket belongs to the customer of the sender.
3. The ticket is not `closed`, after the service locks the ticket row.

The service looks for the ticket in this order. The first match is used.

1. The `In-Reply-To` header.
2. The values of the `References` header, from the newest to the oldest.
3. The subject token `[#<number>]`. The reply subject of the service has this token at the end. The service uses the last token of the subject. A number of 0, a number with a leading 0, or a number that is too large gives no match.

A header value matches a message of a ticket of the same customer: a customer message or a reply. The compare ignores the angle brackets. If one value matches more than one ticket of the customer, the newest ticket is the match. A value that matches no ticket of the customer gives the next value. A sender with no customer row has no ticket.

If the message goes to a ticket, the service adds a `customer_email` message. A ticket with the status `pending` or `resolved` changes to `open`, and the service writes the event `helpdesk.ticket.status_changed`. An auto reply (`autoSubmitted`) gets added with no change of the status. Else the message makes a new ticket. The subject of the ticket is the subject of the email, cut to 200 characters. The subject `(no subject)` is for an empty subject. A new customer gets the display name of the `From` mailbox, cut to 200 characters. If the name is empty, the name is the local part of the address.

## The body

The body is the `text` part. If the message has no `text` part, the service converts the `html` part to plain text. The converter drops `script`, `style`, and other hidden elements, and gives a line break for a block element. The result has no markup. The body has a maximum of 262144 characters. `textTruncated` of the message API is true if the email service or the helpdesk cut the text. A message with no text has the body `(no text)`.

## The limits

A flood must not fill the ticket list. A limit applies only to a message that makes a new ticket. Both limits count over the last hour. Both have the outcome `limited`, the metric, and a `warn` log record with the attribute `limit` (`sender` or `unverified`) and the customer ID.

- `HELPDESK_INBOUND__MAX_NEW_TICKETS_PER_SENDER_PER_HOUR` (default 20): the tickets with the channel `email` of one customer.
- `HELPDESK_INBOUND__MAX_NEW_UNVERIFIED_TICKETS_PER_HOUR` (default 200): the tickets with the channel `email` whose first message has `senderVerified` false. It applies only to an unverified sender. It stops a flood from many spoofed addresses. A verified sender can still make a ticket when this limit is full.

The service counts in the database, so the limits are right with more than one instance. A flood from many addresses of one domain with a DMARC `pass` gets only the sender limit and the spam check. A limit for each domain is later work.

## Delivery and duplicates

The stream delivers an event at least one time. The table `inbound_emails` makes the change happen one time. It keeps a row for `HELPDESK_RETENTION__INBOUND_LOG__PERIOD` (default 7 days, 72 hours or more). Two events of one email, for example an email to 2 support addresses, give one ticket and the outcome `duplicate`.

## Attachments

The helpdesk keeps the text and the metadata of the attachments (the file name, the content type, and the size). It does not keep the content of an attachment or the raw message. The email service deletes the message 72 hours after it received it, and the attachment content is lost then. A copy of the content needs a blob store and a scan path. This is later work.
