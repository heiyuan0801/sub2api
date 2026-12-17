//go:build unit

package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAnnualSettingsAndWindow(t *testing.T) {
	c := DefaultAnnualConfig()
	require.NoError(t, c.Validate())
	require.False(t, c.Open(c.Opens))
	c.Enabled = true
	require.ErrorIs(t, c.Validate(), ErrAnnualConfig)
	c.Archive = true
	require.True(t, c.Open(c.Opens))
	require.False(t, c.Open(c.Opens.Add(-time.Second)))
	require.False(t, c.Open(c.Closes))
	c.Music = "javascript:alert()"
	require.ErrorIs(t, c.Validate(), ErrAnnualConfig)
	c.Music = ""
	c.Budget = 6
	c.ViewCents = 7
	require.ErrorIs(t, c.Validate(), ErrAnnualConfig)
	c.ViewCents = 6
	require.NoError(t, c.Validate())
	c.Pages = append(c.Pages, "days")
	require.ErrorIs(t, c.Validate(), ErrAnnualConfig)
}
func TestAnnualTitleAndCoverage(t *testing.T) {
	c := DefaultAnnualConfig()
	v := AnnualStory{Active: []string{"2026-03-12", "2026-03-14", "2026-03-15"}, Input: 1, Output: 2, Read: 3, Write: 4}
	v.Requests = 10
	v.Hourly[4] = 4
	v.Finish(c, map[string]int64{"z": 5, "a": 5})
	require.Equal(t, "深夜探索者", v.Title)
	require.Equal(t, "a", v.Top[0].Name)
	require.Equal(t, 2, v.Streak)
	require.EqualValues(t, 10, v.Tokens)
	require.Equal(t, "2026-03-12", v.ActiveFrom)
}
