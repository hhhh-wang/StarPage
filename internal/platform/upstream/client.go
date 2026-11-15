package upstream

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var ErrAddressDenied = errors.New("upstream address is not allowed")

type Resolver interface {
	LookupIPAddr(context.Context, string) ([]net.IPAddr, error)
}

type Policy struct {
	PrivateHosts []string
	Resolver     Resolver
}

type policyTransport struct {
	base   *http.Transport
	policy Policy
}

func (t *policyTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if err := t.policy.CheckURL(request.URL); err != nil {
		return nil, err
	}
	return t.base.RoundTrip(request)
}

func (t *policyTransport) CloseIdleConnections() { t.base.CloseIdleConnections() }

func ValidatePrivateHosts(hosts []string) error {
	for _, host := range hosts {
		if host == "" || strings.TrimSpace(host) != host || strings.ContainsAny(host, "/?#@* []") || strings.Contains(host, ":") && net.ParseIP(host) == nil {
			return ErrAddressDenied
		}
	}
	return nil
}

func (p Policy) privateAllowed(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, candidate := range p.PrivateHosts {
		if host == strings.ToLower(strings.TrimSuffix(strings.TrimSpace(candidate), ".")) {
			return true
		}
	}
	return false
}

func (p Policy) CheckURL(target *url.URL) error {
	if target == nil || (target.Scheme != "http" && target.Scheme != "https") || target.Hostname() == "" || target.User != nil || target.Fragment != "" || target.RawQuery != "" {
		return ErrAddressDenied
	}
	if ip := net.ParseIP(target.Hostname()); ip != nil && !publicIP(ip) && !p.privateAllowed(target.Hostname()) {
		return ErrAddressDenied
	}
	return nil
}

func (p Policy) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, ErrAddressDenied
	}
	resolver := p.Resolver
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	addresses, err := resolver.LookupIPAddr(ctx, host)
	if err != nil || len(addresses) == 0 {
		return nil, errors.New("upstream address could not be resolved")
	}
	for _, candidate := range addresses {
		if candidate.Zone != "" || !publicIP(candidate.IP) && !p.privateAllowed(host) {
			return nil, ErrAddressDenied
		}
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}
	for _, candidate := range addresses {
		connection, err := dialer.DialContext(ctx, network, net.JoinHostPort(candidate.IP.String(), port))
		if err == nil {
			return connection, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return nil, errors.New("upstream connection failed")
}

func NewClient(privateHosts []string, timeout time.Duration) *http.Client {
	policy := Policy{PrivateHosts: append([]string(nil), privateHosts...)}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = policy.DialContext
	transport.TLSHandshakeTimeout = 5 * time.Second
	transport.ResponseHeaderTimeout = 15 * time.Second
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	return &http.Client{Timeout: timeout, Transport: &policyTransport{base: transport, policy: policy}, CheckRedirect: func(request *http.Request, previous []*http.Request) error {
		if len(previous) >= 3 || policy.CheckURL(request.URL) != nil || len(previous) == 0 || request.URL.Scheme != previous[0].URL.Scheme || !strings.EqualFold(request.URL.Host, previous[0].URL.Host) {
			return ErrAddressDenied
		}
		return nil
	}}
}

func publicIP(ip net.IP) bool {
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return false
	}
	if value := ip.To4(); value != nil {
		if value[0] == 0 || value[0] >= 224 || value[0] == 100 && value[1] >= 64 && value[1] <= 127 || value[0] == 198 && (value[1] == 18 || value[1] == 19) || value[0] == 192 && value[1] == 0 && value[2] == 0 {
			return false
		}
	}
	return true
}
