package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
)

type annualDay struct {
	Input, Output, Read, Write, Hits, Base                                 int64
	Wallet, Subscription                                                   float64
	Images, Videos, Playback, Measured, Timed, Latency, Generated, Elapsed int64
	Resolution, Name                                                       string
	First                                                                  time.Time
	Models                                                                 map[string]int64
	Hours                                                                  map[int]int64
}

func annualDetails(ctx context.Context, q rewardActivityQuerier, c service.AnnualConfig, id int64) (*service.AnnualStory, error) {
	a, b := c.Bounds()
	lo, hi := a.Format(time.DateOnly), b.Format(time.DateOnly)
	v := &service.AnnualStory{Daily: map[string]int64{}, Cache: -1}
	v.Year = c.Year
	var joined time.Time
	err := q.QueryRowContext(ctx, `SELECT created_at,(SELECT count(*) FROM annual_report_queue pending
 WHERE NOT EXISTS (SELECT FROM annual_report_dates d WHERE d.day=pending.day))
 FROM users WHERE id=$1 AND deleted_at IS NULL`, id).Scan(&joined, &v.Pending)
	if err != nil {
		return nil, err
	}
	end := time.Now().In(service.FestivalZone)
	if end.After(b) {
		end = b.AddDate(0, 0, -1)
	}
	v.Joined = joined.In(service.FestivalZone).Format(time.DateOnly)
	start, _ := time.ParseInLocation(time.DateOnly, v.Joined, service.FestivalZone)
	v.Together = max(0, int(end.Sub(start).Hours()/24)+1)
	err = q.QueryRowContext(ctx, `SELECT count(*),coalesce(min(day)::text,''),coalesce(max(day)::text,''),
 coalesce(to_char(max(archived_at) AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI'),'')
 FROM annual_report_dates WHERE day>=$1 AND day<$2 AND samples>0`, lo, hi).Scan(&v.Coverage, &v.From, &v.Until, &v.AsOf)
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, `SELECT day::text,requests,metrics FROM annual_report_daily
 WHERE user_id=$1 AND day>=$2 AND day<$3 ORDER BY day`, id, lo, hi)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var hits, base, timed, latency, generated, elapsed int64
	models := map[string]int64{}
	var wallet service.AnnualWallet
	for rows.Next() {
		var day string
		var count int64
		var raw []byte
		if err = rows.Scan(&day, &count, &raw); err != nil {
			return nil, err
		}
		var d annualDay
		if err = json.Unmarshal(raw, &d); err != nil {
			return nil, err
		}
		if v.First == "" {
			v.First = d.First.In(service.FestivalZone).Format("2006-01-02 15:04")
			v.FirstModel = d.Name
		}
		v.Requests += count
		v.Daily[day] = count
		for k, n := range d.Models {
			models[k] += n
		}
		for h, n := range d.Hours {
			if h >= 0 && h < 24 {
				v.Hourly[h] += n
			}
		}
		v.Input += d.Input
		v.Output += d.Output
		v.Read += d.Read
		v.Write += d.Write
		v.Images += d.Images
		v.Videos += d.Videos
		v.Playback += d.Playback
		v.Measured += d.Measured
		if d.Resolution != "" {
			v.Resolution = d.Resolution
		}
		hits += d.Hits
		base += d.Base
		timed += d.Timed
		latency += d.Latency
		generated += d.Generated
		elapsed += d.Elapsed
		wallet.Balance += d.Wallet
		wallet.Subscription += d.Subscription
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if timed > 0 {
		v.TTFT = float64(latency) / float64(timed)
	}
	if elapsed > 0 {
		v.TPS = float64(generated) * 1000 / float64(elapsed)
	}
	if base > 0 {
		v.Cache = float64(hits) * 100 / float64(base)
	}
	days, err := q.QueryContext(ctx, `SELECT day::text FROM (
 SELECT day FROM annual_report_daily WHERE user_id=$1 AND day>=$2 AND day<$3
 UNION SELECT bucket_date FROM usage_dashboard_daily_users WHERE user_id=$1 AND bucket_date>=$2 AND bucket_date<$3
 ) d ORDER BY day`, id, lo, hi)
	if err != nil {
		return nil, err
	}
	defer func() { _ = days.Close() }()
	for days.Next() {
		var day string
		if err = days.Scan(&day); err != nil {
			return nil, err
		}
		v.Active = append(v.Active, day)
	}
	if err = days.Err(); err != nil {
		return nil, err
	}
	if c.Rank && v.Pending == 0 && v.Requests > 0 {
		var pct int
		err = q.QueryRowContext(ctx, `SELECT cohort,pct FROM annual_report_ranks WHERE report_year=$1 AND user_id=$2`, c.Year, id).Scan(&v.Cohort, &pct)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if v.Cohort >= 10 {
			v.Percentile = &pct
		}
	}
	if err = q.QueryRowContext(ctx, `SELECT
 (SELECT count(*) FROM user_affiliates af JOIN users u ON af.user_id=u.id WHERE af.inviter_id=$1 AND u.created_at>=$2 AND u.created_at<$3),
 (SELECT coalesce(sum(amount),0) FROM user_affiliate_ledger WHERE user_id=$1 AND action='accrue' AND created_at>=$2 AND created_at<$3),
 (SELECT count(DISTINCT campaign_key) FROM festival_grants WHERE (user_id=$1 OR friend_id=$1) AND grant_day>=$4 AND grant_day<$5),
 count(*) FILTER(WHERE kind='wheel'),count(DISTINCT activity_day) FILTER(WHERE kind='check_in'),
 coalesce(max(reward_cents) FILTER(WHERE kind='wheel'),0)
 FROM reward_activity_claims WHERE user_id=$1 AND activity_day>=$4 AND activity_day<$5`, id, a, b, lo, hi).Scan(&v.Invited, &wallet.Affiliate, &v.Festivals, &v.Draws, &v.Checkins, &wallet.Prize); err != nil {
		return nil, err
	}
	if c.Costs {
		err = q.QueryRowContext(ctx, `SELECT coalesce(sum(amount),0),coalesce(sum(bonus_amount),0),
 coalesce(sum(CASE WHEN status='REFUNDED' THEN amount WHEN status='PARTIALLY_REFUNDED' THEN refund_amount ELSE 0 END),0)
 FROM payment_orders WHERE user_id=$1 AND order_type='balance' AND paid_at>=$2 AND paid_at<$3
 AND status IN ('COMPLETED','PARTIALLY_REFUNDED','REFUNDED')`, id, a, b).Scan(&wallet.Credit, &wallet.Bonus, &wallet.Refund)
		if err != nil {
			return nil, err
		}
		v.Wallet = &wallet
	}
	v.Finish(c, models)
	return v, nil
}
func (r *rewardActivityRepository) AnnualRead(ctx context.Context, id int64, preview bool) (*service.AnnualStory, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	c, err := annualSettings(ctx, tx, false)
	if err != nil {
		return nil, err
	}
	if !preview && !c.Open(time.Now()) {
		return nil, service.ErrAnnualOffline
	}
	v, err := annualDetails(ctx, tx, c, id)
	if err != nil {
		return nil, err
	}
	if !preview {
		err = tx.QueryRowContext(ctx, `INSERT INTO annual_report_visits(report_year,user_id) VALUES($1,$2)
 ON CONFLICT(report_year,user_id) DO UPDATE SET visits=annual_report_visits.visits+1 RETURNING coalesce(share_id::text,'')`, c.Year, id).Scan(&v.ShareID)
		if err != nil {
			return nil, err
		}
		if !c.Sharing {
			v.ShareID = ""
		}
		var raw []byte
		if err = tx.QueryRowContext(ctx, `SELECT coalesce(json_agg(kind),'[]') FROM annual_report_claims WHERE report_year=$1 AND user_id=$2`, c.Year, id).Scan(&raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &v.Claimed); err != nil {
			return nil, err
		}
	}
	return v, tx.Commit()
}
func (r *rewardActivityRepository) AnnualPublic(ctx context.Context, token string) (v service.AnnualPoster, err error) {
	key, e := uuid.Parse(token)
	if e != nil {
		return v, service.ErrAnnualOffline
	}
	c, e := r.AnnualSettings(ctx)
	if e != nil {
		return v, e
	}
	if !c.Open(time.Now()) || !c.Sharing {
		return v, service.ErrAnnualOffline
	}
	var raw []byte
	err = r.db.QueryRowContext(ctx, `SELECT poster FROM annual_report_visits v JOIN users u ON u.id=v.user_id WHERE share_id=$1 AND report_year=$2 AND u.deleted_at IS NULL`, key, c.Year).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return v, service.ErrAnnualOffline
	}
	if err == nil {
		err = json.Unmarshal(raw, &v)
	}
	return
}

