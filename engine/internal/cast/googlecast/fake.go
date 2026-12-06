package googlecast

// Fake is a Cast receiver for tests (here and in the API's): TLS, CASTV2
// framing, the Default Media Receiver's answers. No real Chromecast exists
// on a test machine.

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/json"
	"io"
	"math/big"
	"net"
	"strconv"
	"sync"
	"time"
)

// Fake records the media requests it gets; FailLoads makes that many LOADs
// fail (a format the receiver can't play).
type Fake struct {
	ln net.Listener

	Mu        sync.Mutex
	Got       []map[string]any // media namespace requests, in order
	FailLoads int
	state     string
	time      float64
}

// StartFake listens on loopback.
func StartFake() (*Fake, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "fake-cast"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS12})
	if err != nil {
		return nil, err
	}
	f := &Fake{ln: ln, state: "IDLE"}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(c)
		}
	}()
	return f, nil
}

// Close stops the fake.
func (f *Fake) Close() error { return f.ln.Close() }

// Device is how discovery would report the fake.
func (f *Fake) Device() Device {
	_, p, _ := net.SplitHostPort(f.ln.Addr().String())
	port, _ := strconv.Atoi(p)
	return Device{ID: "fake", Name: "Living room", Model: "Chromecast", Host: "127.0.0.1", Port: port}
}

func (f *Fake) serve(c net.Conn) {
	defer c.Close()
	var wmu sync.Mutex
	write := func(src, dst, ns string, payload map[string]any) {
		b, _ := json.Marshal(payload)
		frame := message{source: src, destination: dst, namespace: ns, payload: string(b)}.encode()
		var hdr [4]byte
		binary.BigEndian.PutUint32(hdr[:], uint32(len(frame)))
		wmu.Lock()
		_, _ = c.Write(append(hdr[:], frame...))
		wmu.Unlock()
	}
	for {
		var hdr [4]byte
		if _, err := io.ReadFull(c, hdr[:]); err != nil {
			return
		}
		buf := make([]byte, binary.BigEndian.Uint32(hdr[:]))
		if _, err := io.ReadFull(c, buf); err != nil {
			return
		}
		m, err := decode(buf)
		if err != nil {
			return
		}
		var p map[string]any
		_ = json.Unmarshal([]byte(m.payload), &p)
		id := p["requestId"]
		switch {
		case m.namespace == nsReceiver && p["type"] == "LAUNCH":
			write(receiver, m.source, nsReceiver, map[string]any{"type": "RECEIVER_STATUS", "requestId": id, "status": map[string]any{
				"applications": []any{map[string]any{"appId": DefaultMediaReceiver, "transportId": "web-5", "sessionId": "s1"}},
			}})
		case m.namespace == nsMedia && m.destination == "web-5":
			answer := f.answer(p, id)
			if p["type"] == "LOAD" && answer["type"] == "MEDIA_STATUS" {
				// Real receivers answer a LOAD more than once (BUFFERING, then PLAYING).
				for range 2 {
					write("web-5", m.source, nsMedia, map[string]any{"type": "MEDIA_STATUS", "requestId": id, "status": []any{
						map[string]any{"mediaSessionId": 7.0, "playerState": "BUFFERING", "currentTime": 0.0}}})
				}
			}
			write("web-5", m.source, nsMedia, answer)
		}
	}
}

func (f *Fake) answer(p map[string]any, id any) map[string]any {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Got = append(f.Got, p)
	switch p["type"] {
	case "LOAD":
		if f.FailLoads > 0 {
			f.FailLoads--
			return map[string]any{"type": "LOAD_FAILED", "requestId": id}
		}
		f.state = "PLAYING"
		f.time, _ = p["currentTime"].(float64)
	case "PAUSE":
		f.state = "PAUSED"
	case "PLAY":
		f.state = "PLAYING"
	case "SEEK":
		f.time, _ = p["currentTime"].(float64)
	case "STOP":
		f.state = "IDLE"
	}
	return map[string]any{"type": "MEDIA_STATUS", "requestId": id, "status": []any{map[string]any{
		"mediaSessionId": 7.0, "playerState": f.state, "currentTime": f.time, "media": map[string]any{"duration": 888.0},
	}}}
}
