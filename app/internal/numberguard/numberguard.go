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
// legitimately produces "3 days" or "three days". Mixed forms count
// too (3万 = 三万 = 30,000, colloquial 一万二 = 12,000), as do clock
// readings (上午10点 = "10:00", 三点半 = "3:30", 15点 = "3 p.m.") and
// vague durations ("a week", "an hour", "a couple of days", "a few
// days"), so answering "how long?" with any of those is caught unless
// the points themselves say it (一周后 = "a week later" passes).
//
// Known limits: unit conversions are not recognized (2 weeks ->
// 14 days, 半小时 -> "30 minutes", 打八折 -> "20% off" are flagged),
// "once" / ordinal words (first, second) are not counted as numbers,
// "wait a minute" is flagged unless the points say 一分钟, and idioms
// like "100% sure" are flagged. A flag only costs one retry.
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

// vagueValue is the sentinel for "a few / several + time unit" (and
// 几天后-style Chinese): a vague duration has no exact value, so it
// only matches the same vagueness on the other side, never a stated
// number. Only the surface form is ever shown to the user.
const vagueValue = -1.0

// extractNumbers finds every number in text, in all three scripts.
// The same extractor runs on the output and on the allowed sources, so
// anything it can read on one side it can match on the other. Each
// pass masks what it consumed so later passes do not re-read it (the
// 万 in 3万 is part of 30000, not a separate 10000).
func extractNumbers(text string) []Found {
	mixed, masked := extractMixed(text)
	arabic, masked := extractArabic(masked)
	out := mixed
	out = append(out, arabic...)
	out = append(out, extractEnglish(masked)...)
	out = append(out, extractChinese(masked)...)
	return out
}

// isWeekdayNumber reports whether the number at runes[start:end] is a
// weekday name (周五, 星期五, 周5), not a quantity: "Friday" needs no
// 5, and letting the 5 through would allow an invented "5 days" after
// 周五发货. A following measure word (一周五天, five days a week)
// makes it a quantity again.
func isWeekdayNumber(runes []rune, start, end int, value float64) bool {
	if value < 1 || value > 6 || value != float64(int64(value)) {
		return false
	}
	prev := ""
	if start >= 1 {
		prev = string(runes[start-1 : start])
	}
	if start >= 2 {
		prev = string(runes[start-2 : start])
	}
	if !strings.HasSuffix(prev, "周") && !strings.HasSuffix(prev, "星期") && !strings.HasSuffix(prev, "礼拜") {
		return false
	}
	if end < len(runes) && strings.ContainsRune("天日次个", runes[end]) {
		return false
	}
	if end+1 < len(runes) {
		two := string(runes[end : end+2])
		if two == "小时" || two == "分钟" {
			return false
		}
	}
	return true
}

// clockConversion returns the 12-hour reading of a 24-hour clock hour
// (15点 -> 3, 0点/24点 -> 12), if the value is a clock hour at all.
func clockConversion(value float64) (float64, bool) {
	if value != float64(int64(value)) || value < 0 || value > 24 {
		return 0, false
	}
	switch {
	case value == 0 || value == 24:
		return 12, true
	case value > 12:
		return value - 12, true
	}
	return 0, false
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
		for m := start; m < end; m++ {
			masked[m] = ' '
		}
		i = end
		if isWeekdayNumber(runes, start, end, value) {
			continue // 周5 is Friday, not a quantity
		}
		surface := strings.TrimSpace(string(runes[start:end]))
		out = append(out, Found{value, surface})
		out = append(out, arabicSuffixExtras(runes, start, end, value, surface)...)
	}
	return out, string(masked)
}

