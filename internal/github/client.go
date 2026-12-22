// Package github provides GitHub API client functionality for gh-find.
package github

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"
)

const (
	pageSize       = 100
	requestTimeout = 30 * time.Second
)

// ClientOptions configures the GitHub API client.
type ClientOptions struct {
	AuthToken    string
	CacheDir     string
	CacheTTL     time.Duration
	DisableCache bool
	Transport    http.RoundTripper
}

// Client wraps the go-gh REST and GraphQL clients.
type Client struct {
	rest    *api.RESTClient
	graphql *api.GraphQLClient
}

// NewClient creates a new GitHub API client with the given options.
func NewClient(opts ClientOptions) (*Client, error) {
	if opts.DisableCache {
		opts.CacheTTL = 0
	}
	apiOpts := api.ClientOptions{
		AuthToken:   opts.AuthToken,
		CacheDir:    opts.CacheDir,
		CacheTTL:    opts.CacheTTL,
		EnableCache: !opts.DisableCache,
		Timeout:     requestTimeout,
		Transport:   opts.Transport,
	}

	rest, err := api.NewRESTClient(apiOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to create GitHub client: %w", err)
	}

	graphql, err := api.NewGraphQLClient(apiOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to create GitHub GraphQL client: %w", err)
	}

	return &Client{
		rest:    rest,
		graphql: graphql,
	}, nil
}

func (c *Client) isOrganization(ctx context.Context, name string) (bool, error) {
	var result struct {
		Type string `json:"type"`
	}

	endpoint := fmt.Sprintf("users/%s", name)
	err := c.rest.DoWithContext(ctx, "GET", endpoint, nil, &result)
	if err != nil {
		return false, fmt.Errorf("failed to get owner type for %s: %w", name, err)
	}

	return result.Type == "Organization", nil
}

// ListRepos returns all repositories for a user or organization with pagination.
// It detects whether the name is a user or org and uses the appropriate endpoint.
func (c *Client) ListRepos(ctx context.Context, name string, types RepoTypes) ([]Repository, error) {
	// Detect if this is a user or organization
	isOrganization, err := c.isOrganization(ctx, name)
	if err != nil {
		return nil, err
	}

	var allRepos []Repository
	page := 1
	perPage := pageSize

	// Determine the base endpoint based on account type
	var baseEndpoint string
	if isOrganization {
		baseEndpoint = fmt.Sprintf("orgs/%s/repos", name)
	} else {
		baseEndpoint = fmt.Sprintf("users/%s/repos", name)
	}

	typeParam := mapRepoTypes(types, isOrganization)

	for {
		endpoint := fmt.Sprintf("%s?type=%s&per_page=%d&page=%d",
			baseEndpoint, typeParam, perPage, page)

		var repos []Repository
		err := c.rest.DoWithContext(ctx, "GET", endpoint, nil, &repos)
		if err != nil {
			return nil, fmt.Errorf("failed to list repos for %s: %w", name, err)
		}

		if len(repos) == 0 {
			break
		}

		allRepos = append(allRepos, repos...)

		// Check if there are more pages
		if len(repos) < perPage {
			break
		}
		page++
	}

	// Apply client-side filtering for repo types to cover the cases that
	// aren't natively supported by the GitHub API.
	archivesOnly := types == (RepoTypes{Archives: true})
	filtered := make([]Repository, 0, len(allRepos))
	for _, repo := range allRepos {
		if repo.Size == 0 || repo.Ref == "" {
			continue
		}

		if repo.Archived && !types.Archives {
			continue
		}

		var shouldInclude bool
		switch {
		case archivesOnly:
			shouldInclude = repo.Archived
		case repo.Fork:
			shouldInclude = types.Forks
		case repo.MirrorURL != "":
			shouldInclude = types.Mirrors
		default:
			shouldInclude = types.Sources
		}
		if shouldInclude {
			filtered = append(filtered, repo)
		}
	}

	return filtered, nil
}

// mapRepoTypes returns the GitHub API type parameter for filtering repositories.
// Returns "all" if the API doesn't support filtering the requested type(s).
func mapRepoTypes(types RepoTypes, isOrganization bool) string {
	// Exact matches produce one selected type. Combinations fall back to "all".
	switch {
	case types == (RepoTypes{Sources: true}) && !isOrganization:
		return "owner"
	case types == (RepoTypes{Sources: true}) && isOrganization:
		return "sources"
	case types == (RepoTypes{Forks: true}) && isOrganization:
		return "forks"
	default:
		return "all"
	}
}

// GetRepo fetches a single repository.
func (c *Client) GetRepo(ctx context.Context, owner, repo string) (Repository, error) {
	var result Repository

	endpoint := fmt.Sprintf("repos/%s/%s", owner, repo)
	err := c.rest.DoWithContext(ctx, "GET", endpoint, nil, &result)
	if err != nil {
		return Repository{}, fmt.Errorf("failed to get repo %s/%s: %w", owner, repo, err)
	}
	if result.Size != 0 && result.Ref == "" {
		return Repository{}, fmt.Errorf("repository %s/%s has no default branch", owner, repo)
	}

	return result, nil
}

// ResolveCommit resolves the repository's branch, tag, or SHA to a commit SHA.
func (c *Client) ResolveCommit(ctx context.Context, repo Repository) (string, error) {
	var commit struct {
		SHA string `json:"sha"`
	}
	endpoint := fmt.Sprintf("repos/%s/%s/commits/%s", repo.Owner, repo.Name, url.PathEscape(repo.Ref))
	if err := c.rest.DoWithContext(ctx, "GET", endpoint, nil, &commit); err != nil {
		return "", fmt.Errorf("failed to resolve %s@%s: %w", repo.FullName, repo.Ref, err)
	}
	if commit.SHA == "" {
		return "", fmt.Errorf("no commit found for %s@%s", repo.FullName, repo.Ref)
	}
	return commit.SHA, nil
}

// GetTree fetches the Git tree for a repository recursively.
func (c *Client) GetTree(ctx context.Context, repo Repository) (*TreeResponse, error) {
	var tree TreeResponse

	// Fetch the tree for the specified ref (branch/tag/SHA) with recursive flag
	endpoint := fmt.Sprintf("repos/%s/%s/git/trees/%s?recursive=1",
		repo.Owner, repo.Name, url.PathEscape(repo.Ref))

	err := c.rest.DoWithContext(ctx, "GET", endpoint, nil, &tree)
	if err != nil {
		return nil, fmt.Errorf("failed to get tree for %s@%s: %w", repo.FullName, repo.Ref, err)
	}

	return &tree, nil
}
