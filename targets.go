package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

type thermostat struct {
	Name, Mode, Unit           string
	Low, High, Target, Current *float64
}

const targetMarker = "\nHA_TARGETS="

// Match only complete read requests. Never consume a command or a compound request.
const (
	readPrefix = `^(?:please )?(?:(?:can|could|would) you )?(?:what(?: is|'s| are| temperature is| temp is) |tell me |show me |check )(?:the |my )?`
	settings   = `(?:heating and cooling |heat and cool |heating |cooling |temperature )?(?:set ?points?|targets?|target temperature|temperature range|settings?)`
	location   = `(?:thermostat (?:in|on|for) (?:the )?)?([a-z0-9 -]+?)(?: thermostat)?`
)

var setpointQuestion = regexp.MustCompile(readPrefix + `(?:` + settings + ` (?:on|for|of|in) (?:the )?` + location + `|` + location + ` (?:set (?:to|at)|` + settings + `))(?: please)?$`)

var readingQuestion = regexp.MustCompile(
	readPrefix + `(?:current |actual |room )?temp(?:erature)? (?:in|on|at|for) (?:the )?` + location + `(?: right now| now)?$`)
var comfortQuestion = regexp.MustCompile(
	`^how (?:warm|cold|hot) is it (?:in|on) (?:the )?` + location + `(?: right now| now)?$`)

var thermostatFollowup = regexp.MustCompile(`^(?:what about|how about|and) (?:the )?([a-z0-9 -]+?)(?: thermostat)?$`)

func thermostatQuery(text string) (string, bool) {
	text = strings.ReplaceAll(norm(text), "’", "'")
	if m := setpointQuestion.FindStringSubmatch(text); m != nil {
		return m[1] + m[2], false
	}
	for _, pattern := range []*regexp.Regexp{readingQuestion, comfortQuestion} {
		if m := pattern.FindStringSubmatch(text); m != nil {
			return m[1], true
		}
	}
	return "", false
}

func uniqueClimate(inventory, name string) bool {
	count := 0
	for _, e := range climateEntry.FindAllStringSubmatch(inventory, -1) {
		if norm(e[1]) == name {
			count++
		}
	}
	return count == 1
}

// The HA agent appends a fresh template rendering just before the user turn.
// Remove it before inference so unrelated requests retain their cached prefix.
func targetReport(req obj, q string, offered map[string]bool) string {
	msgs := list(req["messages"])
	if len(msgs) < 3 || dict(msgs[len(msgs)-1])["role"] != "user" {
		return ""
	}
	ctx := dict(msgs[len(msgs)-2])
	prefix, data, ok := strings.Cut(str(ctx["content"]), targetMarker)
	if !ok || ctx["role"] != "assistant" || !strings.HasPrefix(prefix, "# Contextual information to assist with the following user request.") {
		return ""
	}
	// prepare may already have appended a timer hint after the JSON line.
	if line, tail, found := strings.Cut(data, "\n"); found {
		data = line
		prefix += "\n" + tail
	}
	ctx["content"] = prefix
	if !offered["homeassistant__GetLiveContext"] || (req["tool_choice"] != nil && req["tool_choice"] != "auto") {
		return ""
	}
	_, inventory, ok := strings.Cut(str(dict(msgs[0])["content"]), inventoryHeader)
	if !ok || dict(msgs[0])["role"] != "system" {
		return ""
	}
	name, current := thermostatQuery(q)
	// Inherit the question only across one completed read. The new target must
	// be explicit and the value always comes from this turn's snapshot.
	if follow := thermostatFollowup.FindStringSubmatch(norm(q)); follow != nil && len(msgs) >= 5 {
		prev, answer := dict(msgs[len(msgs)-4]), dict(msgs[len(msgs)-3])
		if prev["role"] != "user" || answer["role"] != "assistant" || len(list(answer["tool_calls"])) != 0 || messageText(answer["content"]) == "" {
			return ""
		}
		prior, reading := thermostatQuery(messageText(prev["content"]))
		if prior == "" || !uniqueClimate(inventory, prior) {
			return ""
		}
		name, current = follow[1], reading
	}
	if name == "" || !uniqueClimate(inventory, name) {
		return ""
	}
	missing := "The requested thermostat target is unavailable. Say that briefly. Do not guess a temperature."
	if current {
		missing = ""
	} // Older templates and missing readings fall back to HA live context.
	var rows []thermostat
	if json.Unmarshal([]byte(data), &rows) != nil {
		return missing
	}
	var t *thermostat
	for i := range rows {
		if norm(rows[i].Name) == name {
			if t != nil {
				return missing
			}
			t = &rows[i]
		}
	}
	if t == nil || (t.Unit != "°F" && t.Unit != "°C") {
		return missing
	}
	if current {
		if t.Current == nil || t.Mode == "" || t.Mode == "unavailable" || t.Mode == "unknown" {
			return ""
		}
		return fmt.Sprintf("Report the current temperature for %s in a short spoken sentence. Keep the value and unit exactly. Current reading: %g%s.", name, *t.Current, t.Unit)
	}
	facts := ""
	switch t.Mode {
	case "heat_cool", "auto":
		if t.Low == nil || t.High == nil || *t.Low > *t.High {
			return missing
		}
		facts = fmt.Sprintf("Heating target %g%s. Cooling target %g%s.", *t.Low, t.Unit, *t.High, t.Unit)
	case "heat", "cool":
		if t.Target == nil {
			return missing
		}
		facts = fmt.Sprintf("%s target %g%s.", t.Mode, *t.Target, t.Unit)
	case "off":
		facts = "Thermostat is off. No active target."
	default:
		return missing
	}
	return "Report the " + name + " thermostat settings in one short spoken sentence. Include every supplied target with its label and unit. " + facts
}
