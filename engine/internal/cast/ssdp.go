package cast

import (
	"context"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/huin/goupnp"
	"github.com/huin/goupnp/httpu"
	"github.com/huin/goupnp/ssdp"
	"github.com/wlynxg/anet"

	"github.com/rivulet-kodi/rivulet-engine/internal/logging"
)

// DiscoverRoots is goupnp.DiscoverDevicesCtx without its net.Interfaces call,
// which Android 11+ blocks (no DLNA TV was ever found on a phone): the SSDP
// search goes out from this device's IPv4 addresses as anet lists them (Wi-Fi
// and hotspot), and each answer's description is fetched.
func DiscoverRoots(ctx context.Context, searchTarget string) ([]goupnp.MaybeRootDevice, error) {
	searchCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	// Each address searches on its own: in one multi-client search, a single
	// address that can't send multicast (mobile data, Smart View's Wi-Fi
	// Direct link) failed the whole search, and no TV was ever listed.
	var (
		mu        sync.Mutex
		wg        sync.WaitGroup
		responses []*http.Response
		seen      = map[string]bool{}
		failed    []string
	)
	for _, ip := range searchAddrs() {
		wg.Add(1)
		go func(ip net.IP) {
			defer wg.Done()
			c, err := httpu.NewHTTPUClientAddr(ip.String())
			if err != nil {
				mu.Lock()
				failed = append(failed, ip.String()+": "+err.Error())
				mu.Unlock()
				return
			}
			defer func() { _ = c.Close() }()
			got, err := ssdp.RawSearch(searchCtx, c, searchTarget, 3)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failed = append(failed, ip.String()+": "+err.Error())
				return
			}
			for _, r := range got {
				key := r.Header.Get("USN") + " " + r.Header.Get("LOCATION")
				if !seen[key] {
					seen[key] = true
					responses = append(responses, r)
				}
			}
		}(ip)
	}
	wg.Wait()
	if len(failed) > 0 {
		logging.For("cast").Debug("ssdp search failed on some addresses", "failed", strings.Join(failed, "; "), "answers", len(responses))
	}
	results := make([]goupnp.MaybeRootDevice, len(responses))
	for i, response := range responses {
		maybe := &results[i]
		maybe.USN = response.Header.Get("USN")
		loc, err := response.Location()
		if err != nil {
			maybe.Err = err
			continue
		}
		maybe.Location = loc
		maybe.Root, maybe.Err = goupnp.DeviceByURLCtx(ctx, loc)
		maybe.LocalAddr = net.ParseIP(response.Header.Get(httpu.LocalAddressHeader))
	}
	return results, nil
}

// searchAddrs is every non-loopback, non-link-local IPv4 address of this
// device, or LANAddress when none can be listed.
func searchAddrs() []net.IP {
	out := usableIPv4(lanAddrs())
	if len(out) == 0 {
		if ip, err := LANAddress(); err == nil {
			out = append(out, ip)
		}
	}
	return out
}

func usableIPv4(addrs []net.Addr) []net.IP {
	var out []net.IP
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok {
			if ip := n.IP.To4(); ip != nil && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() {
				out = append(out, ip)
			}
		}
	}
	return out
}

// lanInterface is a multicast-capable interface with a private IPv4 address.
type lanInterface struct {
	ifi net.Interface
	ip  net.IP
}

// lanInterfaces lists this device's LAN interfaces (Wi-Fi, the hotspot) as
// anet sees them: net.Interfaces fails on Android 11+.
func lanInterfaces() []lanInterface {
	ifs, _ := anet.Interfaces()
	var out []lanInterface
	for _, ifi := range ifs {
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagMulticast == 0 || ifi.Flags&net.FlagLoopback != 0 || notLAN(ifi.Name) {
			continue
		}
		addrs, _ := anet.InterfaceAddrsByInterface(&ifi)
		for _, ip := range usableIPv4(addrs) {
			if ip.IsPrivate() {
				out = append(out, lanInterface{ifi: ifi, ip: ip})
				break
			}
		}
	}
	return out
}

// notLAN: an interface no TV is on. Wi-Fi Direct (p2p*: Smart View's link
// to the TV, which carries no DLNA) and mobile data (rmnet*, ccmni*: the
// carrier's network, private addresses included). The phone's hotspot
// (swlan*, ap*, wlan1) stays.
func notLAN(name string) bool {
	for _, p := range []string{"p2p", "rmnet", "ccmni", "dummy", "tun"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// lanAddrs is the addresses of every interface but notLAN ones.
func lanAddrs() []net.Addr {
	ifs, err := anet.Interfaces()
	if err != nil {
		addrs, _ := anet.InterfaceAddrs()
		return addrs
	}
	var out []net.Addr
	for _, ifi := range ifs {
		if notLAN(ifi.Name) {
			continue
		}
		addrs, _ := anet.InterfaceAddrsByInterface(&ifi)
		out = append(out, addrs...)
	}
	return out
}
