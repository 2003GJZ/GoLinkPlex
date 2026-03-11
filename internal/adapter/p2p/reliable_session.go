package p2p

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	domainp2p "GoLinkPlex/internal/domain/p2p"
	"GoLinkPlex/internal/domain/transport"
	"GoLinkPlex/internal/port"
)

const (
	defaultPayloadSize = 1024
	defaultRTO         = 200 * time.Millisecond
)

type inboundPacket struct {
	header  transport.LPLayerHeader
	payload []byte
}

type AcceptRuntime struct {
	conn        net.PacketConn
	bridge      port.StreamBridge
	dialTimeout time.Duration

	mu       sync.Mutex
	sessions map[string]*ReliableUDPConn
}

func NewAcceptRuntime(conn net.PacketConn, bridge port.StreamBridge, dialTimeout time.Duration) *AcceptRuntime {
	if dialTimeout <= 0 {
		dialTimeout = 5 * time.Second
	}
	return &AcceptRuntime{
		conn:        conn,
		bridge:      bridge,
		dialTimeout: dialTimeout,
		sessions:    make(map[string]*ReliableUDPConn),
	}
}

func (r *AcceptRuntime) Serve(ctx context.Context) error {
	if r.conn == nil || r.bridge == nil {
		return fmt.Errorf("accept runtime dependencies are not fully configured")
	}

	buf := make([]byte, 64*1024)
	for {
		_ = r.conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
		n, addr, err := r.conn.ReadFrom(buf)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				continue
			}
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}

		udpAddr, ok := addr.(*net.UDPAddr)
		if !ok {
			continue
		}
		packet := append([]byte(nil), buf[:n]...)
		if bytes.Equal(packet, []byte("golinkplex-punch")) {
			_, _ = r.conn.WriteTo(packet, udpAddr)
			continue
		}

		header, payload, err := domainp2p.ParseDatagram(packet)
		if err != nil {
			continue
		}

		if session := r.session(udpAddr.String()); session != nil {
			session.HandleInbound(header, payload)
			continue
		}

		if header.StreamID != domainp2p.StreamIDControl {
			continue
		}
		if err := r.handleOpen(ctx, udpAddr, header, payload); err != nil {
			_ = r.sendOpenAck(udpAddr, header.Sequence, false, err.Error())
		}
	}
}

func (r *AcceptRuntime) handleOpen(ctx context.Context, remote *net.UDPAddr, header transport.LPLayerHeader, payload []byte) error {
	frame, err := domainp2p.ParseControlFrame(payload)
	if err != nil {
		return err
	}
	if frame.Opcode != domainp2p.OpcodeOpen {
		return fmt.Errorf("unexpected control opcode %d", frame.Opcode)
	}

	var open domainp2p.OpenPayload
	if err := frame.DecodeBody(&open); err != nil {
		return err
	}
	if open.Network == "" {
		open.Network = "tcp"
	}

	ctx, cancel := context.WithTimeout(ctx, r.dialTimeout)
	defer cancel()

	target, err := (&net.Dialer{}).DialContext(ctx, open.Network, net.JoinHostPort(open.Host, fmt.Sprintf("%d", open.Port)))
	if err != nil {
		return fmt.Errorf("dial target: %w", err)
	}

	session := NewReliableUDPConn(r.conn, remote, false, func() {
		r.mu.Lock()
		delete(r.sessions, remote.String())
		r.mu.Unlock()
	}, 2, 2)
	r.mu.Lock()
	r.sessions[remote.String()] = session
	r.mu.Unlock()

	if err := r.sendOpenAck(remote, header.Sequence, true, ""); err != nil {
		_ = target.Close()
		session.Close()
		return err
	}

	go func() {
		_ = r.bridge.Bridge(context.Background(), session, target)
		_ = session.Close()
		_ = target.Close()
	}()

	return nil
}

