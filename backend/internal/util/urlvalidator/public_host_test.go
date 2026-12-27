package urlvalidator

import (
	"context"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidatePublicHostForDedicatedSearch(t *testing.T) {
	for _, host := range []string{
		"", "localhost.", "x.localhost", "127.0.0.1", "127.1", "2130706433", "0x7f.1",
		"100.64.0.1", "169.254.169.254", "192.0.2.1", "192.168.1.2", "::1",
		"::ffff:10.0.0.8", "fe80::1%lo0", "2001:db8::1",
	} {
		require.ErrorIs(t, ValidatePublicHost(t.Context(), host), ErrOutboundTargetNotAllowed, host)
	}
	for _, host := range []string{"93.184.216.34", "2606:4700:4700::1111"} {
		require.NoError(t, ValidatePublicHost(t.Context(), host))
	}
	for _, tc := range []struct {
		name string
		ips  []netip.Addr
		ok   bool
	}{
		{"empty", nil, false},
		{"mixed", []netip.Addr{netip.MustParseAddr("93.184.216.34"), netip.MustParseAddr("::1")}, false},
		{"public", []netip.Addr{netip.MustParseAddr("93.184.216.34"), netip.MustParseAddr("2606:4700:4700::1111")}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := WithResolver(t.Context(), func(_ context.Context, host string) ([]netip.Addr, error) {
				require.Equal(t, "search.example", host)
				return tc.ips, nil
			})
			err := ValidatePublicHost(ctx, "Search.example.")
			if tc.ok {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, ErrOutboundTargetNotAllowed)
			}
		})
	}
}
