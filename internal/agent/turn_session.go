package agent

import (
	"context"

	"sakura/internal/sakuraruntime"
)

type sessionProvider struct {
	session sakuraruntime.TurnSession
}

func (s sessionProvider) StreamCompletion(ctx context.Context, request sakuraruntime.CompletionRequest) (<-chan sakuraruntime.StreamEvent, error) {
	return s.session.Stream(ctx, request)
}
