// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package api

// Finding TVs: SSDP discovery of UPnP MediaRenderers (and the addresses typed
// by hand), the device list the state publishes, and the hardened HTTP client
// every UPnP request goes through (LAN addresses only, bounded bodies).
// Moved out of casting.go (docs/roadmap/review-2026-12, part 13).

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/huin/goupnp"
	"github.com/huin/goupnp/dcps/av1"
	"github.com/rivulet-kodi/rivulet-engine/internal/cast"
	"github.com/rivulet-kodi/rivulet-engine/internal/logging"
	"github.com/rivulet-kodi/rivulet-engine/internal/netguard"
)

// upnpMaxBody caps any single UPnP description/SOAP response body.
const upnpMaxBody = 1 << 20

// upnpHTTPClient is the only HTTP client used for UPnP description fetches and
// SOAP control. SSDP Location and control URLs are attacker-influenced, so the
// dialer admits only LAN addresses (private/link-local, never loopback,
// unspecified or cloud-metadata), no proxies and no redirects, and response
// bodies are size-bounded.
var upnpHTTPClient = &http.Client{
	Timeout: 10 * time.Second,
	Transport: &limitedBodyTransport{
		rt: &http.Transport{
			Proxy: nil,
			DialContext: (&net.Dialer{
				Timeout: 3 * time.Second,
				Control: upnpDialControl,
			}).DialContext,
			ResponseHeaderTimeout: 5 * time.Second,
			DisableKeepAlives:     true,
		},
		max: upnpMaxBody,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func init() {
	// goupnp fetches device descriptions with this package-level client.
	goupnp.HTTPClientDefault = upnpHTTPClient
}

// validateUPnPIP reports whether ip is an acceptable UPnP peer: a LAN
// (private or link-local) unicast address that is not loopback, unspecified
// or the cloud-metadata address.
func validateUPnPIP(ip net.IP) error {
	switch {
	case ip == nil:
		return fmt.Errorf("upnp: not an IP address")
	case ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast():
		return fmt.Errorf("upnp: blocked address %s", ip)
	case netguard.IsCloudMetadata(ip):
		return fmt.Errorf("upnp: blocked cloud-metadata address %s", ip)
	case !netguard.IsPrivate(ip) && !ip.IsLinkLocalUnicast():
		return fmt.Errorf("upnp: non-LAN address %s", ip)
	}
	return nil
}

// upnpDialControl validates the resolved IP at connect time (rebinding-safe).
func upnpDialControl(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("upnp: cannot parse dial address %q: %w", address, err)
	}
	return validateUPnPIP(net.ParseIP(host))
}

// upnpLocationOK accepts only http(s) Location URLs with a host.
func upnpLocationOK(u *url.URL) bool {
	return u != nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != ""
}

// upnpSameHost reports whether b has the same hostname as a (port may differ,
// devices commonly serve control on another port) and is http(s).
func upnpSameHost(a, b *url.URL) bool {
	if a == nil || b == nil || (b.Scheme != "http" && b.Scheme != "https") {
		return false
	}
	return strings.EqualFold(a.Hostname(), b.Hostname())
}

// limitedBodyTransport caps response bodies at max bytes.
type limitedBodyTransport struct {
	rt  http.RoundTripper
	max int64
}

func (t *limitedBodyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.rt.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if resp.ContentLength > t.max {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("upnp: response body too large (%d bytes)", resp.ContentLength)
	}
	resp.Body = struct {
		io.Reader
		io.Closer
	}{io.LimitReader(resp.Body, t.max), resp.Body}
	return resp, nil
}

type CastingDevice struct {
	ID   string `json:"id"`   // USN from SSDP (unique service name) or UDN
	Name string `json:"name"` // friendlyName from device description
	// Type is what stremio-core casts to: "tv" or "chromecast" (core refuses
	// any other type with "Casting device or source is unavailable", without
	// asking the engine). Kind is the method: dlna, googlecast, lg, browser.
	Type     string `json:"type"`
	Kind     string `json:"kind"`
	Model    string `json:"model"`    // modelName from device description
	Location string `json:"location"` // URL of device description
	// MirrorMAC is the TV's Wi-Fi Direct address, from its description
	// (Samsung's ProductCap; casting_identity.go): "" when it names none.
	MirrorMAC string `json:"mirrorMac,omitempty"`
}

// Package-level device cache — shared across all requests.
var (
	devicesMu     sync.RWMutex
	deviceCache   []CastingDevice
	deviceCachAt  time.Time
	deviceClients map[string]*av1.AVTransport1 // device id → AVTransport client
	deviceSeen    map[string]time.Time         // device id → last round it answered

	// discoveringNow is true while a round runs (one at a time).
	discoveringNow atomic.Bool
	// castDevicesChanged is told when a round ends (the state feed's kick).
	castDevicesChanged func()
)

// deviceKeep is how long a TV stays listed without answering: one round can
// miss it (UDP loss, a busy TV), and a command shouldn't find it gone.
const deviceKeep = 2 * time.Minute

const (
	ssdpSearchTarget = "urn:schemas-upnp-org:device:MediaRenderer:1"
	discoverTimeout  = 10 * time.Second // 2 s SSDP + sequential desc fetches
	soapTimeout      = 5 * time.Second
)

// refreshDevices returns the cached device list. It never starts discovery:
// a round runs when asked (the cast sheet's POST /cast/search, a load that
// can't reach its TV, a TV typed in), not because the list was read (the
// state document reads it on every change; rounds every ~30 s kept the
// phone's radio busy for nothing, owner's log 2026-12-13).
func refreshDevices() []CastingDevice {
	devicesMu.RLock()
	out := deviceCache
	devicesMu.RUnlock()
	if out == nil {
		return []CastingDevice{}
	}
	return out
}

// discovering reports whether a round runs now.
func discovering() bool { return discoveringNow.Load() }

// startDiscovery runs a round in the background (none if one runs): nothing
// waits on discovery, the list and commands read the cache. The new devices
// merge into it: a TV missed by this round stays until unseen for deviceKeep.
func startDiscovery() {
	if !discoveringNow.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer discoveringNow.Store(false)
		devs, clients := discoverDevices()
		mergeDevices(devs, clients, time.Now())
		if f := castDevicesChanged; f != nil {
			f()
		}
	}()
}

