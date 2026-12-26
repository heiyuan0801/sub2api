//go:build integration

package cryptopay

import (
	"context"
	"math/big"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/cryptopay/rpc"
	"github.com/Wei-Shaw/sub2api/internal/cryptopay/scanner"
)

// Only the on-chain observation is supplied by this test, never a credit
// amount, wallet owner or order status.
func (s *Service) TestObserve(ctx context.Context, to string, tx string, confirmed bool) (bool, error) {
	l := s.buildUserVerifyProcessor(s.Config())
	t := testObservation(to, tx)
	if !confirmed {
		return l.ProcessProvisional(ctx, t, 6)
	}
	return l.Process(ctx, t, 6)
}

func testObservation(to, tx string) scanner.Transfer {
	return scanner.Transfer{Chain: ChainPolygon, TxHash: tx, LogIndex: 3, From: "0x" + strings.Repeat("a", 40), To: to, Token: "0xc2132d05d31c914a87c6611c10748aeb04b58e8f", Amount: big.NewInt(2259999), Decimals: 6, BlockNumber: 500, BlockHash: "0x" + strings.Repeat("b", 64)}
}
func (s *Service) TestReceipt(to string) {
	s.userVerify.fetchVerifiedTx = func(_ context.Context, _ string, _ scanner.ChainConfig, tx string) (*verifiedTxSnapshot, error) {
		tr := testObservation(to, tx)
		return &verifiedTxSnapshot{blockNumber: tr.BlockNumber, blockHash: tr.BlockHash, head: 512, final: true, blockTime: time.Now(), transfers: []scanner.Transfer{tr}}, nil
	}
	s.userVerify.securityRangeCheck = func(context.Context, *rpc.Pool, scanner.ChainConfig, uint64) error { return nil }
}
