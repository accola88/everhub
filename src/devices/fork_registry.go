package devices

// Devices this fork adds to the upstream registry. They live in their own file so that devices.go stays as upstream
// ships it and upstream updates merge without conflicts. forkProducts is added to deviceRegisterMap at start-up.
//
// A product id upstream also registers is only replaced when it is listed in forkOverrides; any other clash is a
// mistake and fails TestForkRegistryOverridesAreDeclared, so an upstream update that starts supporting one of our
// devices is noticed instead of silently replaced.

import (
	"OpenLinkHub/src/devices/gc553g2"
	"OpenLinkHub/src/devices/sabrev3pro"
	"OpenLinkHub/src/devices/scufomega"
)

var forkProducts = map[uint16]Product{
	// SCUF OMEGA: command channel on the interface with usage page 0xff42
	14888: {0, 0xff42, "SCUF OMEGA", scufomega.InitWired, nil},                      // cable
	14889: {0, 0xff42, "SCUF OMEGA WIRELESS RECEIVER", nil, scufomega.InitReceiver}, // receiver, no controller linked
	14890: {0, 0xff42, "SCUF OMEGA WIRELESS RECEIVER", nil, scufomega.InitReceiver}, // receiver, controller linked (PC mode)

	// SABRE v3 PRO (ergonomic, 2b3f; symmetrical, 2b43) and their receiver (2b42): Bragi 1.5 command channel on interface 1
	11071: {1, 0, "CORSAIR SABRE v3 PRO", sabrev3pro.InitWired, nil},                          // cable (2b3f)
	11075: {1, 0, "CORSAIR SABRE v3 PRO", sabrev3pro.InitWired, nil},                          // cable, symmetrical (2b43)
	11074: {1, 0, "CORSAIR SABRE v3 PRO WIRELESS USB Receiver", nil, sabrev3pro.InitReceiver}, // receiver (2b42)

	// AVerMedia Live Gamer Ultra 2.1 (GC553G2): registered through its lighting function (07ca:d553, HID LampArray,
	// usage page 0x59); the capture function (07ca:2553) is reached through usbfs by the driver
	54611: {0, 0x59, "AVERMEDIA LIVE GAMER ULTRA 2.1", gc553g2.Init, nil},
}

// forkOverrides are upstream product ids the fork deliberately takes over, with the reason
var forkOverrides = map[uint16]string{
	// upstream drives the 2b42 receiver as a generic Slipstream receiver; the fork's driver also configures the
	// ergonomic SABRE v3 PRO behind it (onboard buttons, DPI stages, settings) and is tested on that hardware
	11074: "SABRE v3 PRO receiver: fork driver instead of slipstreamV2",
	// the symmetrical SABRE v3 PRO PureVector has the properties and button files of the ergonomic one: the fork's driver
	// (stored button assignments, device settings) instead of upstream's sabrev3proWU, as behind the receiver
	11075: "SABRE v3 PRO symmetrical on its cable: fork driver instead of sabrev3proWU",
}

// upstreamProducts keeps the ids upstream registers, before the fork's entries are added (for the test)
var upstreamProducts = map[uint16]bool{}

func init() {
	for id := range deviceRegisterMap {
		upstreamProducts[id] = true
	}
	for id, p := range forkProducts {
		deviceRegisterMap[id] = p
	}
}
