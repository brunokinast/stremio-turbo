package cast

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

func TestPrivateHost(t *testing.T) {
	for ip, want := range map[string]bool{
		"192.168.0.10": true, "10.1.2.3": true, "172.16.5.4": true, "169.254.1.1": true,
		"100.72.1.1": true, "8.8.8.8": false, "1.1.1.1": false, "127.0.0.1": false, "100.128.0.1": false,
	} {
		if got := PrivateHost(net.ParseIP(ip)); got != want {
			t.Errorf("PrivateHost(%s) = %v", ip, got)
		}
	}
}

func TestOpenServices(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	got := OpenServices(context.Background(), "127.0.0.1", map[string][]int{"lg": {1, port}, "roku": {2}})
	if !got["lg"] || got["roku"] {
		t.Fatalf("open = %v", got)
	}
}

// A fake TV answering a unicast M-SEARCH, as DLNA TVs do.
func fakeSSDP(t *testing.T, location string) int {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	go func() {
		buf := make([]byte, 2048)
		for {
			n, from, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if strings.Contains(string(buf[:n]), "M-SEARCH") {
				_, _ = conn.WriteToUDP([]byte("HTTP/1.1 200 OK\r\nCACHE-CONTROL: max-age=1800\r\nLOCATION: "+location+"\r\nST: "+mediaRenderer+"\r\nUSN: uuid:tv::"+mediaRenderer+"\r\n\r\n"), from)
			}
		}
	}()
	return conn.LocalAddr().(*net.UDPAddr).Port
}

func TestSSDPLocation(t *testing.T) {
	port := fakeSSDP(t, "http://127.0.0.1:1693/")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	u, err := SSDPLocation(ctx, "127.0.0.1", port)
	if err != nil || u.String() != "http://127.0.0.1:1693/" {
		t.Fatalf("%v %v", u, err)
	}
}

// A description elsewhere than the TV that answered is ignored: a probe
// never makes the engine fetch another host.
func TestSSDPLocationOffHostIgnored(t *testing.T) {
	port := fakeSSDP(t, "http://10.9.9.9:1693/")
	ctx, cancel := context.WithTimeout(context.Background(), 700*time.Millisecond)
	defer cancel()
	if u, err := SSDPLocation(ctx, "127.0.0.1", port); err == nil {
		t.Fatalf("accepted %v", u)
	}
}
