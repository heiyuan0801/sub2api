package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const FestivalSettingKey = "festival_campaign"

var festivalColor = regexp.MustCompile("^#[0-9a-fA-F]{6}$")
var festivalKeyPattern = regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,47}$")
var ErrFestivalChanged = infraerrors.Conflict("FESTIVAL_CHANGED", "活动已更新或已结束，请刷新页面")
var ErrFestivalBudget = infraerrors.Conflict("FESTIVAL_BUDGET", "活动剩余额度不足，本次未扣减领奖次数或创建订单")

type FestivalConfig struct {
	Paused     bool                  `json:"paused"`
	Archived   bool                  `json:"archived"`
	Ops        *FestivalOptions      `json:"ops"`
	Available  int64                 `json:"-"`
	Key        string                `json:"key"`
	Revision   string                `json:"revision"`
	Enabled    bool                  `json:"enabled"`
	Theme      string                `json:"theme"`
	Title      string                `json:"title"`
	Subtitle   string                `json:"subtitle"`
	StartsAt   time.Time             `json:"starts_at"`
	EndsAt     time.Time             `json:"ends_at"`
	DailyCents int64                 `json:"daily_cents"`
	TotalCents int64                 `json:"total_cents"`
	Activities RewardActivityConfig  `json:"activities"`
	Invite     bool                  `json:"invite"`
	Rewards    AffiliateFixedRewards `json:"rewards"`
	Recharge   bool                  `json:"recharge"`
	Tiers      []RechargeBonusTier   `json:"tiers"`
	Card       bool                  `json:"card"`
}
type FestivalEntry struct {
	Kind  string    `json:"kind"`
	Cents int64     `json:"cents"`
	Time  time.Time `json:"time"`
}
type FestivalStats struct {
	Today    int64           `json:"today"`
	Used     int64           `json:"used"`
	Reserved int64           `json:"reserved"`
	Earned   int64           `json:"earned"`
	Invited  int64           `json:"invited"`
	Entries  []FestivalEntry `json:"entries"`
	Winners  []FestivalEntry `json:"winners"`
}
type FestivalView struct {
	WarmupInvite     bool           `json:"warmup_invite"`
	Config           FestivalConfig `json:"config"`
	Stats            FestivalStats  `json:"stats"`
	Now              time.Time      `json:"now"`
	AffiliateEnabled bool           `json:"affiliate_enabled"`
	PaymentEnabled   bool           `json:"payment_enabled"`
	Exhausted        bool           `json:"exhausted"`
}

func ChristmasPreset() FestivalConfig {
	zone := time.FixedZone("CST", 8*3600)
	ops := DefaultFestivalOptions()
	ops.Reminders = defaultFestivalReminders(true)
	ops.PacketStart = "2026-12-24T20:00:00+08:00"
	ops.Days = []FestivalDay{{Date: "2026-12-25", Stars: 5, Prize: 4, Boost: 2, Budget: 50000}}
	ops.Ranking = []int64{1000, 500, 300}
	ops.Badge = "圣诞星收藏家"
	return FestivalConfig{Ops: ops, Key: "christmas-2026", Theme: "christmas", Title: "圣诞狂欢节", Subtitle: "拆礼盒、转好运，和好友一起分享圣诞惊喜",
		StartsAt: time.Date(2026, 12, 20, 0, 0, 0, 0, zone), EndsAt: time.Date(2026, 12, 29, 0, 0, 0, 0, zone),
		DailyCents: 50000, TotalCents: 300000,
		Activities: RewardActivityConfig{CheckIn: RewardCheckInConfig{Enabled: true, ThresholdCents: 200, MinRewardCents: 5, MaxRewardCents: 20},
			Wheel: RewardWheelConfig{Enabled: true, ThresholdCents: 500, DailyLimit: 3, Prizes: []RewardPrize{
				{Name: "圣诞糖果", RewardCents: 10, Weight: 7000}, {Name: "平安铃铛", RewardCents: 20, Weight: 2000},
				{Name: "惊喜袜子", RewardCents: 100, Weight: 900}, {Name: "圣诞礼盒", RewardCents: 500, Weight: 90}, {Name: "圣诞大奖", RewardCents: 2500, Weight: 10}}}},
		Invite: true, Rewards: AffiliateFixedRewards{Signup: AffiliateRewardPair{Inviter: 1, Invitee: 1}, Recharge: AffiliateRewardPair{Inviter: 1, Invitee: 1}, MinRecharge: 10},
		Recharge: true, Tiers: []RechargeBonusTier{{10, 5}, {30, 10}, {50, 15}, {100, 20}, {300, 25}}, Card: true}
}

