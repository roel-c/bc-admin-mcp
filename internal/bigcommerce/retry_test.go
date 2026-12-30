package bigcommerce_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
	"github.com/roel-c/bc-admin-mcp/internal/config"
	"github.com/stretchr/testify/suite"
)

// RetrySuite checks that a write with an unconfirmed outcome is sent once, and
// that everything safe to repeat is still retried.
type RetrySuite struct {
	suite.Suite
	calls   int
	clients []interface{ Close() }
}

func TestRetrySuite(t *testing.T) {
	suite.Run(t, new(RetrySuite))
}

func (s *RetrySuite) SetupTest() {
	s.calls = 0
}

// onFakeClock runs body with simulated time, so throttling and backoff are
// exercised without real waits.
func (s *RetrySuite) onFakeClock(body func()) {
	synctest.Test(s.T(), func(*testing.T) {
		s.clients = nil
		body()
		for _, c := range s.clients {
			c.Close()
		}
	})
}

type brokenBody struct{}

func (brokenBody) Read([]byte) (int, error) { return 0, errors.New("connection reset") }
func (brokenBody) Close() error             { return nil }

func respond(status int, body string) *http.Response {
	header := make(http.Header)
	header.Set("X-Rate-Limit-Time-Reset-Ms", "1")
	return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(body))}
}

// failOnce fails the first request with the given result and answers the rest
// with success.
func (s *RetrySuite) failOnce(resp *http.Response, err error, success string) *http.Client {
	return &http.Client{Transport: securityRoundTripFunc(func(*http.Request) (*http.Response, error) {
		s.calls++
		if s.calls == 1 {
			return resp, err
		}
		return respond(http.StatusOK, success), nil
	})}
}

func (s *RetrySuite) core(httpClient *http.Client) *bigcommerce.Client {
	c := bigcommerce.NewClientWithHTTPClient(config.BigCommerceConfig{
		RequestsPerSecond: 1000,
		MaxRetries:        3,
	}, slog.New(slog.NewTextHandler(io.Discard, nil)), httpClient)
	s.clients = append(s.clients, c)
	return c
}

func (s *RetrySuite) b2b(httpClient *http.Client) *bigcommerce.B2BClient {
	c := bigcommerce.NewB2BClientWithHTTPClient("hash", "token", 3,
		slog.New(slog.NewTextHandler(io.Discard, nil)), httpClient)
	s.clients = append(s.clients, c)
	return c
}

func (s *RetrySuite) requireSentOnce(err error) {
	var uncertain *bigcommerce.UncertainWriteError
	s.Require().ErrorAs(err, &uncertain)
	s.Contains(err.Error(), "may already have been applied")
	s.Equal(1, s.calls, "an unconfirmed write must not be sent again")
}

func (s *RetrySuite) TestPostNotRepeatedAfterServerError() {
	s.onFakeClock(func() {
		c := s.core(s.failOnce(respond(http.StatusBadGateway, ""), nil, `{}`))
		_, err := c.Post(context.Background(), "carts", map[string]any{})
		s.requireSentOnce(err)

		var upstream *bigcommerce.UpstreamError
		s.ErrorAs(err, &upstream, "the cause must stay reachable")
	})
}

func (s *RetrySuite) TestPostNotRepeatedAfterTimeout() {
	s.onFakeClock(func() {
		c := s.core(s.failOnce(nil, context.DeadlineExceeded, `{}`))
		_, err := c.Post(context.Background(), "carts", map[string]any{})
		s.requireSentOnce(err)
	})
}

func (s *RetrySuite) TestPostNotRepeatedWhenResponseIsCutOff() {
	s.onFakeClock(func() {
		resp := respond(http.StatusOK, "")
		resp.Body = brokenBody{}
		c := s.core(s.failOnce(resp, nil, `{}`))
		_, err := c.Post(context.Background(), "carts", map[string]any{})
		s.requireSentOnce(err)
	})
}

func (s *RetrySuite) TestMultipartPostNotRepeated() {
	s.onFakeClock(func() {
		c := s.core(s.failOnce(respond(http.StatusBadGateway, ""), nil, `{}`))
		_, err := c.PostMultipart(context.Background(), "promotions/1/import-codes", "importfile", "codes.csv", []byte("a"))
		s.requireSentOnce(err)
	})
}

func (s *RetrySuite) TestOrderUpdateNotRepeated() {
	s.onFakeClock(func() {
		c := s.core(s.failOnce(respond(http.StatusBadGateway, ""), nil, `{}`))
		_, err := c.UpdateOrder(context.Background(), 7, json.RawMessage(`{"products":[{"product_id":1,"quantity":1}]}`))
		s.requireSentOnce(err)
	})
}

func (s *RetrySuite) TestGraphQLMutationNotRepeated() {
	s.onFakeClock(func() {
		c := s.core(s.failOnce(respond(http.StatusBadGateway, ""), nil, `{"data":{"ok":true}}`))
		_, err := c.DoGraphQL(context.Background(), "\nmutation($input: X!) { x }", nil)
		s.requireSentOnce(err)
	})
}

func (s *RetrySuite) TestB2BPostsNotRepeated() {
	s.onFakeClock(func() {
		c := s.b2b(s.failOnce(respond(http.StatusBadGateway, ""), nil, `{}`))
		_, err := c.B2BPost(context.Background(), "ip/payments/offline", map[string]any{})
		s.requireSentOnce(err)

		s.calls = 0
		_, err = c.B2BPostMultipart(context.Background(), "companies/1/attachments", "attachmentFile", "a.txt", []byte("a"))
		s.requireSentOnce(err)
	})
}

func (s *RetrySuite) TestRateLimitedPostIsRetried() {
	s.onFakeClock(func() {
		c := s.core(s.failOnce(respond(http.StatusTooManyRequests, ""), nil, `{}`))
		_, err := c.Post(context.Background(), "carts", map[string]any{})
		s.NoError(err)
		s.Equal(2, s.calls)
	})
}

func (s *RetrySuite) TestPostIsRetriedWhenConnectionNeverOpened() {
	s.onFakeClock(func() {
		dialErr := &net.OpError{Op: "dial", Err: errors.New("connection refused")}
		c := s.core(s.failOnce(nil, dialErr, `{}`))
		_, err := c.Post(context.Background(), "carts", map[string]any{})
		s.NoError(err)
		s.Equal(2, s.calls)
	})
}

func (s *RetrySuite) TestRepeatableRequestsAreRetried() {
	s.onFakeClock(func() {
		ctx := context.Background()
		requests := map[string]func(*bigcommerce.Client) error{
			"GET":    func(c *bigcommerce.Client) error { _, err := c.Get(ctx, "x"); return err },
			"PUT":    func(c *bigcommerce.Client) error { _, err := c.Put(ctx, "x", 1); return err },
			"DELETE": func(c *bigcommerce.Client) error { _, err := c.Delete(ctx, "x"); return err },
			"GraphQL query": func(c *bigcommerce.Client) error {
				_, err := c.DoGraphQL(ctx, "\nquery { store { id } }", nil)
				return err
			},
		}
		for name, send := range requests {
			s.calls = 0
			c := s.core(s.failOnce(respond(http.StatusBadGateway, ""), nil, `{"data":{"ok":true}}`))
			s.NoError(send(c), name)
			s.Equal(2, s.calls, name)
		}
	})
}
