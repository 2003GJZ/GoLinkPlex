package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	adapterdiscovery "GoLinkPlex/internal/adapter/discovery"
	adapterforwarding "GoLinkPlex/internal/adapter/forwarding"
	adapterp2p "GoLinkPlex/internal/adapter/p2p"
	"GoLinkPlex/internal/adapter/recovery"
	adaptersignaling "GoLinkPlex/internal/adapter/signaling"
	appforwarding "GoLinkPlex/internal/app/forwarding"
	appp2p "GoLinkPlex/internal/app/p2p"
	appproxy "GoLinkPlex/internal/app/proxy"
	apprecovery "GoLinkPlex/internal/app/recovery"
	domainproxy "GoLinkPlex/internal/domain/proxy"
	"GoLinkPlex/internal/domain/session"
	"GoLinkPlex/internal/domain/tunnel"
	"GoLinkPlex/internal/port"
)

func main() {
	listenAddr := flag.String("listen", "127.0.0.1:1080", "SOCKS5 listen address")
	peerID := flag.String("peer", "peer-b", "remote peer id")
	localPeer := flag.String("local-peer", "peer-a", "local peer id")
	rendezvous := flag.String("rendezvous", "peer-a:peer-b", "shared rendezvous key")
	udpListen := flag.String("udp-listen", "0.0.0.0:43100", "local udp listen address for punching")
	dhtListen := flag.String("dht-listen", ":0", "dht udp listen address")
	allowPublic := flag.Bool("public", false, "allow public bind address")
	flag.Parse()

	host, portNum, err := splitAddress(*listenAddr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid listen address: %v\n", err)
		os.Exit(1)
	}

	discovery, err := adapterdiscovery.NewDHTPeerDiscovery(adapterdiscovery.DHTConfig{
		ListenAddr: *dhtListen,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "create dht discovery failed: %v\n", err)
		os.Exit(1)
	}
	defer discovery.Close()

	signalExchange := buildSignalExchange()
	orchestrator := appp2p.NewConnectOrchestrator(discovery, signalExchange, adapterp2p.NewUDPHolePuncher())
	p2pDialer := adapterforwarding.NewP2PStreamDialer(orchestrator, 5*time.Second)

	recoveryManager := apprecovery.NewManager(
		recovery.NewStaticStrategy("p2p-primary", true, session.RouteP2P, "p2p primary route"),
		recovery.NewStaticStrategy("gateway-fallback", true, session.RouteGateway, "gateway fallback is not implemented yet"),
		recovery.NewStaticStrategy("relay-fallback", true, session.RouteRelay, "relay fallback is not implemented yet"),
	)
	routeDialer := adapterforwarding.NewCoreRouteDialer(
		p2pDialer,
		adapterforwarding.NewMockStreamDialer("gateway", nil),
		adapterforwarding.NewMockStreamDialer("relay", nil),
	)
	tunnelDialer := appforwarding.NewResilientDialer(routeDialer, recoveryManager, adapterforwarding.NewMemoryStateStore())
	service := appproxy.NewService(
		adapterforwarding.NewTCPListenerFactory(),
		tunnelDialer,
		adapterforwarding.NewBiDirectionalBridge(),
	)

	spec := domainproxy.Socks5Spec{
		ID:              "p2p-socks5",
		PeerID:          *peerID,
		BindHost:        host,
		BindPort:        portNum,
		AllowPublicBind: *allowPublic,
		EnableNoAuth:    true,
		P2P: tunnel.P2PProfile{
			LocalPeerID:        *localPeer,
			RendezvousKey:      *rendezvous,
			UDPListenAddr:      *udpListen,
			DiscoveryWindow:    10 * time.Second,
			SignalTTL:          5 * time.Minute,
			SignalPollInterval: 500 * time.Millisecond,
			SignalFetchLimit:   8,
			LocalCandidates:    adapterp2p.ResolveLocalCandidate(*udpListen),
		},
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	runtime, err := service.Start(ctx, spec)
	if err != nil {
		fmt.Fprintf(os.Stderr, "start socks5 service failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Go-LinkPlex SOCKS5 listening on %s for peer %s via rendezvous %s\n", runtime.Addr(), spec.PeerID, spec.P2P.RendezvousKey)
	<-ctx.Done()
	_ = runtime.Close()
	if err := runtime.Wait(); err != nil {
		fmt.Fprintf(os.Stderr, "socks5 service stopped with error: %v\n", err)
		os.Exit(1)
	}
}

func splitAddress(address string) (string, uint16, error) {
	host, portText, err := net.SplitHostPort(address)
	if err != nil {
		return "", 0, err
	}
	portNum, err := strconv.ParseUint(portText, 10, 16)
	if err != nil {
		return "", 0, err
	}
	return host, uint16(portNum), nil
}

func buildSignalExchange() port.SignalExchange {
	appID := os.Getenv("GOLINKPLEX_FEISHU_APP_ID")
	appSecret := os.Getenv("GOLINKPLEX_FEISHU_APP_SECRET")
	appToken := os.Getenv("GOLINKPLEX_FEISHU_APP_TOKEN")
	tableID := os.Getenv("GOLINKPLEX_FEISHU_TABLE_ID")
	if appID == "" || appSecret == "" || appToken == "" || tableID == "" {
		return adaptersignaling.NewNullExchange()
	}
	return adaptersignaling.NewFeishuBitableExchange(adaptersignaling.FeishuBitableConfig{
		AppID:     appID,
		AppSecret: appSecret,
		AppToken:  appToken,
		TableID:   tableID,
	}, &http.Client{Timeout: 10 * time.Second})
}
