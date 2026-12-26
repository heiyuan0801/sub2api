package cryptopay

// Read-only, fixed-address checkout. It has no access to the HD wallet,
// deposit creditor, sweeper or signing keys.
import (
	"context"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/cryptopay/internal/urlvalidator"
	"github.com/Wei-Shaw/sub2api/internal/cryptopay/rpc"
	"github.com/Wei-Shaw/sub2api/internal/cryptopay/scanner"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
)

const CheckoutTRON = "tron"

var errCheckoutNode = errors.New("cannot verify USDT mainnet data")

type CheckoutNetwork struct {
	Chain         string `json:"chain"`
	Contract      string `json:"contract"`
	Confirmations int    `json:"confirmations"`
	decimals      int
}

func CheckoutNetworks() []CheckoutNetwork {
	all := []CheckoutNetwork{{CheckoutTRON, tronUSDT, 0, 6}}
	for _, chain := range []string{ChainPolygon, ChainEthereum, ChainBSC, ChainArbitrum, ChainXLayer, ChainPlasma} {
		for _, token := range watchedTokens[chain] {
			if acceptUSDT(chain, token.Contract, token.Decimals) {
				all = append(all, CheckoutNetwork{chain, token.Contract, requiredSharedConfirmations(chain, CryptoConfig{}), token.Decimals})
			}
		}
	}
	return all
}

type CheckoutNode struct {
	network                   CheckoutNetwork
	address, endpoint, apiKey string
	client                    *http.Client
}

func CheckoutAddress(chain, raw string) (string, error) {
	addr := strings.TrimSpace(raw)
	for _, network := range CheckoutNetworks() {
		if chain != network.Chain || strings.EqualFold(addr, network.Contract) {
			continue
		}
		if chain == CheckoutTRON {
			if tronHex(addr) != "" {
				return addr, nil
			}
		} else if validEVMAddress(addr) && !isZeroAddress(addr) {
			// Reject mixed-case typos instead of silently discarding the checksum.
			normalized := common.HexToAddress(addr).Hex()
			if addr == normalized || strings.ToLower(addr) == addr || strings.ToUpper(addr[2:]) == addr[2:] {
				return normalized, nil
			}
		}
	}
	return "", errors.New("invalid mainnet USDT receiving address")
}

func NewCheckoutNode(chain, address, endpoint, apiKey string) (*CheckoutNode, error) {
	addr, err := CheckoutAddress(chain, address)
	if err != nil {
		return nil, err
	}
	endpoint = strings.TrimSpace(endpoint)
	u, err := url.Parse(endpoint)
	if err != nil || u.User != nil || u.Fragment != "" || len(endpoint) > 2048 || strings.ContainsAny(endpoint, ",; \t\r\n") ||
		(chain == CheckoutTRON && u.RawQuery != "") || (chain != CheckoutTRON && apiKey != "") || len(apiKey) > 256 || strings.ContainsAny(apiKey, "\r\n") {
		return nil, errCheckoutNode
	}
	if _, err := urlvalidator.ValidateHTTPSURL(endpoint, urlvalidator.ValidationOptions{}); err != nil {
		return nil, errCheckoutNode
	}
	for _, network := range CheckoutNetworks() {
		if network.Chain == chain {
			return &CheckoutNode{network, addr, endpoint, apiKey, rpc.NewPublicHTTPClient(6 * time.Second)}, nil
		}
	}
	return nil, errCheckoutNode
}

type CheckoutTransfer struct {
	TxID   string
	Micros int64
	Block  int64
	Time   time.Time
}

type CheckoutBatch struct {
	Head        int64
	Through     int64
	ThroughTime time.Time
	Transfers   []CheckoutTransfer
}

// A probe also exercises the event index. A working block-height endpoint
// alone does not guarantee the operator can read Transfer events.
func (n *CheckoutNode) Scan(ctx context.Context, from int64, since time.Time, wanted map[int64]bool) (CheckoutBatch, error) {
	if n.network.Chain == CheckoutTRON {
		return n.scanTron(ctx, since, wanted)
	}
	result, err := n.scanEVM(ctx, from, wanted)
	if err != nil {
		return CheckoutBatch{}, errCheckoutNode
	}
	return result, nil
}

