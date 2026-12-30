package numberguard

import (
	"reflect"
	"testing"
)

// Legitimate translations that 0.1.14 flagged (false positives), plus
// the vague-duration forms that must now pass only when the points
// actually say so. Each case is Invented(output, points) == nil.
func TestFixLegitimatePass(t *testing.T) {
	cases := []struct{ points, output string }{
		// Arabic digits + Chinese units.
		{"价格3万", "The price is 30,000 yuan."},
		{"价格3万", "The price is 30 thousand yuan."},
		{"价格10万", "The price is 100,000 yuan."},
		{"价格2.5万", "The price is 25,000 yuan."},
		{"价格3千", "The price is 3,000 yuan."},
		{"价格3百元", "The price is 300 yuan."},
		{"预算5亿", "The budget is 500 million."},
		{"预算5亿", "The budget is 500,000,000."},
		{"价格3万5", "The price is 35,000 yuan."},
		{"价格1万5千", "The price is 15,000 yuan."},
		{"预算2亿5千万", "The budget is 250,000,000."},
		{"价格三万5千", "The price is 35,000 yuan."},
		{"价格3万五", "The price is 35,000 yuan."},
		{"价格三点五万", "The price is 35,000 yuan."},
		// Clock times and 半 durations.
		{"上午10点开会", "The meeting is at 10:00 a.m."},
		{"十点开会", "The meeting is at 10:00."},
		{"下午3点半开会", "The meeting is at 3:30 p.m."},
		{"三点半开会", "The meeting is at 3:30."},
		{"三点半开会", "The meeting is at half past three."},
		{"1个半小时后到", "I will arrive in 1.5 hours."},
		{"1个半小时后到", "I will arrive in one and a half hours."},
		{"3天半交货", "Delivery in 3.5 days."},
		{"三天半交货", "Delivery in 3.5 days."},
		{"15点开会", "The meeting is at 3 p.m."},
		{"15点开会", "The meeting is at 15:00."},
		{"二十点开会", "The meeting is at 8 p.m."},
		{"三点十五分开会", "The meeting is at 3:15."},
		{"3点15分开会", "The meeting is at 3:15."},
		// Pronoun / idiom "one".
		{"请确认收到附件", "Please confirm you received the one I attached."},
		{"没人知道", "No one knows."},
		{"等一下", "Wait one second."},
		{"等一下", "Wait one moment, please."},
		{"这个怎么样", "How about this one?"},
		{"请看附件中的文件", "Please look at one of the files."},
		// Colloquial Chinese shorthand (final unit omitted).
		{"价格一万二", "The price is 12,000 yuan."},
		{"价格一百二", "The price is 120 yuan."},
		{"价格三万五", "The price is 35,000 yuan."},
		{"价格两百五", "The price is 250 yuan."},
		{"价格一百二万", "The price is 1,200,000 yuan."},
		{"价格一万零二", "The price is 10,002 yuan."}, // 零 blocks shorthand
		// a/an/couple/few + time unit, when the points say it.
		{"一周后交货", "Delivery in a week."},
		{"一个小时后到", "I will arrive in an hour."},
		{"一天后回复", "I will reply in a day."},
		{"祝你今天愉快", "Have a nice day!"},
		{"半天内回复", "I will reply within half a day."},
		{"每周开会", "We meet once a week."},
		{"几天后交货", "Delivery in a few days."},
		{"两天后交货", "Delivery in a couple of days."},
		{"两小时后到", "I will arrive in a couple of hours."},
		{"半小时后到", "I will arrive in half an hour."},
		// Weekday names are not quantities, but 一周五天 is.
		{"周5发货", "We ship on Friday."},
		{"一周五天工作", "We work five days a week."},
		{"价格3万元，5千元是定金", "The price is 30,000 yuan, and 5,000 yuan is the deposit."},
	}
	for _, c := range cases {
		t.Run(c.points+" -> "+c.output, func(t *testing.T) {
			if bad := Invented(c.output, c.points); len(bad) != 0 {
				t.Errorf("Invented(%q, %q) = %v, want clean", c.output, c.points, Surfaces(bad))
			}
		})
	}
}

// Fabrications that must stay flagged: the original 30-minutes case,
// its vague-duration variants, weekday numbers reused as durations,
// and wrong values near the newly-allowed forms.
func TestFixFabricationsStillFlagged(t *testing.T) {
	const ask = "我已准备好，请帮我执行重新安装操作，我需要知道这个操作需要多久能够完成"
	cases := []struct {
		points, output string
		want           []string
	}{
		{ask, "Please go ahead with the reinstallation. It will take approximately 30 minutes.", []string{"30"}},
		{ask, "It will take thirty minutes.", []string{"thirty"}},
		{ask, "It will take a week.", []string{"a week"}},
		{ask, "It will take an hour.", []string{"an hour"}},
		{ask, "It will take a couple of days.", []string{"a couple of days"}},
		{ask, "It will take a few days.", []string{"a few days"}},
		{ask, "It will take several days.", []string{"several days"}},
		{ask, "It will take one week.", []string{"one"}},
		{ask, "It will take one minute.", []string{"one"}},
		{"周五发货，请问需要多久", "It will take 5 days.", []string{"5"}},
		{"周五发货，请问需要多久", "It will take a week.", []string{"a week"}},
		{"星期五发货，请问需要多久", "It will take 5 days.", []string{"5"}},
		{"价格3万", "The price is 40,000 yuan.", []string{"40,000"}},
		{"上午10点开会", "The meeting is at 11:00 a.m.", []string{"11"}},
		{"下午3点半开会", "The meeting is at 4:30 p.m.", []string{"4"}},
		{"请确认收到附件", "Please confirm you received the one I attached. It takes one week.", []string{"one"}},
		{"等一下", "Wait one minute.", []string{"one"}}, // known limit, see README
		{"价格一万二", "The price is 13,000 yuan.", []string{"13,000"}},
		{"请问需要几天", "It will take a few days.", []string{"a few days"}},
	}
	for _, c := range cases {
		t.Run(c.points+" -> "+c.output, func(t *testing.T) {
			got := Surfaces(Invented(c.output, c.points))
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("Invented(%q, %q) = %v, want %v", c.output, c.points, got, c.want)
			}
		})
	}
}

// Conversions the guard still does not recognize. These stay flagged
// (one retry, then a visible warning) rather than being guessed at.
func TestKnownLimitsStillFlagged(t *testing.T) {
	cases := []struct {
		points, output string
		want           []string
	}{
		{"打八折", "It is 20% off.", []string{"20"}},
		{"半小时后到", "I will arrive in 30 minutes.", []string{"30"}},
		{"两周后交货", "Delivery in 14 days.", []string{"14"}},
	}
	for _, c := range cases {
		t.Run(c.points+" -> "+c.output, func(t *testing.T) {
			got := Surfaces(Invented(c.output, c.points))
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("Invented(%q, %q) = %v, want %v", c.output, c.points, got, c.want)
			}
		})
	}
}
