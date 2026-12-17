package main

import (
	"strings"
	"testing"
)

func TestThermostatTargets(t *testing.T) {
	const row = `{"name":"Upstairs","mode":"heat_cool","unit":"°F","low":68,"high":76,"target":71}`
	const ask = "What temperature is the Upstairs thermostat set to?"
	for _, tc := range []struct{ q, rows, want string }{
		{ask, "[" + row + "]", "Heating target 68°F. Cooling target 76°F."},
		{"What are the heating and cooling setpoints for the Upstairs thermostat?", "[" + row + "]", "Heating target 68°F"},
		{"What's the thermostat on the Upstairs set at?", "[" + row + "]", "Cooling target 76°F"},
		{"Can you tell me the target temperature for the upstairs?", "[" + row + "]", "Heating target 68°F"},
		{ask, "[" + row + "," + row + "]", "unavailable"},
		{ask, "[" + strings.Replace(row, "76", "null", 1) + "]", "unavailable"},
		{ask, "[" + strings.Replace(row, "heat_cool", "heat", 1) + "]", "heat target 71°F"},
		{ask, "[" + strings.Replace(row, "heat_cool", "off", 1) + "]", "No active target"},
		{ask, "invalid", "unavailable"},
		{"What is the current temperature on the upstairs?", "[" + row + "]", ""},
		{"Set the Upstairs thermostat to 71 degrees.", "[" + row + "]", ""},
		{"What's the Upstairs thermostat set to and turn on the lights?", "[" + row + "]", ""},
		{"What's the Studio thermostat set to?", "[" + row + "]", ""},
	} {
		r := targetRequest(tc.q)
		ctx := dict(list(r["messages"])[1])
		orig := str(ctx["content"])
		ctx["content"] = orig + targetMarker + tc.rows
		got := targetReport(r, tc.q, map[string]bool{"homeassistant__GetLiveContext": true})
		if ctx["content"] != orig || (tc.want == "" && got != "") || !strings.Contains(got, tc.want) {
			t.Errorf("%s: %q want %q", tc.q, got, tc.want)
		}
	}
}

func TestCurrentReading(t *testing.T) {
	const q = "What is the current temperature on the Upstairs?"
	const row = `{"name":"Upstairs","mode":"off","unit":"°C","current":20.5,"low":18,"high":25}`
	for _, tc := range []struct{ query, rows, want string }{
		{q, row, "20.5°C"},
		{"How warm is it on the Upstairs?", row, "20.5°C"},
		{"Set the Upstairs thermostat to 23", row, ""},
		{"How warm is it on the Upstairs and turn off the lights?", row, ""},
		{"How warm is it in the Studio?", row, ""},
		{q, row + "," + row, ""},
		{q, strings.Replace(row, "off", "unavailable", 1), ""},
		{q, strings.Replace(row, "20.5", "null", 1), ""},
		{q, strings.Replace(row, "°C", "K", 1), ""},
	} {
		r := targetRequest(tc.query)
		ctx := dict(list(r["messages"])[1])
		ctx["content"] = str(ctx["content"]) + targetMarker + "[" + tc.rows + "]"
		got := targetReport(r, tc.query, map[string]bool{"homeassistant__GetLiveContext": true})
		if (tc.want == "" && got != "") || !strings.Contains(got, tc.want) || strings.Contains(got, "18°C") {
			t.Errorf("%q: got %q", tc.query, got)
		}
	}
}

func TestSnapshotKeepsTimerHint(t *testing.T) {
	const q = "Set a timer for five minutes."
	r := targetRequest(q)
	msgs := list(r["messages"])
	ctx := dict(msgs[1])
	original := str(ctx["content"])
	ctx["content"] = original + targetMarker + "[]"
	offered := map[string]bool{"intent__HassStartTimer": true}
	hintTimer(msgs, q, offered)
	if got := targetReport(r, q, offered); got != "" || ctx["content"] != original+timerHint {
		t.Fatalf("snapshot swallowed timer instructions: %q", ctx["content"])
	}
}
