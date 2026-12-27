package jira

import (
	"os"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/transfer"
)

// SetMaxAttachmentBytes changes the limit of the files, and returns the old one.
func SetMaxAttachmentBytes(n int64) (old int64) {
	old, transfer.MaxBytes = transfer.MaxBytes, n
	return old
}

// SetRemovePart changes how a part of a download is removed.
func SetRemovePart(f func(*os.Root, string) error) (old func(*os.Root, string) error) {
	old, transfer.RemovePart = transfer.RemovePart, f
	return old
}
