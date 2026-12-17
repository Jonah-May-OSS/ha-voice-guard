package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestMath(t *testing.T) {
	for q, want := range map[string]string{"What is 17x23?": "391", "What is seventeen times twenty three?": "391", "How many minutes are there in two and a half hours?": "150 minutes", "what is 48 divided by 6": "8", "1/0": "Division by zero is undefined.", "1/3": "1/3", "12.5 times 2": "25", "How many seconds in 4 minutes?": "240 seconds", "What time is it?": "", "Set a timer for 5 minutes": "", "What's 1+2+3?": "", "two plus two": "4", "19 × 13": "247"} {
		if got := mathAnswer(q); got != want {
			t.Errorf("%q: %q want %q", q, got, want)
		}
	}
}
func chunk(delta obj, reason string) string {
	b, _ := json.Marshal(obj{"choices": []obj{{"index": 0, "finish_reason": reason, "delta": delta}}})
	return "data: " + string(b) + "\n\n"
}
func fragment(i int, name, args string) obj {
	return obj{"index": i, "type": "function", "id": fmt.Sprint("call_", i), "function": obj{"name": name, "arguments": args}}
}
func TestToolBoundary(t *testing.T) {
	for _, name := range []string{"assist_satellite__broadcast", "assist_satellite__HassBroadcast"} {
		for _, q := range []string{"Can you say something encouraging?", "Don't broadcast dinner", "What does broadcast mean?", "Repeat: broadcast dinner", "Can you broadcast dinner?", "Broadcast dinner?", "Do not announce dinner", "Say good morning", "Hello", "Broadcast dinner", "Please announce dinner", "Broadcast lunch", "Broadcast dinner unless I say otherwise", "What time is it?"} {
			for i := 0; i <= len(name); i++ {
				raw := chunk(obj{"tool_calls": []obj{fragment(0, name[:i], "{\"message\":")}}, "") + chunk(obj{"tool_calls": []obj{fragment(0, name[i:], "\"dinner\"}")}}, "tool_calls") + "data: [DONE]\n\n"
				w := httptest.NewRecorder()
				r := reply{w: w, stream: true}
				r.consume(strings.NewReader(raw), q, map[string]bool{name: true})
				got := strings.Contains(w.Body.String(), name)
				want := q == "Broadcast dinner" || q == "Please announce dinner"
				if got != want || want && !strings.Contains(w.Body.String(), "[DONE]") {
					t.Fatalf("%q %d %s", q, i, w.Body.String())
				}
			}
		}
	}
}
func TestBadBatches(t *testing.T) {
	n := "assist_satellite__broadcast"
	for _, calls := range [][]obj{{fragment(0, "get_weather_forecast", "{}"), fragment(1, n, `{"message":"hi"}`)}, {fragment(0, n, "{")}, {fragment(0, "other", "{}")}} {
		w := httptest.NewRecorder()
		r := reply{w: w, stream: true}
		r.consume(strings.NewReader(chunk(obj{"tool_calls": calls}, "tool_calls")), "Broadcast hi", map[string]bool{n: true, "get_weather_forecast": true})
		if strings.Contains(w.Body.String(), "tool_calls") {
			t.Fatal(w.Body.String())
		}
	}
}
func TestHTTP(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), "17x23") {
			io.WriteString(w, `{"choices":[{"message":{"content":"391"},"finish_reason":"stop"}]}`)
			return
		}
		if strings.Contains(string(b), "no result could be verified") {
			io.WriteString(w, `{"choices":[{"message":{"content":"model-generated failure"},"finish_reason":"stop"}]}`)
			return
		}
		if strings.Contains(string(b), "other model") {
			io.WriteString(w, "unchanged")
			return
		}
		if strings.Contains(string(b), "the weather") {
			io.WriteString(w, `{"choices":[{"message":{"tool_calls":[{"id":"x","type":"function","function":{"name":"get_weather_forecast","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`)
			return
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"search_web{query:secret}"},"finish_reason":"stop"}]}`)
	}))
	defer s.Close()
	u, _ := url.Parse(s.URL)
	for q, want := range map[string]string{"17x23": "391", "What is the weather?": "get_weather_forecast", "lookup": "model-generated failure", "other model": "unchanged"} {
		sys := "[ha-voice-guard]"
		if q == "other model" {
			sys = q
		}
		data, _ := json.Marshal(obj{"messages": []obj{{"role": "system", "content": sys}, {"role": "user", "content": q}}, "tools": []obj{{"function": obj{"name": "get_weather_forecast"}}}})
		w := httptest.NewRecorder()
		handler(u).ServeHTTP(w, httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(string(data))))
		if !strings.Contains(w.Body.String(), want) || strings.Contains(w.Body.String(), "secret") {
			t.Fatal(q, w.Body.String())
		}
	}
}
