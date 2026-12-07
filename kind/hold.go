package kind

import "context"

type afterPrepareKey struct{}

// WithAfterPrepare returns a context whose command calls f when its
// prepare is done, before its unit of work: a test holds the command there
// (RFC §27.1, meanwhile).
func WithAfterPrepare(ctx context.Context, f func()) context.Context {
	return context.WithValue(ctx, afterPrepareKey{}, f)
}

// AfterPrepare returns the function of WithAfterPrepare, or nil.
func AfterPrepare(ctx context.Context) func() {
	f, _ := ctx.Value(afterPrepareKey{}).(func())
	return f
}
