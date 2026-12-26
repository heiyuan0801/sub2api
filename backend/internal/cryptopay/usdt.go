package cryptopay

import (
	"github.com/Wei-Shaw/sub2api/internal/cryptopay/ledger"
	"github.com/Wei-Shaw/sub2api/internal/cryptopay/scanner"
)

// Match the contract or mint, not a symbol reported by an RPC node.
func acceptUSDT(chain, contract string, decimals int) bool {
	for _, asset := range watchedTokens[chain] {
		if asset.Symbol == "USDT" && !asset.Native && asset.Decimals == decimals && EqualToken(chain, asset.Contract, contract) {
			return true
		}
	}
	return false
}
func (s *Service) restrictLedger(l *ledger.Ledger) {
	if s.usdtOnly {
		l.AcceptAsset = acceptUSDT
		l.TruncateToCents = true
	}
}
func (s *Service) depositScanConfig(chain string, confirmations, span, concurrency int) (scanner.ChainConfig, bool) {
	cfg, ok := chainScanConfig(chain, confirmations, span, concurrency)
	if !ok || !s.usdtOnly {
		return cfg, ok
	}
	cfg.Tokens = nil
	cfg.Native = false
	cfg.NativeDecimals = 0
	for token, d := range cfg.Decimals {
		if acceptUSDT(chain, token, d) {
			cfg.Tokens = append(cfg.Tokens, token)
		} else {
			delete(cfg.Decimals, token)
		}
	}
	return cfg, len(cfg.Tokens) > 0
}
