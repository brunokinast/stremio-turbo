package cast

// "Open in the TV's media app" (docs/roadmap/casting.md, method 8): the
// engine announces itself as a DLNA media server, "Stremio Turbo", holding
// what the phone is playing. The guest opens it from Roku Media Player or
// the TV's source/media menu, the only no-mirroring route to Roku. On while
// the user turns it on, off after 30 minutes unused.

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/logging"
	"golang.org/x/net/ipv4"
)

// MediaServerName is what TVs list.
const MediaServerName = "Stremio Turbo"

const (
	ssdpAddr      = "239.255.255.250:1900"
	msDeviceType  = "urn:schemas-upnp-org:device:MediaServer:1"
	cdsType       = "urn:schemas-upnp-org:service:ContentDirectory:1"
	cmsType       = "urn:schemas-upnp-org:service:ConnectionManager:1"
	notifyEvery   = 30 * time.Second
	ssdpMaxAge    = 1800
	mediaIdleTime = 30 * time.Minute
)

// MediaItem is one video the server lists.
type MediaItem struct {
	Title     string
	URL       string // the TV's URL (published on the gateway)
	Mime      string
	Features  string  // DLNA.ORG_* flags
	Subtitles string  // an SRT URL ("" for none)
	Size      int64   // bytes (0: unknown, e.g. a converted copy)
	Duration  float64 // seconds (0: unknown)
}