func checkoutBlock(ctx context.Context, pool *rpc.Pool, tag string) (int64, time.Time, error) {
	raw, err := pool.Call(ctx, "eth_getBlockByNumber", []any{tag, false})
	var header struct{ Number, Timestamp hexutil.Uint64 }
	if err != nil || json.Unmarshal(raw, &header) != nil || header.Number == 0 || header.Number > 1<<53 || header.Timestamp == 0 || header.Timestamp > 1<<40 {
		return 0, time.Time{}, errCheckoutNode
	}
	return int64(header.Number), time.Unix(int64(header.Timestamp), 0), nil
}

func checkoutMicros(amount *big.Int, decimals int) int64 {
	if amount == nil || amount.Sign() <= 0 || decimals < 6 {
		return 0
	}
	unit := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(decimals-6)), nil)
	quotient, remainder := new(big.Int).QuoRem(amount, unit, new(big.Int))
	if !quotient.IsInt64() || remainder.Sign() != 0 {
		return 0
	}
	return quotient.Int64()
}

func (n *CheckoutNode) scanEVM(ctx context.Context, from int64, wanted map[int64]bool) (CheckoutBatch, error) {
	var batch CheckoutBatch
	chain := n.network.Chain
	pool, err := rpc.NewPoolWithHTTPClient(n.endpoint, n.client).ForChain(ctx, uint64(cryptoSecurityChainID(chain)))
	if err != nil {
		return batch, errCheckoutNode
	}
	head, ts, err := checkoutBlock(ctx, pool, "latest")
	depth := int64(n.network.Confirmations)
	if err != nil || head <= depth || !checkoutFresh(ts) {
		return batch, errCheckoutNode
	}
	batch.Head = head
	end := head - depth
	if from <= 0 {
		from = end
	}
	if from > end {
		return batch, nil
	}
	// A bounded window per pass, including after downtime. Some RPC plans
	// allow as few as ten blocks per query.
	end = min(end, from+99)
	scan := scanner.NewEVMScanner(pool)
	logs, err := scan.ScanRange(ctx, chain, uint64(from), uint64(end), []string{n.network.Contract}, []string{n.address})
	if err != nil && end-from >= 10 {
		end = from + 9
		logs, err = scan.ScanRange(ctx, chain, uint64(from), uint64(end), []string{n.network.Contract}, []string{n.address})
	}
	if err != nil {
		return batch, errCheckoutNode
	}
	height, through, err := checkoutBlock(ctx, pool, hexutil.EncodeUint64(uint64(end)))
	if err != nil || height != end || through.After(ts) {
		return batch, errCheckoutNode
	}
	batch.Through, batch.ThroughTime = end, through
	for _, t := range logs {
		micros := checkoutMicros(t.Amount, n.network.decimals)
		if !wanted[micros] || micros == 0 || t.Native || !strings.EqualFold(t.To, n.address) || !strings.EqualFold(t.Token, n.network.Contract) || t.BlockNumber < uint64(from) || t.BlockNumber > uint64(end) {
			continue
		}
		final, err := scanner.TransactionIsFinalForChain(ctx, pool, chain, t.BlockNumber, uint64(depth))
		if err != nil {
			return batch, errCheckoutNode
		}
		if !final {
			// Leave the range open until the chain-specific finality gate agrees.
			return CheckoutBatch{Head: head}, nil
		}
		receipt, err := scanner.VerifyTransaction(ctx, pool, t.TxHash)
		if err != nil || receipt.BlockNumber != t.BlockNumber || !strings.EqualFold(receipt.BlockHash, t.BlockHash) {
			return batch, errCheckoutNode
		}
		verified, err := scanner.ExtractReceiptTransfers(chain, receipt)
		if err != nil {
			return batch, errCheckoutNode
		}
		found := false
		for _, v := range verified {
			if v.LogIndex == t.LogIndex && strings.EqualFold(v.Token, t.Token) && strings.EqualFold(v.To, t.To) && strings.EqualFold(v.From, t.From) && v.Amount.Cmp(t.Amount) == 0 {
				found = true
				break
			}
		}
		if !found {
			return batch, errCheckoutNode
		}
		at, err := scanner.VerifyCanonicalBlockTimestamp(ctx, pool, receipt)
		if err != nil || at.After(through) {
			return batch, errCheckoutNode
		}
		batch.Transfers = append(batch.Transfers, CheckoutTransfer{t.TxHash, micros, int64(t.BlockNumber), at})
	}
	return batch, nil
}

func checkoutFresh(at time.Time) bool {
	age := time.Since(at)
	return age >= -30*time.Second && age <= 5*time.Minute
}
