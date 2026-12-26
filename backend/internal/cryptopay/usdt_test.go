package cryptopay

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUSDTContractAllowlist(t *testing.T) {
	svc := &Service{usdtOnly: true}
	for chain, assets := range watchedTokens {
		allowed := 0
		for _, a := range assets {
			if a.Symbol == "USDT" {
				allowed++
			}
			require.Equal(t, a.Symbol == "USDT", acceptUSDT(chain, a.Contract, a.Decimals), chain, a.Symbol)
			require.False(t, acceptUSDT(chain, a.Contract, a.Decimals+1))
			if chain == ChainSolana && a.Symbol == "USDT" {
				require.False(t, acceptUSDT(chain, strings.ToLower(a.Contract), a.Decimals))
			}
		}
		if chain == ChainBase {
			require.Zero(t, allowed)
			continue
		}
		require.Equal(t, 1, allowed)
		if IsEVMChain(chain) {
			cfg, ok := svc.depositScanConfig(chain, 5, 100, 1)
			require.True(t, ok)
			require.False(t, cfg.Native)
			require.Len(t, cfg.Tokens, 1)
			require.Len(t, cfg.Decimals, 1)
			require.True(t, acceptUSDT(chain, strings.ToUpper(cfg.Tokens[0]), cfg.Decimals[cfg.Tokens[0]]))
		}
	}
	require.False(t, acceptUSDT(ChainEthereum, "USDT", 6))
}
