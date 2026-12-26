package cryptopayhost

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/ent"
	cp "github.com/Wei-Shaw/sub2api/internal/cryptopay"
	infra "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// Only the operator can choose where money goes and which nodes are trusted.
// None of these fields can be set by the browser or a settings DB write.
type installation struct {
	MasterKey  string            `json:"master_key"`
	RPC        map[string]string `json:"rpc"`
	EVM        string            `json:"sweep_evm"`
	Solana     string            `json:"sweep_solana"`
	AllowSweep bool              `json:"allow_auto_sweep"`
	Bootstrap  string            `json:"bootstrap_file"`
}
type Policy struct {
	Enabled   bool     `json:"enabled"`
	Chains    []string `json:"chains"`
	Minimum   float64  `json:"credit_min_amount"`
	Maximum   float64  `json:"credit_max_amount"`
	Sweep     bool     `json:"sweep_auto"`
	Threshold float64  `json:"sweep_global_threshold"`
	Revision  string   `json:"revision,omitempty"`
}
type storedPolicy struct {
	Policy
	Approval string `json:"sweep_approval,omitempty"`
}
type Runtime struct {
	approvalKey []byte
	Engine      *cp.Service
	db          *sql.DB
	install     installation
}

var networks = []string{cp.ChainEthereum, cp.ChainPolygon, cp.ChainBSC, cp.ChainArbitrum, cp.ChainXLayer, cp.ChainPlasma, cp.ChainSolana}

func secretFile(path string, dst any) error {
	f, err := os.Open(path)
	if err != nil {
		return errors.New("cannot open USDT configuration")
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 65536 {
		return errors.New("USDT configuration requires a private file (0600)")
	}
	dec := json.NewDecoder(io.LimitReader(f, 65537))
	dec.DisallowUnknownFields()
	if dec.Decode(dst) != nil || dec.Decode(new(any)) != io.EOF {
		return errors.New("invalid USDT configuration JSON")
	}
	return nil
}

func (i installation) validate() error {
	key, err := hex.DecodeString(i.MasterKey)
	defer clear(key)
	if err != nil || len(key) != 32 || bytes.Equal(key, make([]byte, 32)) || len(i.RPC) == 0 {
		return errors.New("USDT requires a persistent 32-byte encryption key and trusted RPC nodes")
	}
	for chain, endpoints := range i.RPC {
		if !slices.Contains(networks, chain) {
			return errors.New("unsupported USDT network")
		}
		nodes := strings.Split(endpoints, ",")
		if len(nodes) > 12 {
			return errors.New("too many USDT RPC nodes")
		}
		for _, endpoint := range nodes {
			u, err := url.Parse(strings.TrimSpace(endpoint))
			if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
				return errors.New("USDT RPC requires HTTPS endpoints")
			}
		}
	}
	return nil
}

func Open(db *sql.DB, client *ent.Client, fulfill Fulfillment, path string) (*Runtime, error) {
	if path == "" {
		return nil, nil
	}
	if !cp.InstanceEnabled() || cp.BackgroundJobsDisabled() || cp.ReadOnly() {
		return nil, errors.New("USDT workers disabled on this instance")
	}
	r := &Runtime{db: db}
	if err := secretFile(path, &r.install); err != nil {
		return nil, err
	}
	if err := r.install.validate(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := cp.LoadConfig(ctx, r); err != nil {
		return nil, errors.New("invalid USDT policy or node configuration")
	}
	key, _ := hex.DecodeString(r.install.MasterKey)
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte("weilai/usdt/approval/v1"))
	r.approvalKey = mac.Sum(nil)
	host := &orderHost{Fulfillment: fulfill, db: client, key: key}
	creditor := cp.NewDepositCreditor(host, db)
	r.Engine = cp.NewService(db, r, creditor, cp.NewAddressService(db), cp.ServiceOptions{MasterKey: r.install.MasterKey, USDTOnly: true})
	r.install.MasterKey = ""
	if err := r.initWallet(ctx); err != nil {
		r.Engine.Close()
		return nil, err
	}
	return r, nil
}
func (r *Runtime) initWallet(ctx context.Context) error {
	st, err := r.Engine.WalletStatus(ctx)
	if err != nil {
		return errors.New("unable to inspect USDT vault")
	}
	if !st.Configured && r.install.Bootstrap != "" {
		var seeds struct {
			Deposit string `json:"deposit_mnemonic"`
			Gas     string `json:"gas_mnemonic"`
		}
		if err := secretFile(r.install.Bootstrap, &seeds); err != nil {
			return err
		}
		if err := r.Engine.InitializeWallet(ctx, seeds.Deposit, seeds.Gas); err != nil {
			return errors.New("unable to initialize USDT vault")
		}
		r.Engine.Reload(ctx)
		st, err = r.Engine.WalletStatus(ctx)
	}
	if err != nil || !st.Ready {
		return errors.New("USDT vault is not ready")
	}
	return nil
}

