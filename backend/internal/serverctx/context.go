package serverctx

import "context"

type ctxKey int

const activeServerKey ctxKey = 1

const LocalServerID = "local"

func WithServerID(ctx context.Context, id string) context.Context {
	if id == "" {
		id = LocalServerID
	}
	return context.WithValue(ctx, activeServerKey, id)
}

func ServerID(ctx context.Context) string {
	if v, ok := ctx.Value(activeServerKey).(string); ok && v != "" {
		return v
	}
	return LocalServerID
}
