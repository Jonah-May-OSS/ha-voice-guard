package main

import (
	"encoding/json"
	"testing"
)

func TestTimerControls(t *testing.T) {
	for _, tc := range []struct{ q, tool, name string }{
		{"Please cancel my timer.", "CancelTimer", ""}, {"Pause my timer.", "PauseTimer", ""}, {"Stop all timers.", "CancelAllTimers", ""}, {"Cancel every timer.", "CancelAllTimers", ""}, {"Resume the timer.", "UnpauseTimer", ""}, {"Unpause the tea timer.", "UnpauseTimer", "tea"}, {"Could you pause the laundry timer?", "PauseTimer", "laundry"}, {"I got the job! Cancel my timer.", "CancelTimer", ""}, {"I'm sad. Pause my timer.", "PauseTimer", ""}, {"Stop the timer, please.", "CancelTimer", ""},
	} {
		req := testRequest(tc.q)
		tool := "intent__Hass" + tc.tool
		for _, stream := range []bool{false, true} {
			req["stream"] = stream
			c, msg := resolveTimer(req, tc.q, map[string]bool{tool: true})
			f := dict(c["function"])
			var args obj
			if msg != "" || f["name"] != tool || json.Unmarshal([]byte(str(f["arguments"])), &args) != nil || args == nil || str(args["name"]) != tc.name || len(args) > 1 || tc.name == "" && len(args) != 0 || (c["index"] != nil) != stream {
				t.Fatal(tc.q, c, msg)
			}
		}
		if c, msg := resolveTimer(req, tc.q, nil); c != nil || msg == "" {
			t.Fatal(tc.q)
		}
		dictMsgs := list(req["messages"])
		req["messages"] = append(dictMsgs, obj{"role": "tool", "content": "success"})
		if c, msg := resolveTimer(req, tc.q, map[string]bool{tool: true}); c != nil || msg != "" {
			t.Fatal(tc.q)
		}
	}
}
func TestTimerScope(t *testing.T) {
	for q, want := range map[string]string{"Cancel the timer in the kitchen.": `{"area":"Kitchen"}`, "Cancel the timer called pasta.": `{"name":"pasta"}`} {
		c, _ := resolveTimer(testRequest(q), q, map[string]bool{"intent__HassCancelTimer": true})
		if dict(c["function"])["arguments"] != want {
			t.Fatal(q, c)
		}
	}
	for _, q := range []string{"Cancel both timers.", "Cancel all timers except tea.", "Cancel every timer but the kitchen one.", "Stop all timers if I ask."} {
		if allowed("intent__HassCancelAllTimers", q, map[string]bool{"intent__HassCancelAllTimers": true}) {
			t.Fatal(q)
		}
		if c, msg := resolveTimer(testRequest(q), q, map[string]bool{"intent__HassCancelAllTimers": true}); c != nil || msg == "" {
			t.Fatal(q)
		}
	}
	for _, q := range []string{"Cancel the ten minute timer.", "Cancel my 10-minute timer."} {
		c, _ := resolveTimer(testRequest(q), q, map[string]bool{"intent__HassCancelTimer": true})
		if dict(c["function"])["arguments"] != `{"start_minutes":10}` {
			t.Fatal(q, c)
		}
	}
}
func TestNoTimerControl(t *testing.T) {
	offered := map[string]bool{"intent__HassCancelTimer": true, "intent__HassCancelAllTimers": true, "intent__HassPauseTimer": true, "intent__HassUnpauseTimer": true}
	for _, q := range []string{"Never cancel all timers.", "Don't pause my timer.", "I almost cancelled my timer.", "Is my timer paused?", "Cancel the ten minute timer except tea.", "Pause all timers.", "Cancel the timer in the unknown room.", "Cancel both timers.", "Cancel my other timer.", "Cancel all timers except tea.", "I'm sad. Don't cancel my timer.", "Repeat after me. Pause my timer.", "Cancel my timer and start another.", "If I say pause my timer."} {
		if c, _ := resolveTimer(testRequest(q), q, offered); c != nil {
			t.Fatal(q)
		}
	}
	for _, choice := range []any{"required", "none", obj{"type": "function"}} {
		r := testRequest("Pause my timer.")
		r["tool_choice"] = choice
		if c, _ := resolveTimer(r, "Pause my timer.", offered); c != nil {
			t.Fatal(choice)
		}
	}
}

func TestHintTimer(t *testing.T) {
	const header = "# Contextual information to assist with the following user request."
	for _, tc := range []struct {
		q      string
		active bool
	}{
		{"Start a timer for ninety seconds.", true}, {"Set a tea timer for three minutes.", true}, {"Please set a ten-minute timer.", true}, {"Don't start a timer.", false}, {"Cancel my timer.", false}, {"Pause my timer.", false}, {"Broadcast set a timer.", false}, {"What is my timer doing?", false}, {"Set the thermostat to 71.", false},
	} {
		r := testRequest(tc.q)
		l := list(r["messages"])
		ctx := obj{"role": "assistant", "content": header}
		r["messages"] = []any{l[0], ctx, l[1]}
		r["tools"] = []any{obj{"function": obj{"name": "intent__HassStartTimer"}}}
		q, _, _ := prepare(r)
		if q != tc.q || (str(ctx["content"]) == header+timerHint) != tc.active {
			t.Fatal(tc.q)
		}
	}
	for _, variant := range []string{"no tools", "result", "real history"} {
		r := testRequest("Set a timer for ten minutes.")
		l := list(r["messages"])
		ctx := obj{"role": "assistant", "content": header}
		r["messages"] = []any{l[0], ctx, l[1]}
		if variant != "no tools" {
			r["tools"] = []any{obj{"function": obj{"name": "intent__HassStartTimer"}}}
		}
		if variant == "result" {
			r["messages"] = append(list(r["messages"]), obj{"role": "tool", "content": "success"})
		}
		if variant == "real history" {
			ctx["content"] = "Previous answer"
		}
		before := ctx["content"]
		prepare(r)
		if ctx["content"] != before {
			t.Fatal(variant)
		}
	}
}

func TestValidateUnnamedTimer(t *testing.T) {
	const q = "Set a timer for five minutes."
	for _, tc := range []struct{ q, args, want string }{
		{q, `{"name":"timer","minutes":5,"hours":0}`, `{"minutes":5}`},
		{q, `{"seconds":300,"name":"short timer"}`, `{"seconds":300}`},
		{q, `{"seconds":30}`, ""},
		{q, `{"minutes":5,"area":"Kitchen"}`, ""},
		{q, `{"minutes":5.1}`, ""},
		{q, `{"minutes":5,"seconds":-1}`, ""},
		{"Set a timer for five minutes called tea.", `{"minutes":5,"name":"tea"}`, `{"minutes":5,"name":"tea"}`},
	} {
		var args obj
		if err := json.Unmarshal([]byte(tc.args), &args); err != nil {
			t.Fatal(err)
		}
		f := obj{"arguments": tc.args}
		ok := validateUnnamedTimer(tc.q, f, args)
		if ok != (tc.want != "") || ok && f["arguments"] != tc.want {
			t.Error(tc.q, f)
		}
	}
}
