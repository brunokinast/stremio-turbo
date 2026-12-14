// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package api

// UPnP events (GENA) from the TV a session casts to: the TV pushes each
// change of its AVTransport (LastChange) to the gateway, and the session
// reads the TV's status at once instead of at its next poll. Measured on a
// Samsung AU7700 (2026-12-13): changes arrive 30-300 ms after they happen,
// a failed load ~3 s after Play; the TV sends 10-20 NOTIFYs per change,
// most of them repeats, so identical ones are dropped. Polling stays: a TV
// that refuses SUBSCRIBE, or a network that drops the callbacks, still works.

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/cast"
	"github.com/rivulet-kodi/rivulet-engine/internal/logging"
)

// eventTimeout is the subscription the engine asks for; it renews before.
const eventTimeout = 300 * time.Second

type castEvents struct {
	gateway *cast.Gateway
	token   func(deviceID string) string // the device's gateway token

	mu   sync.Mutex
	subs map[string]*eventSub // device id → its subscription
}

type eventSub struct {
	id   string        // the callback's id (/ev/<id>)
	url  string        // the TV's eventSubURL
	sid  string        // the TV's subscription id ("" until it answers)
	wake chan struct{} // the session's poll
	last string        // the last event's body: repeats are dropped
	stop chan struct{}
}

func newCastEvents(g *cast.Gateway, token func(string) string) *castEvents {
	e := &castEvents{gateway: g, token: token, subs: map[string]*eventSub{}}
	g.OnEvent(e.received)
	return e
}

// subscribe asks dev for its AVTransport events, in the background; the
// channel ticks on each new one. A device without events never ticks.
func (e *castEvents) subscribe(dev CastingDevice) <-chan struct{} {
	e.unsubscribe(dev.ID)
	sub := &eventSub{wake: make(chan struct{}, 1), stop: make(chan struct{})}
	if dev.Kind != "dlna" {
		return sub.wake
	}
	devicesMu.RLock()
	client := deviceClients[dev.ID]
	devicesMu.RUnlock()
	if client == nil || client.Service == nil || !client.Service.EventSubURL.Ok {
		return sub.wake
	}
	u := client.Service.EventSubURL.URL
	loc := client.Location
	if loc == nil || !upnpSameHost(loc, &u) {
		return sub.wake // the description points events elsewhere: don't follow
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	sub.id, sub.url = hex.EncodeToString(b), u.String()
	e.mu.Lock()
	e.subs[dev.ID] = sub
	e.mu.Unlock()
	go e.keep(dev, sub)
	return sub.wake
}

// keep subscribes, then renews until stopped.
func (e *castEvents) keep(dev CastingDevice, sub *eventSub) {
	callback := e.gateway.EventURL(e.token(dev.ID), sub.id)
	if callback == "" {
		return
	}
	for {
		sid, ok := e.request(sub.url, callback, sub.sid)
		if !ok {
			logging.For("casting").Info("the TV takes no events: polling only", "device", dev.Name)
			return
		}
		e.mu.Lock()
		sub.sid = sid
		e.mu.Unlock()
		select {
		case <-sub.stop:
			e.cancel(sub.url, sid)
			return
		case <-time.After(eventTimeout - time.Minute):
		}
	}
}

// request sends SUBSCRIBE (a new one, or a renewal of sid) and returns the SID.
func (e *castEvents) request(eventURL, callback, sid string) (string, bool) {
	req, err := http.NewRequest("SUBSCRIBE", eventURL, nil)
	if err != nil {
		return "", false
	}
	if sid == "" {
		req.Header.Set("CALLBACK", "<"+callback+">")
		req.Header.Set("NT", "upnp:event")
	} else {
		req.Header.Set("SID", sid)
	}
	req.Header.Set("TIMEOUT", "Second-"+strconv.Itoa(int(eventTimeout.Seconds())))
	resp, err := upnpHTTPClient.Do(req)
	if err != nil {
		return "", false
	}
	_ = resp.Body.Close()
	got := resp.Header.Get("SID")
	if resp.StatusCode != http.StatusOK || got == "" {
		if sid != "" {
			return e.request(eventURL, callback, "") // the TV forgot it: subscribe again
		}
		return "", false
	}
	return got, true
}

func (e *castEvents) cancel(eventURL, sid string) {
	req, err := http.NewRequest("UNSUBSCRIBE", eventURL, nil)
	if err != nil || sid == "" {
		return
	}
	req.Header.Set("SID", sid)
	if resp, err := upnpHTTPClient.Do(req); err == nil {
		_ = resp.Body.Close()
	}
}

// unsubscribe ends deviceID's subscription (the session ended); with wake,
// only the subscription that gave it (a newer session's stays).
func (e *castEvents) unsubscribe(deviceID string, wake ...<-chan struct{}) {
	e.mu.Lock()
	sub := e.subs[deviceID]
	if sub == nil || (len(wake) > 0 && (<-chan struct{})(sub.wake) != wake[0]) {
		e.mu.Unlock()
		return
	}
	delete(e.subs, deviceID)
	e.mu.Unlock()
	if sub != nil {
		close(sub.stop)
	}
}

// received is a TV's NOTIFY: a new one wakes its session's poll.
func (e *castEvents) received(id string, body []byte) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, sub := range e.subs {
		if sub.id != id {
			continue
		}
		if string(body) == sub.last {
			return
		}
		sub.last = string(body)
		select {
		case sub.wake <- struct{}{}:
		default: // a wake is pending already
		}
		return
	}
}
