//go:build with_tailscale

package tailscale

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tailscale"
	"github.com/sagernet/sing-tailscale/control"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

func TestServeRejectsInvalidRules(t *testing.T) {
	for _, rule := range []option.TailscaleServeRule{
		{},
		{HTTP: 80, HTTPS: 443, Proxy: "http://localhost:8080"},
		{HTTP: 80, Proxy: "http://example.com:8080"},
		{HTTP: 80, Proxy: "unix:/tmp/service"},
		{HTTP: 80, Proxy: "http://user@localhost:8080"},
		{HTTP: 80, Proxy: "http://localhost:0"},
		{HTTP: 80, Path: "/a/../b", Proxy: "http://localhost:8080"},
		{HTTP: 80, Forward: "127.0.0.1:80"},
		{TCP: 443, Forward: "0.0.0.0:80"},
		{TCP: 443, Forward: "localhost:65536"},
		{TCP: 443, Forward: "unix:/tmp/service"},
		{TCP: 443, Path: "/", Forward: "127.0.0.1:80"},
	} {
		_, err := normalizeServeRule(rule)
		require.Errorf(t, err, "%+v", rule)
	}
	normalized, err := normalizeServeRule(option.TailscaleServeRule{HTTP: 80, Proxy: "http://[::1]:8080/base"})
	require.NoError(t, err)
	require.Equal(t, "/", normalized.Path)
}

