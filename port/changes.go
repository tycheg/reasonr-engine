package port

import "context"

// ChangeBatch is what one committed unit of work changed (compiler plan
// 0027 §2): the types of the records it wrote, by full name.
type ChangeBatch struct {
	Tenant   Tenant
	Position Position
	Types    []string
}

// ChangeFeed gives the changes committed by every engine instance. A
// gateway reruns live queries on them, and the kernel drops the grants and
// scopes it cached (compiler plan 0029).
type ChangeFeed interface {
	// Changes delivers the batches committed from now on, in commit order
	// per instance. Delivery is at most once: when the channel closes, the
	// subscriber may have missed batches and subscribes again.
	Changes(ctx context.Context) (<-chan ChangeBatch, error)
}
