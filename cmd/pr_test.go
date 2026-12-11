package cmd

import (
	"strings"
	"testing"
)

func TestCheckPRTitle_RefusesBareReadActionWord(t *testing.T) {
	for _, word := range []string{"show", "list", "view", "get", "status", "ls", "Show", "  LIST  "} {
		if err := checkPRTitle([]string{word}); err == nil {
			t.Errorf("checkPRTitle(%q) = nil, want an error refusing it as a title", word)
		}
	}
}

func TestCheckPRTitle_HintIncludesNumericFollowingArg(t *testing.T) {
	err := checkPRTitle([]string{"show", "1234"})
	if err == nil {
		t.Fatal(`checkPRTitle("show", "1234") = nil, want an error`)
	}
	msg := err.Error()
	for _, want := range []string{`"show" looks like a command, not a PR title`, "ado pr --show 1234"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q should contain %q", msg, want)
		}
	}
}

func TestCheckPRTitle_HintWithoutIDWhenFollowingArgIsNotNumeric(t *testing.T) {
	err := checkPRTitle([]string{"list"})
	if err == nil {
		t.Fatal(`checkPRTitle("list") = nil, want an error`)
	}
	if !strings.Contains(err.Error(), "did you mean: ado pr") {
		t.Errorf("error %q should suggest the listing form", err.Error())
	}
}

func TestCheckPRTitle_AcceptsRealTitles(t *testing.T) {
	for _, title := range []string{
		"show the sensor list",
		"fix(api): list endpoint returns 500",
		"Status page",
		"showcase",
	} {
		if err := checkPRTitle([]string{title}); err != nil {
			t.Errorf("checkPRTitle(%q) = %v, want nil", title, err)
		}
	}
}
