// This test-only control plane advertises a private DERP and a certificate
// domain for each node. It uses tailscale.com in a separate fixture module,
// independent of sing-box's sing-tailscale backend. Run it only on the test's
// internal network.
package main

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"

	"tailscale.com/derp/derpserver"
	"tailscale.com/tailcfg"
	"tailscale.com/tstest/integration/testcontrol"
	"tailscale.com/types/key"
)

func main() {
	if len(os.Args) == 3 && os.Args[1] == "backend" {
		// Echo the negotiated protocol so the test can distinguish HTTP/1
		// from Serve's dedicated HTTP/2-to-h2c gRPC transport.
		protocols := new(http.Protocols)
		protocols.SetHTTP1(true)
		protocols.SetUnencryptedHTTP2(true)
		mux := http.NewServeMux()
		mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, r.Proto+" "+os.Args[2])
		})
		server := &http.Server{Addr: "127.0.0.1:" + os.Args[2], Handler: mux, Protocols: protocols}
		log.Fatal(server.ListenAndServe())
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		log.Fatal(err)
	}
	var ip netip.Addr
	for _, addr := range addrs {
		if prefix, err := netip.ParsePrefix(addr.String()); err == nil && prefix.Addr().Is4() && !prefix.Addr().IsLoopback() {
			ip = prefix.Addr()
			break
		}
	}
	if !ip.IsValid() {
		log.Fatal("missing container IPv4 address")
	}
	ln, err := net.Listen("tcp4", ":443")
	if err != nil {
		log.Fatal(err)
	}
	derp := httptest.NewUnstartedServer(derpserver.Handler(derpserver.New(key.NewNode(), log.Printf)))
	derp.Listener.Close()
	derp.Listener = ln
	derp.StartTLS()
	node := &tailcfg.DERPNode{
		Name: "local-1", RegionID: 1, HostName: ip.String(), IPv4: ip.String(),
		IPv6: "none", STUNPort: -1, InsecureForTests: true,
	}
	control := &testcontrol.Server{
		ExplicitBaseURL: "http://" + ip.String(), AllNodesSameUser: true, AllOnline: true,
		RequireAuthKey: "test-only", MagicDNSDomain: "serve.test",
		DNSConfig: &tailcfg.DNSConfig{Proxied: true, Domains: []string{"serve.test"}},
		DERPMap: &tailcfg.DERPMap{Regions: map[int]*tailcfg.DERPRegion{
			1: {RegionID: 1, RegionCode: "local", Nodes: []*tailcfg.DERPNode{node}},
		}},
	}
	log.Fatal(http.ListenAndServe(":80", control))
}