// A changed destination requires a fresh approval even after a restart.
// Never return the stored approval in the web policy.
func (r *Runtime) stamp(p Policy) string {
	p.Revision = ""
	b, _ := json.Marshal(p)
	m := hmac.New(sha256.New, r.approvalKey)
	fmt.Fprintf(m, "%q/%q/%t/", r.install.EVM, r.install.Solana, r.install.AllowSweep)
	_, _ = m.Write(b)
	return hex.EncodeToString(m.Sum(nil))
}

func (r *Runtime) read(ctx context.Context) (Policy, string, error) {
	p := Policy{Chains: []string{}, Minimum: 1, Maximum: 10000, Threshold: 1000}
	var raw string
	err := r.db.QueryRowContext(ctx, "SELECT value FROM settings WHERE key=$1", cp.SettingKeyCryptoConfig).Scan(&raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return p, "", err
	}
	stored := storedPolicy{Policy: p}
	if raw != "" && json.Unmarshal([]byte(raw), &stored) != nil {
		return p, "", errors.New("invalid USDT policy")
	}
	p = stored.Policy
	pin := r.stamp(p)
	if p.Sweep && (!r.install.AllowSweep || !hmac.Equal([]byte(stored.Approval), []byte(pin))) {
		p.Sweep = false
	}
	p.Revision = fmt.Sprintf("%x", sha256.Sum256([]byte(pin+raw)))
	return p, raw, nil
}

func (r *Runtime) config(p Policy) (cp.CryptoConfig, error) {
	c := cp.DefaultCryptoConfig()
	c.Enabled = p.Enabled
	c.Chains = []string{}
	c.CreditMinAmount = p.Minimum
	c.CreditMaxAmount = p.Maximum
	c.CreditMultiplier = 1
	c.InstantCreditEnabled = new(bool)
	c.AutoGasOnDeposit = new(bool)
	c.HotWalletEVM = r.install.EVM
	c.HotWalletSolana = r.install.Solana
	c.SweepGlobalThreshold = p.Threshold
	c.SweepAuto = p.Sweep && p.Enabled && r.install.AllowSweep
	if p.Minimum < 0.01 || p.Maximum < p.Minimum || p.Maximum > 1000000 || p.Threshold < 1 || p.Threshold > 10000000 || (p.Enabled && len(p.Chains) == 0) {
		return c, errors.New("invalid USDT limits or network selection")
	}
	for _, chain := range p.Chains {
		rpc := r.install.RPC[chain]
		if rpc == "" || !slices.Contains(networks, chain) || slices.Contains(c.Chains, chain) {
			return c, errors.New("unavailable USDT network")
		}
		if c.SweepAuto && chain == cp.ChainSolana && r.install.Solana == "" {
			return c, errors.New("missing Solana receiver")
		}
		c.Chains = append(c.Chains, chain)
		c.RPC[chain] = rpc
	}
	normalized, err := cp.NormalizeConfig(c)
	if err != nil || normalized.EVMForwarderEnabled() || normalized.SharedAddressEnabled() {
		return c, errors.New("invalid USDT configuration")
	}
	if c.SweepAuto && normalized.ValidateSweepReady() != nil {
		return c, errors.New("missing sweep destination")
	}
	return normalized, nil
}

// Settings persist only the editable policy. Always reconstruct runtime
// configuration from the protected installation file, even on hot reload.
func (r *Runtime) GetCryptoSetting(ctx context.Context, key string) (string, error) {
	if key != cp.SettingKeyCryptoConfig {
		return "", cp.ErrSettingNotFound
	}
	p, _, err := r.read(ctx)
	if err != nil {
		return "", err
	}
	c, err := r.config(p)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(c)
	return string(b), err
}
func (*Runtime) SetCryptoSetting(context.Context, string, string) error {
	return errors.New("USDT policy requires a conditional update")
}

func (r *Runtime) Save(ctx context.Context, p Policy) error {
	if err := cp.CheckWritable(); err != nil {
		return err
	}
	current, raw, err := r.read(ctx)
	if err != nil {
		return err
	}
	if p.Revision != current.Revision {
		return cp.ErrConfigConflict
	}
	if !p.Enabled {
		p.Sweep = false
	}
	if p.Chains == nil {
		p.Chains = []string{}
	}
	if _, err = r.config(p); err != nil || (p.Sweep && !r.install.AllowSweep) {
		return infra.BadRequest("USDT_POLICY", "Check networks, amounts and sweep destinations")
	}
	if p.Enabled {
		st, err := r.Engine.WalletStatus(ctx)
		if err != nil || !st.Ready || st.Security == nil || st.Security.Locked || st.Security.DepositsPaused {
			return infra.Conflict("USDT_WALLET_LOCKED", "USDT wallet is unavailable")
		}
	}
	p.Revision = ""
	stored := storedPolicy{Policy: p}
	if p.Sweep {
		stored.Approval = r.stamp(p)
	}
	data, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	result, err := r.db.ExecContext(ctx, `INSERT INTO settings(key,value,updated_at) VALUES ($1,$2,now())
 ON CONFLICT (key) DO UPDATE SET value=excluded.value,updated_at=now() WHERE settings.value=$3`, cp.SettingKeyCryptoConfig, string(data), raw)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return cp.ErrConfigConflict
	}
	r.Engine.ReloadWithin(ctx, 3*time.Second)
	return nil
}
