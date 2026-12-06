package googlecast

// CASTV2: length-prefixed CastMessage protobufs over TLS, JSON payloads per
// namespace. Only what the Default Media Receiver needs.

import (
	"bufio"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

const (
	nsConnection = "urn:x-cast:com.google.cast.tp.connection"
	nsHeartbeat  = "urn:x-cast:com.google.cast.tp.heartbeat"
	nsReceiver   = "urn:x-cast:com.google.cast.receiver"
	nsMedia      = "urn:x-cast:com.google.cast.media"

	// DefaultMediaReceiver is Google's own player app on every receiver.
	DefaultMediaReceiver = "CC1AD845"

	sender   = "sender-turbo"
	receiver = "receiver-0"
)

// message is CastMessage (cast_channel.proto) with a UTF-8 payload.
type message struct {
	source, destination, namespace, payload string
}

// encode writes the protobuf: 1 protocol_version (0), 2 source_id,
// 3 destination_id, 4 namespace, 5 payload_type (0: string), 6 payload_utf8.
func (m message) encode() []byte {
	var b []byte
	b = append(b, 0x08, 0x00)
	b = appendString(b, 2, m.source)
	b = appendString(b, 3, m.destination)
	b = appendString(b, 4, m.namespace)
	b = append(b, 0x28, 0x00)
	b = appendString(b, 6, m.payload)
	return b
}

func appendString(b []byte, field int, s string) []byte {
	b = append(b, byte(field<<3|2))
	b = binary.AppendUvarint(b, uint64(len(s)))
	return append(b, s...)
}

// decode reads the fields encode writes; others are skipped.
func decode(b []byte) (message, error) {
	var m message
	for len(b) > 0 {
		key, n := binary.Uvarint(b)
		if n <= 0 {
			return m, errors.New("bad protobuf key")
		}
		b = b[n:]
		field, wire := key>>3, key&7
		switch wire {
		case 0:
			_, n := binary.Uvarint(b)
			if n <= 0 {
				return m, errors.New("bad varint")
			}
			b = b[n:]
		case 2:
			l, n := binary.Uvarint(b)
			if n <= 0 || uint64(len(b)-n) < l {
				return m, errors.New("bad length")
			}
			v := string(b[n : n+int(l)])
			b = b[n+int(l):]
			switch field {
			case 2:
				m.source = v
			case 3:
				m.destination = v
			case 4:
				m.namespace = v
			case 6:
				m.payload = v
			}
		default:
			return m, fmt.Errorf("unsupported wire type %d", wire)
		}
	}
	return m, nil
}

// Conn is one CASTV2 connection.
type Conn struct {
	conn    net.Conn
	writeMu sync.Mutex
	reqID   atomic.Int64

	mu      sync.Mutex
	waiters map[int64]chan map[string]any
	media   chan map[string]any // unsolicited MEDIA_STATUS
	closed  chan struct{}
	err     error
}

// Dial connects to a receiver (its certificate is self-signed: not checked).
func Dial(addr string, timeout time.Duration) (*Conn, error) {
	d := &net.Dialer{Timeout: timeout}
	tc, err := tls.DialWithDialer(d, "tcp", addr, &tls.Config{InsecureSkipVerify: true}) //nolint:gosec // Cast receivers present self-signed certificates
	if err != nil {
		return nil, err
	}
	c := &Conn{conn: tc, waiters: map[int64]chan map[string]any{}, media: make(chan map[string]any, 16), closed: make(chan struct{})}
	go c.read()
	if err := c.send(receiver, nsConnection, map[string]any{"type": "CONNECT"}); err != nil {
		c.Close()
		return nil, err
	}
	go c.heartbeat()
	return c, nil
}

// Close ends the connection.
func (c *Conn) Close() error { return c.conn.Close() }

// Done is closed when the connection ends.
func (c *Conn) Done() <-chan struct{} { return c.closed }

func (c *Conn) send(dest, ns string, payload map[string]any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	frame := message{source: sender, destination: dest, namespace: ns, payload: string(body)}.encode()
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(frame)))
	if _, err := c.conn.Write(append(hdr[:], frame...)); err != nil {
		return err
	}
	return nil
}

// request sends payload with a fresh requestId and waits for the answer
// carrying it.
func (c *Conn) request(dest, ns string, payload map[string]any, timeout time.Duration) (map[string]any, error) {
	id := c.reqID.Add(1)
	payload["requestId"] = id
	ch := make(chan map[string]any, 1)
	c.mu.Lock()
	c.waiters[id] = ch
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.waiters, id)
		c.mu.Unlock()
	}()
	if err := c.send(dest, ns, payload); err != nil {
		return nil, err
	}
	select {
	case r := <-ch:
		return r, nil
	case <-c.closed:
		return nil, c.closeErr()
	case <-time.After(timeout):
		return nil, fmt.Errorf("%v: no answer from the receiver", payload["type"])
	}
}

func (c *Conn) closeErr() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		return c.err
	}
	return io.EOF
}

func (c *Conn) read() {
	r := bufio.NewReader(c.conn)
	var err error
	defer func() {
		c.mu.Lock()
		c.err = err
		c.mu.Unlock()
		close(c.closed)
	}()
	for {
		var hdr [4]byte
		if _, err = io.ReadFull(r, hdr[:]); err != nil {
			return
		}
		n := binary.BigEndian.Uint32(hdr[:])
		if n > 1<<20 {
			err = errors.New("oversized cast message")
			return
		}
		buf := make([]byte, n)
		if _, err = io.ReadFull(r, buf); err != nil {
			return
		}
		m, derr := decode(buf)
		if derr != nil {
			continue
		}
		var payload map[string]any
		if json.Unmarshal([]byte(m.payload), &payload) != nil {
			continue
		}
		if m.namespace == nsHeartbeat && payload["type"] == "PING" {
			_ = c.send(m.source, nsHeartbeat, map[string]any{"type": "PONG"})
			continue
		}
		if id, ok := payload["requestId"].(float64); ok && id != 0 {
			c.mu.Lock()
			ch := c.waiters[int64(id)]
			c.mu.Unlock()
			if ch != nil {
				select {
				case ch <- payload:
				default: // a second answer to the same request (BUFFERING then PLAYING): the first counts
				}
				continue
			}
		}
		if m.namespace == nsMedia {
			select {
			case c.media <- payload:
			default: // nobody is reading: drop the oldest
				select {
				case <-c.media:
				default:
				}
				c.media <- payload
			}
		}
	}
}

func (c *Conn) heartbeat() {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-c.closed:
			return
		case <-t.C:
			if c.send(receiver, nsHeartbeat, map[string]any{"type": "PING"}) != nil {
				c.Close()
				return
			}
		}
	}
}
