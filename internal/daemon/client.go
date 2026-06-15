package daemon

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"sync"
	"sync/atomic"

	"github.com/gngeorgiev/am/internal/config"
)

// Client connects to the daemon over a Unix socket.
type Client struct {
	conn    net.Conn
	reader  *bufio.Reader
	writer  *bufio.Writer
	pending map[string]chan Response
	eventCh chan Event
	mu      sync.Mutex
	nextID  atomic.Int64
	closed  bool
}

// Dial connects to a daemon socket.
func Dial(socketPath string) (*Client, error) {
	conn, err := net.Dial("unix", socketPath)
	if err != nil {
		return nil, err
	}

	c := &Client{
		conn:    conn,
		reader:  bufio.NewReader(conn),
		writer:  bufio.NewWriter(conn),
		pending: make(map[string]chan Response),
		eventCh: make(chan Event, 64),
	}

	go c.readLoop()

	// Subscribe to events.
	c.Call(MethodSubscribe, nil)

	return c, nil
}

// Events returns the channel for server-pushed events.
func (c *Client) Events() <-chan Event {
	return c.eventCh
}

// GetConfig fetches the daemon-owned computed configuration.
func (c *Client) GetConfig() (*config.Config, error) {
	data, err := c.Call(MethodGetConfig, nil)
	if err != nil {
		return nil, err
	}
	var result ConfigData
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, err
	}
	if result.Config == nil {
		return config.DefaultConfig(), nil
	}
	return result.Config, nil
}

// Call sends a synchronous RPC request and waits for the response.
func (c *Client) Call(method string, params any) (json.RawMessage, error) {
	id := fmt.Sprintf("%d", c.nextID.Add(1))

	var rawParams json.RawMessage
	if params != nil {
		var err error
		rawParams, err = json.Marshal(params)
		if err != nil {
			return nil, err
		}
	}

	req := Request{ID: id, Method: method, Params: rawParams}
	ch := make(chan Response, 1)

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, fmt.Errorf("client closed")
	}
	c.pending[id] = ch
	err := writeJSON(c.writer, req)
	c.mu.Unlock()

	if err != nil {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, fmt.Errorf("write request: %w", err)
	}

	resp, ok := <-ch
	if !ok {
		return nil, fmt.Errorf("connection closed")
	}

	if resp.Error != "" {
		return nil, fmt.Errorf("daemon: %s", resp.Error)
	}
	return resp.Data, nil
}

func (c *Client) readLoop() {
	defer func() {
		c.mu.Lock()
		c.closed = true
		for _, ch := range c.pending {
			close(ch)
		}
		c.pending = nil
		close(c.eventCh)
		c.mu.Unlock()
	}()

	for {
		line, err := readJSON(c.reader)
		if err != nil {
			return
		}

		// Try to distinguish Response (has "id") from Event (has "type").
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(line, &raw); err != nil {
			continue
		}

		if _, hasID := raw["id"]; hasID {
			var resp Response
			json.Unmarshal(line, &resp)
			c.mu.Lock()
			ch, ok := c.pending[resp.ID]
			if ok {
				delete(c.pending, resp.ID)
			}
			c.mu.Unlock()
			if ok {
				ch <- resp
			}
		} else if _, hasType := raw["type"]; hasType {
			var evt Event
			json.Unmarshal(line, &evt)
			select {
			case c.eventCh <- evt:
			default:
				// Drop if full
			}
		}
	}
}

// Close closes the connection (does NOT stop the daemon).
func (c *Client) Close() error {
	return c.conn.Close()
}