func (r *AcceptRuntime) sendOpenAck(remote *net.UDPAddr, ack uint32, ok bool, message string) error {
	payload, err := domainp2p.MarshalControlFrame(domainp2p.ControlFrame{
		Opcode: domainp2p.OpcodeOpenAck,
		Body:   domainp2p.OpenAckPayload{OK: ok, Error: message},
	})
	if err != nil {
		return err
	}
	packet, err := domainp2p.MarshalDatagram(transport.LPLayerHeader{
		Version:  1,
		StreamID: domainp2p.StreamIDControl,
		Sequence: 1,
		Ack:      ack,
		Window:   1,
	}, payload)
	if err != nil {
		return err
	}
	_, err = r.conn.WriteTo(packet, remote)
	return err
}

func (r *AcceptRuntime) session(key string) *ReliableUDPConn {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sessions[key]
}

func DialSession(ctx context.Context, conn net.PacketConn, remote *net.UDPAddr, open domainp2p.OpenPayload) (*ReliableUDPConn, error) {
	if conn == nil || remote == nil {
		return nil, fmt.Errorf("dial session requires packet conn and remote addr")
	}

	payload, err := domainp2p.MarshalControlFrame(domainp2p.ControlFrame{
		Opcode: domainp2p.OpcodeOpen,
		Body:   open,
	})
	if err != nil {
		return nil, err
	}
	packet, err := domainp2p.MarshalDatagram(transport.LPLayerHeader{
		Version:  1,
		StreamID: domainp2p.StreamIDControl,
		Sequence: 1,
		Window:   1,
	}, payload)
	if err != nil {
		return nil, err
	}
	if _, err := conn.WriteTo(packet, remote); err != nil {
		return nil, fmt.Errorf("send open frame: %w", err)
	}

	buf := make([]byte, 64*1024)
	for {
		if deadline, ok := ctx.Deadline(); ok {
			_ = conn.SetReadDeadline(deadline)
		} else {
			_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		}
		n, addr, err := conn.ReadFrom(buf)
		if err != nil {
			return nil, fmt.Errorf("read open ack: %w", err)
		}
		if addr.String() != remote.String() {
			continue
		}
		header, payload, err := domainp2p.ParseDatagram(buf[:n])
		if err != nil {
			continue
		}
		if header.StreamID != domainp2p.StreamIDControl {
			continue
		}
		frame, err := domainp2p.ParseControlFrame(payload)
		if err != nil || frame.Opcode != domainp2p.OpcodeOpenAck {
			continue
		}
		var ack domainp2p.OpenAckPayload
		if err := frame.DecodeBody(&ack); err != nil {
			return nil, err
		}
		if !ack.OK {
			if ack.Error == "" {
				ack.Error = "remote rejected open request"
			}
			return nil, fmt.Errorf(ack.Error)
		}
		session := NewReliableUDPConn(conn, remote, true, nil, 2, header.Sequence+1)
		go session.readLoop()
		return session, nil
	}
}

type ReliableUDPConn struct {
	conn      net.PacketConn
	remote    *net.UDPAddr
	ownsConn  bool
	closeFn   func()
	packetCh  chan inboundPacket
	readCh    chan []byte
	closed    chan struct{}
	closeOnce sync.Once

	writeMu sync.Mutex

	mu          sync.Mutex
	nextSendSeq uint32
	nextRecvSeq uint32
	ackWaitSeq  uint32
	ackWaitCh   chan struct{}
	readBuf     bytes.Buffer
	readErr     error
	readDL      time.Time
	writeDL     time.Time
	window      *transport.SlidingWindow
}

func NewReliableUDPConn(conn net.PacketConn, remote *net.UDPAddr, ownsConn bool, closeFn func(), nextSendSeq uint32, nextRecvSeq uint32) *ReliableUDPConn {
	if nextSendSeq == 0 {
		nextSendSeq = 2
	}
	if nextRecvSeq == 0 {
		nextRecvSeq = 2
	}
	session := &ReliableUDPConn{
		conn:        conn,
		remote:      remote,
		ownsConn:    ownsConn,
		closeFn:     closeFn,
		packetCh:    make(chan inboundPacket, 32),
		readCh:      make(chan []byte, 32),
		closed:      make(chan struct{}),
		nextSendSeq: nextSendSeq,
		nextRecvSeq: nextRecvSeq,
		window: transport.NewSlidingWindow(transport.SlidingWindowConfig{
			MinSize:     1,
			MaxSize:     32,
			InitialSize: 1,
			MTUBytes:    transport.HeaderSize + defaultPayloadSize,
		}),
	}
	go session.packetLoop()
	return session
}

