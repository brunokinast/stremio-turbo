package googlecast

import (
	"net"
	"testing"

	"golang.org/x/net/dns/dnsmessage"
)

func TestMessageRoundTrip(t *testing.T) {
	m := message{source: "a", destination: "b", namespace: nsMedia, payload: `{"type":"PING"}`}
	got, err := decode(m.encode())
	if err != nil || got != m {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestSessionLoadControlStatus(t *testing.T) {
	f, err := StartFake()
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s, err := Open(f.Device())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Load(Media{URL: "http://lan/c/t/x.mp4", ContentType: "video/mp4", Title: "Sintel", Start: 754, Subtitles: "http://lan/c/t/subtitles.vtt?from=x"}); err != nil {
		t.Fatal(err)
	}
	st, err := s.Status()
	if err != nil || st.State != "PLAYING" || st.Time != 754 || st.Duration != 888 {
		t.Fatalf("status %+v %v", st, err)
	}
	for _, step := range []func() error{s.Pause, func() error { return s.Seek(100) }, s.Play, s.Stop} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	f.Mu.Lock()
	defer f.Mu.Unlock()
	load := f.Got[0]
	media := load["media"].(map[string]any)
	tracks := media["tracks"].([]any)
	if media["contentId"] != "http://lan/c/t/x.mp4" || load["currentTime"] != 754.0 || len(tracks) != 1 || tracks[0].(map[string]any)["trackContentType"] != "text/vtt" {
		t.Fatalf("load = %v", load)
	}
	var kinds []string
	for _, p := range f.Got[1:] {
		kinds = append(kinds, p["type"].(string))
		if p["type"] != "GET_STATUS" && p["mediaSessionId"] != 7.0 {
			t.Errorf("%v without the media session", p["type"])
		}
	}
	if got := len(kinds); got != 5 || kinds[1] != "PAUSE" || kinds[2] != "SEEK" || kinds[4] != "STOP" {
		t.Fatalf("requests %v", kinds)
	}
}

func TestLoadFailedIsReported(t *testing.T) {
	f, err := StartFake()
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	f.FailLoads = 1
	s, err := Open(f.Device())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Load(Media{URL: "http://lan/x.mp4", ContentType: "video/mp4"}); err == nil {
		t.Fatal("a failed load succeeded")
	}
	if err := s.Load(Media{URL: "http://lan/x.m3u8", ContentType: "application/x-mpegurl"}); err != nil {
		t.Fatalf("second load: %v", err)
	}
}

// An mDNS answer as Chromecasts send it: PTR, then SRV, TXT and A in the
// additional section.
func TestParseAnswer(t *testing.T) {
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{Response: true, Authoritative: true})
	_ = b.StartAnswers()
	inst := dnsmessage.MustNewName("Chromecast-abc._googlecast._tcp.local.")
	_ = b.PTRResource(dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName(service), Class: dnsmessage.ClassINET, TTL: 120}, dnsmessage.PTRResource{PTR: inst})
	_ = b.StartAdditionals()
	_ = b.SRVResource(dnsmessage.ResourceHeader{Name: inst, Class: dnsmessage.ClassINET, TTL: 120}, dnsmessage.SRVResource{Port: 8009, Target: dnsmessage.MustNewName("abc.local.")})
	_ = b.TXTResource(dnsmessage.ResourceHeader{Name: inst, Class: dnsmessage.ClassINET, TTL: 120}, dnsmessage.TXTResource{TXT: []string{"id=abc123", "md=Chromecast", "fn=Living room TV", "ca=4101"}})
	_ = b.AResource(dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName("abc.local."), Class: dnsmessage.ClassINET, TTL: 120}, dnsmessage.AResource{A: [4]byte{192, 168, 0, 50}})
	msg, err := b.Finish()
	if err != nil {
		t.Fatal(err)
	}
	d, ok := parse(msg, net.IPv4(192, 168, 0, 99))
	if !ok || d.Audio || d.ID != "abc123" || d.Name != "Living room TV" || d.Model != "Chromecast" || d.Host != "192.168.0.50" || d.Port != 8009 {
		t.Fatalf("%+v %v", d, ok)
	}
	if _, ok := parse([]byte("garbage"), nil); ok {
		t.Fatal("parsed garbage")
	}
}
