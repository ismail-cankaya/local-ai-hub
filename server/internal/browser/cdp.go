// Package browser modelin ayrı ve boş bir tarayıcı penceresinde sayfa gezmesini sağlar (ADR-0041).
package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/coder/websocket"
)

var errClosed = errors.New("tarayıcı penceresi kapandı")

type message struct {
	ID        int64           `json:"id,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
	Method    string          `json:"method,omitempty"`
	Params    json.RawMessage `json:"params,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// cdp Chrome DevTools Protocol bağlantısıdır.
type cdp struct {
	ws      *websocket.Conn
	onEvent func(message) // sırayla çağrılır, beklememelidir
	gone    chan struct{}

	mu      sync.Mutex
	last    int64
	waiting map[int64]chan message
}

func dial(ctx context.Context, address string, onEvent func(message)) (*cdp, error) {
	ws, _, err := websocket.Dial(ctx, address, nil)
	if err != nil {
		return nil, err
	}
	ws.SetReadLimit(256 << 20) // sayfanın gövdesi ve ekran görüntüsü tek iletidir
	c := &cdp{ws: ws, onEvent: onEvent, gone: make(chan struct{}), waiting: map[int64]chan message{}}
	go c.listen()
	return c, nil
}

func (c *cdp) listen() {
	defer close(c.gone)
	for {
		_, raw, err := c.ws.Read(context.Background())
		if err != nil {
			return
		}
		var m message
		if json.Unmarshal(raw, &m) != nil {
			continue
		}
		if m.ID == 0 {
			c.onEvent(m)
			continue
		}
		c.mu.Lock()
		reply := c.waiting[m.ID]
		delete(c.waiting, m.ID)
		c.mu.Unlock()
		if reply != nil {
			reply <- m
		}
	}
}

func (c *cdp) send(ctx context.Context, session, method string, params any, reply chan message) (int64, error) {
	if params == nil {
		params = struct{}{}
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return 0, err
	}
	c.mu.Lock()
	c.last++
	id := c.last
	if reply != nil {
		c.waiting[id] = reply
	}
	c.mu.Unlock()
	body, err := json.Marshal(message{ID: id, SessionID: session, Method: method, Params: raw})
	if err != nil {
		return id, err
	}
	return id, c.ws.Write(ctx, websocket.MessageText, body)
}

// tell cevabını beklemeden komut yollar; olay işleyicisi bunu kullanır.
func (c *cdp) tell(session, method string, params any) {
	_, _ = c.send(context.Background(), session, method, params, nil)
}

func (c *cdp) call(ctx context.Context, session, method string, params, out any) error {
	reply := make(chan message, 1)
	id, err := c.send(ctx, session, method, params, reply)
	defer func() {
		c.mu.Lock()
		delete(c.waiting, id)
		c.mu.Unlock()
	}()
	if err != nil {
		return errClosed
	}
	select {
	case m := <-reply:
		if m.Error != nil {
			return fmt.Errorf("%s: %s", method, m.Error.Message)
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(m.Result, out)
	case <-c.gone:
		return errClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}
