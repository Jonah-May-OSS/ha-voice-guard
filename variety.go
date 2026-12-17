package main

import (
	"math/rand/v2"
	"sync"
)

// Shuffle generation instructions, never spoken text. State is bounded per
// replica and contains no prompts, prior answers, or household identifiers.
type rotation struct {
	mu      sync.Mutex
	choices []string
	next    int
}

func rotate(choices ...string) *rotation { return &rotation{choices: choices, next: len(choices)} }
func (r *rotation) pick() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.next == len(r.choices) {
		last := r.choices[r.next-1]
		rand.Shuffle(r.next, func(i, j int) { r.choices[i], r.choices[j] = r.choices[j], r.choices[i] })
		if r.next > 1 && r.choices[0] == last {
			r.choices[0], r.choices[1] = r.choices[1], r.choices[0]
		}
		r.next = 0
	}
	s := r.choices[r.next]
	r.next++
	return s
}

var banterAngle = rotate("Ask a short, relevant follow-up.", "Notice one specific detail.", "Offer a playful observation.", "Acknowledge the effort involved.", "Consider what happens next.")
var roastAngle = rotate("Use a friendly everyday analogy.", "Give a gently exaggerated compliment.", "Offer a lighthearted performance review.")
var kindness = rotate("Offer to listen.", "Acknowledge what sounds difficult.", "Validate their feelings.", "Offer quiet company.")
var observation = rotate("Use a terse status report.", "Be brief and precise.", "Sound conversational.", "Be politely efficient.")
var courtesy = rotate("Be warm and informal.", "Use cheerful brevity.", "Acknowledge the user directly.")
var questionAngle = rotate("Be direct.", "Give a concise answer.", "Use a friendly tone.")
var factAngle = rotate("Use plain language.", "Keep the explanation concise.", "Use a concrete detail.")
var delivery = rotate("Speak conversationally.", "Be warm and succinct.", "Be playfully curious.", "Use gentle humor if appropriate.")
var jokeAngle = rotate(
	"Use a pun with a short setup.",
	"Present an absurd defect as a selling point.",
	"Twist the meaning of an everyday phrase.",
	"Use absurdly literal logic.",
	"Give a perfectly logical explanation for something absurd.",
	"Set up a contrast and twist it at the end.",
)
var jokeTopic = rotate("lab safety", "office politics", "artificial intelligence", "a failed experiment", "performance reviews", "the scientific method", "robots", "mandatory training", "the cafeteria", "a job interview", "a broken printer", "budget cuts")