func (c *ReliableUDPConn) HandleInbound(header transport.LPLayerHeader, payload []byte) {
	select {
	case c.packetCh <- inboundPacket{header: header, payload: append([]byte(nil), payload...)}:
	case <-c.closed:
	}
}

func (c *ReliableUDPConn) readLoop() {
	buf := make([]byte, 64*1024)
	for {
		select {
		case <-c.closed:
			return
		default:
		}

		_ = c.conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
		n, addr, err := c.conn.ReadFrom(buf)
		if err != nil {
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				continue
			}
			if errors.Is(err, net.ErrClosed) {
				c.failRead(io.EOF)
				return
			}
			c.failRead(err)
			return
		}
		if addr.String() != c.remote.String() {
			continue
		}
		header, payload, err := domainp2p.ParseDatagram(buf[:n])
		if err != nil {
			continue
		}
		c.HandleInbound(header, payload)
	}
}

func (c *ReliableUDPConn) packetLoop() {
	for {
		select {
		case <-c.closed:
			return
		case packet := <-c.packetCh:
			c.handlePacket(packet.header, packet.payload)
		}
	}
}

func (c *ReliableUDPConn) handlePacket(header transport.LPLayerHeader, payload []byte) {
	c.mu.Lock()
	if c.ackWaitCh != nil && header.Ack >= c.ackWaitSeq {
		close(c.ackWaitCh)
		c.ackWaitCh = nil
		c.window.UpdateRTT(20*time.Millisecond, 0)
	}
	nextRecv := c.nextRecvSeq
	c.mu.Unlock()

	switch header.StreamID {
	case domainp2p.StreamIDControl:
		frame, err := domainp2p.ParseControlFrame(payload)
		if err != nil {
			return
		}
		switch frame.Opcode {
		case domainp2p.OpcodeClose:
			_ = c.sendControl(domainp2p.OpcodeCloseAck, domainp2p.ClosePayload{})
			c.failRead(io.EOF)
		}
	case domainp2p.StreamIDData:
		if header.Sequence != nextRecv {
			_ = c.sendAck()
			return
		}
		select {
		case c.readCh <- append([]byte(nil), payload...):
		case <-c.closed:
			return
		}
		c.mu.Lock()
		c.nextRecvSeq++
		c.mu.Unlock()
		_ = c.sendAck()
	}
}

func (c *ReliableUDPConn) Read(p []byte) (int, error) {
	for {
		c.mu.Lock()
		if c.readBuf.Len() > 0 {
			n, _ := c.readBuf.Read(p)
			c.mu.Unlock()
			return n, nil
		}
		err := c.readErr
		deadline := c.readDL
		c.mu.Unlock()

		if err != nil {
			return 0, err
		}

		var timer <-chan time.Time
		if !deadline.IsZero() {
			d := time.Until(deadline)
			if d <= 0 {
				return 0, osErrDeadlineExceeded()
			}
			timer = time.After(d)
		}

		select {
		case chunk := <-c.readCh:
			c.mu.Lock()
			c.readBuf.Write(chunk)
			c.mu.Unlock()
		case <-c.closed:
			c.mu.Lock()
			err := c.readErr
			c.mu.Unlock()
			if err == nil {
				err = io.EOF
			}
			return 0, err
		case <-timer:
			return 0, osErrDeadlineExceeded()
		}
	}
}

func (c *ReliableUDPConn) Write(p []byte) (int, error) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	written := 0
	for len(p) > 0 {
		chunkLen := defaultPayloadSize
		if len(p) < chunkLen {
			chunkLen = len(p)
		}
		chunk := append([]byte(nil), p[:chunkLen]...)
		p = p[chunkLen:]

		c.mu.Lock()
		seq := c.nextSendSeq
		c.nextSendSeq++
		ack := c.nextRecvSeq - 1
		waitCh := make(chan struct{})
		c.ackWaitSeq = seq
		c.ackWaitCh = waitCh
		c.mu.Unlock()

		payload, err := domainp2p.MarshalDatagram(transport.LPLayerHeader{
			Version:  1,
			StreamID: domainp2p.StreamIDData,
			Sequence: seq,
			Ack:      ack,
			Window:   c.window.Size(),
		}, chunk)
		if err != nil {
			return written, err
		}

		if err := c.sendWithRetry(payload, waitCh); err != nil {
			return written, err
		}
		written += len(chunk)
	}
	return written, nil
}