func TestServeMergePreservesOtherRulesAndRejectsConflicts(t *testing.T) {
	first := option.TailscaleServeRule{HTTP: 80, Path: "/", Proxy: "http://127.0.0.1:3000"}
	second := option.TailscaleServeRule{HTTPS: 443, Path: "/api/", Proxy: "http://[::1]:3001"}
	updated := option.TailscaleServeRule{HTTPS: 443, Path: "/api/", Proxy: "http://localhost:9001"}
	third := option.TailscaleServeRule{HTTPS: 443, Path: "/metrics", Proxy: "http://localhost:9002"}
	stored := []option.TailscaleServeRule{first, second}
	allowed := func(uint16) error { return nil }
	next, err := mergeServeRules(stored, []option.TailscaleServeRule{updated, third}, allowed)
	require.NoError(t, err)
	require.Equal(t, []option.TailscaleServeRule{first, updated, third}, next)
	for _, rule := range []option.TailscaleServeRule{
		{TCP: 443, Forward: "127.0.0.1:8080"},
		{HTTPS: 443, Path: "/api", Proxy: "http://localhost:8080"},
	} {
		_, err = mergeServeRules(stored, []option.TailscaleServeRule{updated, rule}, allowed)
		require.ErrorIs(t, err, os.ErrExist)
		require.Equal(t, []option.TailscaleServeRule{first, second}, stored)
	}
	_, err = prepareServeRules([]option.TailscaleServeRule{second, second})
	require.ErrorIs(t, err, os.ErrInvalid)
	next, err = removeServeRule(next, 443, "/api/")
	require.NoError(t, err)
	require.Equal(t, []option.TailscaleServeRule{first, third}, next)
	next, err = removeServeRule(next, 443, "")
	require.NoError(t, err)
	require.Equal(t, []option.TailscaleServeRule{first}, next)
	_, err = removeServeRule(next, 443, "")
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestServeProfilePersistence(t *testing.T) {
	ctx := t.Context()
	state := t.TempDir()
	local := netip.MustParseAddr("100.64.0.10")
	profile := &tailscale.Snapshot{Online: true}
	profile.Network = &control.NetworkMap{Self: &control.Node{
		StableID: "node-a", User: 42, Name: "node.example.ts.net.", Addresses: []netip.Prefix{netip.PrefixFrom(local, 32)},
	}}
	baseline := option.TailscaleServeRule{HTTP: 8080, Path: "/", Proxy: "http://localhost:9001"}
	extra := option.TailscaleServeRule{TCP: 9876, Forward: "127.0.0.1:9002"}
	newEndpoint := func(rules ...option.TailscaleServeRule) *Endpoint {
		return &Endpoint{
			stateDirectory: state, serveRules: rules, serveInitialized: make(map[serveProfile]bool),
			testSnapshot: func() *tailscale.Snapshot { return profile },
			client:       tailscale.NewClient(tailscale.Options{}), logger: log.NewNOPFactory().Logger(),
		}
	}
	ep := newEndpoint(baseline)
	require.NoError(t, ep.SetTailscaleServe(ctx, extra)) // applies the baseline first
	listed, err := ep.ListTailscaleServe(ctx)
	require.NoError(t, err)
	require.Equal(t, []option.TailscaleServeRule{baseline, extra}, listed)
	// Editing the returned slice cannot change the running table.
	listed[0] = extra
	rules, host := ep.lookupServe(netip.AddrPortFrom(local, 8080))
	require.Equal(t, "node.example.ts.net", host)
	require.Equal(t, []option.TailscaleServeRule{baseline}, rules)
	rules, _ = ep.lookupServe(netip.MustParseAddrPort("100.64.0.11:8080"))
	require.Empty(t, rules)
	require.NoError(t, ep.RemoveTailscaleServe(ctx, 8080, ""))
	require.NoError(t, ep.withServeConfig(ctx, nil))
	listed, err = ep.ListTailscaleServe(ctx)
	require.NoError(t, err)
	require.Equal(t, []option.TailscaleServeRule{extra}, listed)
	// An empty baseline preserves the removal; an explicit one restores it.
	listed, err = newEndpoint().ListTailscaleServe(ctx)
	require.NoError(t, err)
	require.Equal(t, []option.TailscaleServeRule{extra}, listed)
	ep = newEndpoint(baseline)
	listed, err = ep.ListTailscaleServe(ctx)
	require.NoError(t, err)
	require.Equal(t, []option.TailscaleServeRule{baseline, extra}, listed)
	profile.Network.Self.StableID = "node-b"
	rules, _ = ep.lookupServe(netip.AddrPortFrom(local, 8080))
	require.Empty(t, rules)
	listed, err = newEndpoint().ListTailscaleServe(ctx)
	require.NoError(t, err)
	require.Empty(t, listed)
}

func TestServeWebConnection(t *testing.T) {
	const serveHost = "node.example.ts.net"
	backendProtocols := new(http.Protocols)
	backendProtocols.SetHTTP1(true)
	backendProtocols.SetUnencryptedHTTP2(true)
	backend := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Backend-Host", r.Host)
		for _, key := range []string{"X-Forwarded-Host", "X-Forwarded-Proto", "X-Forwarded-For"} {
			w.Header().Set(key, r.Header.Get(key))
		}
		_, _ = io.WriteString(w, r.Proto+" "+r.URL.Path+" "+r.Header.Get("Tailscale-User-Login"))
	}))
	backend.Config.Protocols = backendProtocols
	backend.Start()
	defer backend.Close()
	for _, test := range []struct {
		name, proto, host, contentType, backendProto string
	}{
		{"http", "http", serveHost, "application/grpc", "HTTP/1.1"},
		{"https", "https", serveHost + ":8443", "application/x-www-form-urlencoded", "HTTP/1.1"},
		{"https-grpc", "https", serveHost + ":8443", "application/grpc", "HTTP/2.0"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ep := &Endpoint{controlDialer: N.SystemDialer, startup: endpoint.NewStartupCoordinator("serve-test")}
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			require.NoError(t, err)
			defer listener.Close()
			var tlsConfig *tls.Config
			var transport http.RoundTripper = http.DefaultTransport
			if test.proto == "https" {
				fixture := httptest.NewTLSServer(nil)
				defer fixture.Close()
				tlsConfig = fixture.TLS.Clone()
				transport = fixture.Client().Transport
				transport.(*http.Transport).ForceAttemptHTTP2 = true
			}
			done := make(chan error, 1)
			go func() {
				conn, err := listener.Accept()
				if err == nil {
					defer conn.Close()
					err = ep.serveWebConnection(t.Context(), conn, []option.TailscaleServeRule{{Path: "/app/", Proxy: backend.URL}}, serveHost, tlsConfig)
				}
				done <- err
			}()
			client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
			defer client.CloseIdleConnections()
			url := test.proto + "://" + listener.Addr().String() + "/app/token"
			request, err := http.NewRequestWithContext(context.Background(), "POST", url, nil)
			require.NoError(t, err)
			request.Host = test.host
			request.Header.Set("Content-Type", test.contentType)
			request.Header.Set("Tailscale-User-Login", "untrusted")
			response, err := client.Do(request)
			require.NoError(t, err)
			body, err := io.ReadAll(response.Body)
			response.Body.Close()
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, response.StatusCode)
			require.Equal(t, test.backendProto+" /token ", string(body))
			require.Equal(t, test.host, response.Header.Get("X-Forwarded-Host"))
			require.Equal(t, test.proto, response.Header.Get("X-Forwarded-Proto"))
			require.Equal(t, "127.0.0.1", response.Header.Get("X-Forwarded-For"))
			require.Equal(t, test.host, response.Header.Get("X-Backend-Host"))
			if test.proto == "https" {
				require.Equal(t, 2, response.ProtoMajor)
			}
			request, err = http.NewRequestWithContext(t.Context(), "GET", url, nil)
			require.NoError(t, err)
			request.Host = "unrelated.example"
			response, err = client.Do(request)
			require.NoError(t, err)
			_, err = io.Copy(io.Discard, response.Body)
			response.Body.Close()
			require.NoError(t, err)
			require.Equal(t, http.StatusMisdirectedRequest, response.StatusCode)
			client.CloseIdleConnections()
			select {
			case err := <-done:
				require.NoError(t, err)
			case <-time.After(5 * time.Second):
				t.Fatal("Serve connection did not shut down")
			}
		})
	}
}
