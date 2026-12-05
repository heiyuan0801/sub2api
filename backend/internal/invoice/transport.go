package invoice

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/util/urlvalidator"
	"golang.org/x/net/idna"
)

const openV1Path = "/api/v1/open/v1"

// NormalizeBaseURL canonicalizes the HTTPS endpoint used for requests and credential binding.
func NormalizeBaseURL(raw string) (string, error) {
	parsed, err := parseHTTPSURL(strings.TrimSpace(raw), false)
	if err != nil {
		return "", err
	}
	escapedPath := parsed.EscapedPath()
	if escapedPath == openV1Path || escapedPath == openV1Path+"/" {
		return "https://" + parsed.Host + openV1Path, nil
	}
	path := strings.TrimRight(escapedPath, "/")
	if path != "" && path != "/api/v1" {
		return "", errors.New("invoice API base URL must end at the origin, /api/v1, or /api/v1/open/v1")
	}
	return "https://" + parsed.Host, nil
}

// BaseURLOrigin returns the canonical endpoint used to bind provider settings and credentials.
func BaseURLOrigin(raw string) string {
	origin, _ := NormalizeBaseURL(raw)
	return origin
}

func IsOpenV1(baseURL string) bool {
	return strings.HasSuffix(BaseURLOrigin(baseURL), openV1Path)
}

// ValidateWebhookURL normalizes an HTTPS callback URL and checks its URL components.
func ValidateWebhookURL(raw string) (string, error) {
	parsed, err := parseHTTPSURL(strings.TrimSpace(raw), false)
	if err != nil {
		return "", err
	}
	return parsed.String(), nil
}

func parseHTTPSURL(raw string, allowQuery bool) (*url.URL, error) {
	if len(raw) > 8192 || strings.ContainsAny(raw, "\r\n\t\\#") {
		return nil, errors.New("invalid invoice URL")
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || strings.HasSuffix(parsed.Host, ":") ||
		parsed.User != nil || (!allowQuery && (parsed.RawQuery != "" || parsed.ForceQuery)) {
		return nil, errors.New("invoice URL must use HTTPS without credentials or disallowed URL components")
	}
	host := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.Zone() != "" || !isPublicIP(ip) {
			return nil, errors.New("invoice URL address is blocked")
		}
		host = ip.String()
	} else {
		host, err = idna.Lookup.ToASCII(host)
		host = strings.TrimSuffix(host, ".")
		if err != nil || host == "" || blockedHostname(host) {
			return nil, errors.New("invoice URL hostname is blocked or invalid")
		}
	}
	port := parsed.Port()
	if port != "" {
		number, err := strconv.ParseUint(port, 10, 16)
		if err != nil || number == 0 {
			return nil, errors.New("invalid invoice URL port")
		}
		if number == 443 {
			port = ""
		} else {
			port = strconv.FormatUint(number, 10)
		}
	}
	if port != "" {
		parsed.Host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		parsed.Host = "[" + host + "]"
	} else {
		parsed.Host = host
	}
	return parsed, nil
}

func blockedHostname(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if urlvalidator.IsBlockedHost(host) || !strings.Contains(host, ".") {
		return true
	}
	switch host {
	case "localhost.localdomain", "metadata.google.internal", "metadata.goog", "instance-data.ec2.internal":
		return true
	}
	return false
}

// Special-purpose ranges that the netip unicast helpers do not exclude.
var blockedNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}

var ipv6PublicUnicast = netip.MustParsePrefix("2000::/3")

func isPublicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || (ip.Is6() && !ipv6PublicUnicast.Contains(ip)) {
		return false
	}
	for _, network := range blockedNetworks {
		if network.Contains(ip) {
			return false
		}
	}
	return true
}

type lookupIPsFunc func(context.Context, string, string) ([]netip.Addr, error)

func resolvePublicIPs(ctx context.Context, lookup lookupIPsFunc, host string) ([]netip.Addr, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.Zone() != "" || !isPublicIP(ip) {
			return nil, errors.New("invoice upstream address is blocked")
		}
		return []netip.Addr{ip.Unmap()}, nil
	}
	if blockedHostname(host) {
		return nil, errors.New("invoice upstream hostname is blocked")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ips, err := lookup(ctx, "ip", host)
	if err != nil || len(ips) == 0 {
		return nil, errors.New("could not resolve invoice upstream hostname")
	}
	for _, ip := range ips {
		if ip.Zone() != "" || !isPublicIP(ip) {
			return nil, errors.New("invoice upstream hostname resolves to a blocked address")
		}
	}
	return ips, nil
}

func publicDialContext(lookup lookupIPsFunc, dial func(context.Context, string, string) (net.Conn, error)) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, errors.New("invalid invoice upstream network address")
		}
		ips, err := resolvePublicIPs(ctx, lookup, host)
		if err != nil {
			return nil, err
		}
		// Connect to the checked numeric address so DNS cannot change between the check and dial.
		for _, ip := range ips {
			conn, err := dial(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
			if err == nil {
				return conn, nil
			}
		}
		return nil, errors.New("could not connect to invoice upstream")
	}
}

func newTransport() *http.Transport {
	dialer := &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}
	return &http.Transport{
		DialContext:            publicDialContext(net.DefaultResolver.LookupNetIP, dialer.DialContext),
		ForceAttemptHTTP2:      true,
		MaxIdleConns:           32,
		MaxIdleConnsPerHost:    8,
		IdleConnTimeout:        90 * time.Second,
		TLSHandshakeTimeout:    5 * time.Second,
		ResponseHeaderTimeout:  15 * time.Second,
		MaxResponseHeaderBytes: 64 << 10,
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12},
	}
}

func checkDownloadRedirect(req *http.Request, via []*http.Request) error {
	if len(via) > 0 && via[0].Header.Get("X-API-KEY") != "" {
		return http.ErrUseLastResponse
	}
	if len(via) >= 5 {
		return errors.New("too many invoice download redirects")
	}
	target, err := parseHTTPSURL(req.URL.String(), true)
	if err != nil {
		return err
	}
	req.URL = target
	req.Host = ""
	req.Header.Del("Authorization")
	req.Header.Del("X-API-KEY")
	req.Header.Del("Proxy-Authorization")
	req.Header.Del("Cookie")
	req.Header.Del("Referer")
	return nil
}