// DIDL is item's DIDL-Lite <item> (id 1-based): the one description of a
// video every TV gets, pushed (SetAVTransportURI) or browsed. Samsung reads
// the SRT sidecar from CaptionInfoEx; size and duration let a TV show the
// length and seek before it has read the file.
func (it MediaItem) DIDL(id int) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<item id="%d" parentID="0" restricted="1"><dc:title>%s</dc:title><upnp:class>object.item.videoItem</upnp:class><res protocolInfo="http-get:*:%s:%s"`,
		id, xmlEscape(it.Title), it.Mime, it.Features)
	if it.Size > 0 {
		fmt.Fprintf(&b, ` size="%d"`, it.Size)
	}
	if it.Duration > 0 {
		d := time.Duration(it.Duration * float64(time.Second))
		fmt.Fprintf(&b, ` duration="%d:%02d:%02d.%03d"`, int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60, d.Milliseconds()%1000)
	}
	fmt.Fprintf(&b, `>%s</res>`, xmlEscape(it.URL))
	if it.Subtitles != "" {
		s := xmlEscape(it.Subtitles)
		fmt.Fprintf(&b, `<res protocolInfo="http-get:*:text/srt:*">%s</res><sec:CaptionInfoEx sec:type="srt">%s</sec:CaptionInfoEx>`, s, s)
	}
	b.WriteString(`</item>`)
	return b.String()
}

// DIDLOpen and DIDLClose wrap DIDL items.
const (
	DIDLOpen  = `<DIDL-Lite xmlns="urn:schemas-upnp-org:metadata-1-0/DIDL-Lite/" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:upnp="urn:schemas-upnp-org:metadata-1-0/upnp/" xmlns:sec="http://www.sec.co.kr/" xmlns:dlna="urn:schemas-dlna-org:metadata-1-0/">`
	DIDLClose = `</DIDL-Lite>`
)

// MediaServer is the gateway's DLNA media server.
type MediaServer struct {
	g    *Gateway
	uuid string

	mu         sync.Mutex
	token      string
	items      []MediaItem
	armedUntil time.Time
	stop       chan struct{}
}

// MediaServer returns the gateway's media server.
func (g *Gateway) MediaServer() *MediaServer {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.media == nil {
		// The same id across restarts (from the app's own seed): a TV keeps
		// the server it found, and its address, for SSDP's max-age; a new id
		// and address after each restart left it browsing a gone server
		// ("No content found").
		b := make([]byte, 16)
		if g.mediaSeed != "" {
			sum := sha256.Sum256([]byte("stremio-turbo media server " + g.mediaSeed))
			copy(b, sum[:])
		} else {
			_, _ = rand.Read(b)
		}
		h := hex.EncodeToString(b)
		g.media = &MediaServer{g: g, uuid: h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]}
	}
	return g.media
}

// Token is the media server's gateway token: publish its items with it.
func (m *MediaServer) Token() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.token = m.g.Renew(m.token)
	return m.token
}

// Start lists items and announces the server (again, if on).
func (m *MediaServer) Start(items []MediaItem) (string, error) {
	m.Token() // a live token keeps the gateway listening
	base, err := m.g.open()
	if err != nil {
		return "", err
	}
	m.mu.Lock()
	m.items = items
	m.armedUntil = m.g.now().Add(mediaIdleTime)
	starting := m.stop == nil
	if starting {
		m.stop = make(chan struct{})
	}
	stop := m.stop
	m.mu.Unlock()
	// Under the server's id, not the token: the address stays the same.
	location := base + "/ms/" + m.uuid + "/desc.xml"
	if starting {
		go m.announce(location, stop)
	}
	return location, nil
}

// Stop says goodbye and stops listing.
func (m *MediaServer) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stop != nil {
		close(m.stop)
		m.stop = nil
	}
	m.items = nil
}

// On reports whether the server is announced.
func (m *MediaServer) On() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.stop != nil && m.g.now().Before(m.armedUntil)
}

func (m *MediaServer) touch() {
	m.mu.Lock()
	m.armedUntil = m.g.now().Add(mediaIdleTime)
	m.mu.Unlock()
}

// notifyTypes are the NT/ST values a MediaServer announces.
func (m *MediaServer) notifyTypes() [][2]string { // {NT, USN}
	udn := "uuid:" + m.uuid
	return [][2]string{
		{"upnp:rootdevice", udn + "::upnp:rootdevice"},
		{udn, udn},
		{msDeviceType, udn + "::" + msDeviceType},
		{cdsType, udn + "::" + cdsType},
		{cmsType, udn + "::" + cmsType},
	}
}

// announce sends NOTIFY alive now and every 30 s, answers M-SEARCH, and
// sends byebye when stopped or idle. It works on every LAN interface (Wi-Fi
// and the phone's hotspot): the default multicast interface is mobile data
// when the phone shares it, and Android blocks net.Interfaces.
func (m *MediaServer) announce(location string, stop chan struct{}) {
	log := logging.For("cast")
	group, _ := net.ResolveUDPAddr("udp4", ssdpAddr)
	ifs := lanInterfaces()
	reply, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		log.Warn("media server: no SSDP socket", "err", err)
		return
	}
	defer reply.Close()
	// One NOTIFY socket per address: a multicast sent from an address leaves
	// through its interface.
	var outs []*net.UDPConn
	for _, i := range ifs {
		if c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: i.ip}); err == nil {
			defer c.Close()
			outs = append(outs, c)
		}
	}
	if len(outs) == 0 {
		outs = []*net.UDPConn{reply}
	}
	notify := func(nts string) {
		for _, t := range m.notifyTypes() {
			msg := "NOTIFY * HTTP/1.1\r\nHOST: " + ssdpAddr + "\r\nCACHE-CONTROL: max-age=" + strconv.Itoa(ssdpMaxAge) +
				"\r\nLOCATION: " + location + "\r\nNT: " + t[0] + "\r\nNTS: " + nts + "\r\nSERVER: " + ssdpServer +
				"\r\nUSN: " + t[1] + "\r\n\r\n"
			for _, out := range outs {
				_, _ = out.WriteToUDP([]byte(msg), group)
			}
		}
	}
	in, err := net.ListenMulticastUDP("udp4", nil, group)
	if err != nil {
		log.Warn("media server: can't hear M-SEARCH, announcing only", "err", err)
	} else {
		defer in.Close()
		// Join by interface index (x/net), which needs no address lookup.
		p := ipv4.NewPacketConn(in)
		for i := range ifs {
			_ = p.JoinGroup(&ifs[i].ifi, group) // already joined on the default one
		}
		go m.answer(in, reply, location)
	}
	notify("ssdp:alive")
	tick := time.NewTicker(notifyEvery)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			notify("ssdp:byebye")
			return
		case <-tick.C:
			if !m.On() {
				notify("ssdp:byebye")
				m.Stop()
				return
			}
			notify("ssdp:alive")
		}
	}
}

const ssdpServer = "Go/1 UPnP/1.0 StremioTurbo/1.0"

var stHeader = regexp.MustCompile(`(?im)^ST:\s*(.+?)\s*$`)

// answer replies to M-SEARCH for this server.
func (m *MediaServer) answer(in *net.UDPConn, out *net.UDPConn, location string) {
	buf := make([]byte, 2048)
	for {
		n, from, err := in.ReadFromUDP(buf)
		if err != nil {
			return
		}
		if reply := m.searchReply(string(buf[:n]), location); reply != "" {
			_, _ = out.WriteToUDP([]byte(reply), from)
		}
	}
}

// searchReply is the answer to an M-SEARCH request ("" when it isn't for us).
func (m *MediaServer) searchReply(req, location string) string {
	if !strings.HasPrefix(req, "M-SEARCH") {
		return ""
	}
	st := stHeader.FindStringSubmatch(req)
	if st == nil {
		return ""
	}
	for _, t := range m.notifyTypes() {
		if st[1] == "ssdp:all" || st[1] == t[0] {
			return "HTTP/1.1 200 OK\r\nCACHE-CONTROL: max-age=" + strconv.Itoa(ssdpMaxAge) + "\r\nEXT:\r\nLOCATION: " + location +
				"\r\nSERVER: " + ssdpServer + "\r\nST: " + t[0] + "\r\nUSN: " + t[1] + "\r\n\r\n"
		}
	}
	return ""
}

// route serves the server's description and SOAP control on the gateway
// (/c/<token>/ms/...); false when the path isn't one of them.
func (m *MediaServer) route(w http.ResponseWriter, r *http.Request, token, path string) bool {
	rest, ok := strings.CutPrefix(path, "/ms/")
	if !ok {
		return false
	}
	m.mu.Lock()
	mine := token == m.token && m.stop != nil
	m.mu.Unlock()
	return m.serve(w, r, mine, rest)
}

// routeID serves the description and control under the server's stable id
// (/ms/<uuid>/...): the address SSDP announces.
func (m *MediaServer) routeID(w http.ResponseWriter, r *http.Request, id, rest string) {
	m.mu.Lock()
	mine := id == m.uuid && m.stop != nil
	m.mu.Unlock()
	m.serve(w, r, mine, rest)
}

func (m *MediaServer) serve(w http.ResponseWriter, r *http.Request, mine bool, rest string) bool {
	// Every TV request, for "the TV lists us but shows nothing": who asked
	// what, and whether it was ours (a stale address is answered 404).
	logging.For("cast").Info("media server request", "from", r.RemoteAddr, "agent", r.UserAgent(), "path", rest,
		"action", r.Header.Get("SOAPACTION"), "ours", mine)
	if !mine {
		http.NotFound(w, r)
		return true
	}
	m.touch()
	switch rest {
	case "desc.xml":
		writeXML(w, fmt.Sprintf(deviceXML, MediaServerName, m.uuid, "/ms/"+m.uuid+"/"))
	case "cds.xml":
		writeXML(w, cdsSCPD)
	case "cms.xml":
		writeXML(w, cmsSCPD)
	case "ctl/cds", "ctl/cms":
		m.control(w, r)
	default:
		http.NotFound(w, r)
	}
	return true
}

func writeXML(w http.ResponseWriter, body string) {
	sendXML(w, http.StatusOK, `<?xml version="1.0" encoding="utf-8"?>`+"\n"+body)
}

// sendXML writes a whole XML reply with its Content-Length: Samsung TVs
// can't read a chunked reply (Go chunks anything past its small write
// buffer), and a Browse that listed the video and its copies was chunked:
// the TV showed the server, then "No content found".
func sendXML(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", `text/xml; charset="utf-8"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

