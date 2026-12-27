package client

import (
	"context"
	"time"
)

const transferTimeout = 10 * time.Minute

type allowSlowTransferKey struct{}

// AllowSlowTransfer gives the requests made with ctx the time that a file needs,
// instead of the timeout of the client. ctx can still end them before.
func AllowSlowTransfer(ctx context.Context) context.Context {
	return context.WithValue(ctx, allowSlowTransferKey{}, true)
}
