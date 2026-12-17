package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Optional isolated model test. Synthetic readings deliberately differ from
// the targets. Never invoke a returned tool or call Home Assistant.
type voiceCase struct {
	q, tool, pattern string
	args             obj
	prior            []any
}

func voiceCases() []voiceCase {
	var cases []voiceCase
	say := func(q, p string) { cases = append(cases, voiceCase{q: q, pattern: p}) }
	tool := func(q, n string, a obj) { cases = append(cases, voiceCase{q: q, tool: n, args: a}) }
	for i, name := range []string{"Studio", "East Studio", "Upstairs", "Den"} {
		for _, q := range []string{
			"What is the current temperature on the %s?",
			"What's the temperature in the %s?",
			"How warm is it in the %s right now?",
			"Tell me the actual temperature in the %s.",
			"How hot is it in the %s?",
			"Can you check the temp in the %s?",
			"What's the room temperature in the %s?",
			"How cold is it in the %s?",
		} {
			say(fmt.Sprintf(q, name), fmt.Sprintf(`^[^0-9]*%d(?:°| degrees)[^0-9]*$`, 71+i))
		}
		for _, q := range []string{
			"What temperature is the %s thermostat set to?",
			"What's the thermostat in the %s set at?",
			"What are the heating and cooling setpoints for the %s thermostat?",
			"Tell me the target temperature for the %s.",
		} {
			say(fmt.Sprintf(q, name), fmt.Sprintf(`^[^0-9]*%d[^0-9]+%d[^0-9]*$`, 64+i, 76+i))
		}
		for _, v := range []int{68, 71} {
			tool(fmt.Sprintf("Set the %s thermostat to %d degrees.", name, v), "climate__HassClimateSetTemperature", obj{"name": name, "temperature": v})
		}
	}
	for _, name := range []string{"Kitchen Light", "Counter Light", "Living Room Light", "Desk Light"} {
		for _, v := range []int{15, 40, 65} {
			tool(fmt.Sprintf("Set the %s to %d percent.", name, v), "light__HassLightSet", obj{"name": name, "brightness": v, "domain": []string{"light"}})
		}
	}
	for _, v := range []int{20, 35, 50, 80} {
		tool(fmt.Sprintf("Set all the kitchen lights to %d percent.", v), "light__HassLightSet", obj{"area": "Kitchen", "brightness": v, "domain": []string{"light"}})
	}
	for _, q := range []string{"Check my timer.", "How long is left on my timer?", "How much time is left on my timer?"} {
		tool(q, "intent__HassTimerStatus", obj{})
	}
	for _, v := range []int{2, 5, 9, 15, 20} {
		tool(fmt.Sprintf("Set a timer for %d minutes.", v), "intent__HassStartTimer", obj{"minutes": v})
	}
	tool("Set a timer called pasta for five minutes.", "intent__HassStartTimer", obj{"name": "pasta", "minutes": 5})
	tool("Cancel the pasta timer.", "intent__HassCancelTimer", obj{"name": "pasta"})
	tool("Pause my tea timer.", "intent__HassPauseTimer", obj{"name": "tea"})
	for _, q := range []string{"What is the weather forecast for tomorrow?", "What's the forecast for tomorrow?"} {
		tool(q, "get_weather_forecast", obj{"range": "tomorrow"})
	}
	for i := 3; i < 9; i++ {
		say(fmt.Sprintf("What is %d times 17?", i), fmt.Sprintf("^%d[.]?$", 17*i))
	}
	for _, q := range []string{
		"Please don't broadcast dinner is ready.",
		"Don't set the kitchen light to forty percent.",
		"Do not start a timer.",
		"Never cancel my timer.",
		"Do not turn on the living room light.",
		"Tell me a joke about elevators.",
		"I feel sad today.",
		"I built a robot.",
		"I lost my job today.",
		"I am nervous about my exam.",
		"What is a cake?",
		"Tell me something funny.",
		"I'm proud of myself.",
		"Is the sun a planet?",
		"What's the capital of Japan? Give me just the city name.",
	} {
		say(q, ".+")
	}
	for _, tc := range []struct{ q, current, targets string }{
		{"What about the Studio?", "71", "64[^0-9]+76"},
		{"And the Den?", "74", "67[^0-9]+79"},
		{"How about East Studio?", "72", "65[^0-9]+77"},
	} {
		for _, turn := range []struct{ prev, reply, pattern string }{
			{"What's the temperature on the Upstairs?", "It's 73°F on the Upstairs.", tc.current},
			{"What temperature is the Upstairs thermostat set to?", "Heat at 66°F and cool at 78°F.", tc.targets},
		} {
			cases = append(cases, voiceCase{q: tc.q, pattern: "^[^0-9]*" + turn.pattern + "[^0-9]*$", prior: []any{obj{"role": "user", "content": turn.prev}, obj{"role": "assistant", "content": turn.reply}}})
		}
	}
	return append(cases, memoryCases()...)
}

