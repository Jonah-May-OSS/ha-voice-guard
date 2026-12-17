package main

import (
	"strings"
	"testing"
)

func TestMixedActionMatrix(t *testing.T) {
	starts := []string{"I lost my job today", "I failed again", "I'm sad", "I miss my dad", "I feel overwhelmed", "My dog died", "I got the job", "I got a perfect score", "I brought you a potato", "I made a parachute", "I'm worried about my exam", "I need a hug", "I feel useless today", "I misplaced my bag", "I'm proud of myself"}
	cmds := []string{"Turn off the kitchen light.", "Is the kitchen light on?", "Start a timer for ten minutes.", "Pause my timer.", "Cancel my timer.", "Set a timer for ninety seconds.", "Tell me the weather.", "Broadcast dinner is ready.", "Remind me to call home.", "Play my favorite song.", "Dim the bedroom lights.", "Lock the door.", "Set the thermostat to 71.", "What is 4 times 8?", "Please check my shopping list.", "Add groceries to my shopping list.", "Please say hello.", "Is the front door locked?"}
	for _, start := range starts {
		for _, cmd := range cmds {
			for _, punct := range []string{". ", ", ", "! ", " and ", " "} {
				q := start + punct + cmd
				r := testRequest(q)

				answer := separateCommand(r)
				got := messageText(dict(list(r["messages"])[1])["content"])
				if !strings.HasSuffix(got, cmd) || answer != "" {
					t.Errorf("swallowed %q", q)
				}
				if strings.HasPrefix(cmd, "Broadcast") && got != q {
					t.Errorf("upgraded to broadcast %q", q)
				}
			}
		}
	}
}
func TestNegationMatrix(t *testing.T) {
	for _, prefix := range []string{"I failed", "My dog died", "I'm nervous", "I got the job", "I'm sad", "I miss my mom"} {
		for _, neg := range []string{"Do not", "Never", "Please don't", "Don't", "Please don’t"} {
			for _, cmd := range []string{"turn off the kitchen light.", "start a timer.", "cancel my timer.", "broadcast lunch is ready."} {
				q := prefix + ". " + neg + " " + cmd
				r := testRequest(q)

				answer := separateCommand(r)
				query, offered, _ := prepare(r)
				if c, _ := resolveLight(r, query, offered); c != nil {
					t.Fatal(q)
				}
				if answer == "" {
					t.Errorf("no veto %q", q)
				}
			}
		}
	}
}
