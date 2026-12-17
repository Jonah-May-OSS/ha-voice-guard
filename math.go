package main

import (
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

var binary = regexp.MustCompile(`^(-?[0-9]{1,12}(?:\.[0-9]{1,6})?) *(times|x|multiplied by|divided by|over|plus|minus|[*/+-]) *(-?[0-9]{1,12}(?:\.[0-9]{1,6})?)$`)
var duration = regexp.MustCompile(`^how many (seconds|minutes|hours) (?:are (?:there )?in|in|is) ([0-9]{1,8}(?:\.[0-9]{1,5})?) (hours?|minutes?|days?)$`)
var small = strings.Fields("zero one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen eighteen nineteen")
var tens = strings.Fields("none none twenty thirty forty fifty sixty seventy eighty ninety")

func norm(q string) string {
	return strings.ToLower(strings.Trim(strings.Join(strings.Fields(q), " "), " .?!,"))
}
func numbers(q string) string {
	words := strings.Fields(strings.ReplaceAll(q, " and a half ", " .5 "))
	var out []string
	for i := 0; i < len(words); i++ {
		w := words[i]
		for j, t := range tens {
			if j >= 2 && w == t {
				n := j * 10
				if i+1 < len(words) {
					for k, u := range small[1:10] {
						if words[i+1] == u {
							n += k + 1
							i++
							break
						}
					}
				}
				w = strconv.Itoa(n)
				break
			}
		}
		for j, t := range small {
			if w == t {
				w = strconv.Itoa(j)
				break
			}
		}
		out = append(out, w)
	}
	return strings.ReplaceAll(strings.Join(out, " "), " .5 ", ".5 ")
}
func format(x *big.Rat) string {
	if x.IsInt() {
		return x.Num().String()
	}
	s := strings.TrimRight(strings.TrimRight(x.FloatString(8), "0"), ".")
	r, _ := new(big.Rat).SetString(s)
	if r.Cmp(x) != 0 {
		return x.RatString()
	}
	return s
}
func mathAnswer(q string) string {
	s := numbers(strings.NewReplacer("×", "*", "÷", "/", "−", "-", "what's ", "what is ").Replace(norm(q)))
	if m := duration.FindStringSubmatch(s); m != nil {
		units := map[string]int64{"second": 1, "minute": 60, "hour": 3600, "day": 86400}
		n, _ := new(big.Rat).SetString(m[2])
		return format(n.Mul(n, big.NewRat(units[strings.TrimSuffix(m[3], "s")], units[strings.TrimSuffix(m[1], "s")]))) + " " + m[1]
	}
	for _, p := range []string{"what is ", "calculate ", "how much is ", "please calculate "} {
		s = strings.TrimPrefix(s, p)
	}
	m := binary.FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	a, _ := new(big.Rat).SetString(m[1])
	b, _ := new(big.Rat).SetString(m[3])
	switch m[2] {
	case "+", "plus":
		a.Add(a, b)
	case "-", "minus":
		a.Sub(a, b)
	case "x", "*", "times", "multiplied by":
		a.Mul(a, b)
	default:
		if b.Sign() == 0 {
			return "Division by zero is undefined."
		}
		a.Quo(a, b)
	}
	return format(a)
}
