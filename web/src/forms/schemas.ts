// The Zod schemas of the forms (D4). They follow the field rules of docs/api.md. The server stays
// the source of truth. The lengths count code points. Each field gives its first error only.
import '../lib/zod';
import { z } from 'zod/v4';
import { LOOKUP_EMAIL_TEXT } from '../api/problemToForm';
import { codePoints, isPlainEmail, isUuid } from '../lib/ids';

// eslint-disable-next-line no-control-regex
const CONTROL = /[\u0000-\u001f\u007f]/;
// eslint-disable-next-line no-control-regex
const CONTROL_EXCEPT_BREAKS = /[\u0000-\u0008\u000b\u000c\u000e-\u001f\u007f]/;

/** A text field with a rule. The rule gives an error text, or `undefined` for a good value. */
function textField(rule: (value: string) => string | undefined) {
  return z.string().superRefine((value, ctx) => {
    const message = rule(value);
    if (message !== undefined) ctx.addIssue({ code: 'custom', message });
  });
}

function subject(value: string): string | undefined {
  if (value.trim() === '') return 'Enter a subject.';
  if (codePoints(value) > 200) return 'The subject has a maximum of 200 characters.';
  if (CONTROL.test(value)) return 'The subject has a character that is not allowed.';
  return undefined;
}

/** `required` is true if the field cannot be empty. */
function description(required: boolean) {
  return (value: string): string | undefined => {
    if (value === '') return required ? 'The description cannot be removed.' : undefined;
    if (codePoints(value) > 10000) return 'The description has a maximum of 10000 characters.';
    if (CONTROL_EXCEPT_BREAKS.test(value)) {
      return 'The description has a character that is not allowed.';
    }
    return undefined;
  };
}

function name(value: string): string | undefined {
  if (value.trim() === '') return 'Enter a name.';
  if (codePoints(value) > 200) return 'The name has a maximum of 200 characters.';
  if (CONTROL.test(value)) return 'The name has a character that is not allowed.';
  return undefined;
}

function email(value: string): string | undefined {
  if (value === '') return 'Enter an email address.';
  if (!isPlainEmail(value)) return 'Enter a valid email address.';
  return undefined;
}

function phone(required: boolean) {
  return (value: string): string | undefined => {
    if (value === '') return required ? 'The phone number cannot be removed.' : undefined;
    if (codePoints(value) > 32) return 'The phone number has a maximum of 32 characters.';
    if (CONTROL.test(value)) return 'The phone number has a character that is not allowed.';
    return undefined;
  };
}

/** The text of a web form request has 1 to 10000 characters. Line breaks and tabs are valid. */
function requestText(value: string): string | undefined {
  if (value.trim() === '') return 'Enter a text.';
  if (codePoints(value) > 10000) return 'The text has a maximum of 10000 characters.';
  if (CONTROL_EXCEPT_BREAKS.test(value)) return 'The text has a character that is not allowed.';
  return undefined;
}

/** The reply text has 1 to 65536 characters. Line breaks and tabs are valid. */
function reply(value: string): string | undefined {
  if (value.trim() === '') return 'Enter a reply.';
  if (codePoints(value) > 65536) return 'The reply has a maximum of 65536 characters.';
  if (CONTROL_EXCEPT_BREAKS.test(value)) return 'The reply has a character that is not allowed.';
  return undefined;
}

export const MIN_MINUTES = 1;
export const MAX_MINUTES = 525600;
export const MINUTES_TEXT = `Enter a whole number from ${MIN_MINUTES} to ${MAX_MINUTES}, or leave the field empty.`;

/** One SLA target. An empty value means "no target". */
export function minutes(value: string): string | undefined {
  const text = value.trim();
  if (text === '') return undefined;
  if (!/^\d+$/.test(text) || Number(text) < MIN_MINUTES || Number(text) > MAX_MINUTES) {
    return MINUTES_TEXT;
  }
  return undefined;
}

