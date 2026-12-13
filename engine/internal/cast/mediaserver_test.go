package cast

import (
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestMediaServer(t *testing.T) {
	g := newTestGateway()
	defer g.Close()
	ms := g.MediaServer()
	tok := ms.Token()
	loc, err := ms.Start([]MediaItem{{Title: "Sintel & co", URL: "http://lan/c/x/a.mkv", Mime: "video/x-matroska", Features: "DLNA.ORG_OP=01", Subtitles: "http://lan/c/x/s.srt"}})
	// Announced under the server's id, the same across restarts.
	if err != nil || !strings.HasSuffix(loc, "/ms/"+ms.uuid+"/desc.xml") {
		t.Fatalf("%q %v", loc, err)
	}
	for id, want := range map[string]int{ms.uuid: 200, "00000000-0000-0000-0000-000000000000": 404} {
		w := httptest.NewRecorder()
		g.ServeHTTP(w, httptest.NewRequest("GET", "/ms/"+id+"/desc.xml", nil))
		if w.Code != want {
			t.Fatalf("desc by id %s: %d, want %d", id, w.Code, want)
		}
	}
	defer ms.Stop()
	get := func(method, path, action, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if action != "" {
			r.Header.Set("SOAPACTION", `"`+cdsType+`#`+action+`"`)
		}
		w := httptest.NewRecorder()
		g.ServeHTTP(w, r)
		return w
	}
	if w := get("GET", "/c/"+tok+"/ms/desc.xml", "", ""); w.Code != 200 || !strings.Contains(w.Body.String(), "<friendlyName>Stremio Turbo</friendlyName>") {
		t.Fatalf("desc: %d", w.Code)
	}
	if w := get("GET", "/c/"+strings.Repeat("0", 32)+"/ms/desc.xml", "", ""); w.Code != 404 {
		t.Fatalf("desc without the token: %d", w.Code)
	}
	w := get("POST", "/c/"+tok+"/ms/ctl/cds", "Browse", "<ObjectID>0</ObjectID><BrowseFlag>BrowseDirectChildren</BrowseFlag>")
	b := w.Body.String()
	if w.Code != 200 || !strings.Contains(b, "<NumberReturned>1</NumberReturned>") || !strings.Contains(b, "Sintel &amp;amp; co") || !strings.Contains(b, "text/srt") {
		t.Fatalf("browse: %d %s", w.Code, b)
	}
	// Samsung TVs can't read a chunked reply: every reply says its length;
	// and the DIDL's quotes are &quot;, as DLNA clients expect.
	if w.Header().Get("Content-Length") != strconv.Itoa(len(b)) {
		t.Fatalf("browse Content-Length %q for %d bytes", w.Header().Get("Content-Length"), len(b))
	}
	if strings.Contains(b, "&#34;") || !strings.Contains(b, "&amp;quot;") && !strings.Contains(b, "&quot;") {
		t.Fatalf("browse entities: %s", b)
	}
	if w := get("POST", "/c/"+tok+"/ms/ctl/cds", "Browse", "<ObjectID>9</ObjectID><BrowseFlag>BrowseMetadata</BrowseFlag>"); w.Code != 500 {
		t.Fatalf("browse unknown: %d", w.Code)
	}
	reply := ms.searchReply("M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nST: urn:schemas-upnp-org:device:MediaServer:1\r\nMX: 2\r\n\r\n", loc)
	if !strings.Contains(reply, "LOCATION: "+loc) || !strings.Contains(reply, "ST: urn:schemas-upnp-org:device:MediaServer:1") {
		t.Fatalf("search reply: %q", reply)
	}
	if ms.searchReply("M-SEARCH * HTTP/1.1\r\nST: urn:schemas-upnp-org:device:MediaRenderer:1\r\n\r\n", loc) != "" {
		t.Fatal("answered for a renderer")
	}
	ms.Stop()
	if w := get("GET", "/c/"+tok+"/ms/desc.xml", "", ""); w.Code != 404 {
		t.Fatalf("desc after stop: %d", w.Code)
	}
}

func TestMediaServerStableID(t *testing.T) {
	id := func(seed string) string {
		g := newTestGateway()
		defer g.Close()
		g.SetMediaSeed(seed)
		return g.MediaServer().uuid
	}
	if a, b := id("/data/app"), id("/data/app"); a != b {
		t.Fatalf("seeded ids differ: %s %s", a, b)
	}
	if a, b := id("/data/app"), id("/data/other"); a == b {
		t.Fatal("different seeds, same id")
	}
}

// ─── xmlEscape ───────────────────────────────────────────────────────────────

func TestXMLEscape(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"hello", "hello"},
		{"<tag>", "&lt;tag&gt;"},
		{"a & b", "a &amp; b"},
		{`"quoted"`, "&quot;quoted&quot;"},
		{"'apostrophe'", "&apos;apostrophe&apos;"},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			got := xmlEscape(tc.in)
			if got != tc.want {
				t.Errorf("xmlEscape(%q) = %q; want %q", tc.in, got, tc.want)
			}
		})
	}
}