func (c *ReliableUDPConn) sendWithRetry(payload []byte, waitCh chan struct{}) error {
	for {
		if _, err := c.conn.WriteTo(payload, c.remote); err != nil {
			return err
		}

		rto := defaultRTO
		if srtt := c.window.SmoothedRTT(); srtt > 0 {
			if candidate := 2 * srtt; candidate > rto {
				rto = candidate
			}
		}

		deadline := c.writeDeadlineTime()
		timer := time.NewTimer(rto)
		select {
		case <-waitCh:
			timer.Stop()
			return nil
		case <-c.closed:
			timer.Stop()
			return net.ErrClosed
		case <-timer.C:
		}
		if !deadline.IsZero() && time.Now().After(deadline) {
			return osErrDeadlineExceeded()
		}
	}
}

func (c *ReliableUDPConn) sendAck() error {
	c.mu.Lock()
	ack := c.nextRecvSeq - 1
	window := c.window.Size()
	c.mu.Unlock()
	packet, err := domainp2p.MarshalDatagram(transport.LPLayerHeader{
		Version:  1,
		StreamID: domainp2p.StreamIDControl,
		Ack:      ack,
		Window:   window,
	}, nil)
	if err != nil {
		return err
	}
	_, err = c.conn.WriteTo(packet, c.remote)
	return err
}

func (c *ReliableUDPConn) sendControl(opcode byte, body any) error {
	payload, err := domainp2p.MarshalControlFrame(domainp2p.ControlFrame{
		Opcode: opcode,
		Body:   body,
	})
	if err != nil {
		return err
	}
	c.mu.Lock()
	seq := c.nextSendSeq
	c.nextSendSeq++
	ack := c.nextRecvSeq - 1
	c.mu.Unlock()
	packet, err := domainp2p.MarshalDatagram(transport.LPLayerHeader{
		Version:  1,
		StreamID: domainp2p.StreamIDControl,
		Sequence: seq,
		Ack:      ack,
		Window:   c.window.Size(),
	}, payload)
	if err != nil {
		return err
	}
	_, err = c.conn.WriteTo(packet, c.remote)
	return err
}

func (c *ReliableUDPConn) Close() error {
	var err error
	c.closeOnce.Do(func() {
		close(c.closed)
		_ = c.sendControl(domainp2p.OpcodeClose, domainp2p.ClosePayload{})
		if c.closeFn != nil {
			c.closeFn()
		}
		if c.ownsConn {
			err = c.conn.Close()
		}
		c.failRead(io.EOF)
	})
	return err
}

func (c *ReliableUDPConn) LocalAddr() net.Addr  { return c.conn.LocalAddr() }
func (c *ReliableUDPConn) RemoteAddr() net.Addr { return c.remote }

func (c *ReliableUDPConn) SetDeadline(t time.Time) error {
	c.mu.Lock()
	c.readDL = t
	c.writeDL = t
	c.mu.Unlock()
	return nil
}

func (c *ReliableUDPConn) SetReadDeadline(t time.Time) error {
	c.mu.Lock()
	c.readDL = t
	c.mu.Unlock()
	return nil
}

func (c *ReliableUDPConn) SetWriteDeadline(t time.Time) error {
	c.mu.Lock()
	c.writeDL = t
	c.mu.Unlock()
	return nil
}

func (c *ReliableUDPConn) failRead(err error) {
	c.mu.Lock()
	if c.readErr == nil {
		c.readErr = err
	}
	c.mu.Unlock()
}

func (c *ReliableUDPConn) writeDeadlineTime() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.writeDL
}

func osErrDeadlineExceeded() error {
	return &net.OpError{Err: osDeadlineExceeded{}}
}

type osDeadlineExceeded struct{}

func (osDeadlineExceeded) Error() string   { return "i/o timeout" }
func (osDeadlineExceeded) Timeout() bool   { return true }
func (osDeadlineExceeded) Temporary() bool { return true }