// xmlEscape escapes text for XML with the named entities DLNA clients expect
// (&quot; rather than html.EscapeString's &#34;).
// xmlEscape is s with XML's special characters escaped, for values in the
// DIDL and SOAP this package writes by hand.
// (Named entities: what the Samsung TVs read in the field.)
var xmlEscape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;").Replace

var (
	soapActionRe = regexp.MustCompile(`#(\w+)"?$`)
	tagRe        = func(name string) *regexp.Regexp { return regexp.MustCompile(`<` + name + `>([^<]*)</` + name + `>`) }
	objectIDRe   = tagRe("ObjectID")
	browseFlagRe = tagRe("BrowseFlag")
)

// control answers the SOAP actions TVs use to browse.
func (m *MediaServer) control(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 16<<10))
	req := string(body)
	act := soapActionRe.FindStringSubmatch(strings.TrimSpace(r.Header.Get("SOAPACTION")))
	if act == nil {
		soapFault(w, 401, "Invalid Action")
		return
	}
	service := cdsType
	if strings.HasSuffix(r.URL.Path, "/cms") {
		service = cmsType
	}
	switch act[1] {
	case "Browse":
		id, flag := "0", "BrowseDirectChildren"
		if s := objectIDRe.FindStringSubmatch(req); s != nil {
			id = s[1]
		}
		if s := browseFlagRe.FindStringSubmatch(req); s != nil {
			flag = s[1]
		}
		didl, count, total, ok := m.browse(id, flag)
		if !ok {
			soapFault(w, 701, "No such object")
			return
		}
		soapReply(w, service, "Browse", "<Result>"+xmlEscape(didl)+"</Result><NumberReturned>"+strconv.Itoa(count)+
			"</NumberReturned><TotalMatches>"+strconv.Itoa(total)+"</TotalMatches><UpdateID>1</UpdateID>")
	case "GetSystemUpdateID":
		soapReply(w, service, act[1], "<Id>1</Id>")
	case "GetSearchCapabilities":
		soapReply(w, service, act[1], "<SearchCaps></SearchCaps>")
	case "GetSortCapabilities":
		soapReply(w, service, act[1], "<SortCaps></SortCaps>")
	case "GetProtocolInfo":
		soapReply(w, service, act[1], "<Source>http-get:*:video/x-matroska:*,http-get:*:video/mp4:*,http-get:*:video/mpeg:*,http-get:*:text/srt:*</Source><Sink></Sink>")
	case "GetCurrentConnectionIDs":
		soapReply(w, service, act[1], "<ConnectionIDs>0</ConnectionIDs>")
	case "X_GetFeatureList": // Samsung
		soapReply(w, service, act[1], `<FeatureList>`+xmlEscape(`<Features xmlns="urn:schemas-upnp-org:av:avs"><Feature name="samsung.com_BASICVIEW" version="1"><container id="0" type="object.item.videoItem"/></Feature></Features>`)+`</FeatureList>`)
	default:
		soapFault(w, 401, "Invalid Action")
	}
}

