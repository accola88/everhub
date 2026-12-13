package server

// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/cooling"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUiSpeeds(t *testing.T) {
	cooling.Sent("HUB-API", map[int]byte{7: 45}, 0)
	cooling.Read("HUB-API", 7, "Normal", 0, 59.1)
	t.Cleanup(func() { cooling.Forget("HUB-API") })
	mux := http.NewServeMux()
	setModernUiApiRoutes(mux)
	for serial, want := range map[string]int{"HUB-API": 1, "OTHER": 0, "": 0} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/ui/speeds?serial="+serial, nil))
		var a struct {
			Status int `json:"status"`
			Data   struct {
				Now      int64 `json:"now"`
				Channels map[string]struct {
					Duty    *int     `json:"duty"`
					Profile string   `json:"profile"`
					Temp    *float32 `json:"temp"`
				} `json:"channels"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &a); err != nil || a.Status != 1 || a.Data.Now == 0 || len(a.Data.Channels) != want {
			t.Fatalf("%q: %v %s", serial, err, rec.Body.String())
		}
		if want == 1 {
			c := a.Data.Channels["7"]
			if c.Duty == nil || *c.Duty != 45 || c.Profile != "Normal" || c.Temp == nil || *c.Temp != 59.1 {
				t.Fatalf("channel 7: %+v", c)
			}
		}
	}
}
