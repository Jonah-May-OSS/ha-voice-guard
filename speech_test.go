package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSpeechComesFromUpstream(t *testing.T) {
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req obj
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		if len(list(req["tools"])) > 0 {
			t.Error("unexpected tools on narration turn")
		}
		line := fmt.Sprintf("generated-%d", calls.Add(1))
		if req["stream"] == true {
			fmt.Fprint(w, chunk(obj{"content": line}, "stop")+"data: [DONE]\n\n")
			return
		}
		json.NewEncoder(w).Encode(obj{"choices": []obj{{"message": obj{"content": line}, "finish_reason": "stop"}}})
	}))
	defer s.Close()
	u, _ := url.Parse(s.URL)
	h := handler(u)
	var count int
	for _, q := range []string{"I'm sad.", "I made a chocolate teapot.", "Tell me a joke.", "Please say hello.", "Are you proud of me?", "Pause all timers.", "I miss my dad.", "Tell me a joke.", "Is the Kitchen Light on?"} {
		for _, stream := range []bool{false, true} {
			req := testRequest(q)
			if strings.HasPrefix(q, "Is the") {
				req["messages"] = append(list(req["messages"]), obj{"role": "assistant", "tool_calls": []any{fragment(0, "homeassistant__GetLiveContext", "{}")}}, obj{"role": "tool", "name": "homeassistant__GetLiveContext", "content": "Kitchen Light off"})
			}
			req["stream"] = stream
			b, _ := json.Marshal(req)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(string(b))))
			count++
			if w.Code != 200 || !strings.Contains(w.Body.String(), fmt.Sprintf("generated-%d", count)) || int(calls.Load()) != count {
				t.Fatal(q, w.Body.String())
			}
		}
	}
}

func TestInvalidSpeechFailsClosed(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"choices":[{"message":{"content":"17"},"finish_reason":"stop"}]}`)
	}))
	defer s.Close()
	u, _ := url.Parse(s.URL)
	b, _ := json.Marshal(testRequest("17x23"))
	w := httptest.NewRecorder()
	handler(u).ServeHTTP(w, httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(string(b))))
	if w.Code != 502 || strings.Contains(w.Body.String(), "choices") {
		t.Fatal(w.Body.String())
	}
}

// A complete setup can stream, but a partial number or ellipsis must wait.
func TestSpokenBoundaries(t *testing.T) {
	for _, tc := range []struct{ text, want string }{
		{"Did you finish? I", "Did you finish? "},
		{"Oh!\nReally?", "Oh!\n"},
		{"It's 71.5 degrees.\nGood.", "It's 71.5 degrees.\n"},
		{"It's 71.", ""}, {"Oh... how nice.", ""}, {"3.14159", ""},
	} {
		if got := tc.text[:sentenceEnd(tc.text)]; got != tc.want {
			t.Errorf("%q: got %q", tc.text, got)
		}
	}
}
func TestComedyKeepsUserTopic(t *testing.T) {
	for _, q := range []string{"Tell me a joke about elevators.", "Make me laugh about bad code.", "Roast me."} {
		r := testRequest(q)
		d, data := speechContext(r, q, "")
		if d != comedy {
			t.Fatal(q, d)
		}
		speechOnly(r, d, data)
		msgs := list(r["messages"])
		if str(dict(msgs[len(msgs)-1])["content"]) != q || strings.Contains(str(dict(msgs[0])["content"]), "Topic:") || r["tools"] != nil {
			t.Fatal(q)
		}
	}
	for _, q := range []string{"Tell me a joke and turn off the lights.", "Broadcast a joke.", "Make me laugh and set a timer.", "What's the weather like?"} {
		if d, _ := speechContext(testRequest(q), q, ""); d != "" {
			t.Fatal(q, d)
		}
	}
}

func TestForecastContext(t *testing.T) {
	for _, tc := range []struct {
		name, result, mode string
		recommend          bool
	}{
		{"get_weather_forecast", "Rain 90 percent", report, true},
		{"get_weather_forecast", "Error: service unavailable", unavailable, false},
		{"intent__HassStartTimer", "Timer started", deviceReport, false},
	} {
		q := "Do I need an umbrella?"
		if tc.name != "get_weather_forecast" {
			q = "Set a timer."
		}
		r := testRequest(q)
		r["messages"] = append(list(r["messages"]), obj{"role": "assistant", "tool_calls": []any{fragment(0, tc.name, "{}")}}, obj{"role": "tool", "name": tc.name, "content": tc.result})
		mode, data := speechContext(r, q, "")
		if mode != tc.mode || strings.Contains(data, "recommendation") != tc.recommend || (mode == report || mode == deviceReport) && !strings.Contains(data, tc.result) {
			t.Fatal(tc.name, mode, data)
		}
	}
}
