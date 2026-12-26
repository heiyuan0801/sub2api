package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"

	"golang.org/x/sync/singleflight"
)

const operationsKey = "operations_policy_v1"

type OperationsPolicy struct {
	ProbeBalances bool              `json:"probe_balances"`
	RunwayAlerts  bool              `json:"runway_alerts"`
	Pricing       string            `json:"pricing"`
	Groups        map[string]string `json:"groups"`
	Wallets       map[string]string `json:"wallets"`
	Breakers      map[string]bool   `json:"breakers"`
}

type OperationsCache interface {
	CountFailure(ctx context.Context, id string) (int, error)
	Claim(ctx context.Context, key string, ttl time.Duration) (bool, error)
	Exists(ctx context.Context, key string) (bool, error)
}

type OperationsService struct {
	db       *sql.DB
	cache    OperationsCache
	settings SettingRepository
	mu       sync.RWMutex
	policy   OperationsPolicy
	until    time.Time
	last     *OperationsSnapshot
	loads    singleflight.Group
}

func NewOperationsService(db *sql.DB, cache OperationsCache, settings SettingRepository) *OperationsService {
	return &OperationsService{db: db, cache: cache, settings: settings, policy: OperationsPolicy{Pricing: "warn"}}
}

func validOperationsMode(v string) bool { return v == "off" || v == "warn" || v == "block" }
func validOperationsID(v string) bool {
	id, e := strconv.ParseInt(v, 10, 64)
	return e == nil && id > 0 && strconv.FormatInt(id, 10) == v
}
func (p OperationsPolicy) Valid() bool {
	if !validOperationsMode(p.Pricing) {
		return false
	}
	for id, v := range p.Groups {
		if !validOperationsID(id) || !validOperationsMode(v) {
			return false
		}
	}
	for id, v := range p.Wallets {
		if !validOperationsID(id) || len(v) > 120 || strings.TrimSpace(v) == "" {
			return false
		}
	}
	for id := range p.Breakers {
		if !validOperationsID(id) {
			return false
		}
	}
	return true
}

func (s *OperationsService) Save(ctx context.Context, p OperationsPolicy) error {
	if !p.Valid() {
		return errors.New("invalid operations policy")
	}
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err = s.settings.Set(ctx, operationsKey, string(b)); err == nil {
		s.policy = p
		s.until = time.Now().Add(5 * time.Second)
	}
	return err
}

