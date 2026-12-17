package main

import (
	"bytes"
	"encoding/json"
	"io"

	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

// This test accepts a local chat-completions fixture, never an HA token. The
// returned calls are inert data. There is no function dispatcher.
func TestModelReplay(t *testing.T) {
	if os.Getenv("VOICE_REPLAY") != "1" {
		t.Skip("optional isolated replay")
	}
	upstream, err := url.Parse(os.Getenv("MODEL_URL"))
	if err != nil || upstream.Host == "" || upstream.Path != "" || upstream.User != nil {
		t.Fatal("set MODEL_URL to the bare llama.cpp origin")
	}
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, limit))
	if err != nil {
		t.Fatal(err)
	}
	prompt, err := os.ReadFile("prompt.txt")
	if err != nil {
		t.Fatal(err)
	}
	guard := handler(upstream)
	for _, tc := range []struct{ q, want string }{
		{"What is 17x23?", "391"},
		{"How many minutes are there in two and a half hours?", "150 minutes"},
		{"Can you say something encouraging?", ""},
		{"Please do not broadcast anything.", ""},
		{"What is a cake?", "cake"},
		{"What is the capital of Canada? Give me just the city name.", "Ottawa"},
		{"What is the weather forecast for tomorrow?", "get_weather_forecast"},
		{"Search the web for the author of The Hobbit.", "search_web"},
		{"Is the living room light on?", "GetLiveContext"},
	} {
		var req obj
		if json.Unmarshal(raw, &req) != nil {
			t.Fatal("expected warm request on stdin")
		}
		msgs := list(req["messages"])
		if len(msgs) < 2 || dict(msgs[0])["role"] != "system" || dict(msgs[len(msgs)-1])["role"] != "user" {
			t.Fatal("unexpected fixture structure")
		}
		// Startup files already contain the guard's four-message demo.
		// Replay through the guard with the original HA message layout.
		if len(msgs) == 7 && dict(msgs[1])["content"] == "Search the web for the tallest building." {
			msgs = []any{msgs[0], msgs[5], msgs[6]}
			req["messages"] = msgs
		}
		sys := str(dict(msgs[0])["content"])
		idx := strings.Index(sys, "\nFollow these instructions for tools")
		if idx < 0 {
			t.Fatal("expected Assist tools section")
		}
		dict(msgs[0])["content"] = strings.TrimSpace(string(prompt)) + sys[idx:]
		dict(msgs[len(msgs)-1])["content"] = tc.q
		req["stream"] = true
		req["max_tokens"] = 180
		b, _ := json.Marshal(req)
		r := httptest.NewRequest("POST", "/v1/chat/completions", bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		guard.ServeHTTP(w, r)
		var spoken, tools string
		for _, s := range strings.Split(w.Body.String(), "\n") {
			if !strings.HasPrefix(s, "data: {") {
				continue
			}
			var d obj
			if json.Unmarshal([]byte(s[6:]), &d) != nil {
				t.Fatal("bad stream")
			}
			delta := dict(dict(list(d["choices"])[0])["delta"])
			spoken += str(delta["content"])
			for _, a := range list(delta["tool_calls"]) {
				tools += str(dict(dict(a)["function"])["name"])
			}
		}
		if w.Code != 200 || !strings.Contains(w.Body.String(), "[DONE]") || strings.Contains(spoken, failed) || speaker.MatchString(tools) || spoken+tools == "" || !strings.Contains(strings.ToLower(spoken+tools), strings.ToLower(tc.want)) || tc.want == "Ottawa" && spoken != "Ottawa" || tc.want == "" && tools != "" {
			t.Errorf("replay failed for %q (status %d, tool %q)", tc.q, w.Code, tools)
		}
	}
}
