package web

import (
	"context"
	"encoding/xml"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

const BlogRSSPath = "/blog/rss.xml"

type blogFeedSettings interface {
	GetPublicSettings(context.Context) (*service.PublicSettings, error)
	GetFrontendURL(context.Context) string
}

type rssChannel struct {
	Title       string    `xml:"title"`
	Link        string    `xml:"link"`
	Description string    `xml:"description"`
	Items       []rssItem `xml:"item"`
}

type rssItem struct {
	Title       string  `xml:"title"`
	Link        string  `xml:"link"`
	Description string  `xml:"description,omitempty"`
	Date        string  `xml:"pubDate"`
	GUID        rssGUID `xml:"guid"`
}

type rssGUID struct {
	PermaLink bool   `xml:"isPermaLink,attr"`
	Value     string `xml:",chardata"`
}

// BlogRSS builds a feed from published summaries. The configured site URL is the
// only authority used in feed links, regardless of request or forwarding headers.
func BlogRSS(settings blogFeedSettings, latest func(context.Context) ([]service.BlogSummary, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		ctx := r.Context()
		conf, err := settings.GetPublicSettings(ctx)
		if err != nil {
			http.Error(w, "Blog feed temporarily unavailable", http.StatusServiceUnavailable)
			return
		}
		if conf.BackendModeEnabled {
			http.NotFound(w, r)
			return
		}
		site := seoSiteURL(settings.GetFrontendURL(ctx))
		if site == "" {
			http.Error(w, "Configure the site's public frontend URL to enable RSS.", http.StatusServiceUnavailable)
			return
		}
		posts, err := latest(ctx)
		if err != nil {
			http.Error(w, "Blog feed temporarily unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
		if r.Method == http.MethodHead {
			return
		}
		title := strings.TrimSpace(strings.TrimSpace(conf.SiteName) + " Blog")
		channel := rssChannel{Title: title, Link: site + seoBlogPath, Description: "Recent posts from " + title}
		for _, post := range posts {
			channel.Items = append(channel.Items, rssItem{
				Title: post.Title, Link: channel.Link + "/" + url.PathEscape(post.Slug),
				Description: post.Description, Date: post.PublishedAt.UTC().Format(time.RFC1123Z),
				GUID: rssGUID{Value: channel.Link + "#post-" + strconv.FormatInt(post.ID, 10)},
			})
		}
		feed := struct {
			XMLName xml.Name   `xml:"rss"`
			Version string     `xml:"version,attr"`
			Channel rssChannel `xml:"channel"`
		}{Version: "2.0", Channel: channel}
		_, _ = w.Write([]byte(xml.Header))
		_ = xml.NewEncoder(w).Encode(feed)
	}
}