func mergeDevices(devs []CastingDevice, clients map[string]*av1.AVTransport1, now time.Time) {
	devicesMu.Lock()
	defer devicesMu.Unlock()
	if deviceSeen == nil {
		deviceSeen = map[string]time.Time{}
	}
	merged := make([]CastingDevice, 0, len(devs)+len(deviceCache))
	mergedClients := make(map[string]*av1.AVTransport1, len(clients))
	for _, d := range devs {
		deviceSeen[d.ID] = now
		merged = append(merged, d)
		if c := clients[d.ID]; c != nil {
			mergedClients[d.ID] = c
		}
	}
	for _, d := range deviceCache {
		if slices.ContainsFunc(merged, func(m CastingDevice) bool { return m.ID == d.ID }) || now.Sub(deviceSeen[d.ID]) > deviceKeep {
			continue
		}
		merged = append(merged, d)
		if c := deviceClients[d.ID]; c != nil {
			mergedClients[d.ID] = c
		}
	}
	deviceCache, deviceClients, deviceCachAt = merged, mergedClients, now
}

// discoverDevices runs goupnp UPnP discovery for MediaRenderer:1 devices,
// filters to those exposing AVTransport:1, and returns the device list paired
// with an id→AVTransport1 client map for control.
//
// On any discovery failure an empty (non-nil) slice is returned so that
// /casting always produces [] rather than null.
func discoverDevices() ([]CastingDevice, map[string]*av1.AVTransport1) {
	ctx, cancel := context.WithTimeout(context.Background(), discoverTimeout)
	defer cancel()
	started := time.Now()
	var responders, skipped []string

	// goupnp.DiscoverDevicesCtx: sends SSDP M-SEARCH (2 s internal window),
	// then fetches and parses the device description XML for each responder.
	// Google Cast receivers answer mDNS while SSDP runs.
	castCh := make(chan []CastingDevice, 1)
	go func() { castCh <- googleCastList(ctx) }()
	maybeDevs, ssdpErr := cast.DiscoverRoots(ctx, ssdpSearchTarget) // on error, still list typed-in TVs

	clients := make(map[string]*av1.AVTransport1)
	devices := make([]CastingDevice, 0, len(maybeDevs))
	lan, _ := cast.LANAddress()

	for _, mrd := range maybeDevs {
		if mrd.Err != nil || mrd.Root == nil {
			if mrd.Location != nil {
				skipped = append(skipped, mrd.Location.Host+": "+fmt.Sprint(mrd.Err))
			}
			continue
		}
		responders = append(responders, mrd.Root.Device.FriendlyName+" ("+mrd.Root.Device.ModelName+")")
		dev, client, ok := renderer(mrd.Root, mrd.Location, mrd.USN)
		if !ok {
			continue
		}
		dev.MirrorMAC = mirrorMACOf(dev.Location)
		id := dev.ID
		// A PC with several adapters (VPN, VirtualBox) hears the same TV once per
		// adapter: keep one, preferring the address on the network TVs fetch from.
		if i := slices.IndexFunc(devices, func(d CastingDevice) bool { return d.ID == id }); i >= 0 {
			if lan == nil || sameSubnet(lan, devices[i].Location) || !sameSubnet(lan, dev.Location) {
				continue
			}
			devices[i] = dev
		} else {
			devices = append(devices, dev)
		}
		clients[id] = client
	}

	// TVs typed in under "Can't find your TV?": the network didn't let SSDP
	// find them, so fetch their descriptions directly.
	for _, loc := range manualLocations() {
		if slices.ContainsFunc(devices, func(d CastingDevice) bool { return d.Location == loc.String() }) {
			continue
		}
		dctx, dcancel := context.WithTimeout(ctx, soapTimeout)
		root, err := goupnp.DeviceByURLCtx(dctx, loc)
		dcancel()
		if err != nil {
			continue
		}
		if dev, client, ok := renderer(root, loc, ""); ok && clients[dev.ID] == nil {
			dev.MirrorMAC = mirrorMACOf(dev.Location)
			devices = append(devices, dev)
			clients[dev.ID] = client
		}
	}
	// A TV with both (Cast built in, and DLNA) is listed under each: Cast
	// first, it handles more formats.
	googleCast := <-castCh
	devices = append(googleCast, devices...)
	names := make([]string, 0, len(devices))
	for _, d := range devices {
		names = append(names, d.Kind+": "+d.Name)
	}
	// What the network answered, for "why isn't my TV listed?".
	logging.For("casting").Info("discovery", "took", time.Since(started).Round(time.Millisecond), "lan", fmt.Sprint(lan),
		"responders", responders, "unreadable", skipped, "listed", names, "ssdp_err", ssdpErr)
	return devices, clients
}

