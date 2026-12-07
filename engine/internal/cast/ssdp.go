package cast

import (
	"context"
	"io"
	"net"
	"time"

	"github.com/huin/goupnp"
	"github.com/huin/goupnp/httpu"
	"github.com/huin/goupnp/ssdp"
	"github.com/wlynxg/anet"
)

// DiscoverRoots is goupnp.DiscoverDevicesCtx without its net.Interfaces call,
// which Android 11+ blocks (no DLNA TV was ever found on a phone): the SSDP
// search goes out from this device's IPv4 addresses as anet lists them (Wi-Fi
// and hotspot), and each answer's description is fetched.
func DiscoverRoots(ctx context.Context, searchTarget string) ([]goupnp.MaybeRootDevice, error) {
	var delegates []httpu.ClientInterfaceCtx
	var closers []io.Closer
	defer func() {
		for _, c := range closers {
			_ = c.Close()
		}
	}()
	for _, ip := range searchAddrs() {
		c, err := httpu.NewHTTPUClientAddr(ip.String())
		if err != nil {
			continue
		}
		closers = append(closers, c)
		delegates = append(delegates, c)
	}
	searchCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	responses, err := ssdp.RawSearch(searchCtx, httpu.NewMultiClientCtx(delegates), searchTarget, 3)
	if err != nil {
		return nil, err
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
	addrs, _ := anet.InterfaceAddrs()
	out := usableIPv4(addrs)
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
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagMulticast == 0 || ifi.Flags&net.FlagLoopback != 0 {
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
