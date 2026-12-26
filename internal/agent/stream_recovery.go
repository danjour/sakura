package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"sakura/internal/sakuraruntime"
	"sakura/internal/trace"
)

type streamRecovery struct {
	options   *Options
	turn      *turnState
	compactor *compactionState
	planner   *contextPlanner
}

func (r *streamRecovery) forwardingOptions() sakuraruntime.CollectOptions {
	opts := sakuraruntime.CollectOptions{OnUsage: r.options.OnUsage, OnUsageProgress: r.options.OnUsageProgress}
	rec := r.options.Trace
	onText := r.options.OnText
	if onText != nil || rec != nil {
		forwardingOnText := onText
		opts.OnText = func(s string) {
			if rec != nil {
				rec.StampFirstVisibleEvent()
				rec.StampFirstToken()
			}
			if forwardingOnText != nil {
				forwardingOnText(s)
			}
		}
	}
	onReasoning := r.options.OnReasoning
	if onReasoning != nil || rec != nil {
		forwardingOnReasoning := onReasoning
		opts.OnReasoning = func(s string) {
			if rec != nil {
				rec.StampFirstToken()
			}
			if forwardingOnReasoning != nil {
				forwardingOnReasoning(s)
			}
		}
	}
	if r.options.OnToolCallStart != nil {
		opts.OnToolCallStart = func(id, name string) { r.options.OnToolCallStart(id, name) }
	}
	if r.options.OnToolCallDelta != nil {
		opts.OnToolCallDelta = func(id, fragment string) { r.options.OnToolCallDelta(id, fragment) }
	}
	return opts
}

func (r *streamRecovery) openStream(ctx context.Context, provider Provider, callRetry *modelCallRetrier, request *sakuraruntime.CompletionRequest, exposed []sakuraruntime.ToolDefinition) (<-chan sakuraruntime.StreamEvent, error) {
	stream, err := callRetry.openStream(ctx, provider, *request)
	if err != nil {
		if isImageRejectionError(err) {
			return nil, fmt.Errorf("model %s rejected the image: %s. The model may not support image input — try switching to a vision-capable model (claude, gpt-4o, gemini)", r.options.Model, err.Error())
		}
		if compacted, retried, retryErr := r.compactor.recover(ctx, provider, r.turn.messages, request.Tools, err.Error()); retried {
			r.turn.messages = compacted
			r.turn.suffixFused = false
			if retryErr != nil {
				return nil, retryErr
			}
			retryPlan := r.planner.Plan(r.turn.messages, exposed, r.options.ReasoningEffort)
			*request = retryPlan.Request
			recordContextPlan(*r.options, retryPlan)
			stream, err = callRetry.openStream(ctx, provider, *request)
		}
		if err != nil {
			return nil, err
		}
	}
	return stream, nil
}

func (r *streamRecovery) recoverCollected(ctx context.Context, provider Provider, collected sakuraruntime.CollectedStream, request sakuraruntime.CompletionRequest, exposed []sakuraruntime.ToolDefinition, callRetry *modelCallRetrier) (sakuraruntime.CollectedStream, error) {
	if isImageRejectionError(errors.New(collected.Error)) {
		return collected, fmt.Errorf("model %s rejected the image: %s. The model may not support image input — try switching to a vision-capable model (claude, gpt-4o, gemini)", r.options.Model, collected.Error)
	}
	if compacted, retried, retryErr := r.compactor.recover(ctx, provider, r.turn.messages, request.Tools, collected.Error); retried {
		r.turn.messages = compacted
		r.turn.suffixFused = false
		if retryErr != nil {
			return collected, retryErr
		}
		retryPlan := r.planner.Plan(r.turn.messages, exposed, r.options.ReasoningEffort)
		retryRequest := retryPlan.Request
		recordContextPlan(*r.options, retryPlan)
		retryStream, retryStreamErr := callRetry.openStream(ctx, provider, retryRequest)
		if retryStreamErr != nil {
			return collected, retryStreamErr
		}
		genSpan := r.options.Trace.Span(trace.SpanGeneration)
		collected = sakuraruntime.CollectStreamWithOptions(ctx, retryStream, sakuraruntime.CollectOptions{
			OnUsage:         r.options.OnUsage,
			OnUsageProgress: r.options.OnUsageProgress,
		})
		genSpan.End()
	}
	return collected, nil
}

func (r *streamRecovery) collect(ctx context.Context, provider Provider, stream <-chan sakuraruntime.StreamEvent, request sakuraruntime.CompletionRequest, exposed []sakuraruntime.ToolDefinition, callRetry *modelCallRetrier, forwardingOpts sakuraruntime.CollectOptions) (sakuraruntime.CollectedStream, error) {
	generationSpan := r.options.Trace.Span(trace.SpanGeneration)
	collected := sakuraruntime.CollectStreamWithOptions(ctx, stream, forwardingOpts)
	generationSpan.End()
	if collected.Error != "" {
		updated, stop := r.recoverCollected(ctx, provider, collected, request, exposed, callRetry)
		collected = updated
		if stop != nil {
			return collected, stop
		}
	}
	if ctx.Err() != nil {
		return collected, ctx.Err()
	}
	for collected.Error != "" {
		discarded := strings.TrimSpace(collected.Text) != ""
		collectedErr := collected.Err
		if collectedErr == nil {
			collectedErr = errors.New(collected.Error)
		}
		proceed, retryErr := callRetry.waitAfterError(ctx, collectedErr, discarded)
		if retryErr != nil {
			return collected, retryErr
		}
		if !proceed {
			break
		}
		retryPlan := r.planner.Plan(r.turn.messages, exposed, r.options.ReasoningEffort)
		retryRequest := retryPlan.Request
		recordContextPlan(*r.options, retryPlan)
		retryStream, retryErr := callRetry.openStream(ctx, provider, retryRequest)
		if retryErr != nil {
			return collected, retryErr
		}
		retryGenSpan := r.options.Trace.Span(trace.SpanGeneration)
		collected = sakuraruntime.CollectStreamWithOptions(ctx, retryStream, forwardingOpts)
		retryGenSpan.End()
		if collected.Error != "" {
			updated, stop := r.recoverCollected(ctx, provider, collected, request, exposed, callRetry)
			collected = updated
			if stop != nil {
				return collected, stop
			}
		}
		if ctx.Err() != nil {
			return collected, ctx.Err()
		}
	}
	if collected.Error != "" {
		updated, stop := r.recoverCollected(ctx, provider, collected, request, exposed, callRetry)
		collected = updated
		if stop != nil {
			return collected, stop
		}
		if collected.Error != "" {
			return collected, errors.New(collected.Error)
		}
	}
	return collected, nil
}
