package numberguard

import "testing"

func TestExtractNumbers(t *testing.T) {
	cases := []struct {
		text string
		want []float64
	}{
		{"thirty", []float64{30}},
		{"twenty-five", []float64{25}},
		{"one hundred and twenty-three", []float64{123}},
		{"two thousand twenty-six", []float64{2026}},
		{"three point five", []float64{3.5}},
		{"1,000", []float64{1000}},
		{"30 thousand", []float64{30000}},
		{"December 27th, 2026", []float64{27, 2026}},
		{"二十五", []float64{25}},
		{"一百二十三", []float64{123}},
		{"三万五千", []float64{35000}},
		{"十万", []float64{100000}},
		{"二零二六", []float64{2026}},
		{"三点一四", []float64{3.14}},
		{"一些事情一起处理", nil},                         // idiom 一 is not a quantity
		{"万一不行", nil},                             // 万一 is not a quantity
		{"once you confirm", nil},                 // excluded on purpose
		{"first of all", nil},                     // ordinal words excluded
		{"a week", []float64{1}},                  // a/an + time unit counts (= 一周)
		{"a second", nil},                         // 等一下 politeness, excluded
		{"have a nice day", nil},                  // a not right before the unit
		{"twenty. Five people", []float64{20, 5}}, // sentence break splits
	}
	for _, c := range cases {
		got := extractNumbers(c.text)
		if len(got) != len(c.want) {
			t.Errorf("%q: got %v, want %v", c.text, got, c.want)
			continue
		}
		for i := range got {
			if got[i].Value != c.want[i] {
				t.Errorf("%q: got %v, want %v", c.text, got, c.want)
				break
			}
		}
	}
}
