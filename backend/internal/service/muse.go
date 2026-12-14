package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/util/urlvalidator"
	"github.com/gin-gonic/gin"
)

const (
	MuseSparkModel          = "muse-spark"
	MuseImageModel          = "muse-image"
	MuseVideoModel          = "muse-video"
	MuseVideoPriceTier      = "default"
	MuseDefaultVideoSeconds = 5
	museTaskPrefix          = "muse:"

	OpenAIEndpointCapabilityMuseMedia OpenAIEndpointCapability = "muse_media"
	MuseImageCreate                   GrokMediaEndpoint        = "muse_images"
	MuseVideoCreate                   GrokMediaEndpoint        = "muse_videos"
	MuseVideoStatus                   GrokMediaEndpoint        = "muse_video_status"
)

func DefaultMuseModelIDs() []string {
	return []string{MuseSparkModel, MuseImageModel, MuseVideoModel}
}

func validateMuseCredentials(accountType string, credentials map[string]any) error {
	if accountType != AccountTypeAPIKey {
		return errors.New("an API key account is required for Muse")
	}
	key, _ := credentials["api_key"].(string)
	if strings.TrimSpace(key) == "" {
		return errors.New("missing Muse API key")
	}
	base, _ := credentials["base_url"].(string)
	base = strings.TrimSpace(base)
	u, err := url.Parse(base)
	if err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return errors.New("invalid Muse base URL: credentials, query and fragment are not allowed")
	}
	if _, err := urlvalidator.ValidateURLFormat(base, true); err != nil {
		return errors.New("a valid Muse2API base URL is required")
	}
	return nil
}

func (e GrokMediaEndpoint) IsMuse() bool {
	return e == MuseImageCreate || e == MuseVideoCreate || e == MuseVideoStatus
}

// Keep IDs opaque on the wire and separate from other providers in Redis and usage logs.
var museTaskID = regexp.MustCompile("^[A-Za-z0-9_-]{1,128}$")

func MuseTaskKey(id string) string {
	if !museTaskID.MatchString(id) {
		return ""
	}
	return museTaskPrefix + id
}

