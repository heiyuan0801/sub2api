package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

func annualSettings(ctx context.Context, q rewardActivityQuerier, lock bool) (service.AnnualConfig, error) {
	query := "SELECT config FROM annual_report_settings WHERE id=1"
	if lock {
		query += " FOR UPDATE"
	}
	var b []byte
	err := q.QueryRowContext(ctx, query).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return service.DefaultAnnualConfig(), nil
	}
	var c service.AnnualConfig
	if err == nil {
		err = json.Unmarshal(b, &c)
	}
	return c, err
}
func (r *rewardActivityRepository) AnnualSettings(ctx context.Context) (service.AnnualConfig, error) {
	return annualSettings(ctx, r.db, false)
}
func (r *rewardActivityRepository) AnnualManage(ctx context.Context) (v service.AnnualAdmin, err error) {
	v.Config, err = r.AnnualSettings(ctx)
	if err != nil {
		return
	}
	a, b := v.Config.Bounds()
	err = r.db.QueryRowContext(ctx, `SELECT
 (SELECT count(*) FROM annual_report_dates WHERE day>=$1::date AND day<$2::date AND samples>0),
 (SELECT count(*) FROM annual_report_queue),
 count(*),coalesce(sum(visits),0),count(completed_at),count(shared_at),
 (SELECT count(*) FROM user_registration_attributions WHERE utm_source='annual_report' AND utm_campaign=($3::int)::text),
 (SELECT coalesce(sum(cents),0) FROM annual_report_claims WHERE report_year=$3),
 EXISTS(SELECT FROM annual_report_notices WHERE report_year=$3)
 FROM annual_report_visits WHERE report_year=$3`, a.Format(time.DateOnly), b.Format(time.DateOnly), v.Config.Year).Scan(&v.Days, &v.Pending, &v.Visitors, &v.Views, &v.Finished, &v.Shares, &v.Signups, &v.Paid, &v.Notified)
	return
}
func (r *rewardActivityRepository) AnnualSave(ctx context.Context, c service.AnnualConfig, admin int64, rebuild bool) error {
	if err := c.Validate(); err != nil {
		return err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// Serialize first-time creation too, when no row exists to lock yet.
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(2812026)"); err != nil {
		return err
	}
	old, err := annualSettings(ctx, tx, true)
	if err != nil {
		return err
	}
	if c.Revision != old.Revision {
		return service.ErrAnnualConflict
	}
	c.Revision++
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO annual_report_settings(id,config,revision,updated_by) VALUES (1,$1,$2,$3)
 ON CONFLICT (id) DO UPDATE SET config=excluded.config,revision=excluded.revision,updated_by=excluded.updated_by,updated_at=now()`, data, c.Revision, admin)
	if err != nil {
		return err
	}
	if c.Year != old.Year || !c.Archive {
		if _, err = tx.ExecContext(ctx, "DELETE FROM annual_report_queue"); err != nil {
			return err
		}
	}
	if c.Archive && (rebuild || !old.Archive || c.Year != old.Year || c.Rank && !old.Rank) {
		if err = queueAnnual(ctx, tx, c, true); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Generate only the dates still backed by raw samples. A refresh of the final
// two days picks up late writes. Old summary rows do not depend on retention.
func queueAnnual(ctx context.Context, tx *sql.Tx, c service.AnnualConfig, rebuild bool) error {
	a, b := c.Bounds()
	_, err := tx.ExecContext(ctx, `WITH bounds AS (
 SELECT (min(created_at) AT TIME ZONE 'Asia/Shanghai')::date AS first_day,
 (now() AT TIME ZONE 'Asia/Shanghai')::date AS today
 FROM usage_logs WHERE created_at>=$1 AND created_at<least($2,now()))
 INSERT INTO annual_report_queue(day)
 SELECT dt::date FROM bounds CROSS JOIN LATERAL generate_series(first_day::timestamp,least(today,$3::date-1)::timestamp,interval '1 day') dt
 LEFT JOIN annual_report_dates d ON d.day=dt::date
 WHERE $4 OR d.day IS NULL OR (dt::date>=today-1 AND d.archived_at<now()-interval '1 hour')
 ON CONFLICT DO NOTHING`, a, b, b.Format(time.DateOnly), rebuild)
	return err
}

func (r *rewardActivityRepository) AnnualTick(ctx context.Context) (bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	var ok bool
	if err = tx.QueryRowContext(ctx, "SELECT pg_try_advisory_xact_lock(2812026)").Scan(&ok); err != nil || !ok {
		return false, err
	}
	c, err := annualSettings(ctx, tx, false)
	if err != nil || !c.Archive {
		return false, err
	}
	var day string
	err = tx.QueryRowContext(ctx, `SELECT day::text FROM annual_report_queue ORDER BY day LIMIT 1`).Scan(&day)
	if errors.Is(err, sql.ErrNoRows) {
		if err = queueAnnual(ctx, tx, c, false); err != nil {
			return false, err
		}
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM annual_report_queue)`).Scan(&ok); err != nil {
			return false, err
		}
		if !ok && c.Notify && c.Open(time.Now()) {
			if err = annualNotice(ctx, tx, c); err != nil {
				return false, err
			}
		}
		return ok, tx.Commit()
	}
	if err != nil {
		return false, err
	}
	start, err := time.ParseInLocation(time.DateOnly, day, service.FestivalZone)
	if err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, archiveAnnualDay, start, start.AddDate(0, 0, 1), day); err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM annual_report_queue WHERE day=$1`, day); err != nil {
		return false, err
	}
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT FROM annual_report_queue)").Scan(&ok); err != nil {
		return false, err
	}
	if !ok && c.Rank {
		a, b := c.Bounds()
		_, err = tx.ExecContext(ctx, `INSERT INTO annual_report_ranks(report_year,user_id,cohort,pct)
 SELECT $1,user_id,count(*) OVER (),floor(100.0*(rank() OVER (ORDER BY sum(requests))-1)/greatest(1,count(*) OVER ()-1))
 FROM annual_report_daily WHERE day>=$2 AND day<$3 GROUP BY user_id
 ON CONFLICT(report_year,user_id) DO UPDATE SET cohort=excluded.cohort,pct=excluded.pct`, c.Year, a.Format(time.DateOnly), b.Format(time.DateOnly))
		if err != nil {
			return false, err
		}
	}
	return true, tx.Commit()
}
func annualNotice(ctx context.Context, tx *sql.Tx, c service.AnnualConfig) error {
	var exists bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT FROM annual_report_notices WHERE report_year=$1)", c.Year).Scan(&exists); err != nil || exists {
		return err
	}
	var id int64
	err := tx.QueryRowContext(ctx, `INSERT INTO announcements(title,content,status,notify_mode,targeting,starts_at,ends_at)
 VALUES($1,'属于你的年度 AI 足迹已生成。[打开年度报告](/annual-report)','active','silent',$2::jsonb,now(),$3) RETURNING id`, c.Headline+" · 年度报告", unpublishedLegacyTargeting, c.Closes).Scan(&id)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO announcement_publications(announcement_id,kind,audience,delivery_status,next_attempt_at)
 VALUES ($1,'activity','{"mode":"all"}','queued',now())`, id); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO annual_report_notices VALUES($1,$2)", c.Year, id)
	return err
}

