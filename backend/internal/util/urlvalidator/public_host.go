package urlvalidator

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

// Dedicated group search endpoints always require a public destination, even
// when the instance permits private endpoints for administrator-owned accounts.
var ErrOutboundTargetNotAllowed = errors.New("outbound target is not allowed")

var blockedResolvedPrefixes = func() []netip.Prefix {
	ranges := []string{
		"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8",
		"168.63.129.16/32", "169.254.0.0/16", "172.16.0.0/12",
		"192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16",
		"198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24",
		"224.0.0.0/4", "240.0.0.0/4",
		"2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20",
	}
	out := make([]netip.Prefix, 0, len(ranges))
	for _, r := range ranges {
		out = append(out, netip.MustParsePrefix(r))
	}
	return out
}()

var globalUnicastV6Prefix = netip.MustParsePrefix("2000::/3")

// IsPublicResolvedIP 判断一个解析后的 IP 是否属于可以安全出站的公网地址。
//
// 返回 false 的包括：无效地址、带 zone 的地址、回环、私网、链路本地、
// 组播、未指定地址、非 2000::/3 的 IPv6，以及 blockedResolvedPrefixes 中的任何段。
func IsPublicResolvedIP(ip netip.Addr) bool {
	if !ip.IsValid() || ip.Zone() != "" {
		return false
	}
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() ||
		ip.IsLinkLocalUnicast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	if ip.Is6() && !globalUnicastV6Prefix.Contains(ip) {
		return false
	}
	for _, p := range blockedResolvedPrefixes {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

// IsNonCanonicalIPv4Host excludes abbreviated, trailing-dot, and numeric host
// representations that different DNS resolvers may interpret inconsistently.
func IsNonCanonicalIPv4Host(rawHost string) bool {
	trimmed := strings.TrimSpace(rawHost)
	if trimmed == "" {
		return false
	}
	// Every canonical or non-canonical IPv4 literal (decimal, shorthand, octal,
	// hex 0x..., binary 0b..., trailing-dot) must start with an ASCII digit.
	if trimmed[0] < '0' || trimmed[0] > '9' {
		return false
	}
	trimmed = strings.ToLower(trimmed)
	hadTrailingDot := strings.HasSuffix(trimmed, ".")
	canonical := strings.TrimRight(trimmed, ".")
	if canonical == "" {
		return false
	}
	if addr, err := netip.ParseAddr(canonical); err == nil {
		return hadTrailingDot && addr.Is4()
	}
	// Scan up to 4 dot-separated parts without allocating a []string via strings.Split.
	partCount := 0
	rem := canonical
	for {
		partCount++
		if partCount > 4 {
			return false
		}
		dot := strings.IndexByte(rem, '.')
		var part string
		if dot < 0 {
			part = rem
		} else {
			part = rem[:dot]
		}
		if part == "" || part[0] < '0' || part[0] > '9' {
			return false
		}
		if !isNumericOrHexIPv4Part(part) {
			if _, err := strconv.ParseUint(part, 0, 64); err != nil {
				return false
			}
		}
		if dot < 0 {
			break
		}
		rem = rem[dot+1:]
	}
	return true
}

func isNumericOrHexIPv4Part(part string) bool {
	if part == "" {
		return false
	}
	if strings.HasPrefix(part, "0x") {
		if len(part) <= 2 {
			return false
		}
		for i := 2; i < len(part); i++ {
			c := part[i]
			if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
				return false
			}
		}
		return true
	}
	for i := 0; i < len(part); i++ {
		c := part[i]
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

type Resolver func(context.Context, string) ([]netip.Addr, error)
type resolverKey struct{}

// WithResolver scopes a DNS resolver to the request. No global state is shared.
func WithResolver(ctx context.Context, fn Resolver) context.Context {
	return context.WithValue(ctx, resolverKey{}, fn)
}

// ValidatePublicHost checks every DNS answer. The upstream dialer separately
// validates the actual numeric socket destination immediately before connect.
func ValidatePublicHost(ctx context.Context, host string) error {
	host = strings.TrimSpace(host)
	if IsNonCanonicalIPv4Host(host) {
		return ErrOutboundTargetNotAllowed
	}
	host = strings.TrimRight(strings.ToLower(host), ".")
	if host == "" || IsBlockedHost(host) {
		return ErrOutboundTargetNotAllowed
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if !IsPublicResolvedIP(ip) {
			return ErrOutboundTargetNotAllowed
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	resolve, _ := ctx.Value(resolverKey{}).(Resolver)
	if resolve == nil {
		resolve = func(ctx context.Context, name string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", name)
		}
	}
	ips, err := resolve(ctx, host)
	if err != nil || len(ips) == 0 {
		return ErrOutboundTargetNotAllowed
	}
	for _, ip := range ips {
		if !IsPublicResolvedIP(ip) {
			return ErrOutboundTargetNotAllowed
		}
	}
	return nil
}
