// Package util constructs GitHub API clients.
package util

import (
	"context"

	"github.com/google/go-github/v74/github"
	"golang.org/x/oauth2"
)

// NewClientAndContext returns a GitHub client and a context.TODO context.
// A nonempty token supplies a static OAuth2 access token. An empty token
// leaves the client unauthenticated. The token is not validated here.
func NewClientAndContext(token string) (*github.Client, context.Context, error) {

	// https://godoc.org/github.com/google/go-github/github#Client

	client := github.NewClient(nil)
	ctx := context.TODO()

	if token != "" {

		ts := oauth2.StaticTokenSource(
			&oauth2.Token{AccessToken: token},
		)

		tc := oauth2.NewClient(ctx, ts)

		client = github.NewClient(tc)
	}

	return client, ctx, nil
}
