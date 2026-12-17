package main

import (
	"strings"
	"sync"
	"testing"
)

func TestRotation(t *testing.T) {
	r := rotate("one", "two", "three", "four")
	prev := ""
	for cycle := 0; cycle < 20; cycle++ {
		seen := map[string]bool{}
		for i := 0; i < 4; i++ {
			s := r.pick()
			if seen[s] || s == prev || s == "" {
				t.Fatalf("cycle %d repeated %q", cycle, s)
			}
			seen[s] = true
			prev = s
		}
	}
}

func TestConcurrentRotation(t *testing.T) {
	r := rotate("a", "b", "c", "d")
	results := make(chan string, 80)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				results <- r.pick()
			}
		}()
	}
	wg.Wait()
	close(results)
	counts := map[string]int{}
	for s := range results {
		counts[s]++
	}
	for _, s := range []string{"a", "b", "c", "d"} {
		if counts[s] != 20 {
			t.Error(counts)
		}
	}
}

func TestVarietyRouting(t *testing.T) {
	for _, tc := range []struct{ q, want string }{
		{"I feel sad today.", comfort}, {"I feel lonely tonight.", comfort}, {"I lost my job today.", comfort},
		{"I'm worried about my exam.", comfort}, {"I built a robot.", conversation}, {"Good morning.", conversation},
		{"Thanks.", conversation}, {"Roast me.", comedy}, {"Tell me a joke about trains.", comedy},
		{"I feel sad today. Turn on the kitchen light.", ""}, {"What's the weather today?", ""},
		{"I am tired. Set a timer for five minutes.", ""}, {"What is the capital of Canada? Give me just the city name.", ""},
	} {
		r := testRequest(tc.q)
		mode, data := speechContext(r, tc.q, "")
		if mode != tc.want {
			t.Errorf("%q received mode %q, wanted %q", tc.q, mode, tc.want)
			continue
		}
		if mode == "" {
			continue
		}
		speechOnly(r, mode, data)
		sys := str(dict(list(r["messages"])[0])["content"])
		if mode == comfort && !strings.HasPrefix(sys, comfort) {
			t.Error("lost supportive direction")
		}
		if r["tools"] != nil {
			t.Fatal("narration still has tools")
		}
	}
}

func TestNoVariationOnExactReplies(t *testing.T) {
	for _, d := range []string{report, unavailable, "Return only the verified value, without commentary."} {
		first := ""
		for i := 0; i < 8; i++ {
			r := testRequest("What is 2 plus 2?")
			speechOnly(r, d, "4")
			sys := str(dict(list(r["messages"])[0])["content"])
			if i > 0 && sys != first || r["temperature"] != 0.35 {
				t.Fatal("varied a constrained reply")
			}
			first = sys
		}
	}
}
