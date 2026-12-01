//go:build with_tailscale

package tailscale

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/tailscale/client/local"
	"github.com/sagernet/tailscale/ipn"

	"github.com/stretchr/testify/require"
)

const testServeHost = "node.example.ts.net"

func TestServeRulesShareWebPort(t *testing.T) {
	var config ipn.ServeConfig
	rules := []option.TailscaleServeRule{
		{HTTP: 80, Path: "/", Proxy: "http://127.0.0.1:3000"},
		{HTTPS: 443, Path: "/", Proxy: "https://localhost:8443"},
		{HTTPS: 443, Path: "/api/", Proxy: "http://[::1]:3001"},
		{TCP: 5000, Forward: "127.0.0.2:1234"},
		{TLSTerminatedTCP: 6000, Forward: "[::1]:1234"},
	}
	for _, rule := range rules {
		require.NoError(t, setServeRule(&config, testServeHost, rule))
	}
	require.Equal(t, rules, listServeRules(&config, testServeHost))
	require.Equal(t, testServeHost, config.TCP[6000].TerminateTLS)
	update := option.TailscaleServeRule{HTTPS: 443, Path: "/api/", Proxy: "http://127.0.0.1:9001"}
	require.NoError(t, setServeRule(&config, testServeHost, update))
	require.NoError(t, removeServeRule(&config, testServeHost, 443, "/"))
	rules[2] = update
	require.Equal(t, append(rules[:1:1], rules[2:]...), listServeRules(&config, testServeHost))
	require.NoError(t, removeServeRule(&config, testServeHost, 443, ""))
	require.NotContains(t, config.TCP, uint16(443))
	require.NotContains(t, config.Web, ipn.HostPort(testServeHost+":443"))
}

func TestServeRejectsConflictsWithoutChangingState(t *testing.T) {
	config := &ipn.ServeConfig{
		TCP: map[uint16]*ipn.TCPPortHandler{80: {HTTP: true}, 443: {HTTPS: true}},
		Web: map[ipn.HostPort]*ipn.WebServerConfig{
			testServeHost + ":80": {Handlers: map[string]*ipn.HTTPHandler{"/docs/": {Text: "existing"}}},
		},
		AllowFunnel: map[ipn.HostPort]bool{testServeHost + ":443": true},
		Foreground:  map[string]*ipn.ServeConfig{"session": {TCP: map[uint16]*ipn.TCPPortHandler{8888: {HTTP: true}}}},
	}
	before := config.Clone()
	for _, rule := range []option.TailscaleServeRule{
		{TCP: 80, Forward: "127.0.0.1:8080"},
		{HTTP: 80, Path: "/docs", Proxy: "http://localhost:8080"},
		{HTTP: 80, Path: "/docs/", Proxy: "http://localhost:8080"},
		{HTTPS: 443, Path: "/", Proxy: "http://localhost:8080"},
		{HTTP: 8888, Path: "/", Proxy: "http://localhost:8080"},
	} {
		require.Error(t, setServeRule(config, testServeHost, rule))
		require.Equal(t, before, config)
	}
}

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

func TestServeConfigRetryPreservesConcurrentWriter(t *testing.T) {
	var config ipn.ServeConfig
	etag := "initial"
	var posts int
	var access sync.Mutex
	client := newServeTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		access.Lock()
		defer access.Unlock()
		if r.Method == http.MethodGet {
			w.Header().Set("ETag", etag)
			if err := json.NewEncoder(w).Encode(&config); err != nil {
				t.Error(err)
			}
			return
		}
		posts++
		if posts == 1 {
			config.SetTCPForwarding(1234, "127.0.0.1:8080", false, 0, "")
			etag = "changed"
		}
		if r.Header.Get("If-Match") != etag {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		var next ipn.ServeConfig
		if err := json.NewDecoder(r.Body).Decode(&next); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		config = next
	})
	err := updateServeConfig(t.Context(), client, func(sc *ipn.ServeConfig) error {
		return setServeRule(sc, testServeHost, option.TailscaleServeRule{HTTP: 80, Path: "/", Proxy: "http://localhost:8080"})
	})
	require.NoError(t, err)
	persisted, err := client.GetServeConfig(t.Context())
	require.NoError(t, err)
	require.True(t, persisted.TCP[80].HTTP)
	require.Equal(t, "127.0.0.1:8080", persisted.TCP[1234].TCPForward)
	access.Lock()
	defer access.Unlock()
	require.Equal(t, 2, posts)
}

func TestServeStartupRetryAndConflict(t *testing.T) {
	for _, conflict := range []bool{false, true} {
		name := "transient failure"
		if conflict {
			name = "conflicting listener"
		}
		t.Run(name, func(t *testing.T) {
			var access sync.Mutex
			var config ipn.ServeConfig
			failRead := !conflict
			if conflict {
				config.SetTCPForwarding(81, "127.0.0.1:8000", false, 0, testServeHost)
			}
			client := newServeTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				access.Lock()
				defer access.Unlock()
				w.Header().Set("ETag", "profile")
				if r.Method == http.MethodGet {
					if failRead {
						failRead = false
						http.Error(w, "temporary read failure", http.StatusServiceUnavailable)
					} else if err := json.NewEncoder(w).Encode(config); err != nil {
						t.Error(err)
					}
					return
				}
				var next ipn.ServeConfig
				if err := json.NewDecoder(r.Body).Decode(&next); err != nil {
					t.Error(err)
				}
				config = next
			})
			endpoint := &Endpoint{serveRules: []option.TailscaleServeRule{
				{HTTP: 80, Path: "/", Proxy: "http://localhost:8001"},
				{HTTP: 81, Path: "/", Proxy: "http://localhost:8002"},
			}}
			err := endpoint.applyInitialServe(t.Context(), client, testServeHost)
			require.Error(t, err)
			if conflict {
				require.ErrorIs(t, err, os.ErrExist)
				persisted, err := client.GetServeConfig(t.Context())
				require.NoError(t, err)
				require.NotContains(t, persisted.TCP, uint16(80))
				require.Equal(t, "127.0.0.1:8000", persisted.TCP[81].TCPForward)
			} else {
				require.NoError(t, endpoint.applyInitialServe(t.Context(), client, testServeHost))
				persisted, err := client.GetServeConfig(t.Context())
				require.NoError(t, err)
				require.True(t, persisted.TCP[80].HTTP)
			}
			// The API removes the port, then another Running notification arrives.
			require.NoError(t, updateServeConfig(t.Context(), client, func(sc *ipn.ServeConfig) error {
				return removeServeRule(sc, testServeHost, 81, "")
			}))
			require.NoError(t, endpoint.applyInitialServe(t.Context(), client, testServeHost))
			persisted, err := client.GetServeConfig(t.Context())
			require.NoError(t, err)
			require.NotContains(t, persisted.TCP, uint16(81))
		})
	}
}

func newServeTestClient(t *testing.T, handler http.HandlerFunc) *local.Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return &local.Client{Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		var dialer net.Dialer
		return dialer.DialContext(ctx, network, server.Listener.Addr().String())
	}, OmitAuth: true}
}
