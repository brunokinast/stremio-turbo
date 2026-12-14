// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package api

// A TV's screen-mirroring identity: Samsung TVs name their Wi-Fi Direct
// address in the DLNA description (sec:ProductCap
// "ScreenMirroringP2PMAC=b2:99:d7:34:48:de", AU7700 2021), the same address
// the phone sees for the TV in its Wi-Fi Direct scan and as the Smart View
// display's id (wifi:b2:99:…). The UI shows one TV for all three.

import (
	"context"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

var p2pMAC = regexp.MustCompile(`(?i)ScreenMirroringP2PMAC=([0-9a-f]{2}(?::[0-9a-f]{2}){5})`)

var (
	mirrorMu   sync.Mutex
	mirrorMACs = map[string]string{} // description URL → its P2P address ("" when none)
)

// mirrorMACOf is the TV's Wi-Fi Direct address from its description at
// location (fetched once per location; "" when it names none).
func mirrorMACOf(location string) string {
	mirrorMu.Lock()
	mac, ok := mirrorMACs[location]
	mirrorMu.Unlock()
	if ok {
		return mac
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if req, err := http.NewRequestWithContext(ctx, http.MethodGet, location, nil); err == nil {
		if resp, err := upnpHTTPClient.Do(req); err == nil {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
			_ = resp.Body.Close()
			if m := p2pMAC.FindSubmatch(body); m != nil {
				mac = strings.ToLower(string(m[1]))
			}
		}
	}
	mirrorMu.Lock()
	mirrorMACs[location] = mac
	mirrorMu.Unlock()
	return mac
}
