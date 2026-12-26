package cryptopayhost

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestUSDTPrivateConfiguration(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(file, []byte("{}"), 0600))
	require.NoError(t, os.Chmod(file, 0644))
	var cfg installation
	require.Error(t, secretFile(file, &cfg))
	require.NoError(t, os.Chmod(file, 0600))
	require.NoError(t, secretFile(file, &cfg))
	cfg.MasterKey = strings.Repeat("ab", 32)
	for _, rpc := range []string{"", "http://untrusted.example", "https://user:pass@node.example", "https://node.example,auto"} {
		cfg.RPC = map[string]string{"ethereum": rpc}
		require.Error(t, cfg.validate())
	}
	cfg.RPC = map[string]string{"polygon": "https://node.example", "solana": "https://sol.example"}
	require.NoError(t, cfg.validate())
	r := Runtime{install: cfg}
	p := Policy{Enabled: true, Minimum: 1, Maximum: 10000, Threshold: 1000, Chains: []string{"polygon"}}
	valid, err := r.config(p)
	require.NoError(t, err)
	require.False(t, valid.SweepAuto)
	require.False(t, valid.InstantCreditOn())
	require.False(t, valid.AutoGasOnDepositOn())
	require.Equal(t, 1.0, valid.CreditMultiplier)
	require.Equal(t, []string{"polygon"}, valid.Chains)
	for _, bad := range [][]string{nil, {"tron"}, {"ethereum"}, {"polygon", "polygon"}} {
		p.Chains = bad
		_, err = r.config(p)
		require.Error(t, err)
	}
	p.Chains = []string{"polygon"}
	p.Sweep = true
	r.install.AllowSweep = true
	_, err = r.config(p)
	require.Error(t, err)
	r.install.EVM = "0x" + strings.Repeat("7", 40)
	valid, err = r.config(p)
	require.NoError(t, err)
	require.True(t, valid.SweepAuto)
	original := r.stamp(p)
	r.install.EVM = "0x" + strings.Repeat("8", 40)
	require.NotEqual(t, original, r.stamp(p))
	p.Chains = append(p.Chains, "solana")
	_, err = r.config(p)
	require.Error(t, err)
}

func TestUSDTSweepApprovalBoundToSavedDestination(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() {
		mock.ExpectClose()
		require.NoError(t, db.Close())
	})
	r := Runtime{db: db, approvalKey: []byte("unit-test"), install: installation{AllowSweep: true, EVM: "0x" + strings.Repeat("7", 40)}}
	p := Policy{Enabled: true, Sweep: true, Chains: []string{"polygon"}, Minimum: 1, Maximum: 10000, Threshold: 500}
	raw, err := json.Marshal(storedPolicy{Policy: p, Approval: r.stamp(p)})
	require.NoError(t, err)
	read := func() Policy {
		mock.ExpectQuery("SELECT value FROM settings").WithArgs("crypto.config").WillReturnRows(sqlmock.NewRows([]string{"value"}).AddRow(string(raw)))
		saved, _, err := r.read(t.Context())
		require.NoError(t, err)
		return saved
	}
	approved := read()
	require.True(t, approved.Sweep)
	r.install.EVM = "0x" + strings.Repeat("8", 40)
	rotated := read()
	require.True(t, rotated.Enabled)
	require.False(t, rotated.Sweep)
	require.NotEqual(t, approved.Revision, rotated.Revision)
	require.NoError(t, mock.ExpectationsWereMet())
}