// Policy maps are replaced atomically and never mutated by readers.
func (s *OperationsService) Policy(ctx context.Context) OperationsPolicy {
	if s == nil || s.settings == nil {
		return OperationsPolicy{Pricing: "off"}
	}
	s.mu.RLock()
	p, fresh := s.policy, time.Now().Before(s.until)
	s.mu.RUnlock()
	if fresh {
		return p
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Now().Before(s.until) {
		return s.policy
	}
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	p = OperationsPolicy{}
	raw, err := s.settings.GetValue(ctx, operationsKey)
	if err == nil && json.Unmarshal([]byte(raw), &p) == nil && p.Valid() {
		s.policy = p
	}
	s.until = time.Now().Add(5 * time.Second)
	return s.policy
}

func (s *BillingCacheService) PricingGuard(ctx context.Context, id *int64) string {
	if s == nil || s.operations == nil {
		return "off"
	}
	p := s.operations.Policy(ctx)
	if id != nil {
		if v := p.Groups[strconv.FormatInt(*id, 10)]; v != "" {
			return v
		}
	}
	return p.Pricing
}

type OperationsMetric struct {
	Requests   int64    `json:"requests"`
	Cost       float64  `json:"cost"`
	Cache      *float64 `json:"cache"`
	TTFT       *float64 `json:"ttft"`
	TPS        *float64 `json:"tps"`
	Generation *float64 `json:"generation"`
}
type OperationsRow struct {
	ID       int64                    `json:"id"`
	Name     string                   `json:"name"`
	Platform string                   `json:"platform"`
	Site     string                   `json:"site,omitempty"`
	Rate     float64                  `json:"rate"`
	Balance  *UpstreamBalanceSnapshot `json:"balance,omitempty"`
	History  []OperationsSample       `json:"history,omitempty"`
	Cost     float64                  `json:"cost"`
	Revenue  float64                  `json:"revenue"`
	Metrics  map[int]OperationsMetric `json:"metrics"`
}
type OperationsSample struct {
	At     time.Time `json:"at"`
	Amount float64   `json:"amount"`
	Unit   string    `json:"unit"`
	Rate   *float64  `json:"rate"`
}
type OperationsSnapshot struct {
	At       time.Time        `json:"at"`
	Accounts []*OperationsRow `json:"accounts"`
	Groups   []*OperationsRow `json:"groups"`
}

func (s *OperationsService) Snapshot(ctx context.Context) (*OperationsSnapshot, error) {
	value, err, _ := s.loads.Do("snapshot", func() (any, error) {
		s.mu.RLock()
		last := s.last
		s.mu.RUnlock()
		if last != nil && time.Since(last.At) < 30*time.Second {
			return last, nil
		}
		bounded, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		snap, err := s.load(bounded)
		if err != nil {
			return nil, err
		}
		s.mu.Lock()
		s.last = snap
		s.mu.Unlock()
		return snap, nil
	})
	if err != nil {
		return nil, err
	}
	snap, ok := value.(*OperationsSnapshot)
	if !ok {
		return nil, errors.New("invalid operations snapshot")
	}
	return snap, nil
}

func (s *OperationsService) load(ctx context.Context) (*OperationsSnapshot, error) {
	snap := &OperationsSnapshot{At: time.Now(), Accounts: []*OperationsRow{}, Groups: []*OperationsRow{}}
	accounts, groups := map[int64]*OperationsRow{}, map[int64]*OperationsRow{}
	rows, err := s.db.QueryContext(ctx, `SELECT true,id,name,platform,COALESCE(rate_multiplier,1),COALESCE(credentials->>'base_url',''),COALESCE(extra->'upstream_billing_probe'->'balance','{}'::jsonb)
 FROM accounts WHERE deleted_at IS NULL
 UNION ALL SELECT false,id,name,platform,COALESCE(rate_multiplier,1),'','{}'::jsonb FROM groups WHERE deleted_at IS NULL ORDER BY 2`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var account bool
		var raw string
		var b []byte
		r := &OperationsRow{Metrics: map[int]OperationsMetric{}}
		if err = rows.Scan(&account, &r.ID, &r.Name, &r.Platform, &r.Rate, &raw, &b); err != nil {
			return nil, err
		}
		if account {
			if u, e := url.Parse(raw); e == nil {
				r.Site = strings.ToLower(u.Host)
			}
			var bal UpstreamBalanceSnapshot
			if json.Unmarshal(b, &bal) == nil && bal.Status != "" {
				r.Balance = &bal
			}
			accounts[r.ID] = r
			snap.Accounts = append(snap.Accounts, r)
		} else {
			groups[r.ID] = r
			snap.Groups = append(snap.Groups, r)
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if err = s.loadMetrics(ctx, snap.At, accounts, groups); err != nil {
		return nil, err
	}
	history, err := s.db.QueryContext(ctx, `SELECT DISTINCT ON (account_id,date_trunc('day',bucket)) account_id,bucket,amount,unit,rate FROM upstream_asset_samples WHERE bucket>=now()-interval '7 days' ORDER BY account_id,date_trunc('day',bucket) DESC,bucket DESC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = history.Close() }()
	for history.Next() {
		var id int64
		var sample OperationsSample
		if err = history.Scan(&id, &sample.At, &sample.Amount, &sample.Unit, &sample.Rate); err != nil {
			return nil, err
		}
		if r := accounts[id]; r != nil {
			r.History = append(r.History, sample)
		}
	}
	return snap, history.Err()
}

// One time-bounded scan for both dimensions. Compute rates from paired totals,
// excluding missing TTFT instead of substituting the full request duration.
func (s *OperationsService) loadMetrics(ctx context.Context, at time.Time, accounts, groups map[int64]*OperationsRow) error {
	const cost = `COALESCE(account_stats_cost,total_cost)*COALESCE(account_rate_multiplier,1)`
	const window = `,count(*) FILTER(WHERE created_at >= %[1]s),
 COALESCE(sum(` + cost + `) FILTER(WHERE created_at >= %[1]s),0),
 100.0*sum(cache_read_tokens) FILTER(WHERE created_at >= %[1]s)/NULLIF(sum(input_tokens::bigint+cache_read_tokens+cache_creation_tokens) FILTER(WHERE created_at >= %[1]s),0),
 avg(first_token_ms) FILTER(WHERE created_at >= %[1]s AND first_token_ms>0),
 1000.0*sum(output_tokens) FILTER(WHERE created_at >= %[1]s AND duration_ms>0 AND output_tokens>0)/NULLIF(sum(duration_ms) FILTER(WHERE created_at >= %[1]s AND duration_ms>0 AND output_tokens>0),0),
 1000.0*sum(output_tokens) FILTER(WHERE created_at >= %[1]s AND first_token_ms>0 AND duration_ms>first_token_ms AND output_tokens>0)/NULLIF(sum(duration_ms-first_token_ms) FILTER(WHERE created_at >= %[1]s AND first_token_ms>0 AND duration_ms>first_token_ms AND output_tokens>0),0)`
	query := `SELECT GROUPING(group_id),coalesce(group_id,account_id,0),
 COALESCE(sum(` + cost + `) FILTER(WHERE created_at >= $1),0), COALESCE(sum(actual_cost) FILTER(WHERE created_at >= $1),0)`
	windows := []int{5, 15, 60}
	args := []any{timezone.StartOfDay(at)}
	for _, minutes := range windows {
		args = append(args, at.Add(-time.Duration(minutes)*time.Minute))
		query += fmt.Sprintf(window, "$"+strconv.Itoa(len(args)))
	}
	rows, err := s.db.QueryContext(ctx, query+` FROM usage_logs WHERE created_at>=LEAST($1::timestamptz,$4::timestamptz) GROUP BY GROUPING SETS ((account_id),(group_id))`, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var account int
		var id int64
		var c, revenue float64
		targets := []any{&account, &id, &c, &revenue}
		metrics := make([]OperationsMetric, len(windows))
		for i := range metrics {
			m := &metrics[i]
			targets = append(targets, &m.Requests, &m.Cost, &m.Cache, &m.TTFT, &m.TPS, &m.Generation)
		}
		if err = rows.Scan(targets...); err != nil {
			return err
		}
		r := groups[id]
		if account == 1 {
			r = accounts[id]
		}
		if r != nil {
			r.Cost = c
			r.Revenue = revenue
			for i, w := range windows {
				r.Metrics[w] = metrics[i]
			}
		}
	}
	return rows.Err()
}

type BalanceRunway struct {
	Minutes *float64 `json:"minutes"`
	Spent   float64  `json:"spent"`
	Samples int      `json:"samples"`
}

func (s *OperationsService) Runway(ctx context.Context, id int64) (BalanceRunway, error) {
	var balance float64
	var result BalanceRunway
	err := s.db.QueryRowContext(ctx, `SELECT balance,spent,samples FROM users CROSS JOIN
 (SELECT coalesce(sum(actual_cost),0) AS spent,count(*) AS samples FROM usage_logs
 WHERE user_id=$1 AND billing_type=0 AND created_at>=now()-interval '1 hour' AND actual_cost>0) costs
 WHERE id=$1 AND deleted_at IS NULL`, id).Scan(&balance, &result.Spent, &result.Samples)
	if err == nil && result.Samples >= 3 && result.Spent > 0 {
		v := math.Max(0, balance) * 60 / result.Spent
		result.Minutes = &v
	}
	return result, err
}

func (s *UpstreamBillingProbeService) sampleAsset(ctx context.Context, a *Account, b *UpstreamBalanceSnapshot, rate *float64) error {
	if s.db == nil || b == nil || b.Status != "ok" || b.Amount == nil || b.QueriedAt.IsZero() {
		return nil
	}
	if rate == nil {
		rate = a.RateMultiplier
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO upstream_asset_samples(account_id,bucket,amount,unit,rate)
 VALUES ($1,date_trunc('hour',$2::timestamptz),$3,$4,$5) ON CONFLICT(account_id,bucket) DO UPDATE SET amount=excluded.amount,unit=excluded.unit,rate=excluded.rate`, a.ID, b.QueriedAt, *b.Amount, b.Unit, rate)
	return err
}
