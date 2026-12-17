package main

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

const lightFixture = inventoryHeader + `
- names: Counter Light
  domain: light
  areas: Kitchen
- names: Kitchen Light
  domain: light
  areas: Kitchen
- names: Living Room Lamp
  domain: light
  areas: Living Room
- names: Kitchen Fan
  domain: fan
  areas: Kitchen
`

func TestLightResolution(t *testing.T) {
	offered := map[string]bool{"intent__HassTurnOn": true, "intent__HassTurnOff": true, "homeassistant__GetLiveContext": true}
	msgs := []any{obj{"role": "system", "content": lightFixture}, obj{"role": "user"}}
	req := obj{"messages": msgs}
	for _, tc := range []struct{ q, tool, key, value string }{
		{"Turn off the Kitchen Light.", "intent__HassTurnOff", "name", "Kitchen Light"},
		{"Turn off the kitchen lights.", "intent__HassTurnOff", "area", "Kitchen"},
		{"Turn off all lights in the kitchen.", "intent__HassTurnOff", "area", "Kitchen"},
		{"Please turn on the living room light.", "intent__HassTurnOn", "name", "Living Room Lamp"},
		{"Is the kitchen light off? Do not change anything.", "homeassistant__GetLiveContext", "name", "Kitchen Light"},
		{"Check the counter lamp, please.", "homeassistant__GetLiveContext", "name", "Counter Light"},
	} {
		c, s := resolveLight(req, tc.q, offered)
		f := dict(c["function"])
		var a obj
		if s != "" || f["name"] != tc.tool || json.Unmarshal([]byte(str(f["arguments"])), &a) != nil || len(a) != 2 || a[tc.key] != tc.value || len(list(a["domain"])) != 1 || list(a["domain"])[0] != "light" {
			t.Errorf("%q: %v %s", tc.q, c, s)
		}
	}
	for _, q := range []string{"I almost turned on the kitchen light.", "Do not turn off the kitchen light.", "What if I turn off the kitchen lights?", "Turn on the kitchen light and unlock the door.", "Turn on all lights except the kitchen.", "Turn on the kitchen fan.", "Set the kitchen light to 50%.", "Turn on my lamp tomorrow."} {
		if c, _ := resolveLight(req, q, offered); c != nil {
			t.Errorf("%q got %v", q, c)
		}
	}
	q := "Turn on the kitchen light."
	if c, s := resolveLight(req, "Turn on the missing light.", offered); c != nil || s == "" {
		t.Fatal("unknown light")
	}
	if c, _ := resolveLight(req, q, nil); c != nil {
		t.Fatal("unoffered")
	}
	req["tool_choice"] = "none"
	if c, _ := resolveLight(req, q, offered); c != nil {
		t.Fatal("disabled")
	}
	delete(req, "tool_choice")
	req["messages"] = append(msgs, obj{"role": "tool"})
	if c, _ := resolveLight(req, q, offered); c != nil {
		t.Fatal("repeated call")
	}
	req["messages"] = msgs
	dict(msgs[0])["content"] = lightFixture + "- names: Kitchen Lamp\n  domain: light\n  areas: Hall\n"
	if c, s := resolveLight(req, q, offered); c != nil || s == "" {
		t.Fatal("ambiguous lamp")
	}
}

func TestLightHTTP(t *testing.T) {
	for _, stream := range []bool{false, true} {
		b, _ := json.Marshal(obj{"stream": stream, "messages": []any{obj{"role": "system", "content": lightFixture}, obj{"role": "user", "content": []any{obj{"type": "text", "text": "Turn off the kitchen lights."}}}}, "tools": []any{obj{"function": obj{"name": "intent__HassTurnOff"}}, obj{"function": obj{"name": "homeassistant__GetLiveContext"}}}})
		w := httptest.NewRecorder()
		handler(&url.URL{}).ServeHTTP(w, httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(string(b))))
		got := w.Body.String()
		if w.Code != 200 || strings.Count(got, "intent__HassTurnOff") != 1 || !strings.Contains(got, "Kitchen") || !strings.Contains(got, "call_") || !strings.Contains(got, `"finish_reason":"tool_calls"`) || strings.Contains(got, "[DONE]") != stream {
			t.Fatal(got)
		}
	}
}
