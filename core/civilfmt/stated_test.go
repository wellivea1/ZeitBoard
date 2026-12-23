package civilfmt

import (
	"slices"
	"testing"
)

func TestClockTimesAreReadBackFromASentence(t *testing.T) {
	for text, want := range map[string][]string{
		"Tomorrow from 8 to 9:30 PM.":                    {"8", "9:30 PM"},
		"Between **4:14 and 5:44 AM** on Thursday":       {"4:14", "5:44 AM"},
		"from 11 PM to 1 AM":                             {"11 PM", "1 AM"},
		"entre las 4:14 y las 5:44 a. m. del jueves":     {"5:44 a. m", "4:14"},
		"zwischen 04:14 und 05:44":                       {"04:14", "05:44"},
		"It takes 90 minutes on 2 days, by noon at best": {"noon"},
		"nothing at all":                                 nil,
	} {
		var got []string
		for _, stated := range StatedTimes(text) {
			got = append(got, stated.Text)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q gives %q, want %q", text, got, want)
		}
	}
}

func TestAStatedTimeIsNearOrLasts(t *testing.T) {
	evening := StatedTimes("tomorrow from 8 to 9:30 PM")
	if !evening[0].Near(20*60, 0) || !evening[0].Near(8*60+5, 5) || evening[0].Near(21*60, 5) {
		t.Errorf("8 of \"8 to 9:30 PM\" may be %v", evening[0].Minutes())
	}
	if !evening[0].Lasts(90) || evening[0].Lasts(60) || evening[1].Lasts(90) {
		t.Error("the length of 8 to 9:30 PM is read wrongly")
	}
	if !StatedTimes("from 11 PM to 1 AM")[0].Lasts(120) {
		t.Error("a range past midnight is read wrongly")
	}
}
