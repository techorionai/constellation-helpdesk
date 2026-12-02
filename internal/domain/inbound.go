package domain

import (
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// MaxInboundBodyLength is the largest length of the text of an inbound message,
// in characters. It is the limit of TicketMessage.text in the contract.
const MaxInboundBodyLength = 262144

// NoSubject is the subject of a ticket that an email with no usable subject
// makes.
const NoSubject = "(no subject)"

// NoText is the body of an inbound message that has no text.
const NoText = "(no text)"

// Outcomes of an inbound message (plan 033 D1 to D13). Each outcome is a value
// of the column outcome of inbound_emails and of the attribute outcome of the
// metric constellation.helpdesk.inbound.messages.
const (
	OutcomeTicketCreated        = "ticket_created"
	OutcomeMessageAdded         = "message_added"
	OutcomeDuplicate            = "duplicate"
	OutcomeExpired              = "expired"
	OutcomeLimited              = "limited"
	OutcomeIgnoredRecipient     = "ignored_recipient"
	OutcomeIgnoredNoSender      = "ignored_no_sender"
	OutcomeIgnoredInvalidSender = "ignored_invalid_sender"
	OutcomeIgnoredOwnSender     = "ignored_own_sender"
	OutcomeIgnoredAutoSubmitted = "ignored_auto_submitted"
	OutcomeRejectedSpam         = "rejected_spam"
	OutcomeRejectedDMARC        = "rejected_dmarc"
)

// InboundVerdict is the result of one check of the email service.
type InboundVerdict string

// The verdict values of the email service.
const (
	VerdictPass        InboundVerdict = "pass"
	VerdictFail        InboundVerdict = "fail"
	VerdictGray        InboundVerdict = "gray"
	VerdictNone        InboundVerdict = "none"
	VerdictUnavailable InboundVerdict = "unavailable"
)

// Valid tells whether v is a verdict value of the contract.
func (v InboundVerdict) Valid() bool {
	switch v {
	case VerdictPass, VerdictFail, VerdictGray, VerdictNone, VerdictUnavailable:
		return true
	}
	return false
}

// InboundVerdicts are the results of the checks of an inbound message.
type InboundVerdicts struct {
	Spam, Virus, SPF, DKIM, DMARC InboundVerdict
}

// Verified tells whether the sender is verified. Only the DMARC verdict pass
// checks the alignment of the domain of the From header (plan 033 D5). An SPF
// or DKIM pass alone does not.
func (v InboundVerdicts) Verified() bool { return v.DMARC == VerdictPass }

// KeepAttachments tells whether the helpdesk keeps the attachment metadata. A
// virus verdict other than pass and none drops it (plan 033 D4).
func (v InboundVerdicts) KeepAttachments() bool {
	return v.Virus == VerdictPass || v.Virus == VerdictNone
}

// InboundAddress is a mailbox of a header of an inbound message.
type InboundAddress struct {
	Address string
	Name    string
}

// InboundEmail is an inbound message that the email service stored and parsed.
// It has text of an unknown sender. It never goes in an event, an audit entry,
// a log record, or a metric.
type InboundEmail struct {
	ID         string
	Recipients []string
	From       []InboundAddress
	Subject    string
	// MessageIDHeader, InReplyTo, and References are empty when the header is
	// missing.
	MessageIDHeader string
	InReplyTo       string
	References      []string
	AutoSubmitted   bool
	Verdicts        InboundVerdicts
	// Text and HTML are nil when the message has no such part.
	Text          *string
	HTML          *string
	TextTruncated bool
	HTMLTruncated bool
	Attachments   []Attachment
}

// InboundPolicy holds the addresses of the service for the sender checks.
type InboundPolicy struct {
	// Addresses are the support addresses (HELPDESK_INBOUND__ADDRESSES).
	Addresses []string
	// FromAddress is the sender address of the replies (HELPDESK_EMAIL__FROM).
	FromAddress string
}

func (p InboundPolicy) own(addr string) bool {
	if strings.EqualFold(addr, p.FromAddress) {
		return true
	}
	for _, a := range p.Addresses {
		if strings.EqualFold(addr, a) {
			return true
		}
	}
	return false
}

// RecipientAccepted tells whether an envelope recipient is a support address.
// The compare ignores case (plan 033 D1).
func (p InboundPolicy) RecipientAccepted(recipients []string) bool {
	for _, r := range recipients {
		for _, a := range p.Addresses {
			if strings.EqualFold(r, a) {
				return true
			}
		}
	}
	return false
}

// SenderVerified tells whether the sender of the message is verified. The DMARC
// verdict must be pass. The From header must also have exactly one domain, so
// the verdict cannot be for another domain than the one of the sender.
func (m InboundEmail) SenderVerified() bool {
	if !m.Verdicts.Verified() || len(m.From) == 0 {
		return false
	}
	first := addressDomain(m.From[0].Address)
	for _, a := range m.From[1:] {
		if addressDomain(a.Address) != first {
			return false
		}
	}
	return true
}

// addressDomain returns the lower case domain of an address.
func addressDomain(address string) string {
	i := strings.LastIndexByte(address, '@')
	return strings.ToLower(address[i+1:])
}

// Sender returns the first address of the From header.
func Sender(from []InboundAddress) (InboundAddress, bool) {
	if len(from) == 0 {
		return InboundAddress{}, false
	}
	return from[0], true
}

// Screen applies the checks of D1, D4, and D5 that need no database. It returns
// an outcome that ends the processing, or an empty text if the message goes on.
// The order is: the recipient, the sender, the spam verdict, the DMARC verdict.
func (p InboundPolicy) Screen(m InboundEmail) string {
	if !p.RecipientAccepted(m.Recipients) {
		return OutcomeIgnoredRecipient
	}
	sender, ok := Sender(m.From)
	switch {
	case !ok || sender.Address == "":
		return OutcomeIgnoredNoSender
	case len(checkEmail("/email", sender.Address)) > 0:
		return OutcomeIgnoredInvalidSender
	case p.own(sender.Address):
		return OutcomeIgnoredOwnSender
	case m.Verdicts.Spam == VerdictFail:
		return OutcomeRejectedSpam
	case m.Verdicts.DMARC == VerdictFail:
		return OutcomeRejectedDMARC
	}
	return ""
}

// ThreadKeys returns the header values that can name a ticket, in the order of
// plan 033 D6: In-Reply-To, then the References values from the newest to the
// oldest. It normalizes each value with NormalizeMessageID, and drops empty
// values and repeated values.
func ThreadKeys(inReplyTo string, references []string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(v string) {
		v = NormalizeMessageID(v)
		if v == "" || seen[v] {
			return
		}
		seen[v] = true
		out = append(out, v)
	}
	add(inReplyTo)
	for i := len(references) - 1; i >= 0; i-- {
		add(references[i])
	}
	return out
}

// NormalizeMessageID removes the spaces and one pair of angle brackets of a
// Message-ID value. A stored value can have the brackets or not, so the lookup
// tries both forms of the normalized value.
func NormalizeMessageID(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && v[0] == '<' && v[len(v)-1] == '>' {
		v = strings.TrimSpace(v[1 : len(v)-1])
	}
	return v
}

var subjectToken = regexp.MustCompile(`\[#([0-9]+)\]`)

// SubjectTicketNumber reads the ticket number of the last token "[#<number>]" in
// a subject. A number that is 0, has a leading 0, or does not fit in 63 bits
// gives no match.
func SubjectTicketNumber(subject string) (int64, bool) {
	all := subjectToken.FindAllStringSubmatch(subject, -1)
	if len(all) == 0 {
		return 0, false
	}
	digits := all[len(all)-1][1]
	if digits[0] == '0' {
		return 0, false
	}
	n, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || n < 1 {
		return 0, false
	}
	return n, true
}

// FindThread returns the ID of the ticket that a message continues. It tries
// the header values in order, then the subject token (plan 033 D6). byHeader
// and byNumber return the newest ticket of the sender customer that has the
// value. A value that matches no ticket gives the next value.
func FindThread(keys []string, number int64, hasNumber bool,
	byHeader func(value string) (string, bool, error), byNumber func(number int64) (string, bool, error),
) (string, bool, error) {
	for _, k := range keys {
		id, ok, err := byHeader(k)
		if err != nil {
			return "", false, err
		}
		if ok {
			return id, true, nil
		}
	}
	if hasNumber {
		return byNumber(number)
	}
	return "", false, nil
}

// CandidateUsable tells whether a ticket that was found can get the message,
// after its row is locked (plan 033 D6 and D7): the ticket belongs to the
// sender customer and it is not closed.
func CandidateUsable(t Ticket, customerID string) bool {
	return t.CustomerID == customerID && t.Status != StatusClosed
}

// InboundTicketSubject returns the subject of the ticket that an email makes.
func InboundTicketSubject(subject string) string {
	s := cutRunes(cleanLine(subject), MaxSubjectLength)
	if strings.TrimSpace(s) == "" {
		return NoSubject
	}
	return s
}

// InboundCustomerName returns the name of the customer that an email makes: the
// display name of the From mailbox, or the local part of the address if the
// name has no character other than a space (plan 033 D8).
func InboundCustomerName(sender InboundAddress) string {
	if name := cutRunes(cleanLine(sender.Name), MaxNameLength); strings.TrimSpace(name) != "" {
		return name
	}
	local := sender.Address
	if i := strings.LastIndex(local, "@"); i > 0 {
		local = local[:i]
	}
	if local = cutRunes(cleanLine(local), MaxNameLength); strings.TrimSpace(local) != "" {
		return local
	}
	return cutRunes(cleanLine(sender.Address), MaxNameLength)
}

// InboundBody returns the body of the ticket message of an email, and whether
// the text is cut (plan 033 D12). It uses the text part. If the message has no
// text part, it converts the HTML part to text.
func InboundBody(m InboundEmail) (string, bool) {
	var body string
	truncated := false
	switch {
	case m.Text != nil && strings.TrimSpace(*m.Text) != "":
		body, truncated = cleanBody(*m.Text), m.TextTruncated
	case m.HTML != nil:
		body, truncated = cleanBody(HTMLToText(*m.HTML)), m.HTMLTruncated
	}
	if strings.TrimSpace(body) == "" {
		return NoText, false
	}
	if utf8.RuneCountInString(body) > MaxInboundBodyLength {
		body, truncated = cutRunes(body, MaxInboundBodyLength), true
	}
	return body, truncated
}

// InboundAttachments returns the attachment metadata to keep. The result is
// empty when the virus verdict is not pass or none.
func InboundAttachments(m InboundEmail) []Attachment {
	if !m.Verdicts.KeepAttachments() || len(m.Attachments) == 0 {
		return []Attachment{}
	}
	return m.Attachments
}

// DuplicateOf tells whether a message with this header value and customer
// exists already (plan 033 D10). An empty header value is never a duplicate.
func DuplicateOf(messageIDHeader string, exists bool) bool {
	return messageIDHeader != "" && exists
}

// Limit names for the log record and the metric.
const (
	LimitSender     = "sender"
	LimitUnverified = "unverified"
)

// LimitWindow is the time window of the two limits.
const LimitWindow = time.Hour

// OverSenderLimit tells whether a sender with count tickets in the window is at
// the limit.
func OverSenderLimit(count, limit int) bool { return count >= limit }

// OverUnverifiedLimit tells whether count unverified tickets in the window is
// at the limit. A verified sender never hits this limit.
func OverUnverifiedLimit(verified bool, count, limit int) bool {
	return !verified && count >= limit
}

func cutRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// cleanLine makes a header text safe: it repairs a wrong UTF-8 sequence and
// replaces each control character with a space.
func cleanLine(s string) string {
	s = strings.ToValidUTF8(s, "�")
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

// cleanBody makes a text safe for the database and for display: it repairs a
// wrong UTF-8 sequence, changes each line break to a line feed, and drops each
// control character except a line feed and a tab.
func cleanBody(s string) string {
	s = strings.ToValidUTF8(s, "�")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
}
