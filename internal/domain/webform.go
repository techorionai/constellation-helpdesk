package domain

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/netip"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Limits and fixed values of the web form (plan 014).
const (
	// MaxWebFormTextLength is the largest number of characters of the text.
	MaxWebFormTextLength = 10000
	// MaxWebFormProofLength is the largest number of characters of the proof.
	MaxWebFormProofLength = 2000
	// MaxWebFormWebsiteLength is the largest number of characters of the hidden
	// field.
	MaxWebFormWebsiteLength = 200
	// WebFormAlgorithm is the only algorithm of a challenge.
	WebFormAlgorithm = "SHA-256"
	// WebReplySubject is the subject of an email that an agent sends to a web
	// ticket. It replaces the subject that the customer typed (plan 014 D19).
	WebReplySubject = "Your support request"
	// CodeInvalidProof is the code of the 422 Problem of a proof that is not
	// valid.
	CodeInvalidProof = "invalid_proof"
	// WebFormClockSkew is the time that an expiry can be later than now plus the
	// life of a challenge.
	WebFormClockSkew = time.Minute
	// MinChallengeKeyLength is the smallest length of the challenge key in bytes.
	MinChallengeKeyLength = 32
)

// ErrInvalidProof means that a proof is not valid. The text does not say why,
// because the response does not say it.
var ErrInvalidProof = errors.New("the proof is not valid")

// WebFormChallenge is a proof-of-work challenge in the ALTCHA format.
type WebFormChallenge struct {
	Algorithm string
	Challenge string
	MaxNumber int
	Salt      string
	Signature string
}

// webFormProof is the JSON object in the base64 proof. A field that is not
// listed here is ignored, because a client can add fields, for example the
// time that it took.
type webFormProof struct {
	Algorithm string `json:"algorithm"`
	Challenge string `json:"challenge"`
	Number    *int64 `json:"number"`
	Salt      string `json:"salt"`
	Signature string `json:"signature"`
}

const saltExpiresMark = "?expires="

// randomReader is the source of the random bytes. Tests do not change it.
var randomReader = rand.Reader

// NewWebFormChallenge makes a new challenge that is valid until expires. The
// salt is 16 random bytes in hexadecimal with the expiry time. The number is a
// random value from 0 to maxNumber. The signature is the HMAC-SHA-256 of the
// challenge and the salt with the key. The signature covers the salt, so a
// client cannot change the expiry time in the salt.
func NewWebFormChallenge(key []byte, maxNumber int, expires time.Time) (WebFormChallenge, error) {
	if len(key) < MinChallengeKeyLength {
		return WebFormChallenge{}, errors.New("make the challenge: the key is too short")
	}
	if maxNumber < 1 {
		return WebFormChallenge{}, errors.New("make the challenge: maxnumber must be 1 or more")
	}
	raw := make([]byte, 16)
	if _, err := randomReader.Read(raw); err != nil {
		return WebFormChallenge{}, fmt.Errorf("make the challenge salt: %w", err)
	}
	n, err := rand.Int(randomReader, big.NewInt(int64(maxNumber)+1))
	if err != nil {
		return WebFormChallenge{}, fmt.Errorf("make the challenge number: %w", err)
	}
	salt := hex.EncodeToString(raw) + saltExpiresMark + strconv.FormatInt(expires.Unix(), 10)
	challenge := WebFormChallengeHash(salt, n.Int64())
	return WebFormChallenge{
		Algorithm: WebFormAlgorithm, Challenge: challenge, MaxNumber: maxNumber, Salt: salt,
		Signature: signChallenge(key, challenge, salt),
	}, nil
}

// WebFormChallengeHash returns the hash that a client must find: the hexadecimal
// SHA-256 of the salt and the decimal number.
func WebFormChallengeHash(salt string, number int64) string {
	sum := sha256.Sum256([]byte(salt + strconv.FormatInt(number, 10)))
	return hex.EncodeToString(sum[:])
}

// signChallenge signs the challenge and the salt. The challenge is 64
// hexadecimal characters, and the separator is a line break, so two different
// pairs never give the same signed text.
func signChallenge(key []byte, challenge, salt string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(challenge + "\n" + salt))
	return hex.EncodeToString(mac.Sum(nil))
}

