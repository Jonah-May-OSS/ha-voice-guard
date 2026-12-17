package main

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

// Only an explicit all/every target can select CancelAllTimers. Leave
// ambiguous selectors for a clarification instead of guessing a target.
var timerControl = regexp.MustCompile(`^(?:(?:can|could|would|will) you )?(?:please )?(cancel|stop|pause|resume|unpause) (all (?:my |the )?timers|every timer|(?:my |the )?(?:([a-z]+) )?timer)(?:,? please)?$`)
var timerSelector = regexp.MustCompile(`^(?:(?:can|could|would|will) you )?(?:please )?(cancel|stop|pause|resume|unpause) (?:my |the )?timer (?:(?:called|named) ([a-z]+)|in (?:the )?([a-z -]+?))(?:,? please)?$`)
var areaLine = regexp.MustCompile(`(?m)^  areas: ([^\n]+)$`)
var timerDuration = regexp.MustCompile(`^(?:(?:can|could|would|will) you )?(?:please )?(cancel|stop|pause|resume|unpause) (?:my |the )?([1-9][0-9]{0,3}) (second|minute|hour)s? timer(?:,? please)?$`)
var timerAmbiguous = regexp.MustCompile(`^(?:(?:can|could|would|will) you )?(?:please )?(?:cancel|stop|pause|resume|unpause|delete|clear|dismiss|remove|end) .*\btimers?\b`)
var timerReserved = regexp.MustCompile(`^(?:a|an|the|my|your|our|any|all|every|both|each|other|another|last|first|second|next|previous|remaining|current|active|paused|running|that|this|one|two|three|four|five|six|seven|eight|nine|ten|minute|hour|and|or|no|not|never|only|everybody|please|timer)$`)

func resolveTimer(req obj, q string, offered map[string]bool) (obj, string) {
	if !strings.Contains(strings.ToLower(q), "timer") {
		return nil, ""
	}
	msgs := list(req["messages"])
	if len(msgs) < 2 || dict(msgs[0])["role"] != "system" || dict(msgs[len(msgs)-1])["role"] != "user" || !strings.Contains(str(dict(msgs[0])["content"]), inventoryHeader) {
		return nil, ""
	}
	if c := req["tool_choice"]; c != nil && c != "auto" {
		return nil, ""
	}
	if pair := splitAt.Split(q, 2); len(pair) == 2 {
		if g := group(pair[0]); g != "" && g != "banter" {
			q = pair[1]
		}
	}
	text := norm(q)
	m := timerControl.FindStringSubmatch(text)
	args := obj{}
	if m == nil {
		if sel := timerSelector.FindStringSubmatch(text); sel != nil {
			if sel[2] != "" {
				m = []string{text, sel[1], "", sel[2]}
			} else {
				_, inventory, _ := strings.Cut(str(dict(msgs[0])["content"]), inventoryHeader)
				for _, line := range areaLine.FindAllStringSubmatch(inventory, -1) {
					if norm(line[1]) == sel[3] {
						args["area"] = line[1]
						m = []string{text, sel[1], "", ""}
						break
					}
				}
			}
		}
	}
	if m == nil {
		m = timerDuration.FindStringSubmatch(numbers(strings.ReplaceAll(text, "-", " ")))
		if m == nil {
			if timerAmbiguous.MatchString(text) && !allTimers.MatchString(text) {
				return nil, "Ask for a single timer name or starting duration."
			}
			return nil, ""
		}
		n, _ := strconv.Atoi(m[2])
		args["start_"+m[3]+"s"] = n
	}
	tool := "intent__HassCancelTimer"
	switch m[1] {
	case "pause":
		tool = "intent__HassPauseTimer"
	case "resume", "unpause":
		tool = "intent__HassUnpauseTimer"
	}
	if strings.HasPrefix(m[2], "all ") || m[2] == "every timer" {
		if tool != "intent__HassCancelTimer" {
			return nil, "Ask which timer to select."
		}
		tool = "intent__HassCancelAllTimers"
	} else if len(args) == 0 && m[3] != "" {
		if timerReserved.MatchString(m[3]) {
			return nil, "Ask which timer to select."
		}
		args["name"] = m[3]
	}
	if !allowed(tool, q, offered) {
		return nil, "Explain that timer control is unavailable on this device."
	}
	return proposal(req, tool, args)
}

// Keep the static prefix cacheable. Only extend HA's injected context on
// explicit new timer requests, never the user's words or prior replies.
var timerStart = regexp.MustCompile(`^(?:(?:can|could|would|will) you )?(?:please )?(?:set|start|create) (?:[a-z0-9-]+ ){0,8}timer\b`)

const timerHint = "\nWhen starting timers: pass just the nonzero duration units spoken. Include name only for an explicitly named timer. Never use the duration as its name."

func hintTimer(msgs []any, q string, offered map[string]bool) {
	if len(msgs) < 3 || !offered["intent__HassStartTimer"] || !strings.Contains(str(dict(msgs[0])["content"]), inventoryHeader) || !timerStart.MatchString(norm(q)) {
		return
	}
	ctx := dict(msgs[len(msgs)-2])
	text := str(ctx["content"])
	if ctx["role"] == "assistant" && strings.HasPrefix(text, "# Contextual information to assist with the following user request.") && !strings.HasSuffix(text, timerHint) {
		ctx["content"] = text + timerHint
	}
}

// Only a complete, single-unit request without a name qualifies. Keep the
// model's duration if it is equivalent, even when expressed in other units.
var simpleTimer = regexp.MustCompile(`^(?:(?:can|could|would|will) you )?(?:please )?(?:set|start|create) (?:a )?timer for ([1-9][0-9]{0,3}) (second|minute|hour)s?(?: please)?$`)

func validateUnnamedTimer(q string, f, args obj) bool {
	m := simpleTimer.FindStringSubmatch(numbers(norm(q)))
	if m == nil {
		return true
	}
	if args == nil {
		return false
	}
	units := map[string]int{"seconds": 1, "minutes": 60, "hours": 3600}
	n, _ := strconv.Atoi(m[1])
	total := 0
	for key, v := range args {
		if key == "name" {
			continue
		}
		value, ok := v.(float64)
		if !ok || units[key] == 0 || value < 0 || value > 35996400 || value != float64(int(value)) {
			return false
		}
		total += int(value) * units[key]
	}
	if total != n*units[m[2]+"s"] {
		return false
	}
	delete(args, "name")
	for k, v := range args {
		if v == float64(0) {
			delete(args, k)
		}
	}
	b, err := json.Marshal(args)
	if err != nil {
		return false
	}
	f["arguments"] = string(b)
	return true
}