// Keep only additive aggregates. Never archive prompts, request IDs, credentials,
// IPs, media URLs or upstream account names. Rebuilds cannot shrink a user-day.
const archiveAnnualDay = `WITH src AS MATERIALIZED (
 SELECT user_id, created_at, id, coalesce(nullif(requested_model,''),model) AS name,
 extract(hour from created_at AT TIME ZONE 'Asia/Shanghai')::int AS hr,
 input_tokens,output_tokens,cache_read_tokens,cache_creation_tokens,actual_cost,billing_type,
 image_count,video_count,video_metadata,first_token_ms,duration_ms,
 (coalesce(image_count,0)=0 AND video_count=0 AND coalesce(nullif(billing_mode,''),'token')='token') AS text_usage
 FROM usage_logs WHERE created_at >= $1 AND created_at < least($2,now()) AND request_type<>4
), models AS (
 SELECT user_id,jsonb_object_agg(name,n) AS counts FROM
 (SELECT user_id,name,count(*) n FROM src GROUP BY user_id,name) m GROUP BY user_id
), hours AS (
 SELECT user_id,jsonb_object_agg(hr,n) AS counts FROM
 (SELECT user_id,hr,count(*) n FROM src GROUP BY user_id,hr) h GROUP BY user_id
), firsts AS (
 SELECT DISTINCT ON(user_id) user_id,created_at,name FROM src ORDER BY user_id,created_at,id
), totals AS (
 SELECT user_id,count(*) AS n,jsonb_build_object(
 'input',sum(input_tokens),'output',sum(output_tokens),'read',sum(cache_read_tokens),'write',sum(cache_creation_tokens),
 'hits',sum(cache_read_tokens) FILTER(WHERE text_usage),
 'base',sum(input_tokens::bigint+cache_read_tokens+cache_creation_tokens) FILTER(WHERE text_usage),
 'wallet',sum(actual_cost) FILTER(WHERE billing_type=0),'subscription',sum(actual_cost) FILTER(WHERE billing_type=1),
 'images',sum(image_count) FILTER(WHERE video_count=0),'videos',sum(video_count),
 'playback',sum((video_metadata->>'duration_ms')::bigint) FILTER(WHERE video_count>0 AND video_metadata->>'duration_ms' ~ '^[0-9]{1,12}$'),
 'measured',count(*) FILTER(WHERE video_count>0 AND video_metadata->>'duration_ms' ~ '^[1-9][0-9]{0,11}$'),
 'resolution',max((video_metadata->>'width')||'×'||(video_metadata->>'height')) FILTER(WHERE video_count>0 AND video_metadata->>'width' ~ '^[1-9][0-9]{0,4}$' AND video_metadata->>'height' ~ '^[1-9][0-9]{0,4}$'),
 'latency',sum(first_token_ms) FILTER(WHERE first_token_ms>0 AND text_usage),
 'timed',count(*) FILTER(WHERE first_token_ms>0 AND text_usage),
 'generated',sum(output_tokens) FILTER(WHERE text_usage AND output_tokens>0 AND first_token_ms>0 AND duration_ms>first_token_ms),
 'elapsed',sum(duration_ms-first_token_ms) FILTER(WHERE text_usage AND output_tokens>0 AND first_token_ms>0 AND duration_ms>first_token_ms)
 ) AS metrics FROM src GROUP BY user_id
), saved AS (
 INSERT INTO annual_report_daily(user_id,day,requests,metrics)
 SELECT user_id,$3::date,n,metrics||jsonb_build_object('models',m.counts,'hours',h.counts,'first',f.created_at,'name',f.name)
 FROM totals JOIN models m USING(user_id) JOIN hours h USING(user_id) JOIN firsts f USING(user_id)
 ON CONFLICT(user_id,day) DO UPDATE SET requests=excluded.requests,metrics=excluded.metrics
 WHERE annual_report_daily.requests<=excluded.requests
)
INSERT INTO annual_report_dates(day,samples) SELECT $3::date,count(*) FROM src
ON CONFLICT(day) DO UPDATE SET samples=greatest(annual_report_dates.samples,excluded.samples),archived_at=now()`
