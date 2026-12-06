package cast

// "Can't find your TV?" (docs/roadmap/casting.md, method 10): what a TV at
// a typed address answers, and whether this network lets devices find each
// other at all.

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Services are the casting protocols a TV may answer, by the TCP ports that
// give them away.
var Services = map[string][]int{
	"googlecast": {8009},       // Chromecast, Google TV, Cast built in
	"lg":         {3000, 3001}, // LG webOS (SSAP)
	"samsung":    {8001, 8002}, // Samsung Tizen (remote API)
	"roku":       {8060},       // Roku (ECP)
	"airplay":    {7000},       // AirPlay receivers (Samsung, LG, Roku since 2019)
}

// PrivateHost reports whether ip is an address on a local network (RFC 1918,
// link-local, or a carrier-grade NAT hotspot): the only hosts a probe may touch.
func PrivateHost(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip4 := ip.To4(); ip4 != nil && ip4[0] == 100 && ip4[1]&0xc0 == 64 {
		return true // 100.64.0.0/10: some phone hotspots
	}
	return ip.IsPrivate() || ip.IsLinkLocalUnicast()
}

// OpenServices returns which of Services answer a TCP connection on host.
func OpenServices(ctx context.Context, host string, services map[string][]int) map[string]bool {
	out := map[string]bool{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for name, ports := range services {
		for _, port := range ports {
			wg.Add(1)
			go func(name string, port int) {
				defer wg.Done()
				d := net.Dialer{Timeout: 1500 * time.Millisecond}
				c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
				if err != nil {
					return
				}
				c.Close()
				mu.Lock()
				out[name] = true
				mu.Unlock()
			}(name, port)
		}
	}
	wg.Wait()
	return out
}

const mediaRenderer = "urn:schemas-upnp-org:device:MediaRenderer:1"

// mSearch is an SSDP search sent to hostPort: the multicast group, or one
// device's address for a unicast search (UPnP 1.1: no MX).
func mSearch(target, hostPort string) []byte {
	mx := ""
	if hostPort == "239.255.255.250:1900" {
		mx = "MX: 1\r\n"
	}
	return []byte("M-SEARCH * HTTP/1.1\r\nHOST: " + hostPort + "\r\nMAN: \"ssdp:discover\"\r\n" + mx + "ST: " + target + "\r\n\r\n")
}

// KnownDescriptions are where some TVs keep their DLNA description, for a
// TV that doesn't answer a unicast search.
var KnownDescriptions = []string{
	"http://%s:9197/dmr",      // Samsung
	"http://%s:52323/dmr.xml", // Sony
}

// SSDPLocation asks host (port 1900, or ssdpPort in tests) directly for a
// MediaRenderer, which finds a DLNA TV when the network drops multicast.
// It returns the description URL, which must be on host itself.
func SSDPLocation(ctx context.Context, host string, ssdpPort int) (*url.URL, error) {
	if ssdpPort == 0 {
		ssdpPort = 1900
	}
	conn, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	deadline := time.Now().Add(3 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = conn.SetDeadline(deadline)
	to := &net.UDPAddr{IP: net.ParseIP(host), Port: ssdpPort}
	if to.IP == nil {
		return nil, fmt.Errorf("not an IP: %q", host)
	}
	for i := 0; i < 2; i++ { // UDP: once more in case the first is lost
		if _, err := conn.WriteToUDP(mSearch(mediaRenderer, to.String()), to); err != nil {
			return nil, err
		}
	}
	buf := make([]byte, 4096)
	for {
		n, from, err := conn.ReadFromUDP(buf)
		if err != nil {
			return nil, fmt.Errorf("no DLNA answer from %s", host)
		}
		if !from.IP.Equal(to.IP) {
			continue
		}
		loc := ssdpHeader(buf[:n], "LOCATION")
		u, err := url.Parse(loc)
		if err != nil || u.Hostname() != host || (u.Scheme != "http" && u.Scheme != "https") {
			continue
		}
		return u, nil
	}
}

func ssdpHeader(msg []byte, name string) string {
	res, err := http.ReadResponse(bufio.NewReader(bytes.NewReader(msg)), nil)
	if err != nil {
		return ""
	}
	res.Body.Close()
	return strings.TrimSpace(res.Header.Get(name))
}

// SSDPResponders counts the devices that answer an ssdp:all search on the
// local network within wait: zero on a Wi-Fi that isolates clients or drops
// multicast (hotels, guest networks), where no TV will ever be found.
func SSDPResponders(ctx context.Context, wait time.Duration) (int, error) {
	conn, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	group := &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 1900}
	for i := 0; i < 2; i++ {
		if _, err := conn.WriteToUDP(mSearch("ssdp:all", group.String()), group); err != nil {
			return 0, err
		}
	}
	deadline := time.Now().Add(wait)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = conn.SetDeadline(deadline)
	seen := map[string]bool{}
	buf := make([]byte, 4096)
	for {
		_, from, err := conn.ReadFromUDP(buf)
		if err != nil {
			return len(seen), nil
		}
		seen[from.IP.String()] = true
	}
}