func (c FestivalConfig) Active(now time.Time) bool {
	return c.Enabled && !c.Archived && !now.Before(c.StartsAt) && now.Before(c.EndsAt)
}
func (c *FestivalConfig) Validate() error {
	c.Title = strings.TrimSpace(c.Title)
	c.Subtitle = strings.TrimSpace(c.Subtitle)
	if !festivalKeyPattern.MatchString(c.Key) || (c.Theme != "christmas" && c.Theme != "celebration" && c.Theme != "newyear" && c.Theme != "spring" && c.Theme != "valentine" && c.Theme != "anniversary" && c.Theme != "double11" && c.Theme != "custom") || c.Title == "" || utf8.RuneCountInString(c.Title) > 24 || utf8.RuneCountInString(c.Subtitle) > 90 || strings.ContainsAny(c.Title+c.Subtitle, "\n\r<>") {
		return infraerrors.BadRequest("FESTIVAL_INVALID", "请检查活动标识、主题、名称和副标题")
	}
	if c.StartsAt.IsZero() || !c.EndsAt.After(c.StartsAt) || c.EndsAt.Sub(c.StartsAt) > 366*24*time.Hour {
		return infraerrors.BadRequest("FESTIVAL_TIME", "活动结束时间须晚于开始时间，周期不得超过 366 天")
	}
	if c.DailyCents <= 0 || c.TotalCents < c.DailyCents || c.TotalCents > 10000000000 {
		return infraerrors.BadRequest("FESTIVAL_LIMIT", "每日预算必须大于零且不超过总预算")
	}
	if err := c.Activities.Validate(); err != nil {
		return err
	}
	if err := c.Rewards.Validate(); err != nil {
		return err
	}
	if c.Activities.CheckIn.Enabled && c.Activities.CheckIn.MaxRewardCents > c.DailyCents {
		return infraerrors.BadRequest("FESTIVAL_LIMIT", "签到金额超出每日预算")
	}
	for _, p := range c.Activities.Wheel.Prizes {
		if c.Activities.Wheel.Enabled && (p.RewardCents > c.DailyCents || strings.TrimSpace(p.Name) == "") {
			return infraerrors.BadRequest("FESTIVAL_PRIZE", "请填写奖项名称，金额不得超过每日预算")
		}
	}
	if c.Invite && (c.SignupCostCents() > c.DailyCents || festivalCents(c.Rewards.Recharge.Inviter+c.Rewards.Recharge.Invitee) > c.DailyCents) {
		return infraerrors.BadRequest("FESTIVAL_LIMIT", "双方奖励合计超出每日预算")
	}
	tiers, err := NormalizeRechargeBonusTiers(c.Tiers)
	if err != nil {
		return infraerrors.BadRequest("FESTIVAL_TIERS", "请检查充值档位，金额不得重复，比例和金额最多两位小数")
	}
	if c.Recharge && len(tiers) == 0 {
		return infraerrors.BadRequest("FESTIVAL_TIERS", "请配置至少一个充值档位")
	}
	c.Tiers = tiers
	return c.CheckOptions()
}

func loadFestival(ctx context.Context, repo SettingRepository) (*FestivalConfig, error) {
	return loadFestivalFor(ctx, repo, false)
}

func loadFestivalFor(ctx context.Context, repo SettingRepository, signup bool) (*FestivalConfig, error) {
	if repo == nil {
		return nil, nil
	}
	raw, err := repo.GetValue(ctx, FestivalSettingKey)
	if errors.Is(err, ErrSettingNotFound) {
		return nil, nil
	}
	if err != nil || raw == "" {
		return nil, err
	}
	all, err := ReadFestivals(raw)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	c := PickFestival(all, "", now)
	if c == nil || (!c.Active(now) && !(signup && c.WarmupSignup(now))) {
		return nil, nil
	}
	return c, nil
}

