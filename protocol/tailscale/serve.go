//go:build with_tailscale

package tailscale

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/tailscale/client/local"
	"github.com/sagernet/tailscale/feature"
	"github.com/sagernet/tailscale/ipn"
)

var _ adapter.TailscaleServeEndpoint = (*Endpoint)(nil)

func servePort(rule option.TailscaleServeRule) uint16 {
	return max(rule.HTTP, rule.HTTPS, rule.TCP, rule.TLSTerminatedTCP)
}

// Called with serveAccess held. A conflict is a terminal result for this
// startup: removing the conflicting listener through the API must stay effective.
func (t *Endpoint) applyInitialServe(ctx context.Context, client *local.Client, host string) error {
	if t.serveInitialized || len(t.serveRules) == 0 {
		return nil
	}
	err := updateServeConfig(ctx, client, func(config *ipn.ServeConfig) error {
		for index, rule := range t.serveRules {
			if err := setServeRule(config, host, rule); err != nil {
				return fmt.Errorf("serve[%d]: %w", index, err)
			}
		}
		return nil
	})
	t.serveInitialized = err == nil || errors.Is(err, os.ErrExist) || errors.Is(err, feature.ErrUnavailable)
	return err
}

func (t *Endpoint) retryInitialServe(ctx context.Context, err error) {
	for delay := time.Second; err != nil && ctx.Err() == nil; delay = min(2*delay, time.Minute) {
		t.logger.Warn("initialize Tailscale Serve, retrying: ", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		err = t.withServeConfig(ctx, nil)
	}
}

func validServePath(mount string) bool {
	if mount == "/" {
		return true
	}
	return strings.HasPrefix(mount, "/") && mount != "//" &&
		path.Clean(mount) == strings.TrimSuffix(mount, "/") &&
		!strings.ContainsAny(mount, "?#%\\") && strings.IndexFunc(mount, unicode.IsControl) < 0
}

func validServeBackend(address string) bool {
	host, portString, err := net.SplitHostPort(address)
	if err != nil {
		return false
	}
	port, err := strconv.ParseUint(portString, 10, 16)
	if err != nil || port == 0 {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Zone() == "" && ip.IsLoopback()
}

func normalizeServeRule(rule option.TailscaleServeRule) (option.TailscaleServeRule, error) {
	var ports int
	for _, port := range [...]uint16{rule.HTTP, rule.HTTPS, rule.TCP, rule.TLSTerminatedTCP} {
		if port != 0 {
			ports++
		}
	}
	if ports != 1 {
		return rule, fmt.Errorf("specify exactly one of http, https, tcp and tls_terminated_tcp: %w", os.ErrInvalid)
	}
	if rule.HTTP != 0 || rule.HTTPS != 0 {
		if rule.Forward != "" {
			return rule, fmt.Errorf("forward is only valid for TCP forwarding: %w", os.ErrInvalid)
		}
		if rule.Path == "" {
			rule.Path = "/"
		}
		if !validServePath(rule.Path) {
			return rule, fmt.Errorf("invalid Serve mount path %q: %w", rule.Path, os.ErrInvalid)
		}
		target, err := url.Parse(rule.Proxy)
		if err != nil || (target.Scheme != "http" && target.Scheme != "https" && target.Scheme != "https+insecure") ||
			target.User != nil || target.Fragment != "" || !validServeBackend(target.Host) {
			return rule, fmt.Errorf("proxy must be an HTTP(S) URL with a loopback host and port: %w", os.ErrInvalid)
		}
		// The native proxy dispatches on the literal, lowercase scheme prefix.
		rule.Proxy = target.String()
		return rule, nil
	}
	if rule.Path != "" || rule.Proxy != "" || !validServeBackend(rule.Forward) {
		return rule, fmt.Errorf("TCP forwarding requires a loopback host:port in forward and no path or proxy: %w", os.ErrInvalid)
	}
	return rule, nil
}

func prepareServeRules(rules []option.TailscaleServeRule) ([]option.TailscaleServeRule, error) {
	var prepared []option.TailscaleServeRule
	var check ipn.ServeConfig
	for index, rule := range rules {
		rule, err := normalizeServeRule(rule)
		if err != nil {
			return nil, fmt.Errorf("serve[%d]: %w", index, err)
		}
		port := servePort(rule)
		const host = "node"
		if check.TCP[port] != nil && (rule.Forward != "" || check.GetWebHandler("", serveHostPort(host, port), rule.Path) != nil) {
			return nil, fmt.Errorf("serve[%d]: duplicate listener on port %d at %q: %w", index, port, rule.Path, os.ErrInvalid)
		}
		if err := setServeRule(&check, host, rule); err != nil {
			return nil, fmt.Errorf("serve[%d]: %w", index, err)
		}
		prepared = append(prepared, rule)
	}
	return prepared, nil
}

func serveHostPort(host string, port uint16) ipn.HostPort {
	return ipn.HostPort(net.JoinHostPort(host, strconv.Itoa(int(port))))
}

// A tailnet-only background rule cannot take over a foreground listener or
// share a public Funnel. These configurations live in the same native object.
func checkServePort(config *ipn.ServeConfig, port uint16) error {
	for _, foreground := range config.Foreground {
		if foreground != nil && foreground.TCP[port] != nil {
			return fmt.Errorf("foreground listener on port %d: %w", port, os.ErrExist)
		}
	}
	for hp, enabled := range config.AllowFunnel {
		if p, err := hp.Port(); enabled && err == nil && p == port {
			return fmt.Errorf("Funnel enabled on port %d: %w", port, os.ErrExist)
		}
	}
	return nil
}

func setServeRule(config *ipn.ServeConfig, host string, rule option.TailscaleServeRule) error {
	port := servePort(rule)
	if err := checkServePort(config, port); err != nil {
		return err
	}
	previous := config.TCP[port]
	if previous != nil && (previous.HTTP != (rule.HTTP != 0) || previous.HTTPS != (rule.HTTPS != 0) ||
		(previous.TCPForward != "") != (rule.Forward != "") || (previous.TerminateTLS != "") != (rule.TLSTerminatedTCP != 0)) {
		return fmt.Errorf("different Serve protocol on port %d: %w", port, os.ErrExist)
	}
	if rule.Forward != "" {
		var proxyProtocol int
		if previous != nil {
			proxyProtocol = previous.ProxyProtocol
		}
		config.SetTCPForwarding(port, rule.Forward, rule.TLSTerminatedTCP != 0, proxyProtocol, host)
		return nil
	}
	hp := serveHostPort(host, port)
	handler := &ipn.HTTPHandler{Proxy: rule.Proxy}
	if web := config.Web[hp]; web != nil {
		// SetWebHandler removes the other spelling of the mount. Leave it
		// intact and report the collision instead.
		alias := strings.TrimSuffix(rule.Path, "/")
		if alias == rule.Path {
			alias += "/"
		}
		if web.Handlers[alias] != nil {
			return fmt.Errorf("Serve path %q conflicts with %q on port %d: %w", rule.Path, alias, port, os.ErrExist)
		}
		if old := web.Handlers[rule.Path]; old != nil {
			if old.Proxy == "" {
				return fmt.Errorf("native handler at %s%s: %w", hp, rule.Path, os.ErrExist)
			}
			handler = old.Clone()
			handler.Proxy = rule.Proxy
		}
	}
	config.SetWebHandler(handler, host, port, rule.Path, rule.HTTPS != 0, "")
	return nil
}

func listServeRules(config *ipn.ServeConfig, host string) []option.TailscaleServeRule {
	rules := []option.TailscaleServeRule{}
	for port, handler := range config.TCP {
		if handler == nil {
			continue
		}
		if handler.TCPForward != "" {
			rule := option.TailscaleServeRule{Forward: handler.TCPForward}
			if handler.TerminateTLS != "" {
				rule.TLSTerminatedTCP = port
			} else {
				rule.TCP = port
			}
			rules = append(rules, rule)
			continue
		}
		web := config.Web[serveHostPort(host, port)]
		if web == nil || (!handler.HTTPS && !handler.HTTP) {
			continue
		}
		for mount, proxy := range web.Handlers {
			if proxy == nil || proxy.Proxy == "" {
				continue
			}
			rule := option.TailscaleServeRule{Path: mount, Proxy: proxy.Proxy}
			if handler.HTTPS {
				rule.HTTPS = port
			} else {
				rule.HTTP = port
			}
			rules = append(rules, rule)
		}
	}
	slices.SortFunc(rules, func(a, b option.TailscaleServeRule) int {
		return cmp.Or(cmp.Compare(servePort(a), servePort(b)), strings.Compare(a.Path, b.Path))
	})
	return rules
}

func removeServeRule(config *ipn.ServeConfig, host string, port uint16, mount string) error {
	if port == 0 || (mount != "" && !validServePath(mount)) {
		return fmt.Errorf("invalid Serve port or mount path: %w", os.ErrInvalid)
	}
	if err := checkServePort(config, port); err != nil {
		return err
	}
	if config.TCP[port] == nil {
		return fmt.Errorf("Serve port %d: %w", port, os.ErrNotExist)
	}
	if mount != "" {
		hp := serveHostPort(host, port)
		web := config.Web[hp]
		if web == nil || web.Handlers[mount] == nil {
			return fmt.Errorf("Serve path %q on port %d: %w", mount, port, os.ErrNotExist)
		}
		delete(web.Handlers, mount)
		if len(web.Handlers) > 0 {
			return nil
		}
		delete(config.Web, hp)
	}
	for hp := range config.Web {
		if p, err := hp.Port(); err == nil && p == port {
			if mount != "" {
				return nil // Another host still uses this listener.
			}
			delete(config.Web, hp)
		}
	}
	delete(config.TCP, port)
	return nil
}

func updateServeConfig(ctx context.Context, client *local.Client, modify func(*ipn.ServeConfig) error) error {
	// External native writers share this profile's configuration. Reapply the
	// targeted edit to their latest snapshot after an If-Match failure.
	for attempt := 1; ; attempt++ {
		config, err := client.GetServeConfig(ctx)
		if err != nil {
			return err
		}
		if config == nil || config.ETag == "" {
			return fmt.Errorf("missing Tailscale Serve configuration ETag")
		}
		next := config.Clone()
		if err = modify(next); err != nil {
			return err
		}
		if reflect.DeepEqual(config, next) {
			return nil
		}
		err = client.SetServeConfig(ctx, next)
		if !local.IsPreconditionsFailedError(err) || attempt == 5 {
			return err
		}
	}
}

// Initialize before the first management operation as well as on Running. An
// early API edit must survive subsequent network and state notifications.
func (t *Endpoint) withServeConfig(ctx context.Context, work func(*local.Client, string) error) error {
	t.serveAccess.Lock()
	defer t.serveAccess.Unlock()
	pending := len(t.serveRules) > 0 && !t.serveInitialized
	if !pending && work == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	backend := t.localBackend.Load()
	if backend == nil {
		return fmt.Errorf("Tailscale is not ready yet")
	}
	if pending && backend.State() != ipn.Running {
		return fmt.Errorf("Tailscale must be running to initialize Serve")
	}
	if profile := backend.CurrentProfile(); !profile.Valid() || profile.ID() == "" {
		return fmt.Errorf("Tailscale has no active login profile")
	}
	netMap := backend.NetMapNoPeers()
	if netMap == nil || !netMap.SelfNode.Valid() || netMap.SelfNode.Name() == "" {
		return fmt.Errorf("Tailscale node DNS name is unavailable")
	}
	host := strings.ToLower(strings.TrimSuffix(netMap.SelfNode.Name(), "."))
	client, err := t.server.LocalClient()
	if err != nil {
		return err
	}
	if err := t.applyInitialServe(ctx, client, host); err != nil {
		if !t.serveInitialized {
			return err
		}
		t.logger.Error("initialize Tailscale Serve: ", err)
	}
	if work != nil {
		return work(client, host)
	}
	return nil
}

func (t *Endpoint) ListTailscaleServe(ctx context.Context) ([]option.TailscaleServeRule, error) {
	var rules []option.TailscaleServeRule
	err := t.withServeConfig(ctx, func(client *local.Client, host string) error {
		config, err := client.GetServeConfig(ctx)
		if err == nil && config != nil {
			rules = listServeRules(config, host)
		}
		return err
	})
	return rules, err
}

func (t *Endpoint) SetTailscaleServe(ctx context.Context, rule option.TailscaleServeRule) error {
	rule, err := normalizeServeRule(rule)
	if err != nil {
		return err
	}
	return t.withServeConfig(ctx, func(client *local.Client, host string) error {
		return updateServeConfig(ctx, client, func(config *ipn.ServeConfig) error {
			return setServeRule(config, host, rule)
		})
	})
}

func (t *Endpoint) RemoveTailscaleServe(ctx context.Context, port uint16, mount string) error {
	return t.withServeConfig(ctx, func(client *local.Client, host string) error {
		return updateServeConfig(ctx, client, func(config *ipn.ServeConfig) error {
			return removeServeRule(config, host, port, mount)
		})
	})
}
