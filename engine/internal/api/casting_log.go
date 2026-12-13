// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/logging"
)

// castOutcome records what a cast command answered, so every load, play,
// stop... is in the log with its device, method and result (the TV's own
// error included): a failure on a real TV is explained from the log alone.
type castOutcome struct {
	http.ResponseWriter
	status int
	body   strings.Builder
}

func (o *castOutcome) WriteHeader(code int) {
	if o.status == 0 {
		o.status = code
	}
	o.ResponseWriter.WriteHeader(code)
}

func (o *castOutcome) Write(b []byte) (int, error) {
	if o.status == 0 {
		o.status = http.StatusOK
	}
	if o.body.Len() < 300 {
		o.body.Write(b[:min(len(b), 300-o.body.Len())])
	}
	return o.ResponseWriter.Write(b)
}

func (o *castOutcome) log(dev *CastingDevice, command, method string, took time.Duration) {
	log := logging.For("casting")
	attrs := []any{"device", dev.Name, "kind", dev.Kind, "command", command, "method", method,
		"status", o.status, "took", took.Round(time.Millisecond)}
	if o.status >= 400 || strings.Contains(o.body.String(), `"error"`) {
		attrs = append(attrs, "reply", strings.TrimSpace(o.body.String()))
	}
	if strings.HasSuffix(command, "status") && o.status < 400 {
		log.Debug("cast command", attrs...) // polled every 2 s
		return
	}
	log.Info("cast command", attrs...)
}
