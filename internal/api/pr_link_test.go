package api

import "testing"

func TestPRArtifactURL(t *testing.T) {
	got := PRArtifactURL("p-1", "r-1", 9777)
	want := "vstfs:///Git/PullRequestId/p-1%2Fr-1%2F9777"
	if got != want {
		t.Errorf("PRArtifactURL = %q, want %q", got, want)
	}
}
