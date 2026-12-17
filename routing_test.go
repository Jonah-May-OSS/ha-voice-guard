package main

import (
	"testing"
)

func testRequest(q string) obj {
	return obj{"messages": []any{obj{"role": "system", "content": lightFixture}, obj{"role": "user", "content": []any{obj{"type": "text", "text": q}}}}, "tools": []any{obj{"function": obj{"name": "intent__HassTurnOff"}}, obj{"function": obj{"name": "homeassistant__GetLiveContext"}}}}
}
func TestSeparateScope(t *testing.T) {
	for _, tc := range []struct{ original, expected string }{
		{"I'm sad. Turn off the kitchen light.", "Turn off the kitchen light."},
		{"I lost my keys. Is the Kitchen Light on?", "Is the Kitchen Light on?"},
		{"I misplaced my bag. Turn off the kitchen light.", ""},
		{"I lost my keys. Is the fire alarm on?", ""},
		{"I miss my dad. Broadcast hello.", ""},
		{"I just got promoted. Cancel all timers.", ""},
		{"My dog died. Please don't announce anything.", ""},
		{"I'm nervous. Set a timer for five minutes.", "Set a timer for five minutes."},
		{"I'm nervous, don't turn on the lights.", "don't turn on the lights."},
		{"I failed my exam. Turn off the Kitchen Light.", "Turn off the Kitchen Light."},
		{"I'm upset because you said turn off the Kitchen Light.", ""},
		{"Imagine I'm sad. Turn off the Kitchen Light.", ""},
	} {
		r := testRequest(tc.original)

		separateCommand(r)
		got := messageText(dict(list(r["messages"])[1])["content"])
		if tc.expected == "" {
			tc.expected = tc.original
		}
		if got != tc.expected {
			t.Errorf("%q got %q want %q", tc.original, got, tc.expected)
		}
	}
}
func BenchmarkRouting(b *testing.B) {
	for _, q := range []string{"Turn off the Kitchen Light.", "Please start a timer for seven minutes.", "Check whether the thermostat is online.", "What is the forecast for tomorrow?"} {
		b.Run(q, func(b *testing.B) {
			r := testRequest(q)

			b.ReportAllocs()
			for b.Loop() {
				answer := separateCommand(r)
				if answer != "" {
					b.Fatal("unexpected style")
				}
			}
		})
	}
}
