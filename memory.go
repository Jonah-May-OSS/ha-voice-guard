package main

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

// Only inspect the current HA request. Stop at a missing answer, new topic,
// incomplete call, or the end of the short conversation window.
const memoryDepth = 4

type pastLookup struct {
	question, tool, result string
	args                   obj
}

func previousLookup(history []any) (pastLookup, bool) {
	n := len(history)
	if n < 4 {
		return pastLookup{}, false
	}
	user, call, result, answer := dict(history[n-4]), dict(history[n-3]), dict(history[n-2]), dict(history[n-1])
	calls := list(call["tool_calls"])
	if user["role"] != "user" || call["role"] != "assistant" || len(calls) != 1 || result["role"] != "tool" || !answered(answer) {
		return pastLookup{}, false
	}
	c := dict(calls[0])
	f := dict(c["function"])
	p := pastLookup{question: messageText(user["content"]), tool: str(f["name"]), result: messageText(result["content"])}
	if str(c["id"]) == "" || c["id"] != result["tool_call_id"] || p.question == "" || p.result == "" || resultError.MatchString(p.result) || json.Unmarshal([]byte(str(f["arguments"])), &p.args) != nil || p.args == nil {
		return pastLookup{}, false
	}
	return p, true
}

func answered(m obj) bool {
	return m["role"] == "assistant" && len(list(m["tool_calls"])) == 0 && strings.TrimSpace(messageText(m["content"])) != ""
}

var sameTarget = regexp.MustCompile(`^(?:what(?:'s| is| temperature is) (?:it|that thermostat) set (?:to|at)|what are (?:its|the) (?:settings|set ?points))$`)
var sameReading = regexp.MustCompile(`^(?:how (?:warm|cold|hot) is it there|what(?:'s| is) the (?:current |actual )?temperature there)(?: right now)?$`)

// Track the subject and question independently. Never reuse an old number.
func climateReference(history []any, inventory, text string) (string, bool) {
	current := false
	subject := ""
	kindKnown := false
	for depth := 0; depth < memoryDepth; depth++ {
		text = strings.ReplaceAll(norm(text), "’", "'")
		if m := thermostatFollowup.FindStringSubmatch(text); m != nil {
			if !uniqueClimate(inventory, m[1]) {
				return "", false
			}
			if subject == "" {
				subject = m[1]
			}
		} else if sameReading.MatchString(text) || sameTarget.MatchString(text) {
			if !kindKnown {
				kindKnown = true
				current = sameReading.MatchString(text)
			}
		} else {
			return thermostatQuery(text)
		}
		n := len(history)
		if n < 2 || !answered(dict(history[n-1])) || dict(history[n-2])["role"] != "user" {
			return "", false
		}
		text = messageText(dict(history[n-2])["content"])
		history = history[:n-2]
		original, reading := thermostatQuery(text)
		if original != "" && !sameTarget.MatchString(strings.ReplaceAll(norm(text), "’", "'")) {
			if !uniqueClimate(inventory, original) {
				return "", false
			}
			if subject == "" {
				subject = original
			}
			if !kindKnown {
				current = reading
			}
			return subject, current
		}
	}
	return "", false
}

var lightPronoun = regexp.MustCompile(`^(?:(?:can|could|would) you )?(?:please )?(?:turn it (on|off)|turn (on|off) (?:it|that light)|(?:set|dim) it to ([a-z0-9 -]+?)(?:%| percent)|is it (on|off)(?: now)?)(?: please)?$`)
var relativeSetting = regexp.MustCompile(`^(?:please )?(?:(?:make|set) it [a-z0-9 -]+ degrees? (?:warmer|cooler|higher|lower)|(?:lower|raise) it (?:by )?[a-z0-9 -]+ degrees?)$`)
var lightResult = regexp.MustCompile(`(?m)^- names: ([^\n]+)\n  domain: light\n  state: (?:on|off|'on'|'off'|"on"|"off")$`)

