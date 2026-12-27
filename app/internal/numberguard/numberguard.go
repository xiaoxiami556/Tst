// Package numberguard is the deterministic backstop against invented
// numbers in generated text.
//
// Prompts already tell the model never to answer a question from the
// user's text ("how long will it take?") with a made-up duration, price
// or date, but a small local translation model follows that only
// probabilistically (real use, 2026-12-27: email points asking how
// long a reinstallation takes came back stating "approximately 30
// minutes"). Invented checks every number in the output against the
// allowed sources the caller passes; callers retry once with a
// correction prompt and surface anything that survives, never silently
// swallowing it. The email assistant deliberately does not pass the
// original email as an allowed source: copying a number out of it to
// answer the points' question is the same fabrication.
//
// Numbers are compared by value, across scripts: Arabic numerals
// (30, 1,000, 3.5), English number words (thirty, twenty-five, one
// hundred and twenty), and Chinese numerals (三十, 二十五, 三点五,
// 二零二六) all normalize to the same value, so text written as 三天
// legitimately produces "3 days" or "three days".
//
// Known limits: unit conversions are not recognized (2 weeks ->
// 14 days is flagged), "a week" / "once" / ordinal words (first,
// second) are not counted as numbers, and idioms like "100% sure" are
// flagged. A flag only costs one retry.
package numberguard

import (
	"strconv"
	"strings"
	"unicode"
)

// Found is one number read from text, normalized to its value.
type Found struct {
	Value   float64
	Surface string // as written, for correction prompts and the UI
}

func (n Found) key() string {
	return strconv.FormatFloat(n.Value, 'f', -1, 64)
}

// Invented returns the numbers in output that none of the allowed
// source texts contain, deduplicated by value in order of first
// appearance.
func Invented(output string, allowed ...string) []Found {
	ok := map[string]bool{}
	for _, text := range allowed {
		for _, n := range extractNumbers(text) {
			ok[n.key()] = true
		}
	}
	var bad []Found
	seen := map[string]bool{}
	for _, n := range extractNumbers(output) {
		if !ok[n.key()] && !seen[n.key()] {
			seen[n.key()] = true
			bad = append(bad, n)
		}
	}
	return bad
}

// Surfaces returns the numbers as written, for prompts and warnings.
func Surfaces(ns []Found) []string {
	out := make([]string, len(ns))
	for i, n := range ns {
		out[i] = n.Surface
	}
	return out
}

// extractNumbers finds every number in text, in all three scripts.
// The same extractor runs on the output and on the allowed sources, so
// anything it can read on one side it can match on the other.
func extractNumbers(text string) []Found {
	arabic, masked := extractArabic(text)
	out := arabic
	out = append(out, extractEnglish(masked)...)
	out = append(out, extractChinese(text)...)
	return out
}

// extractArabic reads digit sequences (1,000 / 3.5 / .5 / 3rd), with an
// optional scale word right after ("30 thousand" = 30000). It also
// returns text with the consumed spans blanked out, so the English-word
// pass does not re-read a consumed scale word as its own number.
func extractArabic(text string) ([]Found, string) {
	runes := []rune(text)
	masked := []rune(text)
	var out []Found
	isDigit := func(r rune) bool { return r >= '0' && r <= '9' }
	for i := 0; i < len(runes); {
		start := i
		if runes[i] == '.' && i+1 < len(runes) && isDigit(runes[i+1]) {
			i++ // leading-dot decimal, e.g. .5
		} else if !isDigit(runes[i]) {
			i++
			continue
		}
		for i < len(runes) {
			if isDigit(runes[i]) {
				i++
			} else if runes[i] == ',' && i+1 < len(runes) && isDigit(runes[i+1]) &&
				i > start && isDigit(runes[i-1]) {
				i++ // thousands separator
			} else if runes[i] == '.' && i+1 < len(runes) && isDigit(runes[i+1]) &&
				!strings.ContainsRune(string(runes[start:i]), '.') {
				i++ // decimal point
			} else {
				break
			}
		}
		end := i
		// Ordinal suffix (1st, 2nd, 3rd, 4th) is part of the surface.
		if i+1 < len(runes) {
			suffix := strings.ToLower(string(runes[i : i+2]))
			if suffix == "st" || suffix == "nd" || suffix == "rd" || suffix == "th" {
				end = i + 2
			}
		}
		raw := strings.ReplaceAll(string(runes[start:i]), ",", "")
		value, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			i = end
			continue
		}
		// Optional scale word directly after: "30 thousand", "2 million".
		j := end
		for j < len(runes) && runes[j] == ' ' {
			j++
		}
		k := j
		for k < len(runes) && unicode.IsLetter(runes[k]) {
			k++
		}
		if scale, ok := englishScales[strings.ToLower(string(runes[j:k]))]; ok && j > end {
			value *= scale
			end = k
		}
		out = append(out, Found{value, strings.TrimSpace(string(runes[start:end]))})
		for m := start; m < end; m++ {
			masked[m] = ' '
		}
		i = end
	}
	return out, string(masked)
}

