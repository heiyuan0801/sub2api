package middleware

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"net/http"
	"strings"
	"sync"
	"time"
)

// This is deliberately node-local. Only primitive observations are copied.
// Readers never retain Gin contexts, headers, prompts, IPs or response bodies.
type TrafficRow struct {
	ID       string    `json:"id"`
	User     int64     `json:"user,omitempty"`
	Key      int64     `json:"key"`
	Group    int64     `json:"group,omitempty"`
	Account  int64     `json:"account,omitempty"`
	Model    string    `json:"model"`
	Route    string    `json:"route"`
	Start    time.Time `json:"start"`
	Elapsed  int64     `json:"elapsed"`
	Status   int       `json:"status,omitempty"`
	Upstream int       `json:"upstream,omitempty"`
	Cause    string    `json:"cause"`
	Tries    int       `json:"tries"`
	First    *int64    `json:"first,omitempty"`
}
type trafficWindow struct {
	sync.RWMutex
	active map[*TrafficRow]struct{}
	recent [256]TrafficRow
	cursor int
}

var traffic = trafficWindow{active: make(map[*TrafficRow]struct{})}

const trafficKey = "weilai_live_request"

func watchTraffic(c *gin.Context) func() {
	if c.Request.Method != http.MethodPost || strings.HasSuffix(c.Request.URL.Path, "/count_tokens") {
		return func() {}
	}
	key, ok := GetAPIKeyFromContext(c)
	if !ok || key == nil {
		return func() {}
	}
	rid, _ := c.Request.Context().Value(ctxkey.ClientRequestID).(string)
	if rid == "" {
		rid, _ = c.Request.Context().Value(ctxkey.RequestID).(string)
	}
	v := &TrafficRow{ID: rid, Start: time.Now(), Key: key.ID, User: key.UserID, Route: c.FullPath(), Cause: "receiving"}
	if key.GroupID != nil {
		v.Group = *key.GroupID
	}
	traffic.Lock()
	if len(traffic.active) >= 8192 {
		traffic.Unlock()
		return func() {}
	}
	traffic.active[v] = struct{}{}
	traffic.Unlock()
	c.Set(trafficKey, v)
	return func() {
		_, streamErr := service.GetOpsStreamError(c)
		failed := c.Request.Context().Err() != nil
		status := c.Writer.Status()
		up := c.GetInt(service.OpsUpstreamStatusCodeKey)
		ms, has := c.Get(service.OpsTimeToFirstTokenMsKey)
		traffic.Lock()
		defer traffic.Unlock()
		delete(traffic.active, v)
		v.Elapsed = time.Since(v.Start).Milliseconds()
		v.Status = status
		v.Upstream = up
		if n, ok := ms.(int64); has && ok {
			v.First = &n
		}
		switch {
		case failed:
			v.Cause = "cancelled"
		case streamErr:
			v.Cause = "stream_error"
		case status >= 400 && up >= 400:
			v.Cause = "upstream"
		case status >= 500:
			v.Cause = "gateway"
		case status >= 400:
			v.Cause = "rejected"
		case v.Tries > 1:
			v.Cause = "switched"
		default:
			v.Cause = "completed"
		}
		traffic.recent[traffic.cursor] = *v
		traffic.cursor = (traffic.cursor + 1) % len(traffic.recent)
	}
}

func ObserveTraffic(c *gin.Context, model string, account int64) {
	raw, _ := c.Get(trafficKey)
	v, _ := raw.(*TrafficRow)
	if v == nil {
		return
	}
	key, _ := GetAPIKeyFromContext(c)
	traffic.Lock()
	defer traffic.Unlock()
	if _, ok := traffic.active[v]; !ok {
		return
	}
	if model != "" && len(model) <= 256 {
		v.Model = model
		v.Cause = "routing"
	}
	if account > 0 {
		v.Account = account
		v.Tries++
		v.Cause = "processing"
	}
	if key != nil && key.GroupID != nil {
		v.Group = *key.GroupID
	}
}

func TrafficRows(uid int64) []TrafficRow {
	traffic.RLock()
	defer traffic.RUnlock()
	out := make([]TrafficRow, 0, 128)
	add := func(v TrafficRow) {
		if v.User <= 0 || (uid != 0 && uid != v.User) {
			return
		}
		if uid > 0 {
			v.User = 0
			v.Account = 0
			v.Upstream = 0
		}
		if v.Status == 0 {
			v.Elapsed = time.Since(v.Start).Milliseconds()
		}
		out = append(out, v)
	}
	for v := range traffic.active {
		add(*v)
		if len(out) >= 200 {
			break
		}
	}
	for i := 1; i <= len(traffic.recent) && len(out) < 300; i++ {
		v := traffic.recent[(traffic.cursor+len(traffic.recent)-i)%len(traffic.recent)]
		if time.Since(v.Start) < 30*time.Minute {
			add(v)
		}
	}
	return out
}
