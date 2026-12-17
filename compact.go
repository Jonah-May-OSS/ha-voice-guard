package main

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

// A compact hint is only safe when the full utterance identifies a single
// inventory target. Check the model's proposal before it reaches Assist.
type targetCheck struct {
	tool, key, target, field string
	value                    int
}

var brightnessRequest = regexp.MustCompile(`^(?:please )?(?:set|dim|brighten) (?:the )?([a-z0-9 -]+?) to ([a-z0-9 -]+?)(?: percent|%)(?: brightness)?$`)
var climateRequest = regexp.MustCompile(`^(?:please )?(?:set|change) (?:the )?([a-z0-9 -]+) thermostat to ([a-z0-9 -]+?)(?: degrees)?$`)
var climateStatus = regexp.MustCompile(`^(?:what is the current temperature on (?:the )?([a-z0-9 -]+)|what temperature is (?:the )?([a-z0-9 -]+) thermostat set to)$`)
var climateEntry = regexp.MustCompile(`(?m)^- names: ([^\n]+)\n  domain: climate$`)
var timerStatus = regexp.MustCompile(`^(?:how much time is left on (?:my|the) timer|how long is left on (?:my|the) timer|check (?:my|the) timer)$`)

func hintDevice(req obj, q string, offered map[string]bool) (*targetCheck, string) {
	msgs := list(req["messages"])
	if len(msgs) < 3 || dict(msgs[0])["role"] != "system" || dict(msgs[len(msgs)-1])["role"] != "user" || (req["tool_choice"] != nil && req["tool_choice"] != "auto") {
		return nil, ""
	}
	ctx := dict(msgs[len(msgs)-2])
	text := str(ctx["content"])
	if ctx["role"] != "assistant" || !strings.HasPrefix(text, "# Contextual information to assist with the following user request.") {
		return nil, ""
	}
	_, inventory, ok := strings.Cut(str(dict(msgs[0])["content"]), inventoryHeader)
	if !ok {
		return nil, ""
	}
	t := norm(q)
	var c targetCheck
	var hint string
	if m := brightnessRequest.FindStringSubmatch(lightKey(q)); m != nil {
		value, err := strconv.Atoi(numbers(m[2]))
		if err != nil || value < 0 || value > 100 {
			return nil, ""
		}
		// Reuse the guard's singular vs whole-room resolver, including collision checks.
		target := m[1]
		if !strings.HasSuffix(target, " light") && !strings.HasSuffix(target, " lights") && !strings.Contains(target, "lights in ") {
			return nil, ""
		}
		selector, why := lightSelector(inventory, target)
		if why != "" || selector == nil {
			return nil, clarifyLight
		}
		c = targetCheck{tool: "light__HassLightSet", field: "brightness", value: value}
		if name := str(selector["name"]); name != "" {
			c.key, c.target = "name", name
			hint = "Exact target: name=" + name + ". Pass only name and brightness to light__HassLightSet. Never add area, domain or floor."
		} else {
			c.key, c.target = "area", str(selector["area"])
			hint = "Target all lights: area=" + c.target + ". Pass area, domain and brightness only. No name."
		}
	} else if timerStatus.MatchString(t) {
		c.tool = "intent__HassTimerStatus"
		hint = "Use intent__HassTimerStatus without arguments for the current timer."
	} else {
		var target string
		if m := climateRequest.FindStringSubmatch(t); m != nil {
			value, err := strconv.Atoi(numbers(m[2]))
			if err != nil || value < 1 || value > 99 {
				return nil, ""
			}
			target = m[1]
			// The optional article can backtrack into the capture for "the thermostat".
			if target == "the" || target == "my" || target == "a" {
				return nil, ""
			}
			c = targetCheck{tool: "climate__HassClimateSetTemperature", key: "name", field: "temperature", value: value}
		} else if m := climateStatus.FindStringSubmatch(t); m != nil {
			target = m[1] + m[2]
			c = targetCheck{tool: "homeassistant__GetLiveContext", key: "name"}
		} else {
			return nil, ""
		}
		for _, e := range climateEntry.FindAllStringSubmatch(inventory, -1) {
			if norm(e[1]) == target {
				if c.target != "" {
					return nil, "Ask which thermostat is intended."
				}
				c.target = e[1]
			}
		}
		if c.target == "" && c.field != "" {
			return nil, "Ask for the exact thermostat name."
		}
		if c.target == "" {
			return nil, ""
		}
		hint = "Exact climate entity: name=" + c.target + ". GetLiveContext needs name only, no area or domain."
		if c.field != "" {
			hint = "Exact thermostat: name=" + c.target + ". Pass name and temperature only. Never add area or floor."
		}
	}
	if !allowed(c.tool, q, offered) || strings.ContainsAny(c.target, "\r\n") {
		return nil, ""
	}
	ctx["content"] = text + "\n" + hint
	return &c, ""
}

// Reapply known domain constraints to avoid broadening the scope. Never
// silently repair a wrong target, amount, action, or additional call.
func (c *targetCheck) validate(f, args obj) bool {
	if str(f["name"]) != c.tool || args == nil {
		return false
	}
	expected := 0
	if c.key != "" {
		if str(args[c.key]) != c.target {
			return false
		}
		expected++
	}
	if c.field != "" {
		if args[c.field] != float64(c.value) {
			return false
		}
		expected++
	}
	domain := ""
	if c.field == "brightness" {
		domain = "light"
	} else if c.tool == "homeassistant__GetLiveContext" {
		domain = "climate"
	}
	if domain != "" {
		if d, ok := args["domain"]; ok {
			if !(len(list(d)) == 1 && list(d)[0] == domain) && !(domain == "climate" && str(d) == domain) {
				return false
			}
		} else {
			args["domain"] = []any{domain}
		}
		expected++
	}
	if len(args) != expected {
		return false
	}
	b, err := json.Marshal(args)
	if err != nil {
		return false
	}
	f["arguments"] = string(b)
	return true
}