var englishSmall = map[string]float64{
	"zero": 0, "one": 1, "two": 2, "three": 3, "four": 4, "five": 5,
	"six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10,
	"eleven": 11, "twelve": 12, "thirteen": 13, "fourteen": 14,
	"fifteen": 15, "sixteen": 16, "seventeen": 17, "eighteen": 18,
	"nineteen": 19, "twenty": 20, "thirty": 30, "forty": 40,
	"fifty": 50, "sixty": 60, "seventy": 70, "eighty": 80, "ninety": 90,
}

var englishScales = map[string]float64{
	"hundred": 100, "thousand": 1000, "million": 1e6, "billion": 1e9,
}

// Standalone quantity words. "a"/"an", "once"/"twice" and ordinal words
// (first, second, ...) are deliberately excluded: they are too common in
// ordinary prose ("once you confirm", "first of all") and would flag
// clean emails. "one" is included despite pronoun uses ("the one you
// sent") because "one week" is exactly the fabrication being caught;
// the cost of that false positive is one retry.
var englishStandalone = map[string]float64{"half": 0.5, "dozen": 12}

type wordToken struct {
	word       string
	start, end int // rune offsets in the source text
}

// extractEnglish reads English number words, including compounds
// (twenty-five, one hundred and twenty-three, two thousand twenty-six)
// and word decimals (three point five).
func extractEnglish(text string) []Found {
	runes := []rune(text)
	var toks []wordToken
	for i := 0; i < len(runes); {
		if !unicode.IsLetter(runes[i]) {
			i++
			continue
		}
		j := i
		for j < len(runes) && unicode.IsLetter(runes[j]) {
			j++
		}
		toks = append(toks, wordToken{strings.ToLower(string(runes[i:j])), i, j})
		i = j
	}
	// Two tokens belong to one number only if nothing but spaces or a
	// hyphen separates them ("twenty. Five" is two numbers, not 25).
	adjacent := func(a, b wordToken) bool {
		for _, r := range runes[a.end:b.start] {
			if r != ' ' && r != '-' && r != '\t' {
				return false
			}
		}
		return true
	}
	isNumberWord := func(w string) bool {
		_, small := englishSmall[w]
		_, scale := englishScales[w]
		return small || scale
	}

	var out []Found
	for i := 0; i < len(toks); {
		if v, ok := englishStandalone[toks[i].word]; ok {
			out = append(out, Found{v, string(runes[toks[i].start:toks[i].end])})
			i++
			continue
		}
		if !isNumberWord(toks[i].word) {
			i++
			continue
		}
		// Parse one compound number starting at i.
		var total, current float64
		j := i
		for j < len(toks) {
			if j > i && !adjacent(toks[j-1], toks[j]) {
				break
			}
			w := toks[j].word
			if w == "and" && j+1 < len(toks) && isNumberWord(toks[j+1].word) &&
				adjacent(toks[j], toks[j+1]) {
				j++
				continue
			}
			if v, ok := englishSmall[w]; ok {
				current += v
			} else if w == "hundred" {
				if current == 0 {
					current = 1
				}
				current *= 100
			} else if scale, ok := englishScales[w]; ok {
				if current == 0 {
					current = 1
				}
				total += current * scale
				current = 0
			} else {
				break
			}
			j++
		}
		value := total + current
		end := toks[j-1].end
		// Word decimal: "three point five" = 3.5.
		if j+1 < len(toks) && toks[j].word == "point" && adjacent(toks[j-1], toks[j]) {
			frac := ""
			k := j + 1
			for k < len(toks) && adjacent(toks[k-1], toks[k]) {
				v, ok := englishSmall[toks[k].word]
				if !ok || v > 9 {
					break
				}
				frac += strconv.Itoa(int(v))
				k++
			}
			if frac != "" {
				if parsed, err := strconv.ParseFloat(
					strconv.FormatFloat(value, 'f', -1, 64)+"."+frac, 64); err == nil {
					value = parsed
					end = toks[k-1].end
					j = k
				}
			}
		}
		out = append(out, Found{value, string(runes[toks[i].start:end])})
		i = j
	}
	return out
}

var chineseDigits = map[rune]float64{
	'零': 0, '一': 1, '二': 2, '两': 2, '三': 3, '四': 4,
	'五': 5, '六': 6, '七': 7, '八': 8, '九': 9,
	'壹': 1, '贰': 2, '叁': 3, '肆': 4, '伍': 5,
	'陆': 6, '柒': 7, '捌': 8, '玖': 9,
}

