package main

import (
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
	history := msgs[:len(msgs)-2]
	for depth := 0; depth < memoryDepth; depth++ {
		p, ok := previousLookup(history)
		if !ok || p.tool != forecastTool || len(p.args) != 1 {
			return false
		}
		text := norm(p.question)
		if m := forecastRequest.FindStringSubmatch(text); m != nil {
			return p.args["range"] == m[1]
		}
		m := forecastFollowup.FindStringSubmatch(text)
		if m == nil || p.args["range"] != m[1] {
			return false
		}
		history = history[:len(history)-4]
	}
	return false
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
