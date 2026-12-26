package service

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestOperationsQualityGuards(t *testing.T) {
	j := qualityJob{isolate: true, fail: 2, pass: 2}
	for _, s := range []string{"wrong", "unknown", "wrong"} {
		j.grade(s)
	}
	require.False(t, j.blocked)
	j.grade("wrong")
	require.True(t, j.blocked)
	j.grade("unknown")
	j.grade("pass")
	require.True(t, j.blocked)
	j.grade("pass")
	require.False(t, j.blocked)
	j.isolate = false
	j.grade("wrong")
	j.grade("wrong")
	require.False(t, j.blocked)
	require.Equal(t, "unknown", qualityVerdict("result: 3", 3))
	require.Equal(t, "pass", qualityVerdict(" 42\n", 42))
	require.Equal(t, "wrong", qualityVerdict("41", 42))
	a := &Account{Platform: PlatformOpenAI, Status: "active", Schedulable: true, Extra: map[string]any{"ops_quality_blocked": map[string]any{"gpt-4o": true}}}
	require.False(t, a.IsSchedulableForModelWithContext(t.Context(), "gpt-4o"))
	require.False(t, a.IsModelSupported("gpt-4o"))
	require.True(t, a.IsSchedulableForModelWithContext(t.Context(), "other"))
	require.False(t, canProbeQuality(a, "gpt-image-2"))
	require.True(t, canProbeQuality(a, "gpt-4o"))
}