var chineseSmallUnits = map[rune]float64{'十': 10, '拾': 10, '百': 100, '佰': 100, '千': 1000, '仟': 1000}
var chineseBigUnits = map[rune]float64{'万': 1e4, '萬': 1e4, '亿': 1e8, '億': 1e8}

func isChineseNumeral(r rune) bool {
	if _, ok := chineseDigits[r]; ok {
		return true
	}
	if _, ok := chineseSmallUnits[r]; ok {
		return true
	}
	_, ok := chineseBigUnits[r]
	return ok
}

// extractChinese reads Chinese numerals: 三, 三十, 二十五, 一百二十三,
// 三万五千, 三点五, digit-by-digit years (二零二六 = 2026), and 半
// (半天 = 0.5; 三天半 yields 3, 0.5 and 3.5 so both "three and a half
// days" and "3.5 days" match). Colloquial shorthand like 一万二 for
// 12000 is not recognized (it reads as 10002).
func extractChinese(text string) []Found {
	runes := []rune(text)
	var out []Found
	for i := 0; i < len(runes); {
		if runes[i] == '半' {
			out = append(out, Found{0.5, "半"})
			i++
			continue
		}
		if !isChineseNumeral(runes[i]) {
			i++
			continue
		}
		j := i
		for j < len(runes) && (isChineseNumeral(runes[j]) ||
			(runes[j] == '点' && j+1 < len(runes) && isChineseNumeral(runes[j+1]))) {
			j++
		}
		run := runes[i:j]
		surface := string(run)
		// 一 in idioms (一些, 一起, 一下, 一直, 一般, 一定, 一样, 一共,
		// 一边, 一切, 一向, 一再) and 万一 are not quantities; counting
		// them would let an invented "one week" through.
		if surface == "万一" || (surface == "一" && j < len(runes) &&
			strings.ContainsRune("些起下直般定样共边切向再", runes[j])) {
			i = j
			continue
		}
		if value, ok := parseChinese(run); ok {
			out = append(out, Found{value, surface})
			// 三天半 / 三个半小时: 半 right after a number (optionally
			// past a measure word) also allows the .5 forms.
			k := j
			if k < len(runes) && strings.ContainsRune("天个小时分钟周月年", runes[k]) {
				k++
			}
			if k < len(runes) && runes[k] == '半' {
				out = append(out,
					Found{0.5, "半"},
					Found{value + 0.5, surface + "半"})
			}
		}
		i = j
	}
	return out
}

func parseChinese(run []rune) (float64, bool) {
	// Decimal: 三点五, 三点一四.
	if idx := indexRune(run, '点'); idx >= 0 {
		intPart, ok := parseChineseInt(run[:idx])
		if !ok {
			return 0, false
		}
		frac := ""
		for _, r := range run[idx+1:] {
			d, ok := chineseDigits[r]
			if !ok {
				return 0, false
			}
			frac += strconv.Itoa(int(d))
		}
		if frac == "" {
			return 0, false
		}
		v, err := strconv.ParseFloat(
			strconv.FormatFloat(intPart, 'f', -1, 64)+"."+frac, 64)
		return v, err == nil
	}
	return parseChineseInt(run)
}

func parseChineseInt(run []rune) (float64, bool) {
	if len(run) == 0 {
		return 0, false
	}
	hasUnit := false
	for _, r := range run {
		if _, ok := chineseSmallUnits[r]; ok {
			hasUnit = true
		}
		if _, ok := chineseBigUnits[r]; ok {
			hasUnit = true
		}
	}
	if !hasUnit {
		// Bare digits concatenate: 二零二六 = 2026, 三 = 3.
		s := ""
		for _, r := range run {
			d, ok := chineseDigits[r]
			if !ok {
				return 0, false
			}
			s += strconv.Itoa(int(d))
		}
		v, err := strconv.ParseFloat(s, 64)
		return v, err == nil
	}
	var total, section float64
	pending := -1.0
	for _, r := range run {
		if d, ok := chineseDigits[r]; ok {
			pending = d
		} else if unit, ok := chineseSmallUnits[r]; ok {
			if pending < 0 {
				pending = 1
			}
			section += pending * unit
			pending = -1
		} else if unit, ok := chineseBigUnits[r]; ok {
			if pending >= 0 {
				section += pending
				pending = -1
			}
			if section == 0 {
				section = 1
			}
			total += section * unit
			section = 0
		} else {
			return 0, false
		}
	}
	if pending >= 0 {
		section += pending
	}
	return total + section, true
}

func indexRune(rs []rune, target rune) int {
	for i, r := range rs {
		if r == target {
			return i
		}
	}
	return -1
}
