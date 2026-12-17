package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func pastPair(q, s string) []any {
	return []any{obj{"role": "user", "content": q}, obj{"role": "assistant", "content": s}}
}
func toolRound(q, tool, args, data string) []any {
	return []any{
		obj{"role": "user", "content": q},
		obj{"role": "assistant", "tool_calls": []any{obj{"id": "lookup", "function": obj{"name": tool, "arguments": args}}}},
		obj{"role": "tool", "tool_call_id": "lookup", "content": data},
		obj{"role": "assistant", "content": "Done."},
	}
}
func priorLight() []any {
	return toolRound("Is the kitchen light on?", "homeassistant__GetLiveContext", `{"domain":["light"],"name":"Kitchen Light"}`, `{"result":"Live Context:\n- names: Kitchen Light\n  domain: light\n  state: 'off'\n  areas: Kitchen"}`)
}
func withPast(q string, past []any) obj {
	r := targetRequest(q)
	m := list(r["messages"])
	r["messages"] = append(append([]any{m[0]}, past...), m[1:]...)
	return r
}
func TestLightReference(t *testing.T) {
	for _, tc := range []struct {
		q, tool    string
		brightness float64
	}{
		{"Turn it off.", "intent__HassTurnOff", 0}, {"Please turn it on.", "intent__HassTurnOn", 0},
		{"Set it to 45%.", "light__HassLightSet", 45}, {"Is it on now?", "homeassistant__GetLiveContext", 0},
	} {
		r := withPast(tc.q, priorLight())
		c, why := resolveReference(r, tc.q, map[string]bool{tc.tool: true})
		f := dict(c["function"])
		var args obj
		if f["name"] != tc.tool || why != "" || json.Unmarshal([]byte(str(f["arguments"])), &args) != nil || args["name"] != "Kitchen Light" || args["area"] != nil || len(list(args["domain"])) != 1 || list(args["domain"])[0] != "light" || tc.brightness != 0 && args["brightness"] != tc.brightness {
			t.Error(tc.q, c, why)
		}
	}
}
func TestNoGuessing(t *testing.T) {
	for _, mutate := range []func([]any){
		func(m []any) { dict(m[0])["content"] = "Are all the lights on?" },
		func(m []any) { dict(m[2])["tool_call_id"] = "wrong" },
		func(m []any) { dict(m[2])["content"] = "unavailable" },
		func(m []any) {
			dict(m[2])["content"] = strings.ReplaceAll(str(dict(m[2])["content"]), "Kitchen", "Garage")
		},
		func(m []any) { dict(m[1])["tool_calls"] = append(list(dict(m[1])["tool_calls"]), obj{}) },
		func(m []any) { dict(m[3])["content"] = "" },
	} {
		p := priorLight()
		mutate(p)
		q := "Turn it on."
		if c, msg := resolveReference(withPast(q, p), q, map[string]bool{"intent__HassTurnOn": true}); c != nil || msg == "" {
			t.Error("unverified reference", c, msg)
		}
	}
	for _, q := range []string{"Turn it on.", "Turn it off.", "Dim it to 100%.", "Set it two degrees lower."} {
		for _, p := range [][]any{nil, append(priorLight(), pastPair("Tell me a joke.", "A joke.")...)} {
			if c, msg := resolveReference(withPast(q, p), q, map[string]bool{"intent__HassTurnOn": true, "intent__HassTurnOff": true, "light__HassLightSet": true}); c != nil || msg == "" {
				t.Error(q, c, msg)
			}
		}
	}
}
func TestClimateThread(t *testing.T) {
	inv := "- names: Study\n  domain: climate\n- names: Den\n  domain: climate\n"
	p := pastPair("What's the temperature in the Study?", "70 degrees.")
	p = append(p, pastPair("And the Den?", "71 degrees.")...)
	if name, current := climateReference(p, inv, "What's it set to?"); name != "den" || current {
		t.Error(name, current)
	}
	p = append(p, pastPair("What's it set to?", "69 to 76.")...)
	if name, current := climateReference(p, inv, "And the Study?"); name != "study" || current {
		t.Error(name, current)
	}
	if name, current := climateReference(p, inv, "How warm is it there?"); name != "den" || !current {
		t.Error(name, current)
	}
	for _, turn := range [][]any{pastPair("What's the forecast?", "Sunny."), pastPair("And the attic?", "Unavailable."), pastPair("And the Den?", "")} {
		if name, _ := climateReference(append(p, turn...), inv, "How warm is it there?"); name != "" {
			t.Error(name)
		}
	}
	for i := 0; i < memoryDepth; i++ {
		p = append(p, pastPair("And the Den?", "71 degrees.")...)
	}
	if name, _ := climateReference(p, inv, "How warm is it there?"); name != "" {
		t.Error("stale reference")
	}
}
func TestForecastThread(t *testing.T) {
	p := toolRound("What is the forecast for today?", forecastTool, `{"range":"today"}`, "Sunny")
	p = append(p, toolRound("And tomorrow?", forecastTool, `{"range":"tomorrow"}`, "Cloudy")...)
	q := "How about Monday?"
	if !priorForecast(list(withPast(q, p)["messages"])) {
		t.Fatal("lost local forecast")
	}
	dict(p[2])["content"] = "unavailable"
	if priorForecast(list(withPast(q, p)["messages"])) {
		t.Fatal("followed failed lookup")
	}
}

func TestLightStateFormats(t *testing.T) {
	for _, state := range []string{"on", "off", "'on'", "'off'", `"on"`, `"off"`, "'off", "on'", "unknown", "unavailable", "off and on"} {
		p := priorLight()
		result := dict(p[2])
		var data map[string]string
		if err := json.Unmarshal([]byte(str(result["content"])), &data); err != nil {
			t.Fatal(err)
		}
		data["result"] = strings.Replace(data["result"], "'off'", state, 1)
		raw, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		result["content"] = string(raw)
		q := "Turn it on."
		c, _ := resolveReference(withPast(q, p), q, map[string]bool{"intent__HassTurnOn": true})
		valid := state == "on" || state == "off" || state == "'on'" || state == "'off'" || state == `"on"` || state == `"off"`
		if (c != nil) != valid {
			t.Errorf("state %q produced call %v", state, c)
		}
	}
}
