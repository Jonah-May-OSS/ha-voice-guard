package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

const climateFixture = "- names: Upstairs\n  domain: climate\n  areas: Hallway\n"

func targetRequest(q string) obj {
	return obj{"messages": []any{obj{"role": "system", "content": lightFixture + climateFixture}, obj{"role": "assistant", "content": "# Contextual information to assist with the following user request."}, obj{"role": "user", "content": q}}}
}
func TestCompactTargets(t *testing.T) {
	for _, tc := range []struct {
		q, name, key, target, field string
		n                           int
	}{
		{"Dim the kitchen light to twenty percent.", "light__HassLightSet", "name", "Kitchen Light", "brightness", 20},
		{"Set the lights in the kitchen to 50%.", "light__HassLightSet", "area", "Kitchen", "brightness", 50},
		{"Set the Upstairs thermostat to 71 degrees.", "climate__HassClimateSetTemperature", "name", "Upstairs", "temperature", 71},
		{"What temperature is the Upstairs thermostat set to?", "homeassistant__GetLiveContext", "name", "Upstairs", "", 0},
		{"How much time is left on my timer?", "intent__HassTimerStatus", "", "", "", 0},
	} {
		r := targetRequest(tc.q)
		c, msg := hintDevice(r, tc.q, map[string]bool{tc.name: true})
		if c == nil || msg != "" || c.key != tc.key || c.target != tc.target || c.value != tc.n {
			t.Fatal(tc.q, c, msg)
		}
		f := obj{"name": tc.name}
		args := obj{}
		if tc.key != "" {
			args[tc.key] = tc.target
		}
		if tc.field != "" {
			args[tc.field] = float64(tc.n)
		}
		if !c.validate(f, args) {
			t.Fatal(tc.q)
		}
		if tc.field == "brightness" && !strings.Contains(str(f["arguments"]), `"domain":["light"]`) {
			t.Fatal(args)
		}
		if tc.field != "" {
			args[tc.field] = float64(tc.n + 1)
			if c.validate(f, args) {
				t.Fatal("wrong value")
			}
			args[tc.field] = float64(tc.n)
		}
		if tc.key != "" {
			args[tc.key] = "another device"
			if c.validate(f, args) {
				t.Fatal("wrong target")
			}
			args[tc.key] = tc.target
		}
		args["floor"] = "Downstairs"
		if c.validate(f, args) {
			t.Fatal("extra selector")
		}
	}
}
func TestTargetBoundaries(t *testing.T) {
	const tool = "light__HassLightSet"
	offered := map[string]bool{tool: true}
	q := "Set the kitchen light to 20%."
	for _, input := range []string{"Don't " + q, "I almost set the kitchen light to 20%.", q + " Then turn everything off.", "Tell me a joke.", "Set a timer for one minute."} {
		if c, msg := hintDevice(targetRequest(input), input, offered); c != nil || msg != "" {
			t.Fatal(input)
		}
	}
	r := targetRequest(q)
	if c, _ := hintDevice(r, q, nil); c != nil {
		t.Fatal("tool unavailable")
	}
	r["tool_choice"] = "none"
	if c, _ := hintDevice(r, q, offered); c != nil {
		t.Fatal("disabled")
	}
	delete(r, "tool_choice")
	msgs := list(r["messages"])
	dict(msgs[0])["content"] = lightFixture + "- names: Kitchen Lamp\n  domain: light\n  areas: Hall\n"
	if c, msg := hintDevice(r, q, offered); c != nil || msg == "" {
		t.Fatal("ambiguous")
	}
	r["messages"] = append(msgs, obj{"role": "tool"})
	if c, msg := hintDevice(r, q, offered); c != nil || msg != "" {
		t.Fatal("tool result")
	}
}
func TestRejectWrongLightStream(t *testing.T) {
	const tool = "light__HassLightSet"
	q := "Dim the kitchen light to twenty percent."
	offered := map[string]bool{tool: true}
	c, _ := hintDevice(targetRequest(q), q, offered)
	wrong := fragment(0, tool, `{"name":"Counter Light","brightness":20}`)
	w := httptest.NewRecorder()
	r := reply{w: w, stream: true, target: c}
	if r.consume(strings.NewReader(chunk(obj{"tool_calls": []obj{wrong}}, "tool_calls")), q, offered) == "" || w.Body.Len() != 0 {
		t.Fatal(w.Body.String())
	}
}

func TestThermostatWithoutName(t *testing.T) {
	for _, q := range []string{"Set the thermostat to seventy two degrees.", "Set my thermostat to 70 degrees.", "Set thermostat to 72."} {
		if c, msg := hintDevice(targetRequest(q), q, map[string]bool{"climate__HassClimateSetTemperature": true}); c != nil || msg != "" {
			t.Fatal(q, c, msg)
		}
	}
}
