package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"

	infra "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/gin-gonic/gin"
)

type ControlRequest struct {
	Account   int64   `json:"account_id"`
	Model     string  `json:"model"`
	Minutes   int     `json:"interval_minutes"`
	Fail      int     `json:"fail_limit"`
	Pass      int     `json:"pass_limit"`
	Isolate   bool    `json:"isolate"`
	Threshold float64 `json:"threshold"`
	Email     string  `json:"email"`
	Remove    bool    `json:"remove"`
}

func (s *OperationsService) Controls(ctx context.Context) (json.RawMessage, error) {
	var raw json.RawMessage
	err := s.db.QueryRowContext(ctx, `SELECT json_build_object(
 'quality',COALESCE((SELECT json_agg(q ORDER BY account_id,model) FROM ops_quality q),'[]'),
 'events',COALESCE((SELECT json_agg(e) FROM (SELECT * FROM ops_quality_events ORDER BY created_at DESC LIMIT 50)e),'[]'),
 'alerts',COALESCE((SELECT json_agg(a ORDER BY account_id) FROM ops_balance_alerts a),'[]'))`).Scan(&raw)
	return raw, err
}

var textProbeModel = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9./:_-]{0,128}$`)
var nonTextProbe = regexp.MustCompile(`(?i)image|dall-e|sora|video|tts|audio|realtime|voice|embed|whisper|veo|music|wanx|happywan|banana|moderation`)

func canProbeQuality(a *Account, m string) bool {
	if a == nil || a.IsBedrock() || a.IsVertexServiceAccount() || a.IsOpenAIAgentIdentity() || a.IsSyntheticUITest() || !textProbeModel.MatchString(m) || !a.isModelMappingSupported(m) || isOpenAIImageModel(a.GetMappedModel(m)) || shouldTestHappyWanVideo(a, m) || nonTextProbe.MatchString(m+" "+a.GetMappedModel(m)) {
		return false
	}
	return a.IsOpenAI() || a.Platform == PlatformAnthropic || a.RoutesProtocolByInbound() || a.IsGemini()
}
func (s *OperationsService) SetControl(ctx context.Context, kind string, r ControlRequest, repo AccountRepository) error {
	bad := infra.BadRequest("INVALID_CONTROL", "Check account, supported text model, interval and limits or USD threshold and email")
	if r.Account <= 0 {
		return bad
	}
	if kind == "alert" {
		if r.Remove {
			_, err := s.db.ExecContext(ctx, `DELETE FROM ops_balance_alerts WHERE account_id=$1`, r.Account)
			return err
		}
		addr, err := mail.ParseAddress(r.Email)
		if err != nil || addr.Address != r.Email || strings.ContainsAny(r.Email, "\r\n") || r.Threshold < 0.00000001 || r.Threshold > 1e10 {
			return bad
		}
		_, err = s.db.ExecContext(ctx, `INSERT INTO ops_balance_alerts(account_id,threshold,email) VALUES($1,$2,$3) ON CONFLICT(account_id) DO UPDATE SET threshold=excluded.threshold,email=excluded.email,low=false,pending=false,sampled_at=NULL,notified_at=NULL,next_attempt=now()`, r.Account, r.Threshold, r.Email)
		return err
	}
	if kind != "quality" || !textProbeModel.MatchString(r.Model) {
		return bad
	}
	if !r.Remove {
		if r.Minutes < 10 || r.Minutes > 1440 || r.Fail < 2 || r.Fail > 10 || r.Pass < 1 || r.Pass > 10 {
			return bad
		}
		a, err := repo.GetByID(ctx, r.Account)
		if err != nil {
			return err
		}
		if !canProbeQuality(a, r.Model) {
			return bad
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if r.Remove {
		_, err = tx.ExecContext(ctx, `DELETE FROM ops_quality WHERE account_id=$1 AND model=$2`, r.Account, r.Model)
	} else {
		_, err = tx.ExecContext(ctx, `INSERT INTO ops_quality(account_id,model,interval_minutes,fail_limit,pass_limit,isolate,revision) VALUES($1,$2,$3,$4,$5,$6,txid_current()) ON CONFLICT(account_id,model) DO UPDATE SET interval_minutes=excluded.interval_minutes,fail_limit=excluded.fail_limit,pass_limit=excluded.pass_limit,isolate=excluded.isolate,failures=0,successes=0,blocked=false,verdict='waiting',latency_ms=NULL,tested_at=NULL,due=now(),revision=excluded.revision`, r.Account, r.Model, r.Minutes, r.Fail, r.Pass, r.Isolate)
	}
	if err != nil {
		return err
	}
	if err = publishBlocks(ctx, tx, r.Account); err != nil {
		return err
	}
	return tx.Commit()
}
func publishBlocks(ctx context.Context, tx *sql.Tx, id int64) error {
	if _, err := tx.ExecContext(ctx, `SELECT id FROM accounts WHERE id=$1 FOR UPDATE`, id); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `WITH b AS (SELECT coalesce(jsonb_object_agg(model,true),'{}'::jsonb) AS value FROM ops_quality WHERE blocked AND account_id=$1)
 UPDATE accounts SET extra=jsonb_set(coalesce(extra,'{}'::jsonb),'{ops_quality_blocked}',b.value),updated_at=now() FROM b WHERE id=$1 AND coalesce(extra->'ops_quality_blocked','{}'::jsonb) IS DISTINCT FROM b.value`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO scheduler_outbox(event_type,account_id) VALUES ($1,$2)", SchedulerOutboxEventAccountChanged, id)
	return err
}
func (a *Account) qualityBlocked(model string) bool {
	if a == nil || a.Extra == nil {
		return false
	}
	m, _ := a.Extra["ops_quality_blocked"].(map[string]any)
	return m[strings.TrimSpace(model)] == true
}

type qualityJob struct {
	account, revision               int64
	model                           string
	fail, pass, failures, successes int
	isolate, blocked                bool
}

func (j *qualityJob) grade(verdict string) {
	switch verdict {
	case "pass":
		j.successes++
		j.failures = 0
		if j.successes >= j.pass {
			j.blocked = false
		}
	case "wrong":
		j.failures++
		j.successes = 0
		if j.isolate && j.failures >= j.fail {
			j.blocked = true
		}
	default:
		j.successes = 0
		j.failures = 0
	}
}
func qualityQuestion() (string, int) {
	a, b, c := 11+rand.IntN(84), 11+rand.IntN(84), 100+rand.IntN(900)
	return fmt.Sprintf("Compute (%d * %d) + %d. Return only the final integer using decimal digits.", a, b, c), a*b + c
}
func qualityVerdict(output string, answer int) string {
	v, e := strconv.Atoi(strings.TrimSpace(output))
	if e != nil {
		return "unknown"
	}
	if v == answer {
		return "pass"
	}
	return "wrong"
}

// Suppress ordinary account health mutations during quality-only checks.
// A provider error must not globally pause an otherwise usable account.
type qualityProbeRepo struct{ AccountRepository }

func (qualityProbeRepo) SetError(context.Context, int64, string) error            { return nil }
func (qualityProbeRepo) ClearError(context.Context, int64) error                  { return nil }
func (qualityProbeRepo) UpdateExtra(context.Context, int64, map[string]any) error { return nil }
func (qualityProbeRepo) SetRateLimited(context.Context, int64, time.Time) error   { return nil }
func (qualityProbeRepo) SetTempUnschedulable(context.Context, int64, time.Time, string) error {
	return nil
}

func (s *UpstreamBillingProbeService) qualityTest(ctx context.Context, j qualityJob) string {
	a, err := s.accountRepo.GetByID(ctx, j.account)
	if err != nil || !canProbeQuality(a, j.model) || !a.IsSchedulable() || a.isModelRateLimitedWithContext(ctx, j.model) {
		return "unknown"
	}
	prompt, want := qualityQuestion()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = (&http.Request{}).WithContext(ctx)
	c.Set(accountTestBackgroundKey, true)
	c.Set("ops_question", prompt)
	initAccountTestLogger(c, a.ID, j.model, AccountTestModeDefault)
	base := s.accountTestService
	tester := NewAccountTestService(qualityProbeRepo{base.accountRepo}, base.geminiTokenProvider, base.claudeTokenProvider, base.grokTokenProvider, base.antigravityGatewayService, base.httpUpstream, base.cfg, base.tlsFPProfileService)
	tester.settingService = base.settingService
	tester.pluginManager = base.pluginManager
	tester.openaiGatewayService = base.openaiGatewayService
	if a.RoutesProtocolByInbound() && a.IsAdaptiveAPIProtocol() {
		// A single question must produce exactly one answer, not one per supported protocol.
		err = tester.testCNProviderChatCompletionsConnection(c, a, j.model, prompt)
	} else {
		err = tester.testAccountConnectionForAccount(c, a, j.model, prompt, AccountTestModeDefault)
	}
	text, msg := parseTestSSEOutput(w.Body.String())
	if err != nil || msg != "" || ctx.Err() != nil || w.Code != 200 {
		return "unknown"
	}
	return qualityVerdict(text, want)
}
func (s *UpstreamBillingProbeService) claimQuality(ctx context.Context) (j qualityJob, err error) {
	err = s.db.QueryRowContext(ctx, `UPDATE ops_quality SET due=now()+interval_minutes*interval '1 minute',revision=txid_current()
 WHERE (account_id,model)=(SELECT q.account_id,q.model FROM ops_quality q JOIN accounts a ON q.account_id=a.id
 WHERE a.status='active' AND a.schedulable AND a.deleted_at IS NULL AND q.due<=now() ORDER BY q.due LIMIT 1 FOR UPDATE OF q SKIP LOCKED)
 RETURNING account_id,model,revision,fail_limit,pass_limit,failures,successes,isolate,blocked`).Scan(&j.account, &j.model, &j.revision, &j.fail, &j.pass, &j.failures, &j.successes, &j.isolate, &j.blocked)
	return
}
func (s *UpstreamBillingProbeService) recordQuality(ctx context.Context, j qualityJob, v string, ms int64) error {
	old := j.blocked
	j.grade(v)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `UPDATE ops_quality SET verdict=$4,failures=$5,successes=$6,blocked=$7,latency_ms=$8,tested_at=now(),revision=txid_current() WHERE account_id=$1 AND model=$2 AND revision=$3`, j.account, j.model, j.revision, v, j.failures, j.successes, j.blocked, ms)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return err
	}
	if old != j.blocked {
		if err = publishBlocks(ctx, tx, j.account); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO ops_quality_events(account_id,model,verdict,blocked,latency_ms) VALUES($1,$2,$3,$4,$5)`, j.account, j.model, v, j.blocked, ms); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *UpstreamBillingProbeService) runControls() {
	defer s.wg.Done()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.parentCtx.Done():
			return
		case <-ticker.C:
		}
		if err := s.controlCycle(s.parentCtx); err != nil && s.parentCtx.Err() == nil {
			slog.Warn("operations control cycle failed", "error", err)
		}
	}
}
func (s *UpstreamBillingProbeService) controlCycle(parent context.Context) error {
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	if err := s.sampleAlerts(ctx); err != nil {
		return err
	}
	if s.opsEmail != nil {
		if err := s.sendAlert(ctx); err != nil {
			slog.Warn("balance notification pending retry")
		}
	}
	j, err := s.claimQuality(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	test, stop := context.WithTimeout(parent, 45*time.Second)
	defer stop()
	start := time.Now()
	v := s.qualityTest(test, j)
	save, end := context.WithTimeout(parent, 5*time.Second)
	defer end()
	return s.recordQuality(save, j, v, time.Since(start).Milliseconds())
}
func (s *UpstreamBillingProbeService) sampleAlerts(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT a.id,a.extra->'upstream_billing_probe'->'balance' FROM ops_balance_alerts m JOIN accounts a ON a.id=m.account_id WHERE a.deleted_at IS NULL AND a.status='active' AND a.extra->'upstream_billing_probe'->'balance' IS NOT NULL`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	type sample struct {
		id int64
		b  UpstreamBalanceSnapshot
	}
	var samples []sample
	for rows.Next() {
		var v sample
		var raw []byte
		if err = rows.Scan(&v.id, &raw); err != nil {
			return err
		}
		if json.Unmarshal(raw, &v.b) != nil || v.b.Status != "ok" || v.b.Kind != "wallet" || v.b.Unit != "USD" || v.b.Amount == nil || time.Since(v.b.QueriedAt) > time.Hour || time.Until(v.b.QueriedAt) > time.Minute {
			continue
		}
		samples = append(samples, v)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for _, v := range samples {
		_, err = s.db.ExecContext(ctx, `UPDATE ops_balance_alerts SET sampled_at=$2,low=$3::numeric<threshold,
 pending=CASE WHEN low<>($3::numeric<threshold) THEN true ELSE pending END,
 next_attempt=CASE WHEN low<>($3::numeric<threshold) THEN now() ELSE next_attempt END
 WHERE account_id=$1 AND (sampled_at IS NULL OR sampled_at<$2)`, v.id, v.b.QueriedAt, *v.b.Amount)
		if err != nil {
			return err
		}
	}
	return nil
}
func (s *UpstreamBillingProbeService) sendAlert(ctx context.Context) error {
	var id int64
	var email string
	var threshold float64
	var low bool
	var lease time.Time
	err := s.db.QueryRowContext(ctx, `UPDATE ops_balance_alerts SET next_attempt=now()+interval '5 minutes'
 WHERE account_id=(SELECT account_id FROM ops_balance_alerts WHERE pending AND next_attempt<=now() AND sampled_at>now()-interval '1 hour' ORDER BY next_attempt LIMIT 1 FOR UPDATE SKIP LOCKED) RETURNING account_id,email,threshold,low,next_attempt`).Scan(&id, &email, &threshold, &low, &lease)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	state := "已恢复"
	if low {
		state = "低于阈值"
	}
	if err = s.opsEmail.SendEmail(ctx, email, "上游钱包余额"+state, fmt.Sprintf("上游账号 #%d 的美元钱包余额%s，提醒阈值为 $%g。请在上游资产中复核。", id, state, threshold)); err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE ops_balance_alerts SET pending=false,notified_at=now() WHERE account_id=$1 AND next_attempt=$2 AND low=$3 AND email=$4`, id, lease, low, email)
	return err
}
