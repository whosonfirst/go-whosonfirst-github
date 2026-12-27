// Package repositories lists files changed in GitHub commits.
package repositories

import (
	"context"
	"fmt"
	_ "log"
	"log/slog"
	"regexp"
	"sync"
	"time"

	"github.com/google/go-github/v74/github"
	"github.com/whosonfirst/go-whosonfirst-github/util"
)

// ListCommitFileCallback processes one file change. Returning an error stops
// iteration, but the returned error from ListCommitFilesWithCallback does
// not preserve the callback error.
type ListCommitFileCallback func(context.Context, *github.CommitFile) error

// ListCommitFilesOptions selects a repository, commits and file paths to inspect.
type ListCommitFilesOptions struct {
	AccessToken string         // Leave empty for unauthenticated requests.
	Org         string         // Repository owner.
	Repo        string         // Repository name without the owner.
	Since       *time.Time     // If set, request commits since this time.
	MaxCommits  int            // A positive value limits the number of commits inspected before file filtering.
	Matching    *regexp.Regexp // If set, process only repository-relative paths matching this expression.
}

// ListCommitFiles returns distinct matching file paths in unspecified order.
// It uses the same commit and page limits as ListCommitFilesWithCallback
// and returns a nil slice on error.
func ListCommitFiles(ctx context.Context, opts *ListCommitFilesOptions) ([]string, error) {

	lookup := new(sync.Map)

	cb := func(ctx context.Context, f *github.CommitFile) error {
		lookup.Store(*f.Filename, true)
		return nil
	}

	err := ListCommitFilesWithCallback(ctx, opts, cb)

	if err != nil {
		return nil, err
	}

	files := make([]string, 0)

	lookup.Range(func(k interface{}, v interface{}) bool {
		f := k.(string)
		files = append(files, f)
		return true
	})

	return files, nil
}

// ListCommitFilesWithCallback calls cb in GitHub response order for each
// matching file change. The same path may occur in multiple commits.
// Only the first page of commits is requested. Within a commit, the page
// comparison uses the initial page number throughout, so a multi-page
// response can cause repeated requests and callbacks.
func ListCommitFilesWithCallback(ctx context.Context, opts *ListCommitFilesOptions, cb ListCommitFileCallback) error {

	client, _, err := util.NewClientAndContext(opts.AccessToken)

	if err != nil {
		return fmt.Errorf("Failed to create new client, %w", err)
	}

	commits_opts := &github.CommitsListOptions{}

	if opts.Since != nil {
		commits_opts.Since = *opts.Since
	}

	commits, _, err := client.Repositories.ListCommits(ctx, opts.Org, opts.Repo, commits_opts)

	if err != nil {
		return fmt.Errorf("Failed to list commits for %s, %w", opts.Repo, err)
	}

	for i, rc := range commits {

		slog.Debug("Commit", "sha", *rc.SHA)

		// https://pkg.go.dev/github.com/google/go-github/v71/github#RepositoriesService.GetCommit
		// https://pkg.go.dev/github.com/google/go-github/v71/github#Response
		// https://pkg.go.dev/github.com/google/go-github/v71/github#ListOptions

		page := 1

		list_opts := &github.ListOptions{
			Page: page,
		}

		for {

			slog.Debug("Fetch commits", "sha", *rc.SHA, "page", list_opts.Page)

			c, rsp, err := client.Repositories.GetCommit(ctx, opts.Org, opts.Repo, *rc.SHA, list_opts)

			if err != nil {
				return fmt.Errorf("Failed to get commit %s, %w", *rc.SHA, err)
			}

			for _, f := range c.Files {

				if opts.Matching != nil {

					if !opts.Matching.MatchString(*f.Filename) {
						continue
					}
				}

				err := cb(ctx, f)

				if err != nil {
					return fmt.Errorf("Failed to execute callback for %v", f.Filename)
				}
			}

			slog.Debug("Finished processing page", "current", page, "next", rsp.NextPage, "last", rsp.LastPage)

			if page < rsp.LastPage {
				list_opts.Page = rsp.NextPage
			} else {
				break
			}
		}

		if opts.MaxCommits > 0 && (i+1) >= opts.MaxCommits {
			break
		}
	}

	return nil
}