const PRIORITY = z.enum(['low', 'normal', 'high', 'urgent']);
const STATUS = z.enum(['open', 'pending', 'resolved', 'closed']);

export const newTicketSchema = z.object({
  subject: textField(subject),
  description: textField(description(false)),
  priority: PRIORITY,
  customerId: textField((value) => (value === '' ? 'Choose a customer.' : undefined)),
});
export type NewTicketValues = z.infer<typeof newTicketSchema>;

/** `hasDescription` is true if the ticket has a description. The user cannot remove it. */
export function ticketUpdateSchema(hasDescription: boolean) {
  return z.object({
    subject: textField(subject),
    description: textField(description(hasDescription)),
    status: STATUS,
    priority: PRIORITY,
  });
}
export type TicketUpdateValues = z.infer<ReturnType<typeof ticketUpdateSchema>>;

export const newCustomerSchema = z.object({
  name: textField(name),
  email: textField(email),
  phone: textField(phone(false)),
});
export type NewCustomerValues = z.infer<typeof newCustomerSchema>;

/** `hasPhone` is true if the customer has a phone number. The user cannot remove it. */
export function customerUpdateSchema(hasPhone: boolean) {
  return z.object({
    name: textField(name),
    email: textField(email),
    phone: textField(phone(hasPhone)),
  });
}
export type CustomerUpdateValues = z.infer<ReturnType<typeof customerUpdateSchema>>;

/** The customer lookup by exact email. */
export const lookupSchema = z.object({
  email: textField((value) => (isPlainEmail(value) ? undefined : LOOKUP_EMAIL_TEXT)),
});
export type LookupValues = z.infer<typeof lookupSchema>;

export const slaPolicySchema = z.object({
  firstResponseMinutes: textField(minutes),
  resolutionMinutes: textField(minutes),
});
export type SlaPolicyValues = z.infer<typeof slaPolicySchema>;

export const replySchema = z.object({ text: textField(reply) });
export type ReplyValues = z.infer<typeof replySchema>;

/** The public request form. The hidden field `website` has no rule. */
export const webFormSchema = z.object({
  name: textField(name),
  email: textField(email),
  subject: textField(subject),
  text: textField(requestText),
  website: z.string(),
});
export type WebFormValues = z.infer<typeof webFormSchema>;

function teamName(value: string): string | undefined {
  if (value.trim() === '') return 'Enter a name.';
  if (codePoints(value) > 100) return 'The name has a maximum of 100 characters.';
  if (CONTROL.test(value)) return 'The name has a character that is not allowed.';
  return undefined;
}

/** `required` is true if the field cannot be empty. */
function teamDescription(required: boolean) {
  return (value: string): string | undefined => {
    if (value === '') return required ? 'The description cannot be removed.' : undefined;
    if (codePoints(value) > 500) return 'The description has a maximum of 500 characters.';
    if (CONTROL_EXCEPT_BREAKS.test(value)) {
      return 'The description has a character that is not allowed.';
    }
    return undefined;
  };
}

/** The new team form. An empty description is not sent. */
export const teamSchema = z.object({
  name: textField(teamName),
  description: textField(teamDescription(false)),
});
export type TeamValues = z.infer<typeof teamSchema>;

/** `hasDescription` is true if the team has a description. The API cannot clear it. */
export function teamUpdateSchema(hasDescription: boolean) {
  return z.object({
    name: textField(teamName),
    description: textField(teamDescription(hasDescription)),
  });
}

/** The "Add member" form. The ID is the user ID or the agent ID. */
export const memberSchema = z.object({
  principalType: z.enum(['user', 'agent']),
  principalId: textField((value) => (isUuid(value.trim()) ? undefined : 'Enter a valid ID.')),
});
export type MemberValues = z.infer<typeof memberSchema>;

/** The assignment form. An empty text means "not set". */
export const assignmentSchema = z.object({ teamId: z.string(), assigneeId: z.string() });
export type AssignmentValues = z.infer<typeof assignmentSchema>;
