package jira

import "os"

// SetMaxAttachmentBytes changes the limit of the files, and returns the old one.
func SetMaxAttachmentBytes(n int64) (old int64) {
	old, maxAttachmentBytes = maxAttachmentBytes, n
	return old
}

// SetRemovePart changes how a part of a download is removed.
func SetRemovePart(f func(*os.Root, string) error) (old func(*os.Root, string) error) {
	old, removePart = removePart, f
	return old
}
