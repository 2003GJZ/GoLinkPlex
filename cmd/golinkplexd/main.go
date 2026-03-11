package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	adapterdiscovery "GoLinkPlex/internal/adapter/discovery"
	adapterforwarding "GoLinkPlex/internal/adapter/forwarding"
	adapterp2p "GoLinkPlex/internal/adapter/p2p"
	adaptersignaling "GoLinkPlex/internal/adapter/signaling"
	domainp2p "GoLinkPlex/internal/domain/p2p"
	"GoLinkPlex/internal/port"
)

func main() {
	localPeer := flag.String("local-peer", "peer-a", "local peer id")
	remotePeer := flag.String("remote-peer", "peer-b", "remote peer id allowed to connect")
	rendezvous := flag.String("rendezvous", "peer-a:peer-b", "shared rendezvous key")
	udpListen := flag.String("udp-listen", "0.0.0.0:43100", "udp listen address for punched traffic")
	dhtListen := flag.String("dht-listen", ":0", "dht udp listen address")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	discovery, err := adapterdiscovery.NewDHTPeerDiscovery(adapterdiscovery.DHTConfig{
		ListenAddr: *dhtListen,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "create dht discovery failed: %v\n", err)
		os.Exit(1)
	}
	defer discovery.Close()

	signalExchange := newSignalExchange()

	packetConn, err := net.ListenPacket("udp", *udpListen)
	if err != nil {
		fmt.Fprintf(os.Stderr, "listen p2p udp socket failed: %v\n", err)
		os.Exit(1)
	}
	defer packetConn.Close()

	spec := domainp2p.ConnectSpec{
		LocalPeerID:        *localPeer,
		RemotePeerID:       *remotePeer,
		RendezvousKey:      *rendezvous,
		PunchConfig:        domainp2p.PunchConfig{LocalListenAddr: *udpListen, Attempts: 3, ProbeInterval: 100 * time.Millisecond},
		DiscoveryWindow:    30 * time.Second,
		SignalTTL:          5 * time.Minute,
		SignalPollInterval: 500 * time.Millisecond,
		SignalFetchLimit:   8,
		LocalCandidates:    adapterp2p.ResolveLocalCandidate(packetConn.LocalAddr().String()),
	}
	runtime := adapterp2p.NewResponderRuntime(
		discovery,
		signalExchange,
		adapterp2p.NewAcceptRuntime(packetConn, adapterforwarding.NewBiDirectionalBridge(), 5*time.Second),
		spec,
	)

	fmt.Printf("Go-LinkPlex responder listening on %s for local=%s remote=%s rendezvous=%s\n", packetConn.LocalAddr(), *localPeer, *remotePeer, *rendezvous)
	if err := runtime.Serve(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "responder stopped with error: %v\n", err)
		os.Exit(1)
	}
}

func newSignalExchange() port.SignalExchange {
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
