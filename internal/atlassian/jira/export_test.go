package jira

// SetMaxAttachmentBytes changes the limit of the files, and returns the old one.
func SetMaxAttachmentBytes(n int64) (old int64) {
	old, maxAttachmentBytes = maxAttachmentBytes, n
	return old
}
