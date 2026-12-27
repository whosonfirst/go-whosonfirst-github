package organizations

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/google/go-github/v74/github"
)

type rateLimitedCommitTransport struct{}

func (rateLimitedCommitTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp := &http.Response{
		Request:    req,
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
	}

	var body string
	switch req.URL.Path {
	case "/orgs/example/repos":
		body = `[{"name":"places"}]`
	case "/repos/example/places/commits":
		body = `[{"sha":"abc123"}]`
	case "/repos/example/places/commits/abc123":
		resp.StatusCode = http.StatusForbidden
		resp.Header.Set("X-RateLimit-Remaining", "0")
		body = `{"message":"API rate limit exceeded"}`
	default:
		return nil, fmt.Errorf("unexpected request: %s", req.URL)
	}

	resp.Body = io.NopCloser(strings.NewReader(body))
	return resp, nil
}

func TestListReposEnsureCommitsRateLimit(t *testing.T) {
	transport := http.DefaultTransport
	http.DefaultTransport = rateLimitedCommitTransport{}
	t.Cleanup(func() { http.DefaultTransport = transport })

	opts := NewDefaultListOptions()
	opts.EnsureCommits = true

	repos, err := ListRepos("example", opts)
	var rateLimit *github.RateLimitError
	if !errors.As(err, &rateLimit) {
		t.Fatalf("expected a rate limit error, got %v", err)
	}
	if len(repos) != 0 {
		t.Errorf("unexpected repositories: %v", repos)
	}
}
