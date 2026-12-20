package authorization

import "context"

type clientTypeContextKey struct{}

func withClientType(ctx context.Context, clientType string) context.Context {
	return context.WithValue(ctx, clientTypeContextKey{}, clientType)
}
