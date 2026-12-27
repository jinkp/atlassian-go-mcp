package cliutil

import (
	"fmt"

	"github.com/spf13/cobra"
)

// MoreResults tells the user that a list is not complete. It writes to stderr:
// stdout is a document that scripts read.
func MoreResults(cmd *cobra.Command, shown int) {
	fmt.Fprintf(cmd.ErrOrStderr(), "more results: yes (these are the first %d; raise --max-results to get more)\n", shown)
}
