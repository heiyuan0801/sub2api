//go:build unit

package service

import (
	"bytes"
	"encoding/binary"
	"io"
	"net/http"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestMuseMP4Metadata(t *testing.T) {
	box := func(name string, content ...[]byte) []byte {
		b := append(make([]byte, 4), name...)
		b = append(b, bytes.Join(content, nil)...)
		binary.BigEndian.PutUint32(b, uint32(len(b)))
		return b
	}
	var movie []byte
	for _, version := range []byte{0, 1} {
		clock, track := make([]byte, 32), make([]byte, 96)
		clock[0], track[0] = version, version
		shift := 12 * int(version)
		binary.BigEndian.PutUint32(clock[12+8*version:], 1000)
		binary.BigEndian.PutUint32(track[20+shift:], 5120)
		binary.BigEndian.PutUint16(track[76+shift:], 1280)
		binary.BigEndian.PutUint16(track[80+shift:], 720)
		movie = box("moov", box("mvhd", clock), box("trak", box("tkhd", make([]byte, 84))), box("trak", box("tkhd", track)))
		m, next := museMP4Metadata(movie)
		require.Zero(t, next)
		require.Equal(t, domain.VideoMetadata{Width: 1280, Height: 720, DurationMs: 5120}, m)
	}
	for i := 0; i < len(movie); i++ {
		_, _ = museMP4Metadata(movie[:i])
	}
	for _, data := range [][]byte{[]byte("invalid data"), {0, 0, 0, 1, 'm', 'd', 'a', 't', 255, 255, 255, 255, 255, 255, 255, 255}, box("mdat", movie)} {
		m, _ := museMP4Metadata(data)
		require.Empty(t, m)
	}
	resp := func(b []byte) *http.Response {
		return &http.Response{StatusCode: 206, Body: io.NopCloser(bytes.NewReader(b))}
	}
	first := append(box("ftyp"), box("mdat")...)
	binary.BigEndian.PutUint32(first[8:], 1000000)
	up := &grokMediaContentUpstreamStub{responses: []*http.Response{resp(first), resp(movie)}}
	s := &OpenAIGatewayService{httpUpstream: up}
	out := &OpenAIForwardResult{museMediaURL: "https://muse.example/v1/media/clip.mp4", VideoDurationSeconds: 5, VideoMetadata: &domain.VideoMetadata{GenerationMs: 80100}}
	s.completeMuseVideoMetadata(t.Context(), museTestAccount(), out)
	require.Len(t, up.requests, 2)
	require.Equal(t, "bytes=1000008-1065543", up.request.Header.Get("Range"))
	require.Equal(t, &domain.VideoMetadata{Width: 1280, Height: 720, DurationMs: 5120, GenerationMs: 80100}, out.VideoMetadata)
	require.Equal(t, 5, out.VideoDurationSeconds)
}

func TestMuseMetadataNoUntrustedFetchOrApproximation(t *testing.T) {
	up := &grokMediaContentUpstreamStub{}
	s := &OpenAIGatewayService{httpUpstream: up}
	for _, u := range []string{"https://cdn.example/v1/media/file.mp4", "https://muse.example/admin/status", "https://muse.example/v1/media/../file.mp4", "http://muse.example/v1/media/file.mp4", "https://muse.example/v1/media/a%2fb.mp4"} {
		result := &OpenAIForwardResult{museMediaURL: u}
		s.completeMuseVideoMetadata(t.Context(), museTestAccount(), result)
		require.Nil(t, result.VideoMetadata)
	}
	require.Nil(t, museStatusMetadata([]byte(`{"size":"16:9","total_elapsed":350,"elapsed":-1}`), 0))
	result := &OpenAIForwardResult{museMediaURL: "https://muse.example/v1/media/file.mp4", VideoMetadata: museStatusMetadata([]byte(`{"elapsed":80.1,"result":{"width":720,"height":1280}}`), 5)}
	s.completeMuseVideoMetadata(t.Context(), museTestAccount(), result)
	require.Equal(t, &domain.VideoMetadata{Height: 1280, Width: 720, DurationMs: 5000, GenerationMs: 80100}, result.VideoMetadata)
	require.Empty(t, up.requests)
}
