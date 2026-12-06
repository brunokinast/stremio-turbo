// Package googlecast casts to Chromecasts, Google TVs and TVs with Cast
// built in (docs/roadmap/casting.md, method 4): mDNS discovery and a small
// CASTV2 client for the Default Media Receiver.
package googlecast

import (
	"context"
	"net"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

const service = "_googlecast._tcp.local."

// Device is a Cast receiver on the local network.
type Device struct {
	ID    string // the receiver's id (TXT id=)
	Name  string // what its owner named it (TXT fn=)
	Model string // TXT md=
	Host  string // IPv4 address
	Port  int    // CASTV2, usually 8009
	Audio bool   // audio only (a speaker): TXT ca= without the video-out bit
}

// Discover asks the local network for Cast receivers and collects answers
// for wait. The query leaves from an ephemeral port, so receivers answer by
// unicast (RFC 6762 §6.7): no multicast reception needed (Android without
// a MulticastLock).
func Discover(ctx context.Context, wait time.Duration) ([]Device, error) {
	conn, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	q, err := query()
	if err != nil {
		return nil, err
	}
	group := &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}
	for i := 0; i < 2; i++ {
		if _, err := conn.WriteToUDP(q, group); err != nil {
			return nil, err
		}
	}
	deadline := time.Now().Add(wait)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = conn.SetReadDeadline(deadline)
	found := map[string]Device{}
	buf := make([]byte, 9000)
	for {
		n, from, err := conn.ReadFromUDP(buf)
		if err != nil {
			break
		}
		if d, ok := parse(buf[:n], from.IP); ok && !d.Audio {
			found[d.ID] = d
		}
	}
	out := make([]Device, 0, len(found))
	for _, d := range found {
		out = append(out, d)
	}
	return out, nil
}

// query asks for Cast receivers, with the QU bit set (RFC 6762 §5.4): answer
// by unicast, which some responders only do when asked.
func query() ([]byte, error) {
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{})
	if err := b.StartQuestions(); err != nil {
		return nil, err
	}
	if err := b.Question(dnsmessage.Question{Name: dnsmessage.MustNewName(service), Type: dnsmessage.TypePTR, Class: dnsmessage.ClassINET | 1<<15}); err != nil {
		return nil, err
	}
	return b.Finish()
}

// parse reads one mDNS answer: the PTR to an instance, its SRV (port), TXT
// (id, fn, md) and A records. from is the sender, used when no A record came.
func parse(msg []byte, from net.IP) (Device, bool) {
	var p dnsmessage.Parser
	if _, err := p.Start(msg); err != nil {
		return Device{}, false
	}
	if err := p.SkipAllQuestions(); err != nil {
		return Device{}, false
	}
	var d Device
	isCast := false
	for {
		h, err := p.AnswerHeader()
		if err != nil {
			break
		}
		if err := readRecord(&p, h, &d, &isCast, p.SkipAnswer); err != nil {
			return Device{}, false
		}
	}
	if err := p.SkipAllAuthorities(); err != nil {
		return Device{}, false
	}
	for {
		h, err := p.AdditionalHeader()
		if err != nil {
			break
		}
		if err := readRecord(&p, h, &d, &isCast, p.SkipAdditional); err != nil {
			return Device{}, false
		}
	}
	if !isCast || d.ID == "" {
		return Device{}, false
	}
	if d.Host == "" && from != nil {
		d.Host = from.String()
	}
	if d.Port == 0 {
		d.Port = 8009
	}
	if d.Name == "" {
		d.Name = "Chromecast"
	}
	return d, true
}

func readRecord(p *dnsmessage.Parser, h dnsmessage.ResourceHeader, d *Device, isCast *bool, skip func() error) error {
	switch h.Type {
	case dnsmessage.TypePTR:
		r, err := p.PTRResource()
		if err != nil {
			return err
		}
		if strings.EqualFold(h.Name.String(), service) || strings.HasSuffix(strings.ToLower(r.PTR.String()), service) {
			*isCast = true
		}
	case dnsmessage.TypeSRV:
		r, err := p.SRVResource()
		if err != nil {
			return err
		}
		if strings.HasSuffix(strings.ToLower(h.Name.String()), service) {
			*isCast = true
			d.Port = int(r.Port)
		}
	case dnsmessage.TypeTXT:
		r, err := p.TXTResource()
		if err != nil {
			return err
		}
		for _, kv := range r.TXT {
			k, v, _ := strings.Cut(kv, "=")
			switch k {
			case "id":
				d.ID = v
			case "fn":
				d.Name = v
			case "md":
				d.Model = v
			case "ca":
				if ca, err := strconv.Atoi(v); err == nil {
					d.Audio = ca&1 == 0
				}
			}
		}
	case dnsmessage.TypeA:
		r, err := p.AResource()
		if err != nil {
			return err
		}
		d.Host = net.IP(r.A[:]).String()
	default:
		return skip()
	}
	return nil
}

// Addr is the device's CASTV2 address.
func (d Device) Addr() string { return net.JoinHostPort(d.Host, strconv.Itoa(d.Port)) }