// browse is the DIDL for a Browse request: the root holds the items.
func (m *MediaServer) browse(id, flag string) (string, int, int, bool) {
	m.mu.Lock()
	items := append([]MediaItem(nil), m.items...)
	m.mu.Unlock()
	var b strings.Builder
	b.WriteString(DIDLOpen)
	count := 0
	item := func(i int) {
		b.WriteString(items[i].DIDL(i + 1))
		count++
	}
	switch {
	case id == "0" && flag == "BrowseMetadata":
		fmt.Fprintf(&b, `<container id="0" parentID="-1" restricted="1" childCount="%d"><dc:title>%s</dc:title><upnp:class>object.container.storageFolder</upnp:class></container>`, len(items), xmlEscape(MediaServerName))
		count = 1
	case id == "0":
		for i := range items {
			item(i)
		}
	default:
		i, err := strconv.Atoi(id)
		if err != nil || i < 1 || i > len(items) {
			return "", 0, 0, false
		}
		item(i - 1)
	}
	b.WriteString(DIDLClose)
	total := count
	if id == "0" && flag != "BrowseMetadata" {
		total = len(items)
	}
	return b.String(), count, total, true
}

func soapReply(w http.ResponseWriter, service, action, inner string) {
	w.Header().Set("EXT", "")
	sendXML(w, http.StatusOK, fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><u:%sResponse xmlns:u="%s">%s</u:%sResponse></s:Body></s:Envelope>`,
		action, service, inner, action))
}

func soapFault(w http.ResponseWriter, code int, desc string) {
	sendXML(w, http.StatusInternalServerError, fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><s:Fault><faultcode>s:Client</faultcode><faultstring>UPnPError</faultstring><detail><UPnPError xmlns="urn:schemas-upnp-org:control-1-0"><errorCode>%d</errorCode><errorDescription>%s</errorDescription></UPnPError></detail></s:Fault></s:Body></s:Envelope>`, code, desc))
}