// CheckWebFormProof checks the base64 proof of a request without a store. It
// returns the challenge, which is the key of the store of used challenges, and
// the time that is left until the challenge expires. The time that is left is
// never more than ttl. A challenge with an expiry later than now plus ttl plus
// WebFormClockSkew is not valid. Each failure gives ErrInvalidProof.
func CheckWebFormProof(key []byte, maxNumber int, ttl time.Duration, now time.Time, proof string) (challenge string, left time.Duration, err error) {
	raw, err := base64.StdEncoding.DecodeString(proof)
	if err != nil {
		return "", 0, ErrInvalidProof
	}
	var p webFormProof
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", 0, ErrInvalidProof
	}
	if p.Algorithm != WebFormAlgorithm || p.Number == nil || len(p.Salt) > 200 {
		return "", 0, ErrInvalidProof
	}
	// The signature check comes first. Only a challenge that the service made
	// gets the later steps.
	want := signChallenge(key, p.Challenge, p.Salt)
	if !hmac.Equal([]byte(want), []byte(p.Signature)) {
		return "", 0, ErrInvalidProof
	}
	if *p.Number < 0 || *p.Number > int64(maxNumber) {
		return "", 0, ErrInvalidProof
	}
	if !hmac.Equal([]byte(WebFormChallengeHash(p.Salt, *p.Number)), []byte(p.Challenge)) {
		return "", 0, ErrInvalidProof
	}
	_, after, ok := strings.Cut(p.Salt, saltExpiresMark)
	if !ok {
		return "", 0, ErrInvalidProof
	}
	unix, perr := strconv.ParseInt(after, 10, 64)
	if perr != nil {
		return "", 0, ErrInvalidProof
	}
	left = time.Unix(unix, 0).Sub(now)
	if left <= 0 || left > ttl+WebFormClockSkew {
		return "", 0, ErrInvalidProof
	}
	if left > ttl {
		left = ttl
	}
	return p.Challenge, left, nil
}

// WebFormInput is the content of a request of the web form.
type WebFormInput struct {
	Name    string
	Email   string
	Subject string
	Text    string
	Proof   string
	// Website is the hidden field. A person leaves it empty.
	Website string
}

// Validate checks the fields with the limits of the contract. It returns one
// error for each incorrect field.
func (in WebFormInput) Validate() []FieldError {
	var errs []FieldError
	errs = append(errs, checkName("/name", in.Name)...)
	errs = append(errs, checkEmail("/email", in.Email)...)
	errs = append(errs, checkSubject("/subject", in.Subject)...)
	errs = append(errs, checkWebFormText("/text", in.Text)...)
	if in.Proof == "" {
		errs = append(errs, FieldError{Field: "/proof", Code: CodeRequired, Message: "The proof is required."})
	} else if utf8.RuneCountInString(in.Proof) > MaxWebFormProofLength {
		errs = append(errs, FieldError{Field: "/proof", Code: CodeTooLong, Message: "The proof has a maximum of 2000 characters."})
	}
	if utf8.RuneCountInString(in.Website) > MaxWebFormWebsiteLength {
		errs = append(errs, FieldError{Field: "/website", Code: CodeTooLong, Message: "The field has a maximum of 200 characters."})
	}
	return errs
}

// HoneypotFilled tells whether the hidden field has a value.
func (in WebFormInput) HoneypotFilled() bool { return in.Website != "" }

func checkWebFormText(ptr, v string) []FieldError {
	if strings.TrimSpace(v) == "" {
		return []FieldError{{Field: ptr, Code: CodeRequired, Message: "The text must have at least one character that is not a space."}}
	}
	if utf8.RuneCountInString(v) > MaxWebFormTextLength {
		return []FieldError{{Field: ptr, Code: CodeTooLong, Message: "The text has a maximum of 10000 characters."}}
	}
	if !safeMultilineText(v) {
		return []FieldError{{Field: ptr, Code: CodeInvalidValue, Message: "The text must be valid text with no control characters except line breaks and tabs."}}
	}
	return nil
}

// ClientKey returns the key of a client IP address for the rate limits. An IPv4
// address is the key. An IPv6 address gives its /64 prefix, because one person
// has a full /64. An address that is not known gives the key "unknown".
func ClientKey(ip netip.Addr) string {
	if !ip.IsValid() {
		return "unknown"
	}
	ip = ip.WithZone("").Unmap()
	if ip.Is4() {
		return ip.String()
	}
	p, err := ip.Prefix(64)
	if err != nil {
		return ip.String()
	}
	return p.String()
}

// ReplyBaseSubject returns the subject that the email of a reply uses as the
// ticket subject. A web ticket gets the fixed subject, because the customer
// typed the subject and the address is not verified (plan 014 D19).
func (t Ticket) ReplyBaseSubject() string {
	if t.Channel == ChannelWeb {
		return WebReplySubject
	}
	return t.Subject
}
