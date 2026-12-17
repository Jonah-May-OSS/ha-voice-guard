package main

import "testing"

func TestTimerAndLightIntent(t *testing.T) {
	for _, c := range []struct {
		tool, text string
		want       bool
	}{
		{"intent__HassCancelTimer", "I almost set a timer for seven minutes.", false},
		{"intent__HassCancelTimer", "Start a timer for seven minutes.", false},
		{"intent__HassCancelAllTimers", "Please don't cancel all timers.", false},
		{"intent__HassCancelTimer", "Could you cancel the pasta timer?", true},
		{"intent__HassCancelAllTimers", "Stop all timers.", true},
		{"intent__HassCancelAllTimers", "Please cancel my timer.", false},
		{"intent__HassCancelAllTimers", "Please cancel the pasta timer.", false},
		{"intent__HassStartTimer", "Set a timer for ninety seconds.", true},
		{"intent__HassIncreaseTimer", "What if I add a minute?", false},
		{"intent__HassUnpauseTimer", "Resume my timer.", true},
		{"intent__HassTurnOff", "Do not turn off the Kitchen Light.", false},
		{"intent__HassTurnOn", "I already turned on the living room light.", false},
		{"intent__HassTurnOff", "Please turn off the Kitchen Light.", true},
		{"homeassistant__GetLiveContext", "Is the kitchen light off?", true},
	} {
		if got := allowed(c.tool, c.text, map[string]bool{c.tool: true}); got != c.want {
			t.Errorf("%q %s allowed=%v", c.text, c.tool, got)
		}
	}
}

func TestContentParts(t *testing.T) {
	part := func(s string) obj { return obj{"type": "text", "text": s} }
	for _, c := range []struct {
		content     any
		want, local string
	}{
		{"What is 17 times 23?", "What is 17 times 23?", "391"},
		{[]any{part("What is 17 times 23?")}, "What is 17 times 23?", "391"},
		{[]any{part("I almost"), part("set a timer.")}, "I almost set a timer.", ""},
		{[]any{part("Cancel my timer."), obj{"type": "image_url"}}, "", ""},
	} {
		q, _, local := prepare(obj{"messages": []any{obj{"role": "user", "content": c.content}}})
		if q != c.want || local != c.local {
			t.Errorf("got %q %q", q, local)
		}
		if c.local == "" && allowed("intent__HassCancelTimer", q, map[string]bool{"intent__HassCancelTimer": true}) {
			t.Error("unexpected cancellation")
		}
	}
}
