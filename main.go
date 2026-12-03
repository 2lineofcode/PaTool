package main

import (
	"embed"
	"io/fs"
	"log"
	"net"
	"net/netip"
	"os"

	"github.com/pires/go-proxyproto"

	"patool/internal/app"
)

//go:embed web/dist
var assets embed.FS

func main() {
	dist, err := fs.Sub(assets, "web/dist")
	if err != nil {
		log.Fatal(err)
	}
	server, err := app.NewAuthenticatedServer(dist, ".appdata")
	if err != nil {
		log.Fatal(err)
	}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		log.Fatal(err)
	}
	if proxyIP := os.Getenv("PATOOL_TERMINAL_PROXY_IP"); proxyIP != "" {
		ip, err := netip.ParseAddr(proxyIP)
		if err != nil {
			log.Fatal(err)
		}
		listener = &proxyproto.Listener{
			Listener: listener,
			ConnPolicy: proxyproto.MustPolicyFromRanges(
				[]string{ip.String()}, proxyproto.REQUIRE, proxyproto.SKIP,
			),
			ReadHeaderTimeout: server.ReadHeaderTimeout,
		}
	}
	log.Printf("Patool listening on %s", server.Addr)
	log.Fatal(server.Serve(listener))
}
