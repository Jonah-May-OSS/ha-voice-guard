package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strings"
)

const inventoryHeader = "Static Context: An overview of the areas and the devices in this smart home:"
const clarifyLight = "Ask the user to specify a unique light or room."

var (
	lightPower  = regexp.MustCompile(`^(?:please )?turn (on|off) (?:the )?([a-z0-9 -]+)$`)
	lightStatus = regexp.MustCompile(`^(?:please )?(?:is (?:the )?([a-z0-9 -]+?) (?:on|off)(?:\? do not change anything)?|check (?:the )?([a-z0-9 -]+?)(?:, please)?)$`)
	roomLights  = regexp.MustCompile(`^(?:all (?:the )?)?(?:lights in (?:the )?([a-z0-9 -]+)|([a-z0-9 -]+) lights)$`)
	lampWord    = regexp.MustCompile(`\blamp(s?)\b`)
	lightEntry  = regexp.MustCompile(`(?m)^- names: ([^\n]+)\n  domain: light(?:\n  areas: ([^\n]+))?$`)
)

func lightKey(s string) string {
	return lampWord.ReplaceAllString(norm(s), "light$1")
}

// Resolve only a fresh user turn. A tool result must go back to the model.
func resolveLight(req obj, q string, offered map[string]bool) (obj, string) {
	msgs := list(req["messages"])
	if len(msgs) < 2 || dict(msgs[0])["role"] != "system" || dict(msgs[len(msgs)-1])["role"] != "user" {
		return nil, ""
	}
	if choice := req["tool_choice"]; choice != nil && choice != "auto" {
		return nil, ""
	}
	text := lightKey(q)
	tool, target := "homeassistant__GetLiveContext", ""
	if m := lightPower.FindStringSubmatch(text); m != nil {
		tool = "intent__HassTurnOn"
		if m[1] == "off" {
			tool = "intent__HassTurnOff"
		}
		target = m[2]
	} else if m := lightStatus.FindStringSubmatch(text); m != nil {
		target = m[1] + m[2]
	} else {
		return nil, ""
	}
	if !allowed(tool, q, offered) {
		return nil, ""
	}
	_, inventory, ok := strings.Cut(str(dict(msgs[0])["content"]), inventoryHeader)
	if !ok {
		return nil, ""
	}
	args, why := lightSelector(inventory, target)
	if args == nil {
		return nil, why
	}
	return proposal(req, tool, args)
}
func lightSelector(inventory, target string) (obj, string) {
	area := ""
	if m := roomLights.FindStringSubmatch(target); m != nil {
		area = m[1] + m[2]
	}
	var names []string
	areas := map[string]bool{}
	for _, e := range lightEntry.FindAllStringSubmatch(inventory, -1) {
		if lightKey(e[1]) == target {
			names = append(names, e[1])
		}
		if area != "" && norm(e[2]) == area {
			areas[e[2]] = true
		}
	}
	args := obj{"domain": []string{"light"}}
	switch {
	case len(names) == 1 && len(areas) == 0:
		args["name"] = names[0]
	case len(names) == 0 && len(areas) == 1:
		for a := range areas {
			args["area"] = a
		}
	case len(names) > 0 || len(areas) > 0 || area != "" || strings.HasSuffix(target, " light"):
		return nil, clarifyLight
	default:
		return nil, ""
	}
	return args, ""
}
func proposal(req obj, tool string, args obj) (obj, string) {
	b, _ := json.Marshal(args)
	var id [12]byte
	if _, err := rand.Read(id[:]); err != nil {
		return nil, failed
	}
	call := obj{"type": "function", "id": "call_" + hex.EncodeToString(id[:]), "function": obj{"name": tool, "arguments": string(b)}}
	if req["stream"] == true {
		call["index"] = 0
	}
	return call, ""
}
