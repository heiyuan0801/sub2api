package service

import (
	"context"
	"log/slog"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

var (
	ErrAnnualOffline  = infraerrors.NotFound("ANNUAL_OFFLINE", "年度报告暂未开放或分享已撤回")
	ErrAnnualConfig   = infraerrors.BadRequest("ANNUAL_CONFIG", "请检查年份、时间、页面、称号和奖励预算")
	ErrAnnualConflict = infraerrors.Conflict("ANNUAL_CHANGED", "配置已更新，请刷新后重试")
	ErrAnnualReward   = infraerrors.Conflict("ANNUAL_REWARD", "未达到领取条件、已领取或预算已用完")
)

type AnnualRule struct {
	Metric  string `json:"metric"`
	Minimum int64  `json:"minimum"`
	Name    string `json:"name"`
	Icon    string `json:"icon"`
}
type AnnualConfig struct {
	Revision    int64        `json:"revision"`
	Year        int          `json:"year"`
	Enabled     bool         `json:"enabled"`
	Archive     bool         `json:"archive"`
	Entry       bool         `json:"entry"`
	Notify      bool         `json:"notify"`
	Costs       bool         `json:"costs"`
	Rank        bool         `json:"rank"`
	Sharing     bool         `json:"sharing"`
	Opens       time.Time    `json:"opens"`
	Closes      time.Time    `json:"closes"`
	Theme       string       `json:"theme"`
	Headline    string       `json:"headline"`
	Ending      string       `json:"ending"`
	Music       string       `json:"music"`
	Background  string       `json:"background"`
	Pages       []string     `json:"pages"`
	Rules       []AnnualRule `json:"rules"`
	ActiveDays  int          `json:"active_days"`
	ViewCents   int64        `json:"view_cents"`
	PosterCents int64        `json:"poster_cents"`
	ActiveCents int64        `json:"active_cents"`
	Budget      int64        `json:"budget"`
}

var AnnualPages = []string{"calls", "tokens", "models", "days", "hours", "media", "speed", "wallet", "friends"}

func DefaultAnnualConfig() AnnualConfig {
	return AnnualConfig{Year: 2026, Entry: true, Costs: true, Rank: true, Sharing: true,
		Opens: time.Date(2026, 12, 25, 0, 0, 0, 0, FestivalZone), Closes: time.Date(2027, 3, 1, 0, 0, 0, 0, FestivalZone),
		Theme: "midnight", Headline: "我的 AI 足迹", Ending: "下一次灵感，我们继续一起。", Pages: slices.Clone(AnnualPages), ActiveDays: 30,
		Rules: []AnnualRule{
			{"days", 300, "年度传奇", "✦"},
			{"videos", 5, "光影导演", "◉"},
			{"images", 50, "灵感艺术家", "✺"},
			{"invited", 5, "分享达人", "✧"},
			{"night", 40, "深夜探索者", "☾"},
			{"tokens", 100000000, "Token 大户", "⚡"},
			{"models", 12, "模型探索家", "✷"},
			{"cache", 80, "缓存大师", "◇"},
			{"loyal", 90, "专一主义者", "♥"},
			{"streak", 30, "全勤达人", "☀"},
			{"draws", 10, "幸运锦鲤", "✿"},
		}}
}

func (c AnnualConfig) Validate() error {
	if c.Year < 2026 || c.Year > 2100 ||
		c.Opens.IsZero() || !c.Closes.After(c.Opens) || c.Opens.In(FestivalZone).Year() < c.Year ||
		!slices.Contains([]string{"midnight", "aurora", "sunset"}, c.Theme) || strings.TrimSpace(c.Headline) == "" ||
		utf8.RuneCountInString(c.Headline) > 28 || utf8.RuneCountInString(c.Ending) > 90 ||
		len(c.Rules) > 20 || len(c.Pages) == 0 || c.ActiveDays < 1 || c.ActiveDays > 366 ||
		c.Budget < 0 || c.Budget > 100000000 || c.Enabled && !c.Archive {
		return ErrAnnualConfig
	}
	for _, s := range []string{c.Background, c.Music} {
		if s != "" {
			u, err := url.Parse(s)
			if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || len(s) > 1500 {
				return ErrAnnualConfig
			}
		}
	}
	if c.PosterCents > 0 && !c.Sharing {
		return ErrAnnualConfig
	}
	for _, n := range []int64{c.ViewCents, c.PosterCents, c.ActiveCents} {
		if n < 0 || n > 10000 || n > c.Budget {
			return ErrAnnualConfig
		}
	}
	for i, p := range c.Pages {
		if !slices.Contains(AnnualPages, p) || slices.Contains(c.Pages[:i], p) {
			return ErrAnnualConfig
		}
	}
	for _, r := range c.Rules {
		if !slices.Contains([]string{"days", "videos", "images", "invited", "night", "tokens", "models", "cache", "loyal", "streak", "draws", "requests"}, r.Metric) ||
			r.Minimum < 1 || strings.TrimSpace(r.Name) == "" || utf8.RuneCountInString(r.Name) > 16 || utf8.RuneCountInString(r.Icon) > 5 ||
			slices.Contains([]string{"night", "cache", "loyal"}, r.Metric) && r.Minimum > 100 {
			return ErrAnnualConfig
		}
	}
	return nil
}

func (c AnnualConfig) Open(now time.Time) bool {
	return c.Enabled && !now.Before(c.Opens) && now.Before(c.Closes)
}

func (c AnnualConfig) Bounds() (time.Time, time.Time) {
	a := time.Date(c.Year, 1, 1, 0, 0, 0, 0, FestivalZone)
	return a, a.AddDate(1, 0, 0)
}

type AnnualAdmin struct {
	Config   AnnualConfig `json:"config"`
	Days     int          `json:"days"`
	Pending  int          `json:"pending"`
	Visitors int          `json:"visitors"`
	Views    int          `json:"views"`
	Finished int          `json:"finished"`
	Shares   int          `json:"shares"`
	Signups  int          `json:"signups"`
	Paid     int64        `json:"paid"`
	Notified bool         `json:"notified"`
}
type AnnualModel struct {
	Name  string `json:"name"`
	Count int64  `json:"count"`
}

// This contract is also the entire public projection. Never embed private account data here.
type AnnualPoster struct {
	Year       int    `json:"year"`
	Title      string `json:"title"`
	Icon       string `json:"icon"`
	Days       int    `json:"days"`
	Requests   int64  `json:"requests"`
	Tokens     int64  `json:"tokens"`
	Models     int    `json:"models"`
	From       string `json:"from"`
	Until      string `json:"until"`
	Coverage   int    `json:"coverage"`
	ActiveFrom string `json:"active_from"`
}
type AnnualWallet struct {
	Balance      float64 `json:"balance"`
	Subscription float64 `json:"subscription"`
	Credit       float64 `json:"credit"`
	Refund       float64 `json:"refund"`
	Bonus        float64 `json:"bonus"`
	Affiliate    float64 `json:"affiliate"`
	Prize        int64   `json:"prize"`
}
type AnnualStory struct {
	AnnualPoster
	Joined     string           `json:"joined"`
	Together   int              `json:"together"`
	First      string           `json:"first"`
	FirstModel string           `json:"first_model"`
	AsOf       string           `json:"as_of"`
	Pending    int              `json:"pending"`
	Daily      map[string]int64 `json:"daily"`
	Active     []string         `json:"active"`
	Hourly     [24]int64        `json:"hourly"`
	Top        []AnnualModel    `json:"top"`
	Streak     int              `json:"streak"`
	Input      int64            `json:"input"`
	Output     int64            `json:"output"`
	Read       int64            `json:"read"`
	Write      int64            `json:"write"`
	Images     int64            `json:"images"`
	Videos     int64            `json:"videos"`
	Measured   int64            `json:"measured"`
	Playback   int64            `json:"playback"`
	Resolution string           `json:"resolution"`
	TTFT       float64          `json:"ttft"`
	TPS        float64          `json:"tps"`
	Cache      float64          `json:"cache"`
	Percentile *int             `json:"percentile,omitempty"`
	Cohort     int              `json:"cohort"`
	Invited    int              `json:"invited"`
	Draws      int              `json:"draws"`
	Checkins   int              `json:"checkins"`
	Festivals  int              `json:"festivals"`
	Wallet     *AnnualWallet    `json:"wallet,omitempty"`
	Claimed    []string         `json:"claimed"`
	ShareID    string           `json:"share_id"`
}

func (v *AnnualStory) Finish(c AnnualConfig, models map[string]int64) {
	v.Days = len(v.Active)
	if v.Days > 0 {
		v.ActiveFrom = v.Active[0]
	}
	v.Models = len(models)
	v.Tokens = v.Input + v.Output + v.Read + v.Write
	for k, n := range models {
		v.Top = append(v.Top, AnnualModel{k, n})
	}
	sort.Slice(v.Top, func(i, j int) bool {
		if v.Top[i].Count == v.Top[j].Count {
			return v.Top[i].Name < v.Top[j].Name
		}
		return v.Top[i].Count > v.Top[j].Count
	})
	if len(v.Top) > 5 {
		v.Top = v.Top[:5]
	}
	var prev time.Time
	streak := 0
	for _, day := range v.Active {
		d, _ := time.Parse(time.DateOnly, day)
		if d.Sub(prev) == 24*time.Hour {
			streak++
		} else {
			streak = 1
		}
		v.Streak = max(v.Streak, streak)
		prev = d
	}
	m := map[string]int64{"requests": v.Requests, "days": int64(v.Days), "tokens": v.Tokens, "videos": v.Videos, "images": v.Images, "invited": int64(v.Invited), "draws": int64(v.Draws), "models": int64(v.Models), "streak": int64(v.Streak), "cache": int64(v.Cache)}
	if v.Requests > 0 {
		if len(v.Top) > 0 {
			m["loyal"] = v.Top[0].Count * 100 / v.Requests
		}
		for _, n := range v.Hourly[:6] {
			m["night"] += n
		}
		m["night"] = 100 * m["night"] / v.Requests
	}
	v.Title = "灵感新星"
	v.Icon = "✦"
	for _, r := range c.Rules {
		if m[r.Metric] >= r.Minimum {
			v.Title = r.Name
			v.Icon = r.Icon
			break
		}
	}
}

type AnnualOperations interface {
	AnnualSettings(context.Context) (AnnualConfig, error)
	AnnualManage(context.Context) (AnnualAdmin, error)
	AnnualSave(context.Context, AnnualConfig, int64, bool) error
	AnnualTick(context.Context) (bool, error)
	AnnualRead(context.Context, int64, bool) (*AnnualStory, error)
	AnnualPublic(context.Context, string) (AnnualPoster, error)
	AnnualAction(context.Context, int64, int, string) (string, error)
}

func (s *RewardActivityService) Annual() AnnualOperations { return s.repo }
func (s *RewardActivityService) ApplyAnnualAction(ctx context.Context, id int64, year int, kind string) (string, error) {
	v, err := s.repo.AnnualAction(ctx, id, year, kind)
	if err == nil && slices.Contains([]string{"view", "poster", "active"}, kind) {
		s.invalidateRewardBalance(ctx, id)
	}
	return v, err
}

func (s *RewardActivityService) StartAnnualWorker() func() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			run, stop := context.WithTimeout(ctx, 40*time.Second)
			pending, err := s.repo.AnnualTick(run)
			stop()
			delay := time.Minute
			if err != nil && ctx.Err() == nil {
				slog.Warn("annual report archive", "error", err)
			} else if pending {
				delay = time.Second
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}
		}
	}()
	return func() { cancel(); <-done }
}
