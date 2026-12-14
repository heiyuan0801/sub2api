package service

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"iter"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/tidwall/gjson"
)

// Muse's elapsed is processing time in seconds. Neither total_elapsed (which
// includes queueing) nor the time of the first poll measures generation alone.
func museStatusMetadata(body []byte, outputSeconds int) *domain.VideoMetadata {
	var m domain.VideoMetadata
	status := gjson.ParseBytes(body)
	if seconds := status.Get("elapsed").Float(); seconds > 0 && seconds <= math.MaxInt32/1000 {
		m.GenerationMs = int(math.Round(seconds * 1000))
	}
	if outputSeconds > 0 && outputSeconds <= math.MaxInt32/1000 {
		m.DurationMs = outputSeconds * 1000
	}
	for _, obj := range []gjson.Result{status.Get("result"), status.Get("video"), status} {
		w, h := obj.Get("width").Int(), obj.Get("height").Int()
		if w > 0 && w <= 65535 && h > 0 && h <= 65535 {
			m.Width, m.Height = int(w), int(h)
			break
		}
	}
	if m == (domain.VideoMetadata{}) {
		return nil
	}
	return &m
}

const museMP4ReadSize = 64 * 1024

var museMP4Path = regexp.MustCompile(`^/v1/media/[A-Za-z0-9_-]{1,180}\.mp4$`)

// Only called by the winning settlement attempt. Read a bounded part of the
// account's public media file, without credentials, redirects or external hosts.
// Missing metadata must never affect the price, delivery or retry behavior.
func (s *OpenAIGatewayService) completeMuseVideoMetadata(ctx context.Context, account *Account, result *OpenAIForwardResult) {
	if s.httpUpstream == nil || (result.VideoMetadata != nil && result.VideoMetadata.Width > 0 && result.VideoMetadata.Height > 0 && result.VideoMetadata.DurationMs > 0) {
		return
	}
	base, err := url.Parse(account.GetOpenAIBaseURL())
	if err != nil || base.Host == "" {
		return
	}
	u, err := url.Parse(result.museMediaURL)
	if err != nil || u.User != nil || u.Scheme != base.Scheme || !strings.EqualFold(u.Host, base.Host) || !museMP4Path.MatchString(u.EscapedPath()) {
		return
	}
	ctx, cancel := context.WithTimeout(WithHTTPUpstreamRedirectsDisabled(WithHTTPUpstreamPublicHostsOnly(ctx)), 3*time.Second)
	defer cancel()
	target, err := s.validateOutboundURL(u.String())
	if err != nil {
		return
	}
	proxy := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxy = account.Proxy.URL()
	}
	// Most MP4s start with moov. For files with mdat first, skip its payload
	// by its box size and try one more range instead of downloading the movie.
	var offset int64
	for range 2 {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return
		}
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", offset, offset+museMP4ReadSize-1))
		req.Header.Set("Accept-Encoding", "identity")
		resp, err := s.httpUpstream.Do(req, proxy, account.ID, account.Concurrency)
		if err != nil {
			return
		}
		if resp.StatusCode != http.StatusPartialContent && (offset != 0 || resp.StatusCode != http.StatusOK) {
			_ = resp.Body.Close()
			return
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, museMP4ReadSize))
		_ = resp.Body.Close()
		if err != nil {
			return
		}
		m, next := museMP4Metadata(data)
		if next > 0 && resp.StatusCode == http.StatusPartialContent {
			offset = next
			continue
		}
		if m.Width > 0 && m.Height > 0 {
			if result.VideoMetadata == nil {
				result.VideoMetadata = &domain.VideoMetadata{}
			}
			result.VideoMetadata.Width, result.VideoMetadata.Height = m.Width, m.Height
			if m.DurationMs > 0 {
				result.VideoMetadata.DurationMs = m.DurationMs
			}
		}
		return
	}
}

// Only inspect the ISO BMFF movie and track headers. Sizes are untrusted;
// never allocate from a box length, recurse, or search inside compressed data.
func museMP4Metadata(data []byte) (domain.VideoMetadata, int64) {
	var m domain.VideoMetadata
	for box := range museMP4Boxes(data) {
		if box.kind == "mdat" && box.end >= uint64(len(data)) && box.end <= math.MaxInt64-museMP4ReadSize {
			return m, int64(box.end)
		}
		if box.kind != "moov" {
			continue
		}
		var scale uint32
		var ticks uint64
		for child := range museMP4Boxes(box.data) {
			switch child.kind {
			case "mvhd":
				if len(child.data) >= 16 && child.data[0] == 0 {
					scale = binary.BigEndian.Uint32(child.data[12:])
				} else if len(child.data) >= 24 && child.data[0] == 1 {
					scale = binary.BigEndian.Uint32(child.data[20:])
				}
			case "trak":
				for track := range museMP4Boxes(child.data) {
					if track.kind == "tkhd" {
						w, h, d := museMP4Track(track.data)
						if int64(w)*int64(h) > int64(m.Width)*int64(m.Height) {
							m.Width, m.Height, ticks = w, h, d
						}
					}
				}
			}
		}
		if scale > 0 && ticks > 0 && ticks < math.MaxUint32 {
			ms := math.Round(float64(ticks) * 1000 / float64(scale))
			if ms <= math.MaxInt32 {
				m.DurationMs = int(ms)
			}
		}
		break
	}
	return m, 0
}

// tkhd stores dimensions in 16.16 fixed point and duration in movie timescale.
func museMP4Track(track []byte) (int, int, uint64) {
	var duration uint64
	switch {
	case len(track) >= 84 && track[0] == 0:
		duration = uint64(binary.BigEndian.Uint32(track[20:]))
	case len(track) >= 96 && track[0] == 1:
		duration = binary.BigEndian.Uint64(track[28:])
		track = track[12:]
	default:
		return 0, 0, 0
	}
	return int(binary.BigEndian.Uint16(track[76:])), int(binary.BigEndian.Uint16(track[80:])), duration
}

type museMP4Box struct {
	kind string
	data []byte
	end  uint64
}

func museMP4Boxes(data []byte) iter.Seq[museMP4Box] {
	return func(yield func(museMP4Box) bool) {
		for pos := uint64(0); len(data) >= 8; {
			size, header := uint64(binary.BigEndian.Uint32(data)), 8
			if size == 1 && len(data) >= 16 {
				size, header = binary.BigEndian.Uint64(data[8:]), 16
			}
			if size < uint64(header) || size > math.MaxUint64-pos {
				return
			}
			end := min(size, uint64(len(data)))
			pos += size
			if !yield(museMP4Box{string(data[4:8]), data[header:end], pos}) {
				return
			}
			data = data[end:]
		}
	}
}
