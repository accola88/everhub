package server

// Generated test: every device implementation in src/devices must be categorised by the
// modern UI introspection, so newly added devices show up without manual registration.

import (
	"fmt"
	"sort"
	"testing"

	dev_cc "OpenLinkHub/src/devices/cc"
	dev_ccxt "OpenLinkHub/src/devices/ccxt"
	dev_cduo "OpenLinkHub/src/devices/cduo"
	dev_clipperpromini60 "OpenLinkHub/src/devices/clipperpromini60"
	dev_cone "OpenLinkHub/src/devices/cone"
	dev_cpro "OpenLinkHub/src/devices/cpro"
	dev_darkcorergbproW "OpenLinkHub/src/devices/darkcorergbproW"
	dev_darkcorergbproWU "OpenLinkHub/src/devices/darkcorergbproWU"
	dev_darkcorergbproseW "OpenLinkHub/src/devices/darkcorergbproseW"
	dev_darkcorergbproseWU "OpenLinkHub/src/devices/darkcorergbproseWU"
	dev_darkcorergbseW "OpenLinkHub/src/devices/darkcorergbseW"
	dev_darkcorergbseWU "OpenLinkHub/src/devices/darkcorergbseWU"
	dev_darkcorergbsesongle "OpenLinkHub/src/devices/darkcorergbsesongle"
	dev_darkstarW "OpenLinkHub/src/devices/darkstarW"
	dev_darkstarWU "OpenLinkHub/src/devices/darkstarWU"
	dev_elite "OpenLinkHub/src/devices/elite"
	dev_galleon100sd "OpenLinkHub/src/devices/galleon100sd"
	dev_gc553g2 "OpenLinkHub/src/devices/gc553g2"
	dev_glaivergb "OpenLinkHub/src/devices/glaivergb"
	dev_glaivergbpro "OpenLinkHub/src/devices/glaivergbpro"
	dev_harpoonV2W "OpenLinkHub/src/devices/harpoonV2W"
	dev_harpoonV2WU "OpenLinkHub/src/devices/harpoonV2WU"
	dev_harpoonW "OpenLinkHub/src/devices/harpoonW"
	dev_harpoonWU "OpenLinkHub/src/devices/harpoonWU"
	dev_harpoonrgbpro "OpenLinkHub/src/devices/harpoonrgbpro"
	dev_headsetdongle "OpenLinkHub/src/devices/headsetdongle"
	dev_hs80maxW "OpenLinkHub/src/devices/hs80maxW"
	dev_hs80maxdongle "OpenLinkHub/src/devices/hs80maxdongle"
	dev_hs80rgb "OpenLinkHub/src/devices/hs80rgb"
	dev_hs80rgbW "OpenLinkHub/src/devices/hs80rgbW"
	dev_hs80rgbWU "OpenLinkHub/src/devices/hs80rgbWU"
	dev_hydro "OpenLinkHub/src/devices/hydro"
	dev_ironclaw "OpenLinkHub/src/devices/ironclaw"
	dev_ironclawSEW "OpenLinkHub/src/devices/ironclawSEW"
	dev_ironclawSEWU "OpenLinkHub/src/devices/ironclawSEWU"
	dev_ironclawW "OpenLinkHub/src/devices/ironclawW"
	dev_ironclawWU "OpenLinkHub/src/devices/ironclawWU"
	dev_k100 "OpenLinkHub/src/devices/k100"
	dev_k100airW "OpenLinkHub/src/devices/k100airW"
	dev_k100airWU "OpenLinkHub/src/devices/k100airWU"
	dev_k55 "OpenLinkHub/src/devices/k55"
	dev_k55core "OpenLinkHub/src/devices/k55core"
	dev_k55coretkl "OpenLinkHub/src/devices/k55coretkl"
	dev_k55pro "OpenLinkHub/src/devices/k55pro"
	dev_k55proXT "OpenLinkHub/src/devices/k55proXT"
	dev_k57rgbW "OpenLinkHub/src/devices/k57rgbW"
	dev_k57rgbWU "OpenLinkHub/src/devices/k57rgbWU"
	dev_k60rgbpro "OpenLinkHub/src/devices/k60rgbpro"
	dev_k60rgbprolp "OpenLinkHub/src/devices/k60rgbprolp"
	dev_k65plusW "OpenLinkHub/src/devices/k65plusW"
	dev_k65plusWU "OpenLinkHub/src/devices/k65plusWU"
	dev_k65plusWdongle "OpenLinkHub/src/devices/k65plusWdongle"
	dev_k65pm "OpenLinkHub/src/devices/k65pm"
	dev_k65rgb "OpenLinkHub/src/devices/k65rgb"
	dev_k65rgbRF "OpenLinkHub/src/devices/k65rgbRF"
	dev_k65rm "OpenLinkHub/src/devices/k65rm"
	dev_k68rgb "OpenLinkHub/src/devices/k68rgb"
	dev_k70core "OpenLinkHub/src/devices/k70core"
	dev_k70coretkl "OpenLinkHub/src/devices/k70coretkl"
	dev_k70coretklW "OpenLinkHub/src/devices/k70coretklW"
	dev_k70coretklWU "OpenLinkHub/src/devices/k70coretklWU"
	dev_k70lux "OpenLinkHub/src/devices/k70lux"
	dev_k70luxrgb "OpenLinkHub/src/devices/k70luxrgb"
	dev_k70max "OpenLinkHub/src/devices/k70max"
	dev_k70mk2 "OpenLinkHub/src/devices/k70mk2"
	dev_k70pmW "OpenLinkHub/src/devices/k70pmW"
	dev_k70pmWU "OpenLinkHub/src/devices/k70pmWU"
	dev_k70pro "OpenLinkHub/src/devices/k70pro"
	dev_k70protkl "OpenLinkHub/src/devices/k70protkl"
	dev_k70rgbRF "OpenLinkHub/src/devices/k70rgbRF"
	dev_k70rgbtklcs "OpenLinkHub/src/devices/k70rgbtklcs"
	dev_k95 "OpenLinkHub/src/devices/k95"
	dev_k95platinum "OpenLinkHub/src/devices/k95platinum"
	dev_k95platinumXT "OpenLinkHub/src/devices/k95platinumXT"
	dev_katarpro "OpenLinkHub/src/devices/katarpro"
	dev_katarproW "OpenLinkHub/src/devices/katarproW"
	dev_katarproxt "OpenLinkHub/src/devices/katarproxt"
	dev_lcd "OpenLinkHub/src/devices/lcd"
	dev_lncore "OpenLinkHub/src/devices/lncore"
	dev_lnpro "OpenLinkHub/src/devices/lnpro"
	dev_lsh "OpenLinkHub/src/devices/lsh"
	dev_lt100 "OpenLinkHub/src/devices/lt100"
	dev_m55 "OpenLinkHub/src/devices/m55"
	dev_m55W "OpenLinkHub/src/devices/m55W"
	dev_m55rgbpro "OpenLinkHub/src/devices/m55rgbpro"
	dev_m65prorgb "OpenLinkHub/src/devices/m65prorgb"
	dev_m65rgbelite "OpenLinkHub/src/devices/m65rgbelite"
	dev_m65rgbultra "OpenLinkHub/src/devices/m65rgbultra"
	dev_m65rgbultraW "OpenLinkHub/src/devices/m65rgbultraW"
	dev_m65rgbultraWU "OpenLinkHub/src/devices/m65rgbultraWU"
	dev_m75 "OpenLinkHub/src/devices/m75"
	dev_m75AirW "OpenLinkHub/src/devices/m75AirW"
	dev_m75AirWU "OpenLinkHub/src/devices/m75AirWU"
	dev_m75W "OpenLinkHub/src/devices/m75W"
	dev_m75WU "OpenLinkHub/src/devices/m75WU"
	dev_makr75W "OpenLinkHub/src/devices/makr75W"
	dev_makr75WU "OpenLinkHub/src/devices/makr75WU"
	dev_memory "OpenLinkHub/src/devices/memory"
	dev_mm700 "OpenLinkHub/src/devices/mm700"
	dev_mm800 "OpenLinkHub/src/devices/mm800"
	dev_motherboard "OpenLinkHub/src/devices/motherboard"
	dev_nautilusLcd "OpenLinkHub/src/devices/nautilusLcd"
	dev_nexus "OpenLinkHub/src/devices/nexus"
	dev_nightsabreW "OpenLinkHub/src/devices/nightsabreW"
	dev_nightsabreWU "OpenLinkHub/src/devices/nightsabreWU"
	dev_nightswordrgb "OpenLinkHub/src/devices/nightswordrgb"
	dev_nightswordv2W "OpenLinkHub/src/devices/nightswordv2W"
	dev_nightswordv2WU "OpenLinkHub/src/devices/nightswordv2WU"
	dev_platinum "OpenLinkHub/src/devices/platinum"
	dev_psudongle "OpenLinkHub/src/devices/psudongle"
	dev_psuhid "OpenLinkHub/src/devices/psuhid"
	dev_sabreprocs "OpenLinkHub/src/devices/sabreprocs"
	dev_sabrergbpro "OpenLinkHub/src/devices/sabrergbpro"
	dev_sabrergbproW "OpenLinkHub/src/devices/sabrergbproW"
	dev_sabrergbproWU "OpenLinkHub/src/devices/sabrergbproWU"
	dev_sabrev2proW "OpenLinkHub/src/devices/sabrev2proW"
	dev_sabrev2proWU "OpenLinkHub/src/devices/sabrev2proWU"
	dev_sabrev2prodongle "OpenLinkHub/src/devices/sabrev2prodongle"
	dev_sabrev3pro "OpenLinkHub/src/devices/sabrev3pro"
	dev_scimitar "OpenLinkHub/src/devices/scimitar"
	dev_scimitarSEW "OpenLinkHub/src/devices/scimitarSEW"
	dev_scimitarSEWU "OpenLinkHub/src/devices/scimitarSEWU"
	dev_scimitarW "OpenLinkHub/src/devices/scimitarW"
	dev_scimitarWU "OpenLinkHub/src/devices/scimitarWU"
	dev_scimitarprorgb "OpenLinkHub/src/devices/scimitarprorgb"
	dev_scimitarrgb "OpenLinkHub/src/devices/scimitarrgb"
	dev_scimitarrgbelite "OpenLinkHub/src/devices/scimitarrgbelite"
	dev_scufdongle "OpenLinkHub/src/devices/scufdongle"
	dev_scufdongleV2 "OpenLinkHub/src/devices/scufdongleV2"
	dev_scufenvisionproV2W "OpenLinkHub/src/devices/scufenvisionproV2W"
	dev_scufenvisionproV2WU "OpenLinkHub/src/devices/scufenvisionproV2WU"
	dev_scufenvisionproW "OpenLinkHub/src/devices/scufenvisionproW"
	dev_scufenvisionproWU "OpenLinkHub/src/devices/scufenvisionproWU"
	dev_scufomega "OpenLinkHub/src/devices/scufomega"
	dev_slipstream "OpenLinkHub/src/devices/slipstream"
	dev_slipstreamV2 "OpenLinkHub/src/devices/slipstreamV2"
	dev_st100 "OpenLinkHub/src/devices/st100"
	dev_strafergb "OpenLinkHub/src/devices/strafergb"
	dev_strafergbmk2 "OpenLinkHub/src/devices/strafergbmk2"
	dev_vanguard96 "OpenLinkHub/src/devices/vanguard96"
	dev_vanguard96W "OpenLinkHub/src/devices/vanguard96W"
	dev_vanguard96WU "OpenLinkHub/src/devices/vanguard96WU"
	dev_vanguard96pro "OpenLinkHub/src/devices/vanguard96pro"
	dev_vanguard99airW "OpenLinkHub/src/devices/vanguard99airW"
	dev_vanguard99airWU "OpenLinkHub/src/devices/vanguard99airWU"
	dev_virtuosoSEW "OpenLinkHub/src/devices/virtuosoSEW"
	dev_virtuosoSEWU "OpenLinkHub/src/devices/virtuosoSEWU"
	dev_virtuosoW "OpenLinkHub/src/devices/virtuosoW"
	dev_virtuosoWU "OpenLinkHub/src/devices/virtuosoWU"
	dev_virtuosomaxW "OpenLinkHub/src/devices/virtuosomaxW"
	dev_virtuosomaxdongle "OpenLinkHub/src/devices/virtuosomaxdongle"
	dev_virtuosorgbXTW "OpenLinkHub/src/devices/virtuosorgbXTW"
	dev_virtuosorgbXTWU "OpenLinkHub/src/devices/virtuosorgbXTWU"
	dev_voidV2W "OpenLinkHub/src/devices/voidV2W"
	dev_voidV2dongle "OpenLinkHub/src/devices/voidV2dongle"
	dev_voideliteW "OpenLinkHub/src/devices/voideliteW"
	dev_voidelitedongle "OpenLinkHub/src/devices/voidelitedongle"
	dev_xc7 "OpenLinkHub/src/devices/xc7"
	dev_xeneonedge "OpenLinkHub/src/devices/xeneonedge"
)