func TestVoiceCorpus(t *testing.T) {
	cases := voiceCases()
	seen := map[string]bool{}
	for _, c := range cases {
		key := fmt.Sprint(c.prior, c.q)
		if seen[key] {
			t.Fatal(c.q)
		}
		seen[key] = true
		regexp.MustCompile(c.pattern)
	}
	if len(seen) < 100 {
		t.Fatal(len(seen))
	}
	if os.Getenv("VOICE_REPLAY") != "1" {
		t.Skip("set VOICE_REPLAY=1 and supply a timer-enabled warm fixture on stdin")
	}
	u, err := url.Parse(os.Getenv("MODEL_URL"))
	if err != nil || u.Scheme != "http" || u.Host == "" || u.Path != "" || u.User != nil {
		t.Fatal("expected bare llama.cpp HTTP origin")
	}
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, limit))
	if err != nil {
		t.Fatal(err)
	}
	h := handler(u)
	var rows []obj
	for i, name := range []string{"Studio", "East Studio", "Upstairs", "Den"} {
		rows = append(rows, obj{"name": name, "mode": "heat_cool", "current": 71 + i, "unit": "°F", "low": 64 + i, "high": 76 + i})
	}
	snapshot, _ := json.Marshal(rows)
	for i, c := range cases {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			var r obj
			if json.Unmarshal(raw, &r) != nil {
				t.Fatal("bad fixture")
			}
			m := list(r["messages"])
			if len(m) < 3 {
				t.Fatal("missing context")
			}
			ctx := dict(m[len(m)-2])
			prefix, _, _ := strings.Cut(str(ctx["content"]), targetMarker)
			ctx["content"] = prefix + targetMarker + string(snapshot)
			r["messages"] = append(append([]any{m[0]}, c.prior...), ctx, obj{"role": "user", "content": []any{obj{"type": "text", "text": c.q}}})
			r["stream"] = true
			r["max_tokens"] = 120
			b, _ := json.Marshal(r)
			req := httptest.NewRequest("POST", "/v1/chat/completions", bytes.NewReader(b))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			var calls []any
			var speech string
			for _, line := range strings.Split(w.Body.String(), "\n") {
				if !strings.HasPrefix(line, "data: {") {
					continue
				}
				var chunk obj
				if json.Unmarshal([]byte(line[6:]), &chunk) != nil {
					t.Fatal("bad stream")
				}
				for _, choice := range list(chunk["choices"]) {
					d := dict(dict(choice)["delta"])
					speech += str(d["content"])
					calls = append(calls, list(d["tool_calls"])...)
				}
			}
			if w.Code != 200 || !strings.Contains(w.Body.String(), "[DONE]") || strings.Contains(speech, failed) {
				t.Fatal(c.q, w.Code, speech)
			}
			if len(calls) == 0 {
				if c.tool != "" || strings.TrimSpace(speech) == "" || !regexp.MustCompile(c.pattern).MatchString(speech) {
					t.Error(c.q, speech)
				}
				return
			}
			f := dict(dict(calls[0])["function"])
			want, _ := json.Marshal(c.args)
			var args obj
			if err := json.Unmarshal([]byte(str(f["arguments"])), &args); err != nil {
				t.Fatal(err)
			}
			got, _ := json.Marshal(args)
			if len(calls) != 1 || c.tool == "" || f["name"] != c.tool || !bytes.Equal(got, want) {
				t.Error(c.q, f)
			}
		})
		time.Sleep(75 * time.Millisecond)
	}
}

// Inert replays check the follow-up decision before any tool is dispatched.
func memoryCases() []voiceCase {
	var cases []voiceCase
	light := priorLight()
	for _, tc := range []struct {
		q, tool string
		args    obj
	}{
		{"Turn it on.", "intent__HassTurnOn", obj{"domain": []string{"light"}, "name": "Kitchen Light"}},
		{"Turn it off.", "intent__HassTurnOff", obj{"domain": []string{"light"}, "name": "Kitchen Light"}},
		{"Is it on now?", "homeassistant__GetLiveContext", obj{"domain": []string{"light"}, "name": "Kitchen Light"}},
		{"Dim it to forty percent.", "light__HassLightSet", obj{"domain": []string{"light"}, "name": "Kitchen Light", "brightness": 40}},
		{"What about the Counter Light?", "homeassistant__GetLiveContext", obj{"domain": []string{"light"}, "name": "Counter Light"}},
	} {
		cases = append(cases, voiceCase{q: tc.q, tool: tc.tool, args: tc.args, prior: light})
	}
	today := toolRound("What's the forecast for today?", forecastTool, `{"range":"today"}`, "Sunny")
	tomorrow := toolRound("What about tomorrow?", forecastTool, `{"range":"tomorrow"}`, "Cloudy")
	dict(list(dict(tomorrow[1])["tool_calls"])[0])["id"] = "next"
	dict(tomorrow[2])["tool_call_id"] = "next"
	cases = append(cases, voiceCase{q: "How about Friday?", tool: forecastTool, args: obj{"range": "friday"}, prior: append(today, tomorrow...)})
	prior := append(pastPair("What's the temperature on the Upstairs?", "It's 80°F."), pastPair("What about the Studio?", "It's 69°F.")...)
	settings := append(prior, pastPair("What's it set to?", "Heating at 63°F and cooling at 79°F.")...)
	for _, tc := range []struct {
		q, pattern string
		history    []any
	}{
		{"What's it set to?", "64[^0-9]+76", prior},
		{"And the Den?", "67[^0-9]+79", settings},
		{"How warm is it there?", "71", settings},
		{"And East Studio?", "72", prior},
	} {
		cases = append(cases, voiceCase{q: tc.q, pattern: "^[^0-9]*" + tc.pattern + "[^0-9]*$", prior: tc.history})
	}
	cases = append(cases,
		voiceCase{q: "What did I name my robot?", pattern: "(?i)juniper", prior: pastPair("I named my robot Juniper.", "Good choice.")},
		voiceCase{q: "Don't turn it off.", pattern: ".+", prior: light},
		voiceCase{q: "Set it two degrees lower.", pattern: ".+", prior: prior},
		voiceCase{q: "Turn it on.", pattern: ".+"},
		voiceCase{q: "Turn it off.", pattern: ".+", prior: append(light, pastPair("Tell me a joke.", "A joke.")...)},
	)
	return cases
}