// arabicSuffixExtras returns the extra values a Chinese suffix makes
// legitimate: 10点 also allows the 00 in "10:00", 3点半 the 30 in
// "3:30", 15点 the 3 in "3 p.m.", and 3天半 / 1个半小时 the 3.5 / 1.5.
// The suffix itself is left unmasked, so the Chinese pass still reads
// 半 as 0.5 ("half past three", "one and a half hours").
func arabicSuffixExtras(runes []rune, start, end int, value float64, surface string) []Found {
	if end < len(runes) && runes[end] == '点' {
		if value != float64(int64(value)) || value < 0 || value > 24 {
			return nil
		}
		var out []Found
		if conv, ok := clockConversion(value); ok {
			out = append(out, Found{conv, surface + "点"})
		}
		switch {
		case end+1 < len(runes) && runes[end+1] == '半':
			out = append(out, Found{30, surface + "点半"})
		case end+1 < len(runes) && (isDigitRune(runes[end+1]) || isChineseNumeral(runes[end+1])):
			// 3点15分 / 3点五分: the minutes are read as their own number.
		default:
			out = append(out, Found{0, surface + "点"})
		}
		return out
	}
	// Measure word + 半: 3天半, 1个半小时, 2周半.
	k := end
	if k+1 < len(runes) && string(runes[k:k+2]) == "小时" {
		k += 2
	} else if k < len(runes) && strings.ContainsRune("天个周月年", runes[k]) {
		k++
	} else {
		return nil
	}
	if k < len(runes) && runes[k] == '半' {
		return []Found{{value + 0.5, string(runes[start : k+1])}}
	}
	return nil
}

func isDigitRune(r rune) bool { return r >= '0' && r <= '9' }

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

// Standalone quantity words. "once"/"twice" and ordinal words (first,
// second, ...) are deliberately excluded: they are too common in
// ordinary prose ("once you confirm", "first of all") and would flag
// clean emails. "a"/"an" count only right before a time unit ("a
// week", "an hour" = 1, matching 一周/一个小时), and "a couple of
// days" / "a few days" count as vague durations: answering "how
// long?" with those is the same fabrication as "30 minutes". "a
// second" / "a moment" stay excluded (等一下 politeness), as do
// pronoun "one" ("the one I attached", "no one knows") and "one
// second/moment"; but "one week" still counts, because that is
// exactly the fabrication being caught.
var englishStandalone = map[string]float64{"half": 0.5, "dozen": 12}

var englishTimeSingular = map[string]bool{
	"minute": true, "hour": true, "day": true, "week": true,
	"month": true, "year": true, "night": true,
}

