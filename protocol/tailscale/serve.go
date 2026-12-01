//go:build with_tailscale

package tailscale

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tailscale"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service/filemanager"
)

var _ adapter.TailscaleServeEndpoint = (*Endpoint)(nil)

func servePort(rule option.TailscaleServeRule) uint16 {
	return max(rule.HTTP, rule.HTTPS, rule.TCP, rule.TLSTerminatedTCP)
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

// sing-tailscale has no native LocalAPI Serve store. Keep the background
// listeners in an endpoint-owned file for each control-plane node identity.
type serveProfile struct {
	id   string
	user int64
}

type serveTable struct {
	profile serveProfile
	rules   []option.TailscaleServeRule // immutable, ordered by port and then path
}

func snapshotServeProfile(snapshot *tailscale.Snapshot) serveProfile {
	if snapshot == nil || !snapshot.Online || snapshot.Network == nil || snapshot.Network.Self == nil {
		return serveProfile{}
	}
	self := snapshot.Network.Self
	return serveProfile{self.StableID, self.User}
}

func prepareServeRules(rules []option.TailscaleServeRule) ([]option.TailscaleServeRule, error) {
	var prepared []option.TailscaleServeRule
	for index, rule := range rules {
		rule, err := normalizeServeRule(rule)
		if err == nil {
			for _, previous := range prepared {
				if servePort(previous) == servePort(rule) && previous.Path == rule.Path {
					err = fmt.Errorf("duplicate listener on port %d at %q: %w", servePort(rule), rule.Path, os.ErrInvalid)
					break
				}
			}
		}
		if err == nil {
			prepared, err = setServeRule(prepared, rule)
		}
		if err != nil {
			return nil, fmt.Errorf("serve[%d]: %w", index, err)
		}
	}
	return prepared, nil
}

// The caller owns rules and can discard it on error to roll back a batch.
func setServeRule(rules []option.TailscaleServeRule, rule option.TailscaleServeRule) ([]option.TailscaleServeRule, error) {
	port := servePort(rule)
	for index, previous := range rules {
		if servePort(previous) != port {
			continue
		}
		if previous.HTTP != rule.HTTP || previous.HTTPS != rule.HTTPS || previous.TCP != rule.TCP || previous.TLSTerminatedTCP != rule.TLSTerminatedTCP {
			return nil, fmt.Errorf("different Serve protocol on port %d: %w", port, os.ErrExist)
		}
		if previous.Path == rule.Path {
			rules[index] = rule
			return rules, nil
		}
		if strings.TrimSuffix(previous.Path, "/") == strings.TrimSuffix(rule.Path, "/") {
			return nil, fmt.Errorf("Serve path %q conflicts with %q on port %d: %w", rule.Path, previous.Path, port, os.ErrExist)
		}
	}
	return append(rules, rule), nil
}

func removeServeRule(rules []option.TailscaleServeRule, port uint16, mount string) ([]option.TailscaleServeRule, error) {
	if port == 0 || mount != "" && !validServePath(mount) {
		return nil, fmt.Errorf("invalid Serve port or mount path: %w", os.ErrInvalid)
	}
	updated := slices.DeleteFunc(rules, func(rule option.TailscaleServeRule) bool {
		return servePort(rule) == port && (mount == "" || mount == rule.Path)
	})
	if len(updated) == len(rules) {
		return nil, fmt.Errorf("no Serve rule for port %d at %q: %w", port, mount, os.ErrNotExist)
	}
	return updated, nil
}

func mergeServeRules(stored, baseline []option.TailscaleServeRule, check func(uint16) error) ([]option.TailscaleServeRule, error) {
	next := slices.Clone(stored)
	for index, rule := range baseline {
		err := check(servePort(rule))
		if err == nil {
			next, err = setServeRule(next, rule)
		}
		if err != nil {
			return nil, fmt.Errorf("serve[%d]: %w", index, err)
		}
	}
	return next, nil
}

func (t *Endpoint) servePath(profile serveProfile) string {
	identity := fmt.Sprintf("%q/%d/%q", t.serveControlURL, profile.user, profile.id)
	return filepath.Join(t.stateDirectory, fmt.Sprintf("serve-%x.json", sha256.Sum256([]byte(identity))))
}

func readServeRules(ctx context.Context, name string) ([]option.TailscaleServeRule, error) {
	data, err := filemanager.ReadFile(ctx, name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var rules []option.TailscaleServeRule
	if err = json.Unmarshal(data, &rules); err != nil {
		return nil, err
	}
	return prepareServeRules(rules)
}

func writeServeRules(ctx context.Context, name string, rules []option.TailscaleServeRule) error {
	data, err := json.Marshal(rules)
	if err != nil {
		return err
	}
	return filemanager.WriteFileAtomic(ctx, name, data, 0o600)
}

func (t *Endpoint) checkServePort(snapshot *tailscale.Snapshot, port uint16) error {
	for _, prefix := range snapshot.Network.Self.Addresses {
		if t.client.LocalService(N.NetworkTCP, netip.AddrPort{}, netip.AddrPortFrom(prefix.Addr(), port)) != tailscale.LocalServiceNone {
			return fmt.Errorf("Tailscale local service on port %d: %w", port, os.ErrExist)
		}
	}
	return nil
}

func (t *Endpoint) publishServe(profile serveProfile, rules []option.TailscaleServeRule) {
	slices.SortFunc(rules, func(a, b option.TailscaleServeRule) int {
		return cmp.Or(cmp.Compare(servePort(a), servePort(b)), strings.Compare(a.Path, b.Path))
	})
	t.serveActive.Store(&serveTable{profile, rules})
}

func (t *Endpoint) withServeConfig(ctx context.Context, work func(*tailscale.Snapshot, []option.TailscaleServeRule) ([]option.TailscaleServeRule, error)) error {
	t.serveAccess.Lock()
	defer t.serveAccess.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	snapshot := t.currentSnapshot()
	profile := snapshotServeProfile(snapshot)
	if profile.id == "" {
		return tailscale.ErrNotReady
	}
	name := t.servePath(profile)
	current := t.serveActive.Load()
	if current == nil || current.profile != profile {
		stored, err := readServeRules(ctx, name)
		if err != nil {
			return err
		}
		if !t.serveInitialized[profile] {
			next, err := mergeServeRules(stored, t.serveRules, func(port uint16) error {
				return t.checkServePort(snapshot, port)
			})
			switch {
			case errors.Is(err, os.ErrExist):
				// A conflict is terminal for startup: a runtime removal must
				// not cause the baseline to be applied again.
				t.logger.Error("initialize Tailscale Serve: ", err)
			case err != nil:
				return err
			case !slices.Equal(stored, next):
				if err := writeServeRules(ctx, name, next); err != nil {
					return err
				}
				stored = next
			}
			t.serveInitialized[profile] = true
		}
		t.publishServe(profile, stored)
		current = t.serveActive.Load()
	}
	if work == nil {
		return nil
	}
	next, err := work(snapshot, slices.Clone(current.rules))
	if err != nil || slices.Equal(next, current.rules) {
		return err
	}
	if err := writeServeRules(ctx, name, next); err != nil {
		return err
	}
	t.publishServe(profile, next)
	return nil
}

func (t *Endpoint) watchServe(ctx context.Context) {
	delay := time.Second
	for ctx.Err() == nil {
		snapshot := t.client.Snapshot()
		var retry <-chan time.Time
		if snapshotServeProfile(snapshot).id != "" {
			if err := t.withServeConfig(ctx, nil); err != nil && ctx.Err() == nil && !errors.Is(err, tailscale.ErrNotReady) {
				t.logger.Warn("initialize Tailscale Serve, retrying: ", err)
				retry = time.After(delay)
				delay = min(2*delay, time.Minute)
			} else {
				delay = time.Second
			}
		}
		select {
		case <-ctx.Done():
		case <-snapshot.Changed:
		case <-retry:
		}
	}
}

func (t *Endpoint) ListTailscaleServe(ctx context.Context) ([]option.TailscaleServeRule, error) {
	var listed []option.TailscaleServeRule
	err := t.withServeConfig(ctx, func(_ *tailscale.Snapshot, rules []option.TailscaleServeRule) ([]option.TailscaleServeRule, error) {
		listed = rules
		return rules, nil
	})
	return listed, err
}

func (t *Endpoint) SetTailscaleServe(ctx context.Context, rule option.TailscaleServeRule) error {
	rule, err := normalizeServeRule(rule)
	if err != nil {
		return err
	}
	return t.withServeConfig(ctx, func(snapshot *tailscale.Snapshot, rules []option.TailscaleServeRule) ([]option.TailscaleServeRule, error) {
		if err := t.checkServePort(snapshot, servePort(rule)); err != nil {
			return nil, err
		}
		return setServeRule(rules, rule)
	})
}

func (t *Endpoint) RemoveTailscaleServe(ctx context.Context, port uint16, mount string) error {
	return t.withServeConfig(ctx, func(_ *tailscale.Snapshot, rules []option.TailscaleServeRule) ([]option.TailscaleServeRule, error) {
		return removeServeRule(rules, port, mount)
	})
}

func (t *Endpoint) lookupServe(destination netip.AddrPort) ([]option.TailscaleServeRule, string) {
	table := t.serveActive.Load()
	if table == nil || len(table.rules) == 0 {
		return nil, ""
	}
	snapshot := t.currentSnapshot()
	if snapshotServeProfile(snapshot) != table.profile || !snapshot.IsLocalAddress(destination.Addr().Unmap()) {
		return nil, ""
	}
	port := destination.Port()
	start, _ := slices.BinarySearchFunc(table.rules, port, func(rule option.TailscaleServeRule, port uint16) int {
		return cmp.Compare(servePort(rule), port)
	})
	end := start
	for end < len(table.rules) && servePort(table.rules[end]) == port {
		end++
	}
	return table.rules[start:end], strings.ToLower(strings.TrimSuffix(snapshot.Network.Self.Name, "."))
}
