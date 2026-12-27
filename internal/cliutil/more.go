package cliutil

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/paging"
)

// MaxResultsUsage is the help of --max-results in a command that returns at
// most paging.MaxItems.
func MaxResultsUsage(what string) string {
	return fmt.Sprintf("Maximum number of %s to return, at most %d", what, paging.MaxItems)
}

// MoreResults tells the user that a list is not complete and how to get the
// others: with a larger limit or, if limit is already the maximum, with
// narrower. It writes to stderr: stdout is a document that scripts read.
func MoreResults(cmd *cobra.Command, shown, limit int, narrower string) {
	way := fmt.Sprintf("; raise --max-results, at most %d, to get more", paging.MaxItems)
	if limit >= paging.MaxItems {
		way = ", the maximum of one call; to get the others, use " + narrower
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "more results: yes (these are the first %d%s)\n", shown, way)
}