func (r *rewardActivityRepository) AnnualAction(ctx context.Context, id int64, year int, kind string) (string, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()
	if kind == "revoke" {
		_, err = tx.ExecContext(ctx, `UPDATE annual_report_visits SET share_id=NULL,poster=NULL WHERE user_id=$1 AND report_year=$2`, id, year)
		if err != nil {
			return "", err
		}
		return "", tx.Commit()
	}
	c, err := annualSettings(ctx, tx, false)
	if err != nil {
		return "", err
	}
	if c.Year != year || !c.Open(time.Now()) {
		return "", service.ErrAnnualOffline
	}
	var completed, shared bool
	err = tx.QueryRowContext(ctx, `SELECT completed_at IS NOT NULL,shared_at IS NOT NULL FROM annual_report_visits
 WHERE user_id=$1 AND report_year=$2 FOR UPDATE`, id, year).Scan(&completed, &shared)
	if errors.Is(err, sql.ErrNoRows) {
		return "", service.ErrAnnualReward
	}
	if err != nil {
		return "", err
	}
	if kind == "finish" {
		_, err = tx.ExecContext(ctx, `UPDATE annual_report_visits SET completed_at=coalesce(completed_at,now()) WHERE user_id=$1 AND report_year=$2`, id, year)
		if err != nil {
			return "", err
		}
		return "", tx.Commit()
	}
	if !completed {
		return "", service.ErrAnnualReward
	}
	if kind == "share" && c.Sharing {
		v, e := annualDetails(ctx, tx, c, id)
		if e != nil {
			return "", e
		}
		if v.Pending > 0 {
			return "", service.ErrAnnualReward
		}
		raw, e := json.Marshal(v.AnnualPoster)
		if e != nil {
			return "", e
		}
		var key string
		err = tx.QueryRowContext(ctx, `UPDATE annual_report_visits SET shared_at=coalesce(shared_at,now()),share_id=coalesce(share_id,$3),poster=$4
 WHERE user_id=$1 AND report_year=$2 RETURNING share_id::text`, id, year, uuid.New(), raw).Scan(&key)
		if err != nil {
			return "", err
		}
		return key, tx.Commit()
	}
	// Take the settings lock only for payouts. All nodes share a single ledger and budget.
	c, err = annualSettings(ctx, tx, true)
	if err != nil {
		return "", err
	}
	if c.Year != year || !c.Open(time.Now()) {
		return "", service.ErrAnnualOffline
	}
	cents := map[string]int64{"view": c.ViewCents, "poster": c.PosterCents, "active": c.ActiveCents}[kind]
	if cents <= 0 || kind == "poster" && (!shared || !c.Sharing) {
		return "", service.ErrAnnualReward
	}
	var active, used int64
	err = tx.QueryRowContext(ctx, `SELECT
 (SELECT count(*) FROM (SELECT day FROM annual_report_daily WHERE user_id=$1 AND day>=make_date($2,1,1) AND day<make_date($2+1,1,1)
 UNION SELECT bucket_date FROM usage_dashboard_daily_users WHERE user_id=$1 AND bucket_date>=make_date($2,1,1) AND bucket_date<make_date($2+1,1,1)) days),
 (SELECT coalesce(sum(cents),0) FROM annual_report_claims WHERE report_year=$2)`, id, year).Scan(&active, &used)
	if err != nil {
		return "", err
	}
	if active < 1 || kind == "active" && active < int64(c.ActiveDays) || used+cents > c.Budget {
		return "", service.ErrAnnualReward
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO annual_report_claims(report_year,user_id,kind,cents) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, year, id, kind, cents)
	if err != nil {
		return "", err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return "", service.ErrAnnualReward
	}
	result, err = tx.ExecContext(ctx, `UPDATE users SET balance=balance+$2::numeric/100,updated_at=now() WHERE id=$1 AND deleted_at IS NULL AND status='active'`, id, cents)
	if err != nil {
		return "", err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return "", service.ErrAnnualReward
	}
	return "", tx.Commit()
}
