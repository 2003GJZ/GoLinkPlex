package forwarding

import (
	"context"
	"errors"
	"io"
	"net"
)

type BiDirectionalBridge struct{}

func NewBiDirectionalBridge() BiDirectionalBridge {
	return BiDirectionalBridge{}
}

func (BiDirectionalBridge) Bridge(ctx context.Context, left net.Conn, right net.Conn) error {
	errCh := make(chan error, 2)

	go func() {
		_, err := io.Copy(left, right)
		halfClose(left)
		errCh <- normalizeBridgeErr(err)
	}()

	go func() {
		_, err := io.Copy(right, left)
		halfClose(right)
		errCh <- normalizeBridgeErr(err)
	}()

	var bridgeErr error
	for i := 0; i < 2; i++ {
		select {
		case <-ctx.Done():
			_ = left.Close()
			_ = right.Close()
			return ctx.Err()
		case err := <-errCh:
			if err != nil && bridgeErr == nil {
				bridgeErr = err
			}
		}
	}

	_ = left.Close()
	_ = right.Close()
	return bridgeErr
}

func halfClose(conn net.Conn) {
	type closeWriter interface {
		CloseWrite() error
	}
	if cw, ok := conn.(closeWriter); ok {
		_ = cw.CloseWrite()
		return
	}
	_ = conn.Close()
}

func normalizeBridgeErr(err error) error {
	if err == nil || errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) || errors.Is(err, io.ErrClosedPipe) {
		return nil
	}
	return err
}
