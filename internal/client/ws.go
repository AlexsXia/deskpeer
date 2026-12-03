package client

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"

	"syngnat.top/deskpeer/internal/protocol"
)

type SignalConn struct {
	conn    *websocket.Conn
	writeMu sync.Mutex
}

func (c *Client) DialSignal(ctx context.Context) (*SignalConn, error) {
	wsURL, err := c.signalURL()
	if err != nil {
		return nil, err
	}
	token := c.AccessToken()
	if token == "" {
		return nil, &HTTPError{Status: http.StatusUnauthorized, Code: "unauthorized", Message: "missing access token"}
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
	}
	conn, resp, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
		HTTPHeader:   http.Header{"Authorization": []string{"Bearer " + token}},
		Subprotocols: []string{"deskpeer.v1"},
	})
	if err != nil {
		if resp != nil {
			if resp.Body != nil {
				defer resp.Body.Close()
			}
			if resp.StatusCode >= 400 {
				return nil, decodeHTTPError(resp)
			}
		}
		return nil, err
	}
	return &SignalConn{conn: conn}, nil
}

func (s *SignalConn) Send(ctx context.Context, env protocol.Envelope) error {
	data, err := json.Marshal(env)
	if err != nil {
		return err
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.conn.Write(ctx, websocket.MessageText, data)
}

func (s *SignalConn) Receive(ctx context.Context) (protocol.Envelope, error) {
	for {
		messageType, data, err := s.conn.Read(ctx)
		if err != nil {
			return protocol.Envelope{}, err
		}
		if messageType != websocket.MessageText {
			continue
		}
		var env protocol.Envelope
		if err := json.Unmarshal(data, &env); err != nil {
			return protocol.Envelope{}, err
		}
		if err := env.Validate(); err != nil {
			return protocol.Envelope{}, err
		}
		return env, nil
	}
}

func (s *SignalConn) Ping(ctx context.Context) error {
	return s.conn.Ping(ctx)
}
func (s *SignalConn) Close() error {
	return s.conn.Close(websocket.StatusNormalClosure, "bye")
}
func (s *SignalConn) CloseNow() error {
	return s.conn.CloseNow()
}
