package utils

import "context"

type actorKey struct{}

// WithActor records which user is making a change, so the repository can store it in the audit trail.
func WithActor(ctx context.Context, userID int64) context.Context {
	return context.WithValue(ctx, actorKey{}, userID)
}

// ActorFrom returns the user set by WithActor, or 0 when none was set.
func ActorFrom(ctx context.Context) int64 {
	id, _ := ctx.Value(actorKey{}).(int64)
	return id
}
