//go:build integration

package services_test

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"

	platformconfig "github.com/techorionai/constellation-platform-go/config"

	"github.com/techorionai/constellation-helpdesk/internal/config"
	"github.com/techorionai/constellation-helpdesk/resources/test/testserver"
)

// The helpers of the integration tests of the web form (plan 014, issue 25).

const (
	webKey          = "0123456789abcdef0123456789abcdef"
	challengesPath  = "/v1/public/web-form/challenges"
	submissionsPath = "/v1/public/web-form/submissions"

	metricTicketsCreated = "constellation.helpdesk.tickets.created"
	metricWebSubmissions = "constellation.helpdesk.webform.submissions"
	metricWebChallenges  = "constellation.helpdesk.webform.challenges"
)

// webFormOn turns the web form on with the test values. The challenge is small,
// so that a test solves it fast. The limits of the IP address and of the sender
// are high, and a test sets the limit that it checks. The service trusts the
// local proxy, so each test sends its own client IP address in X-Forwarded-For,
// because all tests share one Valkey and one key prefix.
func webFormOn(edits ...func(*config.WebForm)) testserver.Option {
	return testserver.WithConfigure(func(c *config.Config) {
		c.HTTP.TrustedProxies = "127.0.0.0/8"
		c.WebForm = config.WebForm{
			Enabled: true, ChallengeKey: platformconfig.Secret(webKey), ChallengeMaxNumber: 1000, ChallengeTTL: 10 * time.Minute,
			ChallengeIPLimitPerMinute: 1000, SubmitIPLimitPerHour: 1000, MaxNewTicketsPerSenderPerHour: 5, MaxNewTicketsPerHour: 200,
		}
		for _, e := range edits {
			e(&c.WebForm)
		}
	})
}

// randomIP returns a client IP address that no other test uses.
func randomIP() string {
	n, _ := rand.Int(rand.Reader, big.NewInt(1<<24))
	v := n.Int64()
	return fmt.Sprintf("10.%d.%d.%d", v>>16&255, v>>8&255, v&255)
}

// webClient sends the requests of one visitor with one client IP address.
type webClient struct {
	srv *testserver.Server
	ip  string
}

func newWebClient(srv *testserver.Server) webClient { return webClient{srv: srv, ip: randomIP()} }

func (c webClient) post(t *testing.T, path string, body []byte, headers map[string]string) testserver.Response {
	t.Helper()
	h := map[string]string{"X-Forwarded-For": c.ip, "User-Agent": "webform-test/1.0"}
	for k, v := range headers {
		h[k] = v
	}
	return c.srv.DoHeaders(t, http.MethodPost, path, "", body, h)
}

type challengeBody struct {
	Algorithm string `json:"algorithm"`
	Challenge string `json:"challenge"`
	MaxNumber int    `json:"maxnumber"`
	Salt      string `json:"salt"`
	Signature string `json:"signature"`
}

// challenge gets a challenge and expects 200.
func (c webClient) challenge(t *testing.T) challengeBody {
	t.Helper()
	resp := c.post(t, challengesPath, nil, nil)
	if resp.Status != http.StatusOK {
		t.Fatalf("challenge: status = %d, body = %s", resp.Status, resp.Body)
	}
	var ch challengeBody
	resp.JSON(t, &ch)
	return ch
}

// solve finds the number of a challenge, as the client of a browser does.
func solve(t *testing.T, ch challengeBody) string {
	t.Helper()
	for n := 0; n <= ch.MaxNumber; n++ {
		sum := sha256.Sum256([]byte(ch.Salt + strconv.Itoa(n)))
		if hex.EncodeToString(sum[:]) == ch.Challenge {
			raw, err := json.Marshal(map[string]any{
				"algorithm": ch.Algorithm, "challenge": ch.Challenge, "number": n, "salt": ch.Salt, "signature": ch.Signature,
			})
			if err != nil {
				t.Fatal(err)
			}
			return base64.StdEncoding.EncodeToString(raw)
		}
	}
	t.Fatal("no number solves the challenge")
	return ""
}

// proof gets a challenge and solves it.
func (c webClient) proof(t *testing.T) string {
	t.Helper()
	return solve(t, c.challenge(t))
}

var addressCounter struct {
	sync.Mutex
	n int
}

// newAddress returns an email address that no other test uses.
func newAddress() string {
	addressCounter.Lock()
	defer addressCounter.Unlock()
	addressCounter.n++
	return fmt.Sprintf("visitor-%d-%d@example.com", time.Now().UnixNano(), addressCounter.n)
}

// formFields are the fields of a request of the web form.
func formFields(email, proof string, extra map[string]any) map[string]any {
	f := map[string]any{
		"name": "Visitor Name", "email": email, "subject": "Web subject", "text": "Web text of the request", "proof": proof,
	}
	for k, v := range extra {
		f[k] = v
	}
	return f
}

// submit sends a request with a new proof.
func (c webClient) submit(t *testing.T, email string, extra map[string]any) testserver.Response {
	t.Helper()
	return c.submitWith(t, formFields(email, c.proof(t), extra))
}

func (c webClient) submitWith(t *testing.T, fields map[string]any) testserver.Response {
	t.Helper()
	return c.post(t, submissionsPath, jsonBody(t, fields), nil)
}

// webTickets counts the tickets with the channel web.
func webTickets(t *testing.T, srv *testserver.Server) int {
	t.Helper()
	return count(t, srv, `SELECT count(*) FROM tickets WHERE channel = 'web'`)
}

// eventTypes returns the types of the events as a list.
func eventTypes(evs []testserver.CloudEvent) []string {
	out := make([]string, 0, len(evs))
	for _, e := range evs {
		out = append(out, e.Type)
	}
	return out
}
