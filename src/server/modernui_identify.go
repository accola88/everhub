package server

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/devices"
	"encoding/json"
	"io"
	"net/http"
)

// Capability dispatch keeps the control limited to drivers that implement a
// temporary, self-restoring marker rather than changing saved RGB profiles.
var identifyChannel = func(serial string, channel int) bool {
	result := devices.CallDeviceMethod(serial, "IdentifyChannel", channel)
	return len(result) == 1 && result[0].CanUint() && result[0].Uint() == 1
}

var identifySubChannel = func(serial string, channel, sub int) bool {
	result := devices.CallDeviceMethod(serial, "IdentifySubChannel", channel, sub)
	return len(result) == 1 && result[0].CanUint() && result[0].Uint() == 1
}

var stopIdentify = func(serial string) bool {
	result := devices.CallDeviceMethod(serial, "StopIdentify")
	return len(result) == 1 && result[0].CanUint() && result[0].Uint() == 1
}

func setUiIdentify(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DeviceId  string `json:"deviceId"`
		ChannelId *int   `json:"channelId"`
		SubId     *int   `json:"subId"`
		Stop      bool   `json:"stop"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&req) != nil || decoder.Decode(new(interface{})) != io.EOF ||
		!common.AlphanumericDashRegex.MatchString(req.DeviceId) || (req.Stop && (req.ChannelId != nil || req.SubId != nil)) ||
		(req.SubId != nil && (*req.SubId < 0 || *req.SubId > 255)) ||
		(!req.Stop && (req.ChannelId == nil || *req.ChannelId < 0 || *req.ChannelId > 255)) {
		(&Response{Code: http.StatusOK, Status: 0}).Send(w)
		return
	}
	status := 0
	var ok bool
	switch {
	case req.Stop:
		ok = stopIdentify(req.DeviceId)
	case req.SubId != nil:
		ok = identifySubChannel(req.DeviceId, *req.ChannelId, *req.SubId)
	default:
		ok = identifyChannel(req.DeviceId, *req.ChannelId)
	}
	if ok {
		status = 1
	}
	(&Response{Code: http.StatusOK, Status: status}).Send(w)
}
