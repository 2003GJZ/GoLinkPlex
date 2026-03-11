package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	domainproxy "GoLinkPlex/internal/domain/proxy"
)

func main() {
	mode := flag.String("mode", "client", "chat mode: server or client")
	listenAddr := flag.String("listen", "127.0.0.1:19090", "server listen address")
	targetAddr := flag.String("target", "127.0.0.1:19090", "client target address")
	socksAddr := flag.String("socks5", "", "optional local socks5 proxy address, e.g. 127.0.0.1:1080")
	name := flag.String("name", "", "display name shown to the remote side")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch strings.ToLower(*mode) {
	case "server":
		if err := runServer(ctx, *listenAddr, fallbackName(*name, "server")); err != nil && !errors.Is(err, context.Canceled) {
			fmt.Fprintf(os.Stderr, "chat server failed: %v\n", err)
			os.Exit(1)
		}
	case "client":
		if err := runClient(ctx, *targetAddr, *socksAddr, fallbackName(*name, "client")); err != nil && !errors.Is(err, context.Canceled) {
			fmt.Fprintf(os.Stderr, "chat client failed: %v\n", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "unsupported mode %q, want server or client\n", *mode)
		os.Exit(1)
	}
}

func runServer(ctx context.Context, listenAddr string, name string) error {
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return err
	}
	defer ln.Close()

	fmt.Printf("chat server listening on %s\n", ln.Addr())
	fmt.Println("waiting for one client; type /quit to exit")

	type acceptResult struct {
		conn net.Conn
		err  error
	}
	accepted := make(chan acceptResult, 1)
	go func() {
		conn, acceptErr := ln.Accept()
		accepted <- acceptResult{conn: conn, err: acceptErr}
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case result := <-accepted:
		if result.err != nil {
			return result.err
		}
		defer result.conn.Close()
		fmt.Printf("client connected from %s\n", result.conn.RemoteAddr())
		return runChatSession(ctx, result.conn, name)
	}
}

func runClient(ctx context.Context, targetAddr string, socksAddr string, name string) error {
	var (
		conn net.Conn
		err  error
	)
	if socksAddr == "" {
		dialer := &net.Dialer{Timeout: 5 * time.Second}
		conn, err = dialer.DialContext(ctx, "tcp", targetAddr)
	} else {
		conn, err = dialViaSocks5(ctx, socksAddr, targetAddr)
	}
	if err != nil {
		return err
	}
	defer conn.Close()

	fmt.Printf("connected to %s", targetAddr)
	if socksAddr != "" {
		fmt.Printf(" via SOCKS5 %s", socksAddr)
	}
	fmt.Println()
	fmt.Println("type text and press Enter; type /quit to exit")

	return runChatSession(ctx, conn, name)
}

func runChatSession(ctx context.Context, conn net.Conn, name string) error {
	done := make(chan error, 2)

	go func() {
		done <- readRemote(conn)
	}()
	go func() {
		done <- writeLocal(ctx, conn, name)
	}()

	select {
	case <-ctx.Done():
		_ = conn.Close()
		return ctx.Err()
	case err := <-done:
		_ = conn.Close()
		if errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
			return nil
		}
		return err
	}
}

func readRemote(conn net.Conn) error {
	scanner := bufio.NewScanner(conn)
	for scanner.Scan() {
		fmt.Printf("remote> %s\n", scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	fmt.Println("remote closed the chat")
	return io.EOF
}

func writeLocal(ctx context.Context, conn net.Conn, name string) error {
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "/quit" {
			return nil
		}
		if _, err := fmt.Fprintf(conn, "%s: %s\n", name, line); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return io.EOF
}

func dialViaSocks5(ctx context.Context, socksAddr string, targetAddr string) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", socksAddr)
	if err != nil {
		return nil, fmt.Errorf("dial socks5 proxy: %w", err)
	}

	if _, err := conn.Write([]byte{domainproxy.Version5, 0x01, domainproxy.MethodNoAuth}); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("write socks5 greeting: %w", err)
	}
	reply := make([]byte, 2)
	if _, err := io.ReadFull(conn, reply); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("read socks5 method selection: %w", err)
	}
	if reply[0] != domainproxy.Version5 || reply[1] != domainproxy.MethodNoAuth {
		_ = conn.Close()
		return nil, fmt.Errorf("socks5 proxy rejected no-auth method: %v", reply)
	}

	request, err := buildConnectRequest(targetAddr)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	if _, err := conn.Write(request); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("write socks5 connect request: %w", err)
	}
	if err := readConnectReply(conn); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

func buildConnectRequest(targetAddr string) ([]byte, error) {
	host, portText, err := net.SplitHostPort(targetAddr)
	if err != nil {
		return nil, fmt.Errorf("split target address: %w", err)
	}
	port, err := net.LookupPort("tcp", portText)
	if err != nil {
		return nil, fmt.Errorf("parse target port: %w", err)
	}

	payload := []byte{domainproxy.Version5, domainproxy.CommandConnect, 0x00}
	if ip := net.ParseIP(host); ip != nil {
		if ip4 := ip.To4(); ip4 != nil {
			payload = append(payload, domainproxy.AddressIPv4)
			payload = append(payload, ip4...)
		} else {
			payload = append(payload, domainproxy.AddressIPv6)
			payload = append(payload, ip.To16()...)
		}
	} else {
		if len(host) > 255 {
			return nil, fmt.Errorf("target host too long for socks5 domain: %s", host)
		}
		payload = append(payload, domainproxy.AddressDomain, byte(len(host)))
		payload = append(payload, host...)
	}

	portBuf := make([]byte, 2)
	binary.BigEndian.PutUint16(portBuf, uint16(port))
	payload = append(payload, portBuf...)
	return payload, nil
}

func readConnectReply(conn net.Conn) error {
	header := make([]byte, 4)
	if _, err := io.ReadFull(conn, header); err != nil {
		return fmt.Errorf("read socks5 connect reply: %w", err)
	}
	if header[0] != domainproxy.Version5 {
		return fmt.Errorf("invalid socks5 reply version: %d", header[0])
	}
	if header[1] != domainproxy.ReplySucceeded {
		return fmt.Errorf("socks5 connect rejected with code %d", header[1])
	}

	var addrLen int
	switch header[3] {
	case domainproxy.AddressIPv4:
		addrLen = net.IPv4len
	case domainproxy.AddressIPv6:
		addrLen = net.IPv6len
	case domainproxy.AddressDomain:
		size := make([]byte, 1)
		if _, err := io.ReadFull(conn, size); err != nil {
			return fmt.Errorf("read socks5 domain size: %w", err)
		}
		addrLen = int(size[0])
	default:
		return fmt.Errorf("unsupported socks5 bind address type: %d", header[3])
	}

	if addrLen > 0 {
		addr := make([]byte, addrLen)
		if _, err := io.ReadFull(conn, addr); err != nil {
			return fmt.Errorf("read socks5 bind address: %w", err)
		}
	}

	port := make([]byte, 2)
	if _, err := io.ReadFull(conn, port); err != nil {
		return fmt.Errorf("read socks5 bind port: %w", err)
	}
	return nil
}

func fallbackName(name string, defaultName string) string {
	if strings.TrimSpace(name) == "" {
		return defaultName
	}
	return name
}