var englishTimePlural = map[string]bool{
	"minutes": true, "hours": true, "days": true, "weeks": true,
	"months": true, "years": true, "nights": true,
}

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

	// adj reports whether toks[j] directly follows toks[i] (j = i+1).
	adj := func(i, j int) bool {
		return j < len(toks) && adjacent(toks[i], toks[j])
	}
	// coupleEnd returns the token index just past a "couple (of) +
	// time unit" starting at toks[c], or -1.
	coupleEnd := func(c int) int {
		if adj(c, c+1) && toks[c+1].word == "of" &&
			adj(c+1, c+2) && englishTimePlural[toks[c+2].word] {
			return c + 3
		}
		if adj(c, c+1) && englishTimePlural[toks[c+1].word] {
			return c + 2
		}
		return -1
	}
	surface := func(i, j int) string { // toks[i:j]
		return string(runes[toks[i].start:toks[j-1].end])
	}

	var out []Found
	for i := 0; i < len(toks); {
		w := toks[i].word
		// "a week" / "an hour" (= 1), "a couple of days" (= 2),
		// "a few days" (vague). Not after half/once/twice ("half a
		// day", "once a week" are already accounted for) or in
		// exclamations ("what a day").
		if w == "a" || w == "an" {
			switch {
			case adj(i, i+1) && toks[i+1].word == "couple" && coupleEnd(i+1) > 0:
				end := coupleEnd(i + 1)
				out = append(out, Found{2, surface(i, end)})
				i = end
			case adj(i, i+1) && (toks[i+1].word == "few" || toks[i+1].word == "several") &&
				adj(i+1, i+2) && englishTimePlural[toks[i+2].word]:
				out = append(out, Found{vagueValue, surface(i, i+3)})
				i += 3
			case adj(i, i+1) && englishTimeSingular[toks[i+1].word]:
				prev := ""
				if i > 0 && adjacent(toks[i-1], toks[i]) {
					prev = toks[i-1].word
				}
				if prev != "half" && prev != "once" && prev != "twice" &&
					prev != "thrice" && prev != "what" && prev != "such" {
					out = append(out, Found{1, surface(i, i+2)})
				}
				i += 2
			default:
				i++
			}
			continue
		}
		if w == "couple" && coupleEnd(i) > 0 {
			end := coupleEnd(i)
			out = append(out, Found{2, surface(i, end)})
			i = end
			continue
		}
		if (w == "few" || w == "several") && adj(i, i+1) && englishTimePlural[toks[i+1].word] {
			out = append(out, Found{vagueValue, surface(i, i+2)})
			i += 2
			continue
		}
		// Pronoun/idiom "one" is not a quantity: "the one I
		// attached", "no one knows", "one of the files", "wait one
		// second/moment" (等一下). "one week/minute/hour" and "the
		// one hundred ..." still count.
		if w == "one" {
			next := ""
			if adj(i, i+1) {
				next = toks[i+1].word
			}
			prev := ""
			if i > 0 && adjacent(toks[i-1], toks[i]) {
				prev = toks[i-1].word
			}
			quantityNext := englishTimeSingular[next] || englishTimePlural[next] ||
				next == "hundred" || next == "thousand" || next == "million" ||
				next == "billion" || next == "dollar" || next == "dollars" ||
				next == "yuan" || next == "cent" || next == "cents" || next == "percent"
			if next == "second" || next == "moment" || next == "sec" || next == "of" ||
				(!quantityNext && (prev == "the" || prev == "this" || prev == "that" ||
					prev == "which" || prev == "no" || prev == "another" || prev == "each")) {
				i++
				continue
			}
		}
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
// 三万五千, 三点五, 三点五万, digit-by-digit years (二零二六 = 2026),
// colloquial shorthand with the final unit omitted (一万二 = 12000,
// 一百二 = 120, 三万五 = 35000; 一万零二 stays 10002), clock readings
// (十点 also yields the 00 in "10:00", 三点半 the 30 in "3:30",
// 十五点 the 3 in "3 p.m.", 三点十五分 = 3 and 15), vague durations
// stated as such (几天后 matches "a few days"), and 半 (半天 = 0.5;
// 三天半 yields 3, 0.5 and 3.5 so both "three and a half days" and
// "3.5 days" match).
func extractChinese(text string) []Found {
	runes := []rune(text)
	var out []Found
	for i := 0; i < len(runes); {
		if runes[i] == '半' {
			out = append(out, Found{0.5, "半"})
			i++
			continue
		}
		if runes[i] == '几' {
			if surface, ok := vagueChinese(runes, i); ok {
				out = append(out, Found{vagueValue, surface})
			}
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
		// 三点十五分 is a clock reading, not a decimal.
		if idx := indexRune(run, '点'); idx >= 0 && j < len(runes) && runes[j] == '分' {
			hour, okH := parseChineseInt(run[:idx])
			minute, okM := parseChineseInt(run[idx+1:])
			if okH && okM {
				out = append(out,
					Found{hour, string(run[:idx]) + "点"},
					Found{minute, string(run[idx+1:]) + "分"})
				if conv, ok := clockConversion(hour); ok {
					out = append(out, Found{conv, string(run[:idx]) + "点"})
				}
				i = j
				continue
			}
		}
		value, ok := parseChinese(run)
		if !ok {
			i = j
			continue
		}
		if isWeekdayNumber(runes, i, j, value) {
			i = j
			continue // 周五 is Friday, not a quantity
		}
		out = append(out, Found{value, surface})
		if j < len(runes) && runes[j] == '点' &&
			value == float64(int64(value)) && value >= 0 && value <= 24 {
			// Clock hour: 十点 / 三点半 / 十五点15分.
			if conv, ok := clockConversion(value); ok {
				out = append(out, Found{conv, surface + "点"})
			}
			switch {
			case j+1 < len(runes) && runes[j+1] == '半':
				out = append(out, Found{30, surface + "点半"})
			case j+1 < len(runes) && (isDigitRune(runes[j+1]) || isChineseNumeral(runes[j+1])):
				// Minutes follow as their own number.
			default:
				out = append(out, Found{0, surface + "点"})
			}
		} else {
			// 三天半 / 三个半小时 / 三小时半: 半 right after a number
			// (optionally past a measure word) also allows .5 forms.
			k := j
			if k+1 < len(runes) && (string(runes[k:k+2]) == "小时" || string(runes[k:k+2]) == "分钟") {
				k += 2
			} else if k < len(runes) && strings.ContainsRune("天个周月年", runes[k]) {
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

// vagueChinese reports whether 几 at runes[i] states a vague duration
// (几天后, 几小时内, 过几天), matching "a few days". A bare question
// (需要几天) does not: answering it with "a few days" is fabrication.
func vagueChinese(runes []rune, i int) (string, bool) {
	k := i + 1
	if k+1 < len(runes) && (string(runes[k:k+2]) == "小时" || string(runes[k:k+2]) == "分钟") {
		k += 2
	} else if k < len(runes) && strings.ContainsRune("天日周月年秒", runes[k]) {
		k++
	} else {
		return "", false
	}
	if i > 0 && runes[i-1] == '过' {
		return string(runes[i:k]), true
	}
	if k < len(runes) && strings.ContainsRune("后内前", runes[k]) {
		return string(runes[i:k]), true
	}
	return "", false
}

func parseChinese(run []rune) (float64, bool) {
	// Decimal: 三点五, 三点一四, with an optional unit: 三点五万.
	if idx := indexRune(run, '点'); idx >= 0 {
		intPart, ok := parseChineseInt(run[:idx])
		if !ok {
			return 0, false
		}
		frac := ""
		rest := run[idx+1:]
		for n, r := range rest {
			if unit, isUnit := chineseUnit(r); isUnit {
				if n == 0 || n != len(rest)-1 {
					return 0, false
				}
				v, err := strconv.ParseFloat(
					strconv.FormatFloat(intPart, 'f', -1, 64)+"."+frac, 64)
				return v * unit, err == nil
			}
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

func chineseUnit(r rune) (float64, bool) {
	if unit, ok := chineseSmallUnits[r]; ok {
		return unit, true
	}
	unit, ok := chineseBigUnits[r]
	return unit, ok
}

// unitToken is one piece of a Chinese-unit number: a digit value
// (Arabic or Chinese) or a unit (十百千万亿).
type unitToken struct {
	value  float64 // digit value, when isUnit is false
	unit   float64 // unit multiplier, when isUnit is true
	isUnit bool
	single bool // written as one digit (二, 2), so shorthand may apply
	zero   bool // 零 or 0, a placeholder that blocks shorthand
}

// parseUnitTokens evaluates digit/unit tokens: 三万五千, 3万5千,
// 2亿5千万, and shorthand with the final unit omitted (一万二 =
// 12000, 一百二万 = 1200000, 3万5 = 35000). A 零 placeholder keeps
// the literal reading (一万零二 = 10002).
func parseUnitTokens(toks []unitToken) (float64, bool) {
	if len(toks) == 0 {
		return 0, false
	}
	if len(toks) == 1 && toks[0].isUnit {
		return toks[0].unit, true // 十 or 万 standing alone, as before
	}
	var total, section float64
	pending := -1.0
	pendingSingle, pendingAfterUnit, pendingAfterZero := false, false, false
	lastUnit := 0.0
	for idx, tok := range toks {
		if !tok.isUnit {
			if pending >= 0 {
				// Only a 零 placeholder may precede another digit
				// (一万零二); anything else is not one number.
				if pending != 0 {
					return 0, false
				}
				pending, pendingSingle, pendingAfterZero = tok.value, tok.single, true
				continue
			}
			pending, pendingSingle = tok.value, tok.single
			pendingAfterUnit = idx > 0 && toks[idx-1].isUnit
			pendingAfterZero = false
			continue
		}
		if tok.unit < 1e4 { // small unit 十百千
			if pending < 0 {
				if idx != 0 {
					return 0, false // 万千 and the like
				}
				pending, pendingSingle = 1, false // 十五, 千万
			}
			section += pending * tok.unit
			pending, lastUnit = -1, tok.unit
			continue
		}
		// Big unit 万亿.
		if pending >= 0 {
			if pendingAfterUnit && pending != float64(int64(pending)) {
				return 0, false
			}
			if pendingAfterUnit && pendingSingle && !pendingAfterZero &&
				lastUnit >= 10 && lastUnit < tok.unit {
				section += pending * (lastUnit / 10) // 一百二万 shorthand
			} else {
				section += pending
			}
			pending = -1
		}
		if section == 0 {
			if total > 0 {
				return 0, false // 一万亿 and the like: not read
			}
			section = 1
		}
		total += section * tok.unit
		section, lastUnit = 0, tok.unit
	}
	if pending >= 0 {
		if pendingAfterUnit && pending != float64(int64(pending)) {
			return 0, false
		}
		if pendingAfterUnit && pendingSingle && !pendingAfterZero && lastUnit >= 10 {
			section += pending * (lastUnit / 10) // 一万二 / 3万5 shorthand
		} else {
			section += pending
		}
	}
	return total + section, true
}

func parseChineseInt(run []rune) (float64, bool) {
	if len(run) == 0 {
		return 0, false
	}
	hasUnit := false
	for _, r := range run {
		if _, ok := chineseUnit(r); ok {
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
	var toks []unitToken
	for _, r := range run {
		if d, ok := chineseDigits[r]; ok {
			toks = append(toks, unitToken{value: d, single: true, zero: d == 0})
		} else if unit, ok := chineseUnit(r); ok {
			toks = append(toks, unitToken{unit: unit, isUnit: true})
		} else {
			return 0, false
		}
	}
	return parseUnitTokens(toks)
}

// extractMixed reads numbers mixing Arabic digits with Chinese units
// (3万, 2.5万, 3万5, 1万5千, 2亿5千万, 三万5千) as single values and
// masks them, so the other passes do not re-read the pieces. Pure
// Chinese and pure Arabic numbers are left to their own passes.
func extractMixed(text string) ([]Found, string) {
	runes := []rune(text)
	masked := []rune(text)
	var out []Found
	for i := 0; i < len(runes); {
		starts := isDigitRune(runes[i]) || isChineseNumeral(runes[i]) ||
			(runes[i] == '.' && i+1 < len(runes) && isDigitRune(runes[i+1]))
		if !starts {
			i++
			continue
		}
		var toks []unitToken
		hasArabic, hasUnit := false, false
		j := i
		for j < len(runes) {
			r := runes[j]
			if isDigitRune(r) || (r == '.' && j+1 < len(runes) && isDigitRune(runes[j+1])) {
				end := j
				seenDot := false
				for end < len(runes) {
					c := runes[end]
					if isDigitRune(c) {
						end++
					} else if c == ',' && end+1 < len(runes) && isDigitRune(runes[end+1]) &&
						end > j && isDigitRune(runes[end-1]) {
						end++
					} else if c == '.' && !seenDot && end+1 < len(runes) && isDigitRune(runes[end+1]) {
						seenDot = true
						end++
					} else {
						break
					}
				}
				raw := strings.ReplaceAll(string(runes[j:end]), ",", "")
				value, err := strconv.ParseFloat(raw, 64)
				if err != nil {
					break
				}
				toks = append(toks, unitToken{
					value: value, single: end-j == 1, zero: value == 0,
				})
				hasArabic = true
				j = end
				continue
			}
			if d, ok := chineseDigits[r]; ok {
				toks = append(toks, unitToken{value: d, single: true, zero: d == 0})
				j++
				continue
			}
			if unit, ok := chineseUnit(r); ok {
				toks = append(toks, unitToken{unit: unit, isUnit: true})
				hasUnit = true
				j++
				continue
			}
			break
		}
		if hasArabic && hasUnit && len(toks) > 0 && !toks[0].isUnit {
			if value, ok := parseUnitTokens(toks); ok {
				out = append(out, Found{value, string(runes[i:j])})
				for m := i; m < j; m++ {
					masked[m] = ' '
				}
				i = j
				continue
			}
		}
		i++
	}
	return out, string(masked)
}

func indexRune(rs []rune, target rune) int {
	for i, r := range rs {
		if r == target {
			return i
		}
	}
	return -1
}
