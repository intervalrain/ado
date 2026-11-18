package cmd

import (
	"reflect"
	"testing"
)

func TestResolveSearchTypes_AcceptsNewAliasesAndCommaLists(t *testing.T) {
	got, err := resolveSearchTypes([]string{"story,feature", "epic"})
	if err != nil {
		t.Fatalf("resolveSearchTypes: %v", err)
	}
	want := []string{"User Story", "Feature", "Epic"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestResolveSearchTypes_RejectsUnknownType(t *testing.T) {
	if _, err := resolveSearchTypes([]string{"saga"}); err == nil {
		t.Fatal("expected an error for an unknown type")
	}
}
