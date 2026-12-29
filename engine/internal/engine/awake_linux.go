// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

//go:build !android

package engine

import (
	"context"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/rivulet-kodi/rivulet-engine/internal/logging"
)

// inhibitSuspend is the desktop portal's flag for "don't suspend by yourself":
// the screen may still turn off and lock, and the user can still suspend.
const inhibitSuspend uint32 = 4

var (
	awakeOnce sync.Once
	awakeCh   chan bool
)

// systemKeepAwake keeps a Linux desktop from suspending while on. It asks the
// XDG desktop portal, which GNOME, KDE and the others answer alike. The desktop
// drops the request when its D-Bus connection closes, so the connection is the
// request: open while on, and gone with the process. Without a desktop (a
// server, a container) there is nobody to ask, and nothing to do.
func systemKeepAwake(on bool) {
	awakeOnce.Do(func() {
		awakeCh = make(chan bool, 1)
		go func() {
			var conn *dbus.Conn
			for on := range awakeCh {
				if conn != nil {
					_ = conn.Close()
					conn = nil
				}
				if !on {
					continue
				}
				var err error
				if conn, err = inhibit("Downloading"); err != nil {
					logging.For("engine").Warn("cannot keep the system awake", "err", err)
				}
			}
		}()
	})
	awakeCh <- on
}

// inhibit returns the connection that holds the request.
func inhibit(reason string) (*dbus.Conn, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err = conn.Object("org.freedesktop.portal.Desktop", "/org/freedesktop/portal/desktop").
		CallWithContext(ctx, "org.freedesktop.portal.Inhibit.Inhibit", 0,
			"", inhibitSuspend, map[string]dbus.Variant{"reason": dbus.MakeVariant(reason)}).Err
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}
