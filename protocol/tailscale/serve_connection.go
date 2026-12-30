//go:build with_tailscale

package tailscale

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/bufio"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"golang.org/x/net/http2"
)

func (t *Endpoint) serveConnection(ctx context.Context, conn net.Conn, onClose N.CloseHandlerFunc, rules []option.TailscaleServeRule, host string) {
	var result error
	defer func() {
		conn.Close()
		if onClose != nil {
			onClose(result)
		}
	}()
	rawConn := conn
	stop := context.AfterFunc(ctx, func() { rawConn.Close() })
	defer stop()
	rule := rules[0]
	var tlsConfig *tls.Config
	if rule.HTTPS != 0 || rule.TLSTerminatedTCP != 0 {
		tlsConfig = &tls.Config{
			MinVersion: tls.VersionTLS12,
			GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
				if host == "" || hello.ServerName != "" && !strings.EqualFold(strings.TrimSuffix(hello.ServerName, "."), host) {
					return nil, errors.New("invalid Tailscale Serve TLS name")
				}
				cert, key, err := t.GetTailscaleCertificate(hello.Context(), host, 0)
				if err != nil {
					return nil, err
				}
				pair, err := tls.X509KeyPair(cert, key)
				return &pair, err
			},
		}
	}
	if rule.Forward == "" {
		result = t.serveWebConnection(ctx, conn, rules, host, tlsConfig)
		return
	}
	if tlsConfig != nil {
		tlsConn := tls.Server(conn, tlsConfig)
		handshakeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		result = tlsConn.HandshakeContext(handshakeCtx)
		cancel()
		if result != nil {
			return
		}
		defer tlsConn.Close()
		conn = tlsConn
	}
	backend, err := t.wrapUnderlayDialer(t.controlDialer).DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr(rule.Forward))
	if err != nil {
		result = err
		return
	}
	defer backend.Close()
	result = bufio.CopyConn(ctx, conn, backend)
}

func (t *Endpoint) serveWebConnection(ctx context.Context, conn net.Conn, rules []option.TailscaleServeRule, host string, tlsConfig *tls.Config) error {
	proxies := make(map[string]http.Handler, len(rules))
	for _, rule := range rules {
		target, err := url.Parse(rule.Proxy)
		if err != nil {
			return err
		}
		transport := &http.Transport{
			DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
				return t.wrapUnderlayDialer(t.controlDialer).DialContext(ctx, network, M.ParseSocksaddr(address))
			},
			TLSHandshakeTimeout: 10 * time.Second,
			ForceAttemptHTTP2:   true,
		}
		if target.Scheme == "https+insecure" {
			target.Scheme = "https"
			transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} // explicit per-rule opt-in
		}
		defer transport.CloseIdleConnections()
		var localDialer net.Dialer
		h2c := &http2.Transport{
			AllowHTTP: true,
			DialTLSContext: func(ctx context.Context, network, address string, _ *tls.Config) (net.Conn, error) {
				return localDialer.DialContext(ctx, network, address)
			},
		}
		defer h2c.CloseIdleConnections()
		proxy := func(roundTripper http.RoundTripper) http.Handler {
			return &httputil.ReverseProxy{
				Transport: roundTripper,
				Rewrite: func(r *httputil.ProxyRequest) {
					for key := range r.Out.Header {
						if strings.HasPrefix(strings.ToLower(key), "tailscale-") {
							delete(r.Out.Header, key)
						}
					}
					r.SetURL(target)
					r.Out.Host = r.In.Host
					r.SetXForwarded()
				},
			}
		}
		ordinary, grpc := proxy(transport), proxy(h2c)
		proxies[rule.Path] = http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
			if target.Scheme == "http" && request.ProtoMajor == 2 && strings.HasPrefix(request.Header.Get("Content-Type"), "application/grpc") {
				grpc.ServeHTTP(w, request)
			} else {
				ordinary.ServeHTTP(w, request)
			}
		})
	}
	listener := &serveConnListener{conn: conn, done: make(chan struct{})}
	var httpConn net.Conn = &serveWebConn{Conn: conn, done: listener.Close}
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	if tlsConfig != nil {
		protocols.SetHTTP2(true)
		tlsConfig.NextProtos = []string{"h2", "http/1.1"}
		httpConn = tls.Server(httpConn, tlsConfig)
	}
	listener.conn = httpConn
	server := &http.Server{
		BaseContext:       func(net.Listener) context.Context { return ctx },
		Protocols:         protocols,
		TLSConfig:         tlsConfig,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       90 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
			requestHost, _, err := net.SplitHostPort(request.Host)
			if err != nil {
				requestHost = request.Host
			}
			if host == "" || !strings.EqualFold(strings.TrimSuffix(requestHost, "."), host) {
				http.Error(w, "invalid Tailscale Serve host", http.StatusMisdirectedRequest)
				return
			}
			mount := matchServeMount(rules, request.URL.Path)
			if mount == "" {
				http.NotFound(w, request)
				return
			}
			prefix := strings.TrimSuffix(mount, "/")
			http.StripPrefix(prefix, proxies[mount]).ServeHTTP(w, request)
		}),
	}
	err := server.Serve(listener)
	if errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}

func matchServeMount(rules []option.TailscaleServeRule, requestPath string) string {
	cleanPath := path.Clean(requestPath)
	if cleanPath != "/" && strings.HasSuffix(requestPath, "/") {
		cleanPath += "/"
	}
	best := ""
	for _, rule := range rules {
		prefix := strings.TrimSuffix(rule.Path, "/")
		if len(rule.Path) > len(best) && (cleanPath == rule.Path || cleanPath == prefix || strings.HasPrefix(cleanPath, prefix+"/")) {
			best = rule.Path
		}
	}
	return best
}

// Serve over the authenticated tunnel connection, never a host TCP listener.
type serveConnListener struct {
	conn      net.Conn
	delivered bool
	done      chan struct{}
	closeOnce sync.Once
}

func (l *serveConnListener) Accept() (net.Conn, error) {
	if !l.delivered {
		l.delivered = true
		return l.conn, nil
	}
	<-l.done
	return nil, net.ErrClosed
}

func (l *serveConnListener) Addr() net.Addr { return l.conn.LocalAddr() }

func (l *serveConnListener) Close() error {
	l.closeOnce.Do(func() { close(l.done) })
	return nil
}

type serveWebConn struct {
	net.Conn
	done func() error
}

func (c *serveWebConn) Close() error {
	err := c.Conn.Close()
	c.done()
	return err
}
