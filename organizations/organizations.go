// Package organizations lists and creates GitHub repositories.
package organizations

import (
	"fmt"
	"log"
	"log/slog"
	"strings"
	"time"

	"github.com/google/go-github/v74/github"
	"github.com/whosonfirst/go-whosonfirst-github/util"
)

// ListOptions filters repositories by name, fork status, archive status and activity.
// All filters must pass. Prefix matching is case-sensitive, and exclusions take
// precedence. Setting both Forked and NotForked matches no repositories.
type ListOptions struct {
	Prefix          []string   // If nonempty, require a name starting with any of these prefixes.
	Exclude         []string   // Skip names starting with any of these prefixes.
	Forked          bool       // Include only forks.
	NotForked       bool       // Skip forks.
	ExcludeArchived bool       // Skip archived repositories.
	AccessToken     string     // Leave empty for unauthenticated requests.
	PushedSince     *time.Time // If set, skip repositories last pushed before this time.
	Debug           bool       // Log push time comparisons.
	EnsureCommits   bool       // Require the first commit returned since PushedSince (if set) to list at least one file of any type.
}

// CreateOptions describes a repository to create and the credentials to use.
type CreateOptions struct {
	AccessToken string // Token used to authenticate the creation request.
	Name        string // Repository name without the owner.
	Description string // Repository description.
	Private     bool   // Create a private repository.
}

// NewDefaultListOptions returns options for an unauthenticated, unfiltered listing.
func NewDefaultListOptions() *ListOptions {

	opts := ListOptions{
		Prefix:          []string{},
		Exclude:         []string{},
		Forked:          false,
		NotForked:       false,
		ExcludeArchived: false,
		AccessToken:     "",
		PushedSince:     nil,
		Debug:           false,
	}

	return &opts
}

// CreateRepo creates a repository in org_name, or under the authenticated
// user's account if org_name is empty.
func CreateRepo(org_name string, opts *CreateOptions) error {

	// https://docs.github.com/en/rest/reference/repos#create-an-organization-repository
	// https://github.com/google/go-github/blob/v17.0.0/example/newrepo/main.go
	// https://github.com/google/go-github/blob/v17.0.0/github/repos.go#L262

	client, ctx, err := util.NewClientAndContext(opts.AccessToken)

	if err != nil {
		return fmt.Errorf("Failed to create new client, %w", err)
	}

	r := &github.Repository{
		Name:        &opts.Name,
		Private:     &opts.Private,
		Description: &opts.Description,
	}

	_, _, err = client.Repositories.Create(ctx, org_name, r)

	if err != nil {
		return fmt.Errorf("Failed to create repository, %w", err)
	}

	return nil
}

// ListRepos returns matching repository names in GitHub's response order.
// On error it returns the names collected so far along with the error.
func ListRepos(org string, opts *ListOptions) ([]string, error) {

	repos := make([]string, 0)

	cb := func(r *github.Repository) error {
		repos = append(repos, *r.Name)
		return nil
	}

	err := ListReposWithCallback(org, opts, cb)

	return repos, err
}

// ListReposWithCallback calls cb for each matching repository in the order
// GitHub returns them across pages. A callback error stops the listing
// and is wrapped in the returned error.
func ListReposWithCallback(org string, opts *ListOptions, cb func(repo *github.Repository) error) error {

	client, ctx, err := util.NewClientAndContext(opts.AccessToken)

	if err != nil {
		return err
	}

	gh_opts := &github.RepositoryListByOrgOptions{
		ListOptions: github.ListOptions{PerPage: 100},
	}

	for {

		select {
		case <-ctx.Done():
			break
		default:
			// pass
		}

		possible, resp, err := client.Repositories.ListByOrg(ctx, org, gh_opts)

		if err != nil {
			return err
		}

		for _, r := range possible {

			if len(opts.Prefix) > 0 {

				has_prefix := false

				for _, prefix := range opts.Prefix {
					if strings.HasPrefix(*r.Name, prefix) {
						has_prefix = true
						break
					}
				}

				if !has_prefix {
					continue
				}
			}

			if len(opts.Exclude) > 0 {

				is_excluded := false

				for _, prefix := range opts.Exclude {

					if strings.HasPrefix(*r.Name, prefix) {
						is_excluded = true
						break
					}
				}

				if is_excluded {
					continue
				}
			}

			if opts.Forked && !*r.Fork {
				continue
			}

			if opts.NotForked && *r.Fork {
				continue
			}

			if opts.ExcludeArchived && *r.Archived {
				continue
			}

			if opts.PushedSince != nil {

				if opts.Debug {
					log.Printf("SINCE %s pushed at %v (%v) : %t\n", *r.Name, r.PushedAt, *opts.PushedSince, r.PushedAt.Before(*opts.PushedSince))
				}

				if r.PushedAt.Before(*opts.PushedSince) {
					continue
				}
			}

			// https://pkg.go.dev/github.com/google/go-github/v71@v48.2.0/github#RepositoriesService.ListCommits
			// https://pkg.go.dev/github.com/google/go-github/v71@v48.2.0/github#CommitsListOptions
			// https://pkg.go.dev/github.com/google/go-github/v71@v48.2.0/github#RepositoryCommit
			// https://pkg.go.dev/github.com/google/go-github/v71@v48.2.0/github#Commit
			// https://pkg.go.dev/github.com/google/go-github/v71@v48.2.0/github#CommitFile

			if opts.EnsureCommits {

				commits_opts := &github.CommitsListOptions{}

				if opts.PushedSince != nil {
					commits_opts.Since = *opts.PushedSince
				}

				commits, _, err := client.Repositories.ListCommits(ctx, org, *r.Name, commits_opts)

				if err != nil {
					return fmt.Errorf("Failed to list commits for %s, %w", *r.Name, err)
				}

				if len(commits) == 0 {
					continue
				}

				last_commit := commits[0]

				// START OF this does not check whether actual WOF files have been updated
				// It should also be reconciled with the repositories package

				list_opts := new(github.ListOptions)
				c, _, err := client.Repositories.GetCommit(ctx, org, *r.Name, *last_commit.SHA, list_opts)

				if len(c.Files) == 0 {
					slog.Info("No files in last commit", "org", org, "repo", *r.Name, "sha", *last_commit.SHA)
					continue
				}

				// END OF this does not check whether actual WOF files have been updated
			}

			err := cb(r)

			if err != nil {
				return fmt.Errorf("Failed to invoke callback for '%s', %w", *r.Name, err)
			}

		}

		if resp.NextPage == 0 {
			break
		}

		gh_opts.ListOptions.Page = resp.NextPage
	}

	return nil
}
