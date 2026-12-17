package main

import "testing"

func TestForecastRead(t *testing.T) {
	for _, tc := range []struct{ q, want string }{
		{"What's the weather like today?", "today"},
		{"What is the weather forecast for tomorrow?", "tomorrow"},
		{"Show me the local forecast for Monday.", "monday"},
		{"Show me the forecast for Friday.", ""},
		{"What is the weather in Tokyo tomorrow?", ""},
		{"What's the weather forecast tomorrow and turn on the kitchen light?", ""},
		{"Don't check the forecast for today.", ""},
		{"What about tomorrow?", ""},
	} {
		r := forecastFixture(tc.q)
		got, _ := resolveForecast(r, tc.q, map[string]bool{forecastTool: true})
		if tc.want == "" {
			if got != nil {
				t.Error(tc.q, got)
			}
			continue
		}
		if dict(got["function"])["arguments"] != `{"range":"`+tc.want+`"}` {
			t.Error(tc.q, got)
		}
		r["tool_choice"] = "none"
		if c, _ := resolveForecast(r, tc.q, map[string]bool{forecastTool: true}); c != nil {
			t.Fatal(c)
		}
	}
}
func forecastFixture(q string) obj {
	r := targetRequest(q)
	p := obj{"required": []any{"range"}, "properties": obj{"range": obj{"enum": []any{"today", "tomorrow", "monday"}}}}
	r["tools"] = []any{obj{"function": obj{"name": forecastTool, "parameters": p}}}
	return r
}
func TestForecastFollowup(t *testing.T) {
	for _, args := range []string{`{"range":"today"}`, `{"range":"today","location":"Tokyo"}`, `{"range":"monday"}`} {
		q := "What about tomorrow?"
		r := forecastFixture(q)
		m := list(r["messages"])
		r["messages"] = []any{m[0], obj{"role": "user", "content": "What's the forecast for today?"}, obj{"role": "assistant", "tool_calls": []any{obj{"id": "a", "function": obj{"name": forecastTool, "arguments": args}}}}, obj{"role": "tool", "tool_call_id": "a", "content": "Sunny"}, obj{"role": "assistant", "content": "Sunny today."}, m[1], m[2]}
		c, _ := resolveForecast(r, q, map[string]bool{forecastTool: true})
		if (c != nil) != (args == `{"range":"today"}`) {
			t.Error(args, c)
		}
	}
}
