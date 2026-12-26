package service

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/tidwall/gjson"
)

// This opt-in breaker only handles the transient errors which would otherwise
// be logged and ignored. Credential, quota and configured rule handling wins.
func (s *RateLimitService) tripTransientBreaker(ctx context.Context, a *Account, status int) bool {
	if s == nil || s.operations == nil || s.operations.cache == nil || a == nil || s.accountRepo == nil {
		return false
	}
	switch status {
	case 500, 502, 503, 504:
	default:
		return false
	}
	id := strconv.FormatInt(a.ID, 10)
	if !s.operations.Policy(ctx).Breakers[id] {
		return false
	}
	n, err := s.operations.cache.CountFailure(ctx, id)
	if err != nil || n != 3 {
		return false
	}
	until := time.Now().Add(time.Minute)
	if a.OverloadUntil != nil && a.OverloadUntil.After(until) {
		return false
	}
	if err = s.accountRepo.SetOverloaded(ctx, a.ID, until); err != nil {
		return false
	}
	s.notifyAccountSchedulingBlocked(a, until, "transient_5xx")
	slog.Warn("upstream_breaker_open", "account_id", a.ID, "until", until)
	return true
}

// Learn only from explicit unsupported-input errors on a matching structured
// part. Invalid image bytes, MIME, dimensions, safety errors etc. never qualify.
func unsupportedModality(message string) string {
	msg := strings.ToLower(strings.TrimSpace(message))
	for _, kind := range []string{"image", "audio", "video"} {
		for _, phrase := range []string{"does not support " + kind + " input", "doesn't support " + kind + " input", "does not support " + kind + "s", kind + " input is not supported", kind + " inputs are not supported", "unsupported modality: " + kind} {
			if strings.Contains(msg, phrase) {
				return kind
			}
		}
	}
	return ""
}

func inputModalities(body []byte) map[string]bool {
	if !bytes.Contains(body, []byte("_url")) && !bytes.Contains(body, []byte("input_")) {
		return nil
	}
	result := make(map[string]bool)
	root := gjson.ParseBytes(body)
	for _, path := range []string{"messages", "input"} {
		entries := root.Get(path)
		if !entries.IsArray() {
			continue
		}
		for _, entry := range entries.Array() {
			parts := entry.Get("content")
			if !parts.IsArray() {
				continue
			}
			for _, part := range parts.Array() {
				switch part.Get("type").String() {
				case "input_image", "image_url":
					result["image"] = true
				case "input_audio", "audio_url":
					result["audio"] = true
				case "input_video", "video_url":
					result["video"] = true
				}
			}
		}
	}
	return result
}

type modalityProbe struct {
	cache OperationsCache
	keys  map[string]string
}

func (s *OpenAIGatewayService) modalityProbe(account *Account, body []byte) modalityProbe {
	var p modalityProbe
	if s.billingCacheService == nil || s.billingCacheService.operations == nil || account == nil || !account.IsOpenAI() {
		return p
	}
	p.cache = s.billingCacheService.operations.cache
	if p.cache == nil {
		return p
	}
	kinds := inputModalities(body)
	if len(kinds) == 0 {
		return p
	}
	model := gjson.GetBytes(body, "model").String()
	if model == "" || len(model) > 256 {
		return p
	}
	p.keys = map[string]string{}
	for kind := range kinds {
		p.keys[kind] = fmt.Sprintf("ops:modality:%d:%s:%s", account.ID, kind, model)
	}
	return p
}

func (p modalityProbe) skip(ctx context.Context) bool {
	for _, key := range p.keys {
		if exists, err := p.cache.Exists(ctx, key); err == nil && exists {
			return true
		}
	}
	return false
}
func (p modalityProbe) rejected(ctx context.Context, status int, msg string) bool {
	if len(p.keys) == 0 || (status != 400 && status != 422) {
		return false
	}
	key := p.keys[unsupportedModality(msg)]
	if key == "" {
		return false
	}
	_, _ = p.cache.Claim(ctx, key, 10*time.Minute)
	return true
}
func unsupportedInputFailover() *UpstreamFailoverError {
	return newOpenAIUpstreamFailoverError(http.StatusBadGateway, nil, nil, "Upstream does not support this input modality", false)
}

// Require an explicit completed envelope. Preserve tool calls, refusals,
// incomplete generations, reasoning-only turns and all non-text products.
func emptyBufferedTurn(body []byte) bool {
	if !gjson.ValidBytes(body) {
		return false
	}
	r := gjson.ParseBytes(body)
	// A completed turn with reported generation can be billable even when the
	// public output is empty (e.g. hidden reasoning). Never replay such a turn.
	if r.Get("usage.output_tokens").Int() > 0 || r.Get("usage.completion_tokens").Int() > 0 {
		return false
	}
	if r.Get("error").Raw != "" && r.Get("error").Raw != "null" {
		return false
	}
	if r.Get("status").String() == "completed" && r.Get("output").IsArray() {
		if r.Get("output_text").String() != "" || r.Get("incomplete_details.reason").Exists() {
			return false
		}
		for _, item := range r.Get("output").Array() {
			if item.Get("type").String() != "message" || !item.Get("content").IsArray() {
				return false
			}
			for _, part := range item.Get("content").Array() {
				if part.Get("type").String() != "output_text" || strings.TrimSpace(part.Get("text").String()) != "" {
					return false
				}
			}
		}
		return true
	}
	choices := r.Get("choices")
	if !choices.IsArray() || r.Get("object").String() != "chat.completion" {
		return false
	}
	for _, choice := range choices.Array() {
		msg := choice.Get("message")
		if !msg.IsObject() || choice.Get("finish_reason").String() != "stop" {
			return false
		}
		visible := false
		msg.ForEach(func(k, v gjson.Result) bool {
			if k.String() == "role" || v.Type == gjson.Null {
				return true
			}
			if v.IsArray() && len(v.Array()) == 0 {
				return true
			}
			if strings.TrimSpace(v.String()) != "" {
				visible = true
			}
			return !visible
		})
		if visible {
			return false
		}
	}
	return true
}
