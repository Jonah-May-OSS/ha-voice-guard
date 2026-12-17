package main

import (
	"strings"
	"testing"
)

func TestStyleIsolation(t *testing.T) {
	for _, q := range []string{
		"I'm sad. Turn off the kitchen light.", "I'm lonely, call my sister.", "I'm tired, set a timer for twenty minutes.",
		"I made a timer for the lab.", "I made a shopping list.", "I made you turn off the lights.",
		"I'm scared. Lock the front door.", "I'm nervous, please check the porch camera.",
		"I miss my mom. Play some music.", "I got a raise today. Broadcast good news.",
		"I almost set a timer.", "Turn off the kitchen light.", "I feel like a failure. What time is it?",
		"I'm sad. What is 5 plus 9?", "Please tell me a joke.", "Why do people feel lonely?", "I am sad, turn off the heating.",
		"I passed my driving test. Announce I passed.", "I feel like a failure, add ice cream to the shopping list.",
		"My dog is sick. Set an alarm for seven.", "I am worried about my child. Is the bedroom light on?",
	} {

		m := obj{"role": "user", "content": q}
		req := obj{"messages": []any{obj{"role": "system", "content": inventoryHeader}, m}}
		answer := separateCommand(req)
		if got := answer; got != "" {
			t.Errorf("%q got %q", q, got)
		}
		if !strings.HasSuffix(q, str(m["content"])) {
			t.Errorf("%s corrupted", q)
		}
	}
}
func TestKeepResults(t *testing.T) {
	for _, q := range []string{"I feel useless today.", "I'm nervous. Turn on the living room light.", "I got the job!"} {
		m := obj{"role": "user", "content": q}
		req := obj{"messages": []any{obj{"role": "system", "content": inventoryHeader}, m, obj{"role": "tool", "content": "success"}}}

		answer := separateCommand(req)
		if answer != "" || m["content"] != q {
			t.Fatal(q)
		}
	}
}
func TestPrivateTone(t *testing.T) {
	for _, q := range []string{"My cat died yesterday.", "I feel like a failure.", "I'm proud of myself.", "I miss my mom.", "I need a hug.", "I just got promoted!", "I'm nervous about my interview.", "I'm scared.", "I lost my job today.", "I failed my exam."} {
		if g := group(q); g == "" || g == "banter" {
			t.Error(q)
		}
	}
}

func TestStyleBoundaries(t *testing.T) {
	for _, q := range []string{"I made a mistake.", "I made a terrible decision.", "I made you worry.", "I'm sad. What can I do?", "I built a robot and need help.", "I'm scared. Can we pause the timer?", "I made you a cake. Call mom.", "I'm nervous about a medical appointment.", "I brought you some bad news.", "I made a new shopping list."} {
		r := testRequest(q)
		if s := separateCommand(r); s != "" {
			t.Errorf("%s => %s", q, s)
		}
	}
	for _, choice := range []any{"required", "none", obj{"type": "function"}} {
		r := testRequest("I'm sad. Turn off the Kitchen Light.")
		r["tool_choice"] = choice
		if separateCommand(r) != "" || !strings.HasPrefix(messageText(dict(list(r["messages"])[1])["content"]), "I'm sad.") {
			t.Fatal(choice)
		}
	}
}
