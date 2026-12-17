package main

import (
	"encoding/json"
	"regexp"
	"strings"
)

type obj = map[string]any

func str(x any) string { s, _ := x.(string); return s }
func dict(x any) obj   { m, _ := x.(obj); return m }
func list(x any) []any { a, _ := x.([]any); return a }

var announce = regexp.MustCompile(`^(?:please )?(?:broadcast|announce)[ :]+(?:that )?(.+)$`)
var veto = regexp.MustCompile(`\b(no|not|never|cancel|unless|if|example|pretend|simulate|hypothetical|don't|dont|instead|stop|test only)\b`)
var exact = regexp.MustCompile(`\b(just|only) (?:give me |say |tell me )?(?:the |a )?(?:city name|answer|number|name|word|result)\b|\b(?:one word|no commentary|nothing else)\b`)
var machinery = regexp.MustCompile(`(?i)[{}]|<\||\|>|tool_call|\b(?:search_web|search_wikipedia|unit_convert|get_weather_forecast|homeassistant__\w+|assist_satellite__\w+)\b|\bcalculate\s*[\[(]|\b(?:query|operation|arguments)\s*["']?\s*:`)
var statusQuestion = regexp.MustCompile(`^(?:is|are|was|were|did|does|what|which|how many|check whether|can you check|could you check)\b`)
var mutation = regexp.MustCompile(`(?i)turnon|turnoff|settemperature|lightset|hassset|(?:start|cancelall|cancel|pause|unpause|increase|decrease)timer|vacuum__|^script__|additem|removeitem|completeitem`)
var nonCommand = regexp.MustCompile(`^(?:please )?(?:i (?:almost|nearly|already|dreamed|dreamt)|do not|don't|don’t|dont|never|pretend|imagine|if i|suppose i|what if)\b`)
var allTimers = regexp.MustCompile(`^(?:(?:can|could|would|will) you )?(?:please )?(?:cancel|stop|clear|delete|dismiss|remove|end) (?:all (?:my |the )?timers|every timer)(?:,? please)?$`)
var cancelRequest = regexp.MustCompile(`\b(?:cancel|stop|end|clear|delete|dismiss|remove|kill|abort|turn off|shut off|silence)\b`)

var speaker = regexp.MustCompile(`(?i)broadcast|announc|assist_satellite|speak|intercom|^tts[_.]`)
var private = regexp.MustCompile(`^(?:(?:can|could|would|will) you )?(?:please )?(?:say|repeat|greet|encourage|cheer|comfort|tell me a joke|tell me something|talk to me|hello|hi|good morning|good evening|thank you)\b`)

const refusal = "Explain briefly that no broadcast was sent because an explicit command is required."
const failed = "Explain that no result could be verified. Do not imply success."

func explicit(q string) bool {
	n := norm(q)
	return announce.MatchString(n) && !veto.MatchString(n) && !strings.HasSuffix(strings.TrimSpace(q), "?") && !strings.ContainsAny(n, ";\"")
}
func messageMatches(q string, args obj) bool {
	m := announce.FindStringSubmatch(norm(q))
	return len(m) == 2 && len(args) == 1 && norm(str(args["message"])) == m[1]
}
func allowed(name, q string, offered map[string]bool) bool {
	text := norm(q)
	if (text == "" && mutation.MatchString(name)) || !offered[name] || private.MatchString(text) || (mutation.MatchString(name) && (statusQuestion.MatchString(text) || nonCommand.MatchString(text))) {
		return false
	}
	// A timer mention alone is not permission to cancel a running timer.
	if (name == "intent__HassCancelTimer" || name == "intent__HassCancelAllTimers") && !cancelRequest.MatchString(text) {
		return false
	}
	if name == "intent__HassCancelAllTimers" && !allTimers.MatchString(text) {
		return false
	}
	if speaker.MatchString(name) {
		return (name == "assist_satellite__HassBroadcast" || name == "assist_satellite__broadcast") && explicit(q)
	}
	return true
}
func tidy(s, q string) string {
	if machinery.MatchString(s) {
		return failed
	}
	s = strings.TrimSpace(strings.ReplaceAll(s, "*", ""))
	if exact.MatchString(norm(q)) || shortFact.MatchString(q) {
		if i := strings.IndexAny(s, "!?\n"); i >= 0 {
			s = s[:i]
		}
		if i := strings.Index(s, ". "); i >= 0 {
			s = s[:i]
		}
		s = strings.TrimRight(s, ". ")
	}
	return s
}

var repeatPhrase = regexp.MustCompile(`(?i)^(?:please )?repeat after me[,: ]+(.+)$`)
var shortFact = regexp.MustCompile(`(?i)^(?:tell me |what is |what's |what’s )?(?:the )?capital (?:city )?of [\pL .'?-]+$`)

// HA may send OpenAI content parts instead of a plain string. Don't interpret
// a fragment of a mixed-media message as permission to act.
func messageText(content any) string {
	if s, ok := content.(string); ok {
		return s
	}
	var parts []string
	for _, part := range list(content) {
		p := dict(part)
		t, ok := p["text"].(string)
		if !ok || p["type"] != "text" {
			return ""
		}
		parts = append(parts, t)
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}

func prepare(req obj) (q string, offered map[string]bool, local string) {
	msgs := list(req["messages"])
	offered = map[string]bool{}
	for _, x := range list(req["tools"]) {
		name := str(dict(dict(x)["function"])["name"])
		offered[name] = true
	}
	for i := len(msgs) - 1; i >= 0; i-- {
		m := dict(msgs[i])
		if m["role"] == "user" {
			q = messageText(m["content"])
			break
		}
	}
	if len(msgs) == 0 {
		return
	}
	if dict(msgs[len(msgs)-1])["role"] == "user" {
		hintTimer(msgs, q, offered)
		local = mathAnswer(q)
		if m := repeatPhrase.FindStringSubmatch(strings.TrimSpace(q)); len(m) == 2 {
			local = tidy(m[1], q)
		}
		if exact.MatchString(norm(q)) {
			dict(msgs[len(msgs)-1])["content"] = q + " Return only the answer. No second sentence."
		}
	}
	if dict(msgs[len(msgs)-1])["role"] != "user" {
		for n := range offered {
			if speaker.MatchString(n) {
				offered[n] = false
			}
		}
	}
	// Show the model the native call format, without performing a search.
	if offered["search_web"] && dict(msgs[0])["role"] == "system" {
		var example []any
		if err := json.Unmarshal([]byte(`[{"role":"user","content":"Search the web for the tallest building."},{"role":"assistant","content":"","tool_calls":[{"id":"call_1","type":"function","function":{"name":"search_web","arguments":"{\"query\":\"tallest building\"}"}}]},{"role":"tool","tool_call_id":"call_1","name":"search_web","content":"Burj Khalifa"},{"role":"assistant","content":"Burj Khalifa."}]`), &example); err != nil {
			panic(err)
		}
		req["messages"] = append(append([]any{msgs[0]}, example...), msgs[1:]...)
	}
	return
}
