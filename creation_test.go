package main

import "testing"

func TestIsolatedCreationRoute(t *testing.T) {
	for _, q := range []string{"I built a time machine.", "I made a calendar.", "I invented a weather machine.", "I built a music box."} {
		m, _ := speechContext(testRequest(q), q, "")
		if m != conversation {
			t.Errorf("not conversation: %s, got %q", q, m)
		}
	}
	for _, q := range []string{"Turn off the Kitchen Light.", "I built a time machine and turn off the light.", "I made a calendar. What's on my calendar?", "I made a calendar, add lunch tomorrow.", "I made a timer for ten minutes.", "I built a time machine now start a timer.", "I made a calendar show today.", "I made a new calendar. Read it.", "Check the weather.", "Play music.", "Set a reminder.", "I built a new light switch.", "I made a calendar and set a timer.", "I made a calendar, what time is it?", "I made a calendar. Turn off the fan."} {
		m, _ := speechContext(testRequest(q), q, "")
		if m == conversation {
			t.Errorf("swallowed possible command: %s", q)
		}
	}
}