func TestUiDeviceCategories(t *testing.T) {
	cases := []struct {
		name     string
		instance interface{}
	}{
		{"cc", &dev_cc.Device{}},
		{"ccxt", &dev_ccxt.Device{}},
		{"cduo", &dev_cduo.Device{}},
		{"clipperpromini60", &dev_clipperpromini60.Device{}},
		{"cone", &dev_cone.Device{}},
		{"cpro", &dev_cpro.Device{}},
		{"darkcorergbproW", &dev_darkcorergbproW.Device{}},
		{"darkcorergbproWU", &dev_darkcorergbproWU.Device{}},
		{"darkcorergbproseW", &dev_darkcorergbproseW.Device{}},
		{"darkcorergbproseWU", &dev_darkcorergbproseWU.Device{}},
		{"darkcorergbseW", &dev_darkcorergbseW.Device{}},
		{"darkcorergbseWU", &dev_darkcorergbseWU.Device{}},
		{"darkcorergbsesongle", &dev_darkcorergbsesongle.Device{}},
		{"darkstarW", &dev_darkstarW.Device{}},
		{"darkstarWU", &dev_darkstarWU.Device{}},
		{"elite", &dev_elite.Device{}},
		{"galleon100sd", &dev_galleon100sd.Device{}},
		{"gc553g2", &dev_gc553g2.Device{}},
		{"glaivergb", &dev_glaivergb.Device{}},
		{"glaivergbpro", &dev_glaivergbpro.Device{}},
		{"harpoonV2W", &dev_harpoonV2W.Device{}},
		{"harpoonV2WU", &dev_harpoonV2WU.Device{}},
		{"harpoonW", &dev_harpoonW.Device{}},
		{"harpoonWU", &dev_harpoonWU.Device{}},
		{"harpoonrgbpro", &dev_harpoonrgbpro.Device{}},
		{"headsetdongle", &dev_headsetdongle.Device{}},
		{"hs80maxW", &dev_hs80maxW.Device{}},
		{"hs80maxdongle", &dev_hs80maxdongle.Device{}},
		{"hs80rgb", &dev_hs80rgb.Device{}},
		{"hs80rgbW", &dev_hs80rgbW.Device{}},
		{"hs80rgbWU", &dev_hs80rgbWU.Device{}},
		{"hydro", &dev_hydro.Device{}},
		{"ironclaw", &dev_ironclaw.Device{}},
		{"ironclawSEW", &dev_ironclawSEW.Device{}},
		{"ironclawSEWU", &dev_ironclawSEWU.Device{}},
		{"ironclawW", &dev_ironclawW.Device{}},
		{"ironclawWU", &dev_ironclawWU.Device{}},
		{"k100", &dev_k100.Device{}},
		{"k100airW", &dev_k100airW.Device{}},
		{"k100airWU", &dev_k100airWU.Device{}},
		{"k55", &dev_k55.Device{}},
		{"k55core", &dev_k55core.Device{}},
		{"k55coretkl", &dev_k55coretkl.Device{}},
		{"k55pro", &dev_k55pro.Device{}},
		{"k55proXT", &dev_k55proXT.Device{}},
		{"k57rgbW", &dev_k57rgbW.Device{}},
		{"k57rgbWU", &dev_k57rgbWU.Device{}},
		{"k60rgbpro", &dev_k60rgbpro.Device{}},
		{"k60rgbprolp", &dev_k60rgbprolp.Device{}},
		{"k65plusW", &dev_k65plusW.Device{}},
		{"k65plusWU", &dev_k65plusWU.Device{}},
		{"k65plusWdongle", &dev_k65plusWdongle.Device{}},
		{"k65pm", &dev_k65pm.Device{}},
		{"k65rgb", &dev_k65rgb.Device{}},
		{"k65rgbRF", &dev_k65rgbRF.Device{}},
		{"k65rm", &dev_k65rm.Device{}},
		{"k68rgb", &dev_k68rgb.Device{}},
		{"k70core", &dev_k70core.Device{}},
		{"k70coretkl", &dev_k70coretkl.Device{}},
		{"k70coretklW", &dev_k70coretklW.Device{}},
		{"k70coretklWU", &dev_k70coretklWU.Device{}},
		{"k70lux", &dev_k70lux.Device{}},
		{"k70luxrgb", &dev_k70luxrgb.Device{}},
		{"k70max", &dev_k70max.Device{}},
		{"k70mk2", &dev_k70mk2.Device{}},
		{"k70pmW", &dev_k70pmW.Device{}},
		{"k70pmWU", &dev_k70pmWU.Device{}},
		{"k70pro", &dev_k70pro.Device{}},
		{"k70protkl", &dev_k70protkl.Device{}},
		{"k70rgbRF", &dev_k70rgbRF.Device{}},
		{"k70rgbtklcs", &dev_k70rgbtklcs.Device{}},
		{"k95", &dev_k95.Device{}},
		{"k95platinum", &dev_k95platinum.Device{}},
		{"k95platinumXT", &dev_k95platinumXT.Device{}},
		{"katarpro", &dev_katarpro.Device{}},
		{"katarproW", &dev_katarproW.Device{}},
		{"katarproxt", &dev_katarproxt.Device{}},
		{"lcd", &dev_lcd.Device{}},
		{"lncore", &dev_lncore.Device{}},
		{"lnpro", &dev_lnpro.Device{}},
		{"lsh", &dev_lsh.Device{}},
		{"lt100", &dev_lt100.Device{}},
		{"m55", &dev_m55.Device{}},
		{"m55W", &dev_m55W.Device{}},
		{"m55rgbpro", &dev_m55rgbpro.Device{}},
		{"m65prorgb", &dev_m65prorgb.Device{}},
		{"m65rgbelite", &dev_m65rgbelite.Device{}},
		{"m65rgbultra", &dev_m65rgbultra.Device{}},
		{"m65rgbultraW", &dev_m65rgbultraW.Device{}},
		{"m65rgbultraWU", &dev_m65rgbultraWU.Device{}},
		{"m75", &dev_m75.Device{}},
		{"m75AirW", &dev_m75AirW.Device{}},
		{"m75AirWU", &dev_m75AirWU.Device{}},
		{"m75W", &dev_m75W.Device{}},
		{"m75WU", &dev_m75WU.Device{}},
		{"makr75W", &dev_makr75W.Device{}},
		{"makr75WU", &dev_makr75WU.Device{}},
		{"memory", &dev_memory.Device{}},
		{"mm700", &dev_mm700.Device{}},
		{"mm800", &dev_mm800.Device{}},
		{"motherboard", &dev_motherboard.Device{}},
		{"nautilusLcd", &dev_nautilusLcd.Device{}},
		{"nexus", &dev_nexus.Device{}},
		{"nightsabreW", &dev_nightsabreW.Device{}},
		{"nightsabreWU", &dev_nightsabreWU.Device{}},
		{"nightswordrgb", &dev_nightswordrgb.Device{}},
		{"nightswordv2W", &dev_nightswordv2W.Device{}},
		{"nightswordv2WU", &dev_nightswordv2WU.Device{}},
		{"platinum", &dev_platinum.Device{}},
		{"psudongle", &dev_psudongle.Device{}},
		{"psuhid", &dev_psuhid.Device{}},
		{"sabreprocs", &dev_sabreprocs.Device{}},
		{"sabrergbpro", &dev_sabrergbpro.Device{}},
		{"sabrergbproW", &dev_sabrergbproW.Device{}},
		{"sabrergbproWU", &dev_sabrergbproWU.Device{}},
		{"sabrev2proW", &dev_sabrev2proW.Device{}},
		{"sabrev2proWU", &dev_sabrev2proWU.Device{}},
		{"sabrev2prodongle", &dev_sabrev2prodongle.Device{}},
		{"scimitar", &dev_scimitar.Device{}},
		{"scimitarSEW", &dev_scimitarSEW.Device{}},
		{"scimitarSEWU", &dev_scimitarSEWU.Device{}},
		{"scimitarW", &dev_scimitarW.Device{}},
		{"scimitarWU", &dev_scimitarWU.Device{}},
		{"scimitarprorgb", &dev_scimitarprorgb.Device{}},
		{"scimitarrgb", &dev_scimitarrgb.Device{}},
		{"scimitarrgbelite", &dev_scimitarrgbelite.Device{}},
		{"scufdongle", &dev_scufdongle.Device{}},
		{"scufdongleV2", &dev_scufdongleV2.Device{}},
		{"scufenvisionproV2W", &dev_scufenvisionproV2W.Device{}},
		{"scufenvisionproV2WU", &dev_scufenvisionproV2WU.Device{}},
		{"scufenvisionproW", &dev_scufenvisionproW.Device{}},
		{"scufenvisionproWU", &dev_scufenvisionproWU.Device{}},
		{"scufomega", &dev_scufomega.Device{}},
		{"scufomegaReceiver", &dev_scufomega.Receiver{}},
		{"sabrev3pro", &dev_sabrev3pro.Device{}},
		{"sabrev3proReceiver", &dev_sabrev3pro.Receiver{}},
		{"slipstream", &dev_slipstream.Device{}},
		{"slipstreamV2", &dev_slipstreamV2.Device{}},
		{"st100", &dev_st100.Device{}},
		{"strafergb", &dev_strafergb.Device{}},
		{"strafergbmk2", &dev_strafergbmk2.Device{}},
		{"vanguard96", &dev_vanguard96.Device{}},
		{"vanguard96W", &dev_vanguard96W.Device{}},
		{"vanguard96WU", &dev_vanguard96WU.Device{}},
		{"vanguard96pro", &dev_vanguard96pro.Device{}},
		{"vanguard99airW", &dev_vanguard99airW.Device{}},
		{"vanguard99airWU", &dev_vanguard99airWU.Device{}},
		{"virtuosoSEW", &dev_virtuosoSEW.Device{}},
		{"virtuosoSEWU", &dev_virtuosoSEWU.Device{}},
		{"virtuosoW", &dev_virtuosoW.Device{}},
		{"virtuosoWU", &dev_virtuosoWU.Device{}},
		{"virtuosomaxW", &dev_virtuosomaxW.Device{}},
		{"virtuosomaxdongle", &dev_virtuosomaxdongle.Device{}},
		{"virtuosorgbXTW", &dev_virtuosorgbXTW.Device{}},
		{"virtuosorgbXTWU", &dev_virtuosorgbXTWU.Device{}},
		{"voidV2W", &dev_voidV2W.Device{}},
		{"voidV2dongle", &dev_voidV2dongle.Device{}},
		{"voideliteW", &dev_voideliteW.Device{}},
		{"voidelitedongle", &dev_voidelitedongle.Device{}},
		{"xc7", &dev_xc7.Device{}},
		{"xeneonedge", &dev_xeneonedge.Device{}},
	}
	counts := map[string]int{}
	for _, c := range cases {
		methods := exportedMethods(c.instance)
		if !sort.StringsAreSorted(methods) {
			t.Fatalf("%s: methods not sorted", c.name)
		}
		cat := deviceCategory(c.instance, "", methods, deviceChannels(c.instance))
		counts[cat]++
		t.Logf("%-22s %s", c.name, cat)
	}
	t.Logf("categories: %v", counts)
}

// RGB ports kept in a separate RgbDevices map are reported with their hidden LED count
func TestUiRgbChannels(t *testing.T) {
	d := &dev_cc.Device{RgbDevices: map[int]*dev_cc.Devices{
		2: {ChannelId: 2, Name: "QL RGB Series Fan", LedChannels: 34},
		0: {ChannelId: 0, Name: "AIO", LedChannels: 24},
	}}
	ch := channelMap(d, "RgbDevices")
	if len(ch) != 2 || ch[0].Key != "0" || ch[1].Key != "2" {
		t.Fatalf("unexpected channels %+v", ch)
	}
	if fmt.Sprint(ch[1].Fields["LedChannels"]) != "34" {
		t.Fatalf("LedChannels missing: %+v", ch[1].Fields)
	}
	if channelMap(&dev_xc7.Device{}, "RgbDevices") != nil {
		t.Fatal("device without RgbDevices must give nil")
	}
}