// renderer turns a UPnP description into a castable device: it needs an
// AVTransport:1 service whose control URL stays on the host that answered.
func renderer(root *goupnp.RootDevice, location *url.URL, usn string) (CastingDevice, *av1.AVTransport1, bool) {
	// av1.NewAVTransport1ClientsFromRootDevice: pure in-memory; searches
	// the device tree for AVTransport:1 services and wraps each in a
	// goupnp.ServiceClient with the resolved control URL.
	avClients, err := av1.NewAVTransport1ClientsFromRootDevice(root, location)
	if err != nil || len(avClients) == 0 {
		return CastingDevice{}, nil, false // a MediaRenderer without AVTransport:1
	}
	// The SOAP control URL comes from the (untrusted) description XML.
	// Require it to stay on the host that answered SSDP and route all
	// control traffic through the LAN-only client.
	if !upnpLocationOK(location) || !upnpSameHost(location, &avClients[0].SOAPClient.EndpointURL) {
		logging.For("casting").Warn("ignoring UPnP device with off-host control URL", "location", location.Redacted())
		return CastingDevice{}, nil, false
	}
	avClients[0].SOAPClient.HTTPClient = *upnpHTTPClient
	d := &root.Device
	id := usn
	if id == "" {
		id = d.UDN
	}
	name := d.FriendlyName
	if name == "" {
		name = location.String()
	}
	return CastingDevice{ID: id, Name: name, Kind: "dlna", Type: "tv", Model: d.ModelName, Location: location.String()}, avClients[0], true
}

var (
	manualMu sync.Mutex
	manual   []*url.URL // description URLs of TVs found by /cast/probe
)

func manualLocations() []*url.URL {
	manualMu.Lock()
	defer manualMu.Unlock()
	return slices.Clone(manual)
}

// addManual remembers a TV found by address, and makes the next /casting
// search again so it's listed at once.
func addManual(loc *url.URL) {
	manualMu.Lock()
	if !slices.ContainsFunc(manual, func(u *url.URL) bool { return u.String() == loc.String() }) {
		manual = append(manual, loc)
	}
	manualMu.Unlock()
	startDiscovery()
}