// Keep admin settings and all ordinary order quotes intact outside the window.
func (s *PaymentConfigService) GetCheckoutConfig(ctx context.Context) (*PaymentConfig, error) {
	cfg, err := s.GetPaymentConfig(ctx)
	if err != nil {
		return nil, err
	}
	c, err := loadFestival(ctx, s.settingRepo)
	if err != nil {
		return nil, err
	}
	if c != nil && c.Recharge {
		available, err := c.PaymentAvailable(ctx, s)
		if err != nil {
			return nil, err
		}
		if !available {
			return cfg, nil
		}
		cfg.festival = c
		cfg.FirstRechargeBonusEnabled = false
		cfg.RechargeBonusMode = RechargeBonusModeBonus
		cfg.RechargeBonusTiers = c.Tiers
		cfg.RechargeBonusNotice = "节日充值赠金按下单时档位锁定，活动预算有限，以下单结果为准。"
	}
	return cfg, nil
}

func festivalCents(v float64) int64 { return int64(math.Round(v * 100)) }

type FestivalGrant struct {
	Kind, Source                           string
	UserID, FriendID, Amount, FriendAmount int64
	OrderID                                *int64
}
type festivalExecer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

// A settings row lock serializes admission across all nodes. The next statement
// gets a fresh READ COMMITTED snapshot. Payment quotes reserve their entire
// subsidy at order creation, including late settlements. No mutable counters.
func (c *FestivalConfig) Reserve(ctx context.Context, tx festivalExecer, g FestivalGrant) error {
	if c == nil || g.Amount+g.FriendAmount <= 0 {
		return nil
	}
	if c.Paused {
		return ErrFestivalPaused
	}
	if _, err := tx.ExecContext(ctx, "SELECT id FROM settings WHERE key=$1 FOR UPDATE", FestivalSettingKey); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `
 INSERT INTO festival_grants(campaign_key,kind,source,user_id,friend_id,amount_cents,friend_cents,order_id)
 SELECT campaign_key,$3,$4,$5,NULLIF($6::bigint,0),$7,$8,$9 FROM festival_catalog
 WHERE campaign_key=$1 AND cfg->>'revision'=$2 AND cfg->>'paused' IS DISTINCT FROM 'true'
 AND (EXISTS(SELECT 1 FROM active_festival WHERE campaign_key=$1) OR
      ($3='signup' AND `+FestivalWarmupPredicate+`) OR
      ($3='ranking' AND cfg->>'enabled'='true' AND (cfg->>'ends_at')::timestamptz<=statement_timestamp()))
 AND (SELECT COALESCE(sum(cost),0) FROM festival_costs WHERE campaign_key=$1)+$10 <= (cfg->>'total_cents')::bigint
 AND (SELECT COALESCE(sum(cost),0) FROM festival_costs WHERE campaign_key=$1
 AND grant_day=(statement_timestamp() AT TIME ZONE 'Asia/Shanghai')::date)+$10 <= $11::bigint
 ON CONFLICT DO NOTHING`, c.Key, c.Revision, g.Kind, g.Source, g.UserID, g.FriendID, g.Amount, g.FriendAmount, g.OrderID, g.Amount+g.FriendAmount, c.Day(time.Now()).Budget)
	if err != nil {
		return fmt.Errorf("reserve festival reward: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrFestivalBudget
	}
	return nil
}

func (s *RewardActivityService) Festival(ctx context.Context, userID int64) (*FestivalView, error) {
	return s.repo.Festival(ctx, userID)
}
func (s *RewardActivityService) SaveFestival(ctx context.Context, c FestivalConfig) error {
	if err := c.Validate(); err != nil {
		return err
	}
	return s.repo.SaveFestival(ctx, c)
}

func (c *FestivalConfig) CampaignKey() string {
	if c == nil {
		return ""
	}
	return c.Key
}

type festivalRevisionKey struct{}

func WithFestivalRevision(ctx context.Context, revision string) context.Context {
	return context.WithValue(ctx, festivalRevisionKey{}, revision)
}
func ExpectedFestivalRevision(ctx context.Context) string {
	revision, _ := ctx.Value(festivalRevisionKey{}).(string)
	return revision
}
func (s *SettingService) festivalInvite(ctx context.Context) (*FestivalConfig, error) {
	if s == nil {
		return nil, nil
	}
	c, err := loadFestival(ctx, s.settingRepo)
	if err != nil || c == nil || !c.Invite {
		return nil, err
	}
	return c, nil
}
