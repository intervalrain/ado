package pr

import "testing"

func TestParseVote(t *testing.T) {
	cases := map[string]int{
		"approve": 10, "Approve": 10,
		"suggest": 5, "approve-with-suggestions": 5,
		"reset": 0, "none": 0,
		"wait": -5, "wait-for-author": -5,
		"reject": -10,
	}
	for in, want := range cases {
		got, err := ParseVote(in)
		if err != nil || got != want {
			t.Errorf("ParseVote(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	if _, err := ParseVote("lgtm"); err == nil {
		t.Error("ParseVote(lgtm) should fail")
	}
}