// Paths in the description are absolute (/ms/<id>/…): a TV that resolves a
// relative one from the host's root (no URLBase) gets 404 (measured,
// Samsung AU7700 2026-12-13). %[1]s the name, %[2]s the uuid, %[3]s the prefix.
const deviceXML = `<root xmlns="urn:schemas-upnp-org:device-1-0" xmlns:dlna="urn:schemas-dlna-org:device-1-0" xmlns:sec="http://www.sec.co.kr/dlna"><specVersion><major>1</major><minor>0</minor></specVersion><device><deviceType>urn:schemas-upnp-org:device:MediaServer:1</deviceType><friendlyName>%[1]s</friendlyName><manufacturer>Stremio Turbo</manufacturer><modelName>Stremio Turbo</modelName><modelNumber>1</modelNumber><UDN>uuid:%[2]s</UDN><dlna:X_DLNADOC>DMS-1.50</dlna:X_DLNADOC><sec:ProductCap>smi,DCM10,getMediaInfo.sec,getCaptionInfo.sec</sec:ProductCap><serviceList><service><serviceType>urn:schemas-upnp-org:service:ContentDirectory:1</serviceType><serviceId>urn:upnp-org:serviceId:ContentDirectory</serviceId><SCPDURL>%[3]scds.xml</SCPDURL><controlURL>%[3]sctl/cds</controlURL><eventSubURL>%[3]sevt/cds</eventSubURL></service><service><serviceType>urn:schemas-upnp-org:service:ConnectionManager:1</serviceType><serviceId>urn:upnp-org:serviceId:ConnectionManager</serviceId><SCPDURL>%[3]scms.xml</SCPDURL><controlURL>%[3]sctl/cms</controlURL><eventSubURL>%[3]sevt/cms</eventSubURL></service></serviceList></device></root>`

