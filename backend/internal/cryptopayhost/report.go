package cryptopayhost

import (
	"context"
	"strings"
	"time"
)

type Network struct {
	Unscanned     *uint64 `json:"unscanned"`
	Latency       *int64  `json:"latency_ms"`
	Pending       *int64  `json:"pending"`
	Gas           string  `json:"gas,omitempty"`
	Enough        *bool   `json:"enough"`
	Chain         string  `json:"chain"`
	Nodes         int     `json:"nodes"`
	Confirmations int     `json:"confirmations"`
	State         string  `json:"state,omitempty"`
	Cursor        *uint64 `json:"cursor,omitempty"`
	Head          *uint64 `json:"head,omitempty"`
	SweepMinimum  float64 `json:"sweep_minimum"`
}

type Report struct {
	Ready       bool      `json:"ready"`
	Reason      string    `json:"reason,omitempty"`
	Policy      Policy    `json:"policy"`
	Networks    []Network `json:"networks"`
	Running     bool      `json:"running"`
	WalletReady bool      `json:"wallet_ready"`
	CanSweep    bool      `json:"can_sweep"`
	EVM         string    `json:"evm"`
	Solana      string    `json:"solana"`
	GasEVM      string    `json:"gas_evm"`
	GasSolana   string    `json:"gas_solana"`
	Sweeps      []Event   `json:"sweeps"`
	Deposits    []Event   `json:"deposits"`
}
type Event struct {
	ID     int64     `json:"id"`
	Chain  string    `json:"chain"`
	Status string    `json:"status"`
	Amount string    `json:"amount"`
	Time   time.Time `json:"time"`
	Tx     string    `json:"tx"`
}

// Only public addresses and operational fields are projected. Never return
// raw node URLs, signed transactions, gas payloads or provider errors.
func (r *Runtime) Report(ctx context.Context) (*Report, error) {
	p, _, err := r.read(ctx)
	if err != nil {
		return nil, err
	}
	cfg := r.Engine.Config()
	rep := &Report{Policy: p, Running: cfg.Enabled, CanSweep: r.install.AllowSweep, EVM: r.install.EVM, Solana: r.install.Solana, Deposits: []Event{}, Sweeps: []Event{}}
	st, err := r.Engine.WalletStatus(ctx)
	if err != nil {
		return nil, err
	}
	rep.WalletReady = st.Ready && st.Security != nil && !st.Security.Locked && !st.Security.DepositsPaused
	if hot, err := r.Engine.HotAddresses(ctx); err == nil && hot != nil {
		rep.GasEVM, rep.GasSolana = hot.EVM, hot.Solana
	}
	for _, chain := range networks {
		if nodes := r.install.RPC[chain]; nodes != "" {
			rep.Networks = append(rep.Networks, Network{Chain: chain, Nodes: 1 + strings.Count(nodes, ","), Confirmations: cfg.Confirmations[chain], SweepMinimum: cfg.SweepMinPerAddress[chain]})
		}
	}
	if cfg.Enabled {
		probe, cancel := context.WithTimeout(ctx, 3*time.Second)
		status, err := r.Engine.ChainStatus(probe)
		cancel()
		if err == nil && status != nil {
			for _, chain := range status.Chains {
				for i := range rep.Networks {
					n := &rep.Networks[i]
					if n.Chain == chain.Chain {
						n.State, n.Cursor, n.Head = chain.State, chain.Cursor, chain.Head
						n.Pending, n.Unscanned = chain.PendingDeposits, chain.Unscanned
						for _, node := range chain.Nodes {
							if node.LatencyMS != nil && (n.Latency == nil || *node.LatencyMS < *n.Latency) {
								n.Latency = node.LatencyMS
							}
						}
					}
				}
			}
		}
	}
	if cfg.Enabled {
		probe, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		if gate, e := r.Engine.SweepGate(probe); e == nil && gate != nil {
			rep.Ready, rep.Reason = gate.Ready, gate.Reason
		}
		wallets, _ := r.Engine.HotWalletStatuses(probe)
		for _, w := range wallets {
			if w.Error != "" || w.ErrorCode != "" || w.Balance == "" {
				continue
			}
			for i := range rep.Networks {
				n := &rep.Networks[i]
				if n.Chain == w.Chain {
					n.Gas = w.Balance + " " + w.Symbol
					n.Enough = &w.Enough
				}
			}
		}
	}
	for _, q := range []struct {
		sql string
		out *[]Event
	}{
		{"SELECT id,chain,status,amount::text,created_at,tx_hash FROM deposit_transactions ORDER BY id DESC LIMIT 10", &rep.Deposits},
		{"SELECT id,chain,status,amount::text,created_at,coalesce(nullif(sweep_tx_hash,''),gas_tx_hash) FROM sweep_records ORDER BY id DESC LIMIT 10", &rep.Sweeps},
	} {
		rows, err := r.db.QueryContext(ctx, q.sql)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var event Event
			if err := rows.Scan(&event.ID, &event.Chain, &event.Status, &event.Amount, &event.Time, &event.Tx); err != nil {
				_ = rows.Close()
				return nil, err
			}
			*q.out = append(*q.out, event)
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return rep, nil
}
