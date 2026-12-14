// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package api

// The TV's volume (DLNA RenderingControl:1): POST
// /casting/{id}/player/volume?volume=0..100 and /player/mute?muted=true|false.
// The session shows the level (volume, muted); measured on a Samsung AU7700:
// Get/SetVolume and Get/SetMute work.

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/huin/goupnp"
	av1 "github.com/huin/goupnp/dcps/av1"
)

var (
	rcMu      sync.Mutex
	rcClients = map[string]*av1.RenderingControl1{} // device id → its RenderingControl (nil: none)
)

// renderingControl is dev's RenderingControl client (described once; nil
// when the TV has none, or points it at another host).
func renderingControl(dev *CastingDevice) *av1.RenderingControl1 {
	rcMu.Lock()
	rc, ok := rcClients[dev.ID]
	rcMu.Unlock()
	if ok {
		return rc
	}
	if loc, err := url.Parse(dev.Location); err == nil && upnpLocationOK(loc) {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		if root, err := goupnp.DeviceByURLCtx(ctx, loc); err == nil {
			if cs, err := av1.NewRenderingControl1ClientsFromRootDevice(root, loc); err == nil && len(cs) > 0 && upnpSameHost(loc, &cs[0].SOAPClient.EndpointURL) {
				cs[0].SOAPClient.HTTPClient = *upnpHTTPClient
				rc = cs[0]
			}
		}
	}
	rcMu.Lock()
	rcClients[dev.ID] = rc
	rcMu.Unlock()
	return rc
}

// tvVolume is dev's volume (0-100) and mute (ok false: it won't say).
func tvVolume(dev *CastingDevice) (volume int, muted, ok bool) {
	rc := renderingControl(dev)
	if rc == nil {
		return 0, false, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
	defer cancel()
	v, err := rc.GetVolumeCtx(ctx, 0, "Master")
	if err != nil {
		return 0, false, false
	}
	m, _ := rc.GetMuteCtx(ctx, 0, "Master")
	return int(v), m, true
}

// castingVolume sets the TV's volume or mute.
func (s *server) castingVolume(w http.ResponseWriter, dev *CastingDevice, cmd string, params url.Values) {
	rc := renderingControl(dev)
	if rc == nil {
		castFail(w, http.StatusNotImplemented, codeTVRefused, "this TV doesn't take volume from the app")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
	defer cancel()
	resp := map[string]any{"status": "ok", "action": cmd, "deviceId": dev.ID}
	var err error
	if cmd == "mute" {
		muted, _ := strconv.ParseBool(params.Get("muted"))
		err = rc.SetMuteCtx(ctx, 0, "Master", muted)
		resp["muted"] = muted
	} else {
		v, perr := strconv.Atoi(params.Get("volume"))
		if perr != nil || v < 0 || v > 100 {
			castFail(w, http.StatusBadRequest, codeBadSource, "volume must be 0-100")
			return
		}
		err = rc.SetVolumeCtx(ctx, 0, "Master", uint16(v))
		resp["volume"] = v
	}
	if err != nil {
		castFail(w, http.StatusBadGateway, tvErrCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}
