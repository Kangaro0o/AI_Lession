package server

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
)

type hub struct {
	mu      sync.Mutex
	clients map[*wsClient]struct{}
}

type wsClient struct {
	ch chan []byte
}

func newHub() *hub { return &hub{clients: map[*wsClient]struct{}{}} }

func (h *hub) add() *wsClient {
	c := &wsClient{ch: make(chan []byte, 1)}
	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()
	return c
}

func (h *hub) remove(c *wsClient) {
	h.mu.Lock()
	delete(h.clients, c)
	h.mu.Unlock()
}

// broadcast keeps only the newest full snapshot per client.  Dropping an
// older snapshot is safe because every message contains the complete state.
func (h *hub) broadcast(viewJSON []byte) {
	msg := []byte(`{"type":"state","state":` + string(viewJSON) + `}`)
	h.mu.Lock()
	for c := range h.clients {
		select {
		case c.ch <- msg:
		default:
			select {
			case <-c.ch:
			default:
			}
			select {
			case c.ch <- msg:
			default:
			}
		}
	}
	h.mu.Unlock()
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.bad(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true, // LAN devices use IP origins; no external CORS surface
	})
	if err != nil {
		return
	}
	defer conn.Close(websocket.StatusNormalClosure, "bye")

	c := s.hub.add()
	defer s.hub.remove(c)

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	initial := []byte(`{"type":"state","state":` + string(s.mgr.ViewJSON()) + `}`)
	wctx, wcancel := context.WithTimeout(ctx, 5*time.Second)
	err = conn.Write(wctx, websocket.MessageText, initial)
	wcancel()
	if err != nil {
		return
	}

	go func() {
		for {
			typ, data, err := conn.Read(ctx)
			if err != nil {
				cancel()
				return
			}
			// 客户端应用层心跳：回 pong 让平板能识别半开连接并回退 HTTP 轮询。
			// 与状态推送共用同一个发送队列，避免并发写 WebSocket。
			if typ == websocket.MessageText && string(data) == "ping" {
				select {
				case c.ch <- []byte(`{"type":"pong"}`):
				default:
				}
			}
		}
	}()

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-c.ch:
			wctx, wcancel := context.WithTimeout(ctx, 5*time.Second)
			err := conn.Write(wctx, websocket.MessageText, msg)
			wcancel()
			if err != nil {
				return
			}
		case <-ticker.C:
			pctx, pcancel := context.WithTimeout(ctx, 5*time.Second)
			err := conn.Ping(pctx)
			pcancel()
			if err != nil {
				return
			}
		}
	}
}
