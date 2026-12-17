package main

import (
	"encoding/json"
	"regexp"
	"strings"
)

const forecastTool = "get_weather_forecast"
const dayRange = `(today|tomorrow|monday|tuesday|wednesday|thursday|friday|saturday|sunday)`

var forecastRequest = regexp.MustCompile(`^(?:please )?(?:what is|what's|tell me|give me|check|show me) (?:the )?(?:local )?(?:weather forecast|forecast|weather like|weather) (?:for )?` + dayRange + `(?: please)?$`)
var forecastFollowup = regexp.MustCompile(`^(?:what about|how about|and) ` + dayRange + `$`)

// Only inherit a local forecast when the prior turn actually made that
// single lookup. Leave locations, units and other tools to the agent.
func priorForecast(msgs []any) bool {
	if len(msgs) < 7 {
		return false
	}
	prev, call, result, answer := dict(msgs[len(msgs)-6]), dict(msgs[len(msgs)-5]), dict(msgs[len(msgs)-4]), dict(msgs[len(msgs)-3])
	if prev["role"] != "user" || call["role"] != "assistant" || result["role"] != "tool" || answer["role"] != "assistant" || len(list(answer["tool_calls"])) != 0 || messageText(answer["content"]) == "" {
		return false
	}
	m := forecastRequest.FindStringSubmatch(norm(messageText(prev["content"])))
	calls := list(call["tool_calls"])
	if m == nil || len(calls) != 1 {
		return false
	}
	c := dict(calls[0])
	f := dict(c["function"])
	var args obj
	return str(c["id"]) != "" && c["id"] == result["tool_call_id"] && f["name"] == forecastTool && json.Unmarshal([]byte(str(f["arguments"])), &args) == nil && len(args) == 1 && args["range"] == m[1]
}

func resolveForecast(req obj, q string, offered map[string]bool) (obj, string) {
	msgs := list(req["messages"])
	if len(msgs) < 3 || dict(msgs[len(msgs)-1])["role"] != "user" || !strings.Contains(str(dict(msgs[0])["content"]), inventoryHeader) || !allowed(forecastTool, q, offered) || (req["tool_choice"] != nil && req["tool_choice"] != "auto") {
		return nil, ""
	}
	t := norm(q)
	m := forecastRequest.FindStringSubmatch(t)
	if m == nil {
		m = forecastFollowup.FindStringSubmatch(t)
		if m == nil || !priorForecast(msgs) {
			return nil, ""
		}
	}
	for _, tool := range list(req["tools"]) {
		f := dict(dict(tool)["function"])
		if f["name"] != forecastTool {
			continue
		}
		params := dict(f["parameters"])
		required := list(params["required"])
		if len(required) != 1 || required[0] != "range" {
			return nil, ""
		}
		for _, day := range list(dict(dict(params["properties"])["range"])["enum"]) {
			if day == m[1] {
				return proposal(req, forecastTool, obj{"range": day})
			}
		}
	}
	return nil, ""
}
