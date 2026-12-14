package domain

// VideoMetadata holds measured output and processing details only. Billing
// duration, pricing tier and the time until the first successful poll are
// separate usage log fields. Missing measurements are never inferred from them.
type VideoMetadata struct {
	Width        int `json:"width,omitempty"`
	Height       int `json:"height,omitempty"`
	DurationMs   int `json:"duration_ms,omitempty"`
	GenerationMs int `json:"generation_ms,omitempty"`
}