// Only the endpoint selects the billable capability. Re-encode the JSON so
// upstream and billing see the same duration even with duplicate input fields.
func ParseMuseRequest(endpoint GrokMediaEndpoint, contentType string, body []byte) (GrokMediaRequestInfo, []byte, error) {
	var info GrokMediaRequestInfo
	if endpoint == MuseVideoStatus {
		return info, nil, nil
	}
	if typ, _, err := mime.ParseMediaType(contentType); contentType != "" && (err != nil || typ != "application/json") {
		return info, nil, errors.New("expected application/json for Muse")
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(body, &payload); err != nil || payload == nil {
		return info, nil, errors.New("invalid Muse JSON body")
	}
	if err := json.Unmarshal(payload["prompt"], &info.Prompt); err != nil || strings.TrimSpace(info.Prompt) == "" {
		return info, nil, errors.New("prompt is required")
	}
	info.N = 1
	if n, ok := payload["n"]; ok {
		if json.Unmarshal(n, &info.N) != nil || info.N <= 0 || (endpoint == MuseVideoCreate && info.N != 1) {
			return info, nil, errors.New("invalid n for Muse generation")
		}
	}
	switch endpoint {
	case MuseImageCreate:
		info.Model = MuseImageModel
	case MuseVideoCreate:
		info.Model = MuseVideoModel
		var seconds int32
		if raw, ok := payload["duration"]; ok {
			if json.Unmarshal(raw, &seconds) != nil || seconds <= 0 {
				return info, nil, errors.New("duration must be a positive integer in seconds")
			}
		} else {
			seconds = MuseDefaultVideoSeconds
		}
		info.DurationSeconds = int(seconds)
		payload["duration"], _ = json.Marshal(seconds)
	default:
		return info, nil, errors.New("unsupported Muse operation")
	}
	payload["model"], _ = json.Marshal(info.Model)
	normalized, err := json.Marshal(payload)
	if err != nil {
		return info, nil, err
	}
	parseGrokMediaJSONRequest(normalized, &info)
	for _, field := range []string{"image_url", "input_reference", "reference_image"} {
		if v := strings.TrimSpace(museImageReference(payload[field])); v != "" {
			info.InputImageURLs = append(info.InputImageURLs, v)
		}
	}
	info.SizeTier = NormalizeImageBillingTierOrDefault(info.Size)
	return info, normalized, nil
}

func museImageReference(raw json.RawMessage) string {
	var s string
	if len(raw) > 0 && json.Unmarshal(raw, &s) == nil {
		return s
	}
	var obj struct{ URL string }
	if len(raw) > 0 && json.Unmarshal(raw, &obj) == nil {
		return obj.URL
	}
	return ""
}

type MuseMediaResponse struct {
	Result *OpenAIForwardResult
	Body   []byte
	Status int
}

// Return a usable public media URL without proxying arbitrary destinations or
// attaching the upstream account credential to subsequent browser downloads.
func museMediaURL(base, raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.User != nil {
		return "", errors.New("invalid Muse media URL")
	}
	if u.IsAbs() {
		if (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" {
			return "", errors.New("invalid Muse media origin")
		}
		return u.String(), nil
	}
	if u.Host != "" || !strings.HasPrefix(u.Path, "/v1/media/") || strings.Contains(u.Path, "..") || strings.Contains(u.Path, "\\") || len(u.Path) == len("/v1/media/") {
		return "", errors.New("invalid Muse media path")
	}
	origin, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	return origin.ResolveReference(u).String(), nil
}

func parseMuseResponse(base string, endpoint GrokMediaEndpoint, task string, body []byte, result *OpenAIForwardResult) ([]byte, error) {
	var payload map[string]json.RawMessage
	if json.Unmarshal(body, &payload) != nil || payload == nil {
		return nil, errors.New("invalid Muse response")
	}
	var id, status string
	if raw := payload["id"]; raw != nil && json.Unmarshal(raw, &id) != nil {
		return nil, errors.New("invalid Muse task ID")
	}
	switch endpoint {
	case MuseVideoCreate:
		result.ResponseID = MuseTaskKey(id)
		if result.ResponseID == "" {
			return nil, errors.New("missing or invalid Muse task ID")
		}
		payload = museTaskFields(payload)
	case MuseVideoStatus:
		if task == "" || (id != "" && MuseTaskKey(id) != task) {
			return nil, errors.New("mismatched Muse task ID")
		}
		if json.Unmarshal(payload["status"], &status) != nil || status == "" {
			return nil, errors.New("missing Muse task status")
		}
		result.ResponseID = task
		upstream := payload
		payload = museTaskFields(upstream)
		switch strings.ToLower(strings.TrimSpace(status)) {
		case "succeeded", "completed":
			media, err := museVideoResult(base, upstream, result)
			if err != nil {
				return nil, err
			}
			// Both variants use the same downstream contract and settlement path.
			payload["status"] = json.RawMessage(`"succeeded"`)
			payload["result"], _ = json.Marshal(media)
			if upstream["url"] != nil {
				payload["url"] = media["url"]
			}
			if upstream["video"] != nil {
				payload["video"] = payload["result"]
			}
			result.VideoCount = 1
			result.VideoMetadata = museStatusMetadata(body, result.VideoDurationSeconds)
			if err := json.Unmarshal(media["url"], &result.museMediaURL); err != nil {
				return nil, err
			}
		case "failed", "cancelled", "canceled", "error":
			payload["status"] = json.RawMessage(`"failed"`)
		}
	case MuseImageCreate:
		var images []map[string]json.RawMessage
		if json.Unmarshal(payload["data"], &images) != nil || len(images) == 0 {
			return nil, errors.New("no images in Muse response")
		}
		for _, item := range images {
			var b64 string
			if len(item["url"]) > 0 && string(item["url"]) != "null" {
				if err := rewriteMuseURL(base, item); err != nil {
					return nil, err
				}
			} else if json.Unmarshal(item["b64_json"], &b64) != nil || strings.TrimSpace(b64) == "" {
				return nil, errors.New("missing URL or base64 data for Muse image")
			}
		}
		result.ImageCount = len(images)
		result.ImageEndpoint = true
		payload["data"], _ = json.Marshal(images)
	default:
		return nil, errors.New("unsupported Muse response")
	}
	return json.Marshal(payload)
}

// Poll responses can contain upstream account metadata, internal prompts and
// several aliases for the download link. Only release links after settlement.
func museTaskFields(raw map[string]json.RawMessage) map[string]json.RawMessage {
	out := make(map[string]json.RawMessage)
	for _, key := range []string{"id", "task_id", "object", "model", "kind", "status", "progress", "created_at", "started_at", "updated_at", "elapsed", "duration", "error"} {
		if v, ok := raw[key]; ok {
			out[key] = v
		}
	}
	return out
}

// Muse2API documents result.url, but deployed versions also send video.url
// and/or a top-level url. Elapsed measures processing time, never video length.
func museVideoResult(base string, payload map[string]json.RawMessage, result *OpenAIForwardResult) (map[string]json.RawMessage, error) {
	media := make(map[string]json.RawMessage)
	for _, key := range []string{"result", "video"} {
		var nested map[string]json.RawMessage
		if data := payload[key]; data != nil && json.Unmarshal(data, &nested) != nil {
			return nil, errors.New("invalid Muse video result")
		}
		for _, field := range []string{"url", "duration"} {
			if v := nested[field]; media[field] == nil && len(v) > 0 && string(v) != "null" {
				media[field] = v
			}
		}
	}
	if media["url"] == nil {
		media["url"] = payload["url"]
	}
	if err := rewriteMuseURL(base, media); err != nil {
		return nil, err
	}
	duration := media["duration"]
	if duration == nil {
		duration = payload["duration"]
	}
	if duration != nil && string(duration) != "null" {
		var seconds int32
		if json.Unmarshal(duration, &seconds) != nil || seconds <= 0 {
			return nil, errors.New("invalid Muse video duration")
		}
		result.VideoDurationSeconds = int(seconds)
	}
	return media, nil
}

func rewriteMuseURL(base string, item map[string]json.RawMessage) error {
	var raw string
	if json.Unmarshal(item["url"], &raw) != nil {
		return errors.New("missing Muse media URL")
	}
	u, err := museMediaURL(base, raw)
	if err != nil {
		return err
	}
	item["url"], err = json.Marshal(u)
	return err
}

// Buffer successful replies so task ownership and completion billing can be
// committed before the caller receives an id or a download link.
func (s *OpenAIGatewayService) ForwardMuseMedia(ctx context.Context, c *gin.Context, a *Account, endpoint GrokMediaEndpoint, task string, info GrokMediaRequestInfo, body []byte) (*MuseMediaResponse, error) {
	if !a.SupportsOpenAIEndpointCapability(OpenAIEndpointCapabilityMuseMedia) || !endpoint.IsMuse() {
		return nil, errors.New("an API key account is required for Muse")
	}
	base, err := s.validateUpstreamBaseURL(a.GetOpenAIBaseURL())
	if err != nil {
		return nil, err
	}
	target := buildOpenAIEndpointURL(base, "/v1/videos")
	if endpoint == MuseImageCreate {
		target = buildOpenAIEndpointURL(base, "/v1/images/generations")
	}
	if endpoint == MuseVideoStatus {
		id := strings.TrimPrefix(task, museTaskPrefix)
		if task == "" || MuseTaskKey(id) != task {
			return nil, errors.New("invalid Muse task")
		}
		u, err := url.Parse(target)
		if err != nil {
			return nil, err
		}
		target = u.JoinPath(id).String()
	}
	req, err := http.NewRequestWithContext(ctx, endpoint.httpMethod(), target, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if endpoint.RequiresRequestBody() {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(a.GetCredential("api_key")))
	a.ApplyHeaderOverrides(ctx, req.Header)
	proxy := ""
	if a.ProxyID != nil && a.Proxy != nil {
		proxy = a.Proxy.URL()
	}
	start := time.Now()
	resp, err := s.httpUpstream.Do(req, proxy, a.ID, a.Concurrency)
	SetOpsLatencyMs(c, OpsUpstreamLatencyMsKey, time.Since(start).Milliseconds())
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := ReadUpstreamResponseBody(resp.Body, s.cfg, c, openAITooLargeError)
	if err != nil {
		return nil, err
	}
	// A timed-out create might already have consumed credits. Never replay it.
	if resp.StatusCode >= 300 {
		writeGrokMediaResponse(c, resp, data, s.responseHeaderFilter)
		return nil, fmt.Errorf("upstream Muse service returned HTTP %d", resp.StatusCode)
	}
	result := &OpenAIForwardResult{
		Model: info.Model, BillingModel: info.Model, UpstreamModel: info.Model, Duration: time.Since(start),
		ResponseHeaders: resp.Header.Clone(), RequestID: resp.Header.Get("X-Request-ID"),
		VideoDurationSeconds: info.DurationSeconds,
	}
	if endpoint == MuseImageCreate {
		result.ImageSize = info.SizeTier
	}
	data, err = parseMuseResponse(base, endpoint, task, data, result)
	if err != nil {
		return nil, err
	}
	return &MuseMediaResponse{Result: result, Body: data, Status: resp.StatusCode}, nil
}
