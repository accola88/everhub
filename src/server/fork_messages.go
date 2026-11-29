package server

// Package: server
// The texts of the API answers of the fork's devices (SABRE v3 PRO ergo, SCUF OMEGA, AVerMedia GC553G2). They live here
// and not in database/language/*.json, so upstream's language files stay exactly as upstream has them and an upstream
// update never conflicts there. Only German and English have the texts so far; every other language gets the English
// text (and the Go code passes an English fallback for a key that is in neither table).
// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/language"
	"strings"
)

// forkMessages: language (the part of the backend language code before the underscore, "de" for de_DE) -> key -> text
var forkMessages = map[string]map[string]string{
	"de": {
		// SCUF OMEGA
		"txtOmegaPlayStationLocked": "Im PlayStation-Modus nicht verfügbar: Der Controller ignoriert diese Einstellung dort.",
		"txtOmegaPairNotConfirmed":  "Das Koppeln muss ausdrücklich bestätigt werden.",
		"txtOmegaPairUnsupported":   "Der Controller unterstützt das Koppeln über diese Verbindung nicht.",
		"txtOmegaPairRefused":       "Der Controller hat den Koppel-Befehl abgelehnt.",
		"txtOmegaPairNoAnswer":      "Der Controller hat den Koppel-Befehl nicht beantwortet.",
		"txtOmegaNotConnected":      "Controller nicht verbunden.",
		"txtOmegaNoReceiver":        "Der Controller ist nicht über einen Empfänger verbunden.",
		"txtOmegaReceiverWrite":     "Der Empfänger hat die Abfragerate nicht übernommen.",
		"txtOmegaResetExternal":     "Zurücksetzen auf Werkseinstellungen: am Controller X + PS 5 Sekunden halten oder mit der Software des Herstellers. Firmware-Updates nur mit der Software des Herstellers.",
		"txtOmegaCalNotMeasured":    "Kalibrierung nicht übernommen: erst beide Messschritte dieses Eingangs durchführen.",
		"txtOmegaCalBusy":           "Ein Kalibrierschritt läuft noch.",

		// SABRE v3 PRO ergo
		"txtSabreSettingSaved":       "Einstellung gespeichert",
		"txtSabreSettingFailed":      "Einstellung konnte nicht geändert werden",
		"txtSabreSettingUnsupported": "Diese Maus unterstützt diese Einstellung nicht",
		"txtSabreSettingInvalid":     "Der Wert ist für diese Einstellung nicht zulässig",
		"txtSabreStageRequired":      "Mindestens eine DPI-Stufe muss aktiv bleiben",
		"txtSabreLeftClickRequired":  "Mindestens eine Taste muss den Linksklick behalten",
		"txtSabreAssignmentSaved":    "Tastenbelegung in der Maus gespeichert",
		"txtSabreAssignmentFailed":   "Tastenbelegung konnte nicht gespeichert werden",
		"txtSabreTextInvalid":        "Der Text muss aus 1 bis 900 Zeichen bestehen: nur druckbare ASCII-Zeichen und Zeilenumbrüche",

		// AVerMedia GC553G2
		"txtCaptureInterruptRequired":    "Bitte zuerst bestätigen, dass die Videoaufnahme kurz unterbrochen werden darf",
		"txtCaptureRestartRequired":      "Bitte zuerst bestätigen, dass die Karte neu starten darf: Bild und Ton sind einige Sekunden weg",
		"txtCaptureFirmware":             "Einstellungen werden nur mit der Firmware 1.0.10.2 geändert",
		"txtCaptureBusy":                 "Ein anderer Befehl an die Karte läuft noch",
		"txtCaptureUnavailable":          "Die Capture-Karte ist nicht erreichbar",
		"txtCaptureStopped":              "Das Gerät ist angehalten",
		"txtCapturePartial":              "Die Karte wurde gelesen, aber einige Werte ließen sich nicht lesen",
		"txtCaptureStatusRead":           "Kartenstatus gelesen",
		"txtCaptureEdidRead":             "EDID gelesen",
		"txtCaptureReadFailed":           "Die Karte konnte nicht gelesen werden",
		"txtCaptureSettingSaved":         "Einstellung gespeichert",
		"txtCaptureSettingFailed":        "Die Einstellung konnte nicht geändert werden",
		"txtCaptureModeChanged":          "Modus gewechselt, die Karte ist wieder da",
		"txtCaptureModeFailed":           "Der Modus konnte nicht gewechselt werden",
		"txtCaptureRgbSaved":             "Beleuchtung geändert",
		"txtCaptureRgbRead":              "Beleuchtung gelesen",
		"txtCaptureRgbFailed":            "Die Beleuchtung konnte nicht geändert werden",
		"txtCaptureRgbUnavailable":       "Die Beleuchtung der Karte ist nicht verfügbar",
		"txtCaptureRgbEffectUnavailable": "Die Beleuchtungsvoreinstellungen der Karte sind nicht verfügbar",
	},
	"en": {
		// SCUF OMEGA
		"txtOmegaPlayStationLocked": "Not available in PlayStation mode: the controller ignores this setting there.",
		"txtOmegaPairNotConfirmed":  "Pairing needs an explicit confirmation.",
		"txtOmegaPairUnsupported":   "The controller does not support pairing over this connection.",
		"txtOmegaPairRefused":       "The controller refused the pairing command.",
		"txtOmegaPairNoAnswer":      "The controller did not answer the pairing command.",
		"txtOmegaNotConnected":      "Controller not connected.",
		"txtOmegaNoReceiver":        "The controller is not connected through a receiver.",
		"txtOmegaReceiverWrite":     "The receiver did not accept the polling rate.",
		"txtOmegaResetExternal":     "Factory reset: hold X + PS for 5 seconds on the controller, or use the manufacturer's software. Firmware updates only in the manufacturer's software.",
		"txtOmegaCalNotMeasured":    "Calibration not applied: measure both steps of this input first.",
		"txtOmegaCalBusy":           "A calibration step is still running.",

		// SABRE v3 PRO ergo
		"txtSabreSettingSaved":       "Setting saved",
		"txtSabreSettingFailed":      "Unable to change the setting",
		"txtSabreSettingUnsupported": "This mouse does not support this setting",
		"txtSabreSettingInvalid":     "The value is not valid for this setting",
		"txtSabreStageRequired":      "At least one DPI stage must stay enabled",
		"txtSabreLeftClickRequired":  "At least one button must keep the left click",
		"txtSabreAssignmentSaved":    "Button assignment saved in the mouse",
		"txtSabreAssignmentFailed":   "Unable to save the button assignment",
		"txtSabreTextInvalid":        "The text must have 1 to 900 characters: printable ASCII characters and line breaks only",

		// AVerMedia GC553G2
		"txtCaptureInterruptRequired":    "Confirm first that the video capture may be interrupted for a moment",
		"txtCaptureRestartRequired":      "Confirm first that the card may restart: video and audio are gone for several seconds",
		"txtCaptureFirmware":             "Settings are only changed on firmware 1.0.10.2",
		"txtCaptureBusy":                 "Another command to the card is still running",
		"txtCaptureUnavailable":          "The capture card is not reachable",
		"txtCaptureStopped":              "The device is stopped",
		"txtCapturePartial":              "The card was read, but some values could not be read",
		"txtCaptureStatusRead":           "Card status read",
		"txtCaptureEdidRead":             "EDID read",
		"txtCaptureReadFailed":           "Unable to read the card",
		"txtCaptureSettingSaved":         "Setting saved",
		"txtCaptureSettingFailed":        "Unable to change the setting",
		"txtCaptureModeChanged":          "Mode changed, the card is back",
		"txtCaptureModeFailed":           "Unable to change the mode",
		"txtCaptureRgbSaved":             "Lighting changed",
		"txtCaptureRgbRead":              "Lighting read",
		"txtCaptureRgbFailed":            "Unable to change the lighting",
		"txtCaptureRgbUnavailable":       "The lighting of the card is not available",
		"txtCaptureRgbEffectUnavailable": "The lighting presets of the card are not available",
	},
}

// forkFallbackLanguage is used for every language that has no table
const forkFallbackLanguage = "en"

// forkLanguage is the language of the answers: the language of the dashboard settings (language package) without
// the country part. Without a loaded language it is English.
func forkLanguage() string {
	if l := language.GetLanguage(""); l != nil {
		return l.Code
	}
	return forkFallbackLanguage
}

// forkMessageFor is the text of a key in a language (code like "de_DE" or "de"): the table of the language, then the
// English table, then the fallback the caller gives (English text next to the key in the Go code)
func forkMessageFor(code, key, fallback string) string {
	lang, _, _ := strings.Cut(strings.ToLower(code), "_")
	if text, ok := forkMessages[lang][key]; ok && text != "" {
		return text
	}
	if text, ok := forkMessages[forkFallbackLanguage][key]; ok && text != "" {
		return text
	}
	return fallback
}

// forkMessage is the text of a key in the current language
func forkMessage(key, fallback string) string {
	return forkMessageFor(forkLanguage(), key, fallback)
}