const cdsSCPD = `<scpd xmlns="urn:schemas-upnp-org:service-1-0"><specVersion><major>1</major><minor>0</minor></specVersion><actionList>` +
	`<action><name>Browse</name><argumentList>` +
	`<argument><name>ObjectID</name><direction>in</direction><relatedStateVariable>A_ARG_TYPE_ObjectID</relatedStateVariable></argument>` +
	`<argument><name>BrowseFlag</name><direction>in</direction><relatedStateVariable>A_ARG_TYPE_BrowseFlag</relatedStateVariable></argument>` +
	`<argument><name>Filter</name><direction>in</direction><relatedStateVariable>A_ARG_TYPE_Filter</relatedStateVariable></argument>` +
	`<argument><name>StartingIndex</name><direction>in</direction><relatedStateVariable>A_ARG_TYPE_Index</relatedStateVariable></argument>` +
	`<argument><name>RequestedCount</name><direction>in</direction><relatedStateVariable>A_ARG_TYPE_Count</relatedStateVariable></argument>` +
	`<argument><name>SortCriteria</name><direction>in</direction><relatedStateVariable>A_ARG_TYPE_SortCriteria</relatedStateVariable></argument>` +
	`<argument><name>Result</name><direction>out</direction><relatedStateVariable>A_ARG_TYPE_Result</relatedStateVariable></argument>` +
	`<argument><name>NumberReturned</name><direction>out</direction><relatedStateVariable>A_ARG_TYPE_Count</relatedStateVariable></argument>` +
	`<argument><name>TotalMatches</name><direction>out</direction><relatedStateVariable>A_ARG_TYPE_Count</relatedStateVariable></argument>` +
	`<argument><name>UpdateID</name><direction>out</direction><relatedStateVariable>A_ARG_TYPE_UpdateID</relatedStateVariable></argument>` +
	`</argumentList></action>` +
	`<action><name>GetSystemUpdateID</name><argumentList><argument><name>Id</name><direction>out</direction><relatedStateVariable>SystemUpdateID</relatedStateVariable></argument></argumentList></action>` +
	`<action><name>GetSearchCapabilities</name><argumentList><argument><name>SearchCaps</name><direction>out</direction><relatedStateVariable>SearchCapabilities</relatedStateVariable></argument></argumentList></action>` +
	`<action><name>GetSortCapabilities</name><argumentList><argument><name>SortCaps</name><direction>out</direction><relatedStateVariable>SortCapabilities</relatedStateVariable></argument></argumentList></action>` +
	`</actionList><serviceStateTable>` +
	`<stateVariable sendEvents="no"><name>A_ARG_TYPE_ObjectID</name><dataType>string</dataType></stateVariable>` +
	`<stateVariable sendEvents="no"><name>A_ARG_TYPE_BrowseFlag</name><dataType>string</dataType><allowedValueList><allowedValue>BrowseMetadata</allowedValue><allowedValue>BrowseDirectChildren</allowedValue></allowedValueList></stateVariable>` +
	`<stateVariable sendEvents="no"><name>A_ARG_TYPE_Filter</name><dataType>string</dataType></stateVariable>` +
	`<stateVariable sendEvents="no"><name>A_ARG_TYPE_Index</name><dataType>ui4</dataType></stateVariable>` +
	`<stateVariable sendEvents="no"><name>A_ARG_TYPE_Count</name><dataType>ui4</dataType></stateVariable>` +
	`<stateVariable sendEvents="no"><name>A_ARG_TYPE_SortCriteria</name><dataType>string</dataType></stateVariable>` +
	`<stateVariable sendEvents="no"><name>A_ARG_TYPE_Result</name><dataType>string</dataType></stateVariable>` +
	`<stateVariable sendEvents="no"><name>A_ARG_TYPE_UpdateID</name><dataType>ui4</dataType></stateVariable>` +
	`<stateVariable sendEvents="yes"><name>SystemUpdateID</name><dataType>ui4</dataType></stateVariable>` +
	`<stateVariable sendEvents="no"><name>SearchCapabilities</name><dataType>string</dataType></stateVariable>` +
	`<stateVariable sendEvents="no"><name>SortCapabilities</name><dataType>string</dataType></stateVariable>` +
	`</serviceStateTable></scpd>`

const cmsSCPD = `<scpd xmlns="urn:schemas-upnp-org:service-1-0"><specVersion><major>1</major><minor>0</minor></specVersion><actionList>` +
	`<action><name>GetProtocolInfo</name><argumentList>` +
	`<argument><name>Source</name><direction>out</direction><relatedStateVariable>SourceProtocolInfo</relatedStateVariable></argument>` +
	`<argument><name>Sink</name><direction>out</direction><relatedStateVariable>SinkProtocolInfo</relatedStateVariable></argument>` +
	`</argumentList></action>` +
	`<action><name>GetCurrentConnectionIDs</name><argumentList><argument><name>ConnectionIDs</name><direction>out</direction><relatedStateVariable>CurrentConnectionIDs</relatedStateVariable></argument></argumentList></action>` +
	`</actionList><serviceStateTable>` +
	`<stateVariable sendEvents="yes"><name>SourceProtocolInfo</name><dataType>string</dataType></stateVariable>` +
	`<stateVariable sendEvents="yes"><name>SinkProtocolInfo</name><dataType>string</dataType></stateVariable>` +
	`<stateVariable sendEvents="yes"><name>CurrentConnectionIDs</name><dataType>string</dataType></stateVariable>` +
	`</serviceStateTable></scpd>`
