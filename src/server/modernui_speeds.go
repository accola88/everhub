package server

// Package: server
// What the fan drivers really did (src/cooling), for the fan pages of the modern UI:
// GET /api/ui/speeds?serial=<device> -> {now, channels: {channelId: {duty, dutyAt, profile, sensor, temp, tempAt, failed}}}
// "now" is the server's clock (unix ms), so the UI can tell how old a reading is without trusting the browser's clock.
// A device whose driver has no hooks answers with no channels; the UI then estimates as before.
// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/cooling"
	"net/http"
	"time"
)

type uiSpeedsData struct {
	Now      int64                   `json:"now"`
	Channels map[int]cooling.Channel `json:"channels"`
}

func getUiSpeeds(w http.ResponseWriter, r *http.Request) {
	resp := &Response{Code: http.StatusOK, Status: 1, Data: uiSpeedsData{
		Now:      time.Now().UnixMilli(),
		Channels: cooling.Snapshot(r.URL.Query().Get("serial")),
	}}
	resp.Send(w)
}
