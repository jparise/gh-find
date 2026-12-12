package github

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	// batchSize is the number of files to query per GraphQL request.
	batchSize = 100
)

// GetFileCommitDates fetches the last commit date for paths at the commit SHA in repo.Ref.
func (c *Client) GetFileCommitDates(ctx context.Context, repo Repository, paths []string) (map[string]time.Time, error) {
	if len(paths) == 0 {
		return nil, nil
	}

	results := make(map[string]time.Time, len(paths))

	// Process files in batches to stay within GraphQL API limits.
	for i := 0; i < len(paths); i += batchSize {
		end := min(i+batchSize, len(paths))
		batch := paths[i:end]

		query := buildFileHistoryQuery(repo.Owner, repo.Name, repo.Ref, batch)

		var response struct {
			Repository struct {
				Object map[string]struct {
					Nodes []struct {
						CommittedDate time.Time `json:"committedDate"`
					} `json:"nodes"`
				} `json:"object"`
			} `json:"repository"`
		}

		err := c.graphql.DoWithContext(ctx, query, nil, &response)
		if err != nil {
			return nil, fmt.Errorf("failed to fetch file commit dates: %w", err)
		}

		if len(response.Repository.Object) == 0 {
			return nil, fmt.Errorf("commit %s not found in %s/%s", repo.Ref, repo.Owner, repo.Name)
		}

		// Extract commit dates from the response
		for j, path := range batch {
			alias := "file" + strconv.Itoa(j)
			history, ok := response.Repository.Object[alias]
			if !ok || len(history.Nodes) == 0 {
				continue // File doesn't exist or no commit history
			}

			results[path] = history.Nodes[0].CommittedDate
		}
	}

	return results, nil
}

// buildFileHistoryQuery builds a compact GraphQL query with aliases for each file.
// Query structure (shown formatted for readability, actual query is compact):
//
//	{
//	  repository(owner: "owner", name: "repo") {
//	    object(oid: "commit SHA") {
//	      ... on Commit {
//	        file0: history(first: 1, path: "path0") {
//	          nodes { committedDate }
//	        }
//	      }
//	    }
//	  }
//	}
func buildFileHistoryQuery(owner, repo, commit string, paths []string) string {
	var buf strings.Builder
	buf.Grow(200 + len(paths)*80) // estimate: 200 bytes base overhead + ~80 bytes per path

	fmt.Fprintf(&buf, "{repository(owner:%q,name:%q){object(oid:%q){...on Commit{", owner, repo, commit)

	for i, path := range paths {
		escapedPath, _ := json.Marshal(path)
		fmt.Fprintf(&buf, "%s:history(first:1,path:%s){nodes{committedDate}}", "file"+strconv.Itoa(i), escapedPath)
	}

	buf.WriteString("}}}}")

	return buf.String()
}
