// Package basepath lets a router in front of the web router tell it which base path it has already
// removed from a request.
package basepath

import (
	"context"
	"strings"
)

type removedKey struct{}

// WithRemoved notes the base path that was removed from the path of the request.
func WithRemoved(ctx context.Context, basePath string) context.Context {
	return context.WithValue(ctx, removedKey{}, strings.TrimRight(basePath, "/"))
}

// Removed returns the base path that was removed, without a trailing slash, or "" if there is none.
func Removed(ctx context.Context) string {
	basePath, _ := ctx.Value(removedKey{}).(string)

	return basePath
}
