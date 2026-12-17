package main

import (
	"regexp"
	"strings"
)

// Recognize prefaces only for mixed commands. Never select spoken text here.
var groups = []struct {
	name  string
	match *regexp.Regexp
}{
	{"grief", regexp.MustCompile(`^(?:my (?:dog|cat|pet|friend|dad|mom|father|mother|grandma|grandpa|brother|sister) (?:died|passed away)|i lost my (?:dog|cat|friend|dad|mom))(?: today| yesterday| last (?:night|week))?(?:\. please don't announce anything)?$`)},
	{"miss", regexp.MustCompile(`^i (?:really )?miss my (?:old )?(?:dad|mom|father|mother|dog|cat|friend|brother|sister|partner)$`)},
	{"job", regexp.MustCompile(`^i (?:just )?lost my job(?: today)?$`)},
	{"company", regexp.MustCompile(`^(?:i(?: am|'m| feel) (?:so |very )?lonely(?: tonight)?(?:\. can you stay with me)?|i (?:need a hug|don't need advice\. can you just listen))$`)},
	{"worry", regexp.MustCompile(`^i(?: am|'m| feel) (?:really |so |a little )?(?:nervous|anxious|worried|scared|afraid)(?: about (?:my |the )?(?:exam|interview|driving test|tomorrow)(?: tomorrow)?)?$`)},
	{"sick", regexp.MustCompile(`^my (?:dog|cat|pet) is sick(?: and i'm worried)?$`)},
	{"setback", regexp.MustCompile(`^(?:i failed(?: again| my (?:driving test|exam))?(?:, and i feel stupid|\. can you just be nice)?|i feel (?:like a failure|useless|stupid))(?: today)?$`)},
	{"rest", regexp.MustCompile(`^(?:(?:i had|i've had|i'm having) a (?:terrible|rough|bad|hard|awful|long) (?:day|night)|i(?: am|'m| feel) (?:completely |so |really )?(?:overwhelmed|worn out|drained|exhausted|sad|down|feeling down|upset|stressed|hurting|bad about my presentation))(?:\. (?:could you be kind for a moment|please be nice))?$`)},
	{"boost", regexp.MustCompile(`^(?:i need (?:a little |some )?encouragement|can you (?:say something encouraging|be nice|be kind|encourage me))$`)},
	{"success", regexp.MustCompile(`^(?:i (?:just )?(?:won|got (?:the job|a perfect score|a raise|promoted)|won (?:my first race|the race)|(?:finally )?passed my (?:driving test|exam)|finished the project i was afraid to start)|i've (?:finally )?graduated|i'm proud of myself)(?: today)?$`)},
	{"pause", regexp.MustCompile(`^i(?: am|'m) scared\. can we pause for a minute$`)},
	{"banter", regexp.MustCompile(`^(?:i (?:made|built|brought|solved|finished|named|arrived|completed|invented|showed up) [a-z '-]{1,65}|i think the coffee machine likes me more than you do|are you proud of me|do you miss me when i am gone|what do you think of my [a-z -]{1,60})$`)},
}
var action = regexp.MustCompile(`\b(turn|switch|dim|set|timer|alarm|remind|pause|play|stop|open|close|start|lock|unlock|lights?|lamps?|thermostat|temperature|broadcast|announce|say|repeat|search|weather|cancel|add|delete|show|send|call|check|tell|calculate|volume|door|fan|music|change|run|please|and|to-do|list)\b`)

func group(q string) string {
	s := strings.ReplaceAll(norm(q), "’", "'")
	for _, g := range groups {
		if g.match.MatchString(s) {
			if g.name == "banter" && action.MatchString(s) {
				return ""
			}
			return g.name
		}
	}
	return ""
}

var misplaced = regexp.MustCompile(`^i (?:lost|misplaced|can't find) my [a-z -]{1,32}$`)
var splitAt = regexp.MustCompile(`[,.!] +`)
var negativeTail = regexp.MustCompile(`^(?:please )?(?:do not|don't|dont|never)\b`)
var simple = regexp.MustCompile(`^(?:please )?(?:turn (?:off|on) |is (?:the )?.+ (?:on|off)\??$|(?:set|start) a timer for |what is [0-9]+ (?:times|plus|minus|divided by) [0-9]+)`)

// Only handle a fresh, single-text HA turn, before prepare rewrites tool choices.
func separateCommand(req obj) string {
	msgs := list(req["messages"])
	if len(msgs) < 2 || (req["tool_choice"] != nil && req["tool_choice"] != "auto") {
		return ""
	}
	m := dict(msgs[len(msgs)-1])
	if m["role"] != "user" {
		return ""
	}
	if parts, ok := m["content"].([]any); ok && (len(parts) != 1 || dict(parts[0])["type"] != "text") {
		return ""
	}
	q := messageText(m["content"])
	first, _, _ := strings.Cut(strings.TrimSpace(q), " ")
	switch strings.ToLower(first) {
	case "i", "i'm", "i’m", "i've", "i’ve", "my", "can", "are", "do":
	default:
		return ""
	}
	if !strings.Contains(str(dict(msgs[0])["content"]), inventoryHeader) {
		return ""
	}
	pair := splitAt.Split(q, 2)
	if len(pair) == 2 && group(q) == "" {
		g := group(pair[0])
		// A statement about a misplaced object may precede a read-only light lookup.
		if g == "" && misplaced.MatchString(strings.ToLower(pair[0])) && lightStatus.MatchString(lightKey(pair[1])) {
			offered := map[string]bool{}
			for _, x := range list(req["tools"]) {
				offered[str(dict(dict(x)["function"])["name"])] = true
			}
			if c, _ := resolveLight(req, pair[1], offered); c != nil {
				m["content"] = pair[1]
			}
		}
		if g == "" || g == "banter" {
			return ""
		}
		tail := strings.ToLower(pair[1])
		if negativeTail.MatchString(strings.ReplaceAll(tail, "’", "'")) {
			m["content"] = pair[1]
			return "Confirm only that you won't make changes. Never describe the device state."
		}
		if simple.MatchString(tail) && !strings.ContainsAny(strings.TrimRight(tail, ".?!"), ";,.!?") && !speaker.MatchString(tail) {
			m["content"] = pair[1]
		}
		return ""
	}
	return ""
}
