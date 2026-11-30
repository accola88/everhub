package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestUiIdentifyValidationAndDispatch(t *testing.T) {
	old := identifyChannel
	t.Cleanup(func() { identifyChannel = old })
	calls := 0
	identifyChannel = func(id string, channel int) bool {
		calls++
		return id == "HUB-1" && channel == 0
	}
	post := func(body string) int {
		rec := httptest.NewRecorder()
		setUiIdentify(rec, httptest.NewRequest(http.MethodPost, "/api/ui/identify", strings.NewReader(body)))
		var result struct{ Status int }
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.Status
	}
	for _, body := range []string{`x`, `{}`, `{"deviceId":"HUB-1"}`, `{"deviceId":"HUB-1","channelId":null}`, `{"deviceId":"../hub","channelId":0}`, `{"deviceId":"","channelId":0}`, `{"deviceId":"HUB-1","channelId":-1}`, `{"deviceId":"HUB-1","channelId":256}`, `{"deviceId":"HUB-1","channelId":1.5}`, `{"deviceId":"HUB-1","channelId":0,"save":true}`, `{"deviceId":"HUB-1","channelId":0} {}`, `{"deviceId":"` + strings.Repeat("a", 4096) + `","channelId":0}`} {
		if post(body) != 0 || calls != 0 {
			t.Fatalf("invalid request dispatched: %.60s", body)
		}
	}
	if post(`{"deviceId":"HUB-1","channelId":0}`) != 1 || calls != 1 {
		t.Fatal("channel zero did not dispatch")
	}
	if post(`{"deviceId":"HUB-1","channelId":1}`) != 0 || calls != 2 {
		t.Fatal("driver refusal not returned")
	}
}

func postIdentify(t *testing.T, body string) int {
	t.Helper()
	rec := httptest.NewRecorder()
	setUiIdentify(rec, httptest.NewRequest(http.MethodPost, "/api/ui/identify", strings.NewReader(body)))
	var result struct{ Status int }
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result.Status
}

// stubIdentify replaces the three driver calls and records which one ran.
func stubIdentify(t *testing.T) *[]string {
	t.Helper()
	oldChannel, oldSub, oldStop := identifyChannel, identifySubChannel, stopIdentify
	t.Cleanup(func() { identifyChannel, identifySubChannel, stopIdentify = oldChannel, oldSub, oldStop })
	var calls []string
	identifyChannel = func(id string, channel int) bool {
		calls = append(calls, fmt.Sprintf("channel %s %d", id, channel))
		return true
	}
	identifySubChannel = func(id string, channel, sub int) bool {
		calls = append(calls, fmt.Sprintf("sub %s %d %d", id, channel, sub))
		return id == "HUB-1" && sub != 9
	}
	stopIdentify = func(id string) bool {
		calls = append(calls, "stop "+id)
		return id == "HUB-1"
	}
	return &calls
}

func TestUiIdentifyStopDispatch(t *testing.T) {
	calls := stubIdentify(t)
	if postIdentify(t, `{"deviceId":"HUB-1","stop":true}`) != 1 || !reflect.DeepEqual(*calls, []string{"stop HUB-1"}) {
		t.Fatalf("stop did not reach the driver: %v", *calls)
	}
	if postIdentify(t, `{"deviceId":"OTHER","stop":true}`) != 0 || len(*calls) != 2 {
		t.Fatal("the driver's refusal of a stop was not returned")
	}
	// stop:false is an ordinary start and needs a channel.
	if postIdentify(t, `{"deviceId":"HUB-1","stop":false}`) != 0 || len(*calls) != 2 {
		t.Fatal("stop:false without a channel was dispatched")
	}
}

func TestUiIdentifySubChannelDispatch(t *testing.T) {
	calls := stubIdentify(t)
	if postIdentify(t, `{"deviceId":"HUB-1","channelId":3,"subId":2}`) != 1 || !reflect.DeepEqual(*calls, []string{"sub HUB-1 3 2"}) {
		t.Fatalf("subId did not select the sub channel call: %v", *calls)
	}
	// subId 0 is a valid fan, not an absent field.
	if postIdentify(t, `{"deviceId":"HUB-1","channelId":3,"subId":0}`) != 1 || (*calls)[1] != "sub HUB-1 3 0" {
		t.Fatalf("subId 0 fell back to the channel call: %v", *calls)
	}
	if postIdentify(t, `{"deviceId":"HUB-1","channelId":3,"subId":9}`) != 0 {
		t.Fatal("the driver's refusal of a sub channel was not returned")
	}
	n := len(*calls)
	for _, body := range []string{
		`{"deviceId":"HUB-1","subId":2}`,                 // no channel
		`{"deviceId":"HUB-1","channelId":3,"subId":-1}`,  // out of range
		`{"deviceId":"HUB-1","channelId":3,"subId":256}`, // out of range
	} {
		if postIdentify(t, body) != 0 || len(*calls) != n {
			t.Fatalf("invalid request dispatched: %s", body)
		}
	}
	// Without a subId the plain channel call is used.
	if postIdentify(t, `{"deviceId":"HUB-1","channelId":3,"subId":null}`) != 1 || (*calls)[n] != "channel HUB-1 3" {
		t.Fatalf("null subId did not use the channel call: %v", *calls)
	}
}

func TestUiIdentifyStopCannotBeCombinedWithATarget(t *testing.T) {
	calls := stubIdentify(t)
	for _, body := range []string{
		`{"deviceId":"HUB-1","stop":true,"channelId":0}`,
		`{"deviceId":"HUB-1","stop":true,"channelId":3}`,
		`{"deviceId":"HUB-1","stop":true,"subId":0}`,
		`{"deviceId":"HUB-1","stop":true,"channelId":3,"subId":2}`,
	} {
		if postIdentify(t, body) != 0 || len(*calls) != 0 {
			t.Fatalf("stop combined with a target was dispatched: %s -> %v", body, *calls)
		}
	}
}
