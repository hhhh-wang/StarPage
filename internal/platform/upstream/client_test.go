package upstream

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"
)

type resolverFunc func(context.Context, string) ([]net.IPAddr, error)

func (f resolverFunc) LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error) {
	return f(ctx, host)
}

func TestPrivateUpstreamRequiresExplicitHostAndPinsResolvedAddresses(t *testing.T) {
	for _, value := range []string{"http://127.0.0.1", "https://[::1]", "http://169.254.169.254", "http://10.0.0.1", "http://100.64.0.1", "http://user:placeholder@public.example.invalid", "http://public.example.invalid?key=placeholder"} {
		target, _ := url.Parse(value)
		if err := (Policy{}).CheckURL(target); err == nil {
			t.Fatal("default policy allowed a private address or URL credentials", value)
		}
	}
	policy := Policy{Resolver: resolverFunc(func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("198.51.100.1")}, {IP: net.ParseIP("127.0.0.1")}}, nil
	})}
	if _, err := policy.DialContext(context.Background(), "tcp", "mixed.example.invalid:80"); !errors.Is(err, ErrAddressDenied) {
		t.Fatal("mixed DNS addresses did not reject the private result before dialing", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
	defer server.Close()
	client := NewClient(nil, time.Second)
	defer client.CloseIdleConnections()
	if _, err := client.Get(server.URL); err == nil {
		t.Fatal("an unlisted loopback server was contacted")
	}
	client = NewClient([]string{"127.0.0.1"}, time.Second)
	defer client.CloseIdleConnections()
	response, err := client.Get(server.URL)
	if err != nil || response.StatusCode != 204 {
		t.Fatal("an explicitly listed test host was not reachable", err)
	}
	response.Body.Close()
}

func TestUpstreamRedirectCannotSendAuthorizationToAnotherOrigin(t *testing.T) {
	var contacted atomic.Bool
	second := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { contacted.Store(true) }))
	defer second.Close()
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, second.URL, http.StatusTemporaryRedirect)
	}))
	defer first.Close()
	client := NewClient([]string{"127.0.0.1"}, time.Second)
	defer client.CloseIdleConnections()
	request, _ := http.NewRequest(http.MethodPost, first.URL, nil)
	request.Header.Set("Authorization", "Bearer isolated-test-placeholder")
	response, err := client.Do(request)
	if response != nil {
		response.Body.Close()
	}
	if err == nil || contacted.Load() {
		t.Fatal("a redirect forwarded a provider request to a different origin", err, contacted.Load())
	}
}