func confirmedLight(p pastLookup, inventory string) string {
	if p.tool != "homeassistant__GetLiveContext" || len(p.args) != 2 || len(list(p.args["domain"])) != 1 || list(p.args["domain"])[0] != "light" {
		return ""
	}
	text := lightKey(p.question)
	target := ""
	if m := lightStatus.FindStringSubmatch(text); m != nil {
		target = m[1] + m[2]
	} else if m := thermostatFollowup.FindStringSubmatch(text); m != nil {
		target = m[1]
	} else {
		return ""
	}
	if !strings.HasSuffix(target, " light") {
		return ""
	}
	args, _ := lightSelector(inventory, target)
	name := str(args["name"])
	if name == "" || p.args["name"] != name {
		return ""
	}
	var data struct{ Result string }
	if json.Unmarshal([]byte(p.result), &data) != nil || strings.Count(data.Result, "- names: ") != 1 {
		return ""
	}
	match := lightResult.FindStringSubmatch(data.Result)
	if match == nil || match[1] != name {
		return ""
	}
	return name
}

func resolveReference(req obj, q string, offered map[string]bool) (obj, string) {
	msgs := list(req["messages"])
	n := len(msgs)
	if n < 3 || dict(msgs[n-1])["role"] != "user" || dict(msgs[0])["role"] != "system" || (req["tool_choice"] != nil && req["tool_choice"] != "auto") {
		return nil, ""
	}
	text := strings.ReplaceAll(norm(q), "’", "'")
	if neg := negativeTail.FindString(text); neg != "" && lightPronoun.MatchString(strings.TrimSpace(strings.TrimPrefix(text, neg))) {
		return nil, "Confirm that you will leave the device unchanged. Do not report any device state."
	}
	if relativeSetting.MatchString(text) {
		return nil, "Ask for the thermostat name and an absolute target temperature. Never infer a change from a room reading."
	}
	m := lightPronoun.FindStringSubmatch(text)
	follow := thermostatFollowup.FindStringSubmatch(lightKey(q))
	if m == nil && follow == nil {
		return nil, ""
	}
	_, inventory, ok := strings.Cut(str(dict(msgs[0])["content"]), inventoryHeader)
	if !ok {
		return nil, ""
	}
	ctx := dict(msgs[n-2])
	if ctx["role"] != "assistant" || !strings.HasPrefix(str(ctx["content"]), "# Contextual information to assist with the following user request.") {
		if m != nil {
			return nil, clarifyLight
		}
		return nil, ""
	}
	p, found := previousLookup(msgs[:n-2])
	name := confirmedLight(p, inventory)
	tool := "homeassistant__GetLiveContext"
	if m == nil {
		if !strings.HasSuffix(follow[1], " light") && !strings.HasSuffix(follow[1], " lights") {
			return nil, ""
		}
		if !found || name == "" {
			return nil, ""
		}
		args, why := lightSelector(inventory, follow[1])
		if why != "" || args == nil || !allowed(tool, q, offered) {
			return nil, clarifyLight
		}
		return proposal(req, tool, args)
	}
	if name == "" {
		return nil, "Ask which device the user means. Do not claim any action or device state."
	}
	args := obj{"name": name, "domain": []string{"light"}}
	switch m[1] + m[2] {
	case "on":
		tool = "intent__HassTurnOn"
	case "off":
		tool = "intent__HassTurnOff"
	}
	if m[3] != "" {
		value, err := strconv.Atoi(numbers(m[3]))
		if err != nil || value < 0 || value > 100 {
			return nil, "Ask for a brightness between zero and one hundred percent."
		}
		tool = "light__HassLightSet"
		args["brightness"] = value
	}
	if !allowed(tool, q, offered) {
		return nil, "Explain that the requested tool is unavailable."
	}
	return proposal(req, tool, args)
}
