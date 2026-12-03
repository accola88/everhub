package server

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/dashboard"
	"OpenLinkHub/src/devices"
	"OpenLinkHub/src/language"
	"OpenLinkHub/src/logger"
	"OpenLinkHub/src/stats"
	"OpenLinkHub/src/systeminfo"
	"OpenLinkHub/src/temperatures"
	"OpenLinkHub/src/templates"
	"OpenLinkHub/src/version"
	"bytes"
	"net/http"
)

// uiXeneonPreview serves the kiosk page of one XENEON EDGE (?deviceId=serial) for the preview on the display page of
// the modern UI. It renders upstream's web/xeneon.html unchanged, with the same data as upstream's /xeneon; the modern
// UI shows it in an inert frame without geolocation, so nothing on the preview acts on the system.
func uiXeneonPreview(w http.ResponseWriter, r *http.Request) {
	serial := r.URL.Query().Get("deviceId")
	var xeneon *common.Device
	for _, dev := range devices.GetDevices() {
		if dev.ProductType == common.ProductTypeXeneonEdge && (serial == "" || dev.Serial == serial) {
			xeneon = dev
			break
		}
	}
	if xeneon == nil {
		(&Response{Code: http.StatusNotFound, Message: language.GetValue("txtXeneonEdgeUnavailable")}).Send(w)
		return
	}
	renderXeneonPreview(w, xeneon)
}

// renderXeneonPreview renders web/xeneon.html for the given XENEON EDGE (also used by the LCD harness of the dev tools)
func renderXeneonPreview(w http.ResponseWriter, xeneon *common.Device) {
	dash := dashboard.GetDashboard()
	web := templates.Web{
		Title:        dash.PageTitle,
		Devices:      devices.GetDevices(),
		BuildInfo:    version.GetBuildInfo(),
		SystemInfo:   systeminfo.GetInfo(),
		CpuTemp:      dash.TemperatureToString(temperatures.GetCpuTemperature()),
		GpuTemp:      dash.TemperatureToString(temperatures.GetGpuTemperature()),
		Dashboard:    dash,
		BatteryStats: stats.GetBatteryStats(),
		Device:       xeneon,
		Page:         "xeneon",
	}
	var body bytes.Buffer
	if err := templates.GetTemplate().ExecuteTemplate(&body, "xeneon.html", web); err != nil {
		logger.Log(logger.Fields{"error": err, "serial": xeneon.Serial}).Error("Unable to render the XENEON EDGE preview")
		(&Response{Code: http.StatusInternalServerError, Message: language.GetValue("txtUnableToServeWebContent")}).Send(w)
		return
	}
	for _, header := range headers {
		w.Header().Set(header.Key, header.Value)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = body.WriteTo(w)
}
