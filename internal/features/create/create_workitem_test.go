package create

import "testing"

func TestFieldOps_ReproStepsGoToTheBugField(t *testing.T) {
	ops := fieldOps(&CreateWorkItemRequest{Title: "t", Type: "Bug", ReproSteps: "<p>steps</p>"})
	for _, op := range ops {
		if op.Path == "/fields/Microsoft.VSTS.TCM.ReproSteps" {
			if op.Value != "<p>steps</p>" {
				t.Fatalf("repro value = %v", op.Value)
			}
			return
		}
	}
	t.Fatalf("no ReproSteps op in %+v", ops)
}

func TestFieldOps_NoReproWhenEmpty(t *testing.T) {
	for _, op := range fieldOps(&CreateWorkItemRequest{Title: "t", Type: "Task"}) {
		if op.Path == "/fields/Microsoft.VSTS.TCM.ReproSteps" {
			t.Fatalf("unexpected ReproSteps op: %+v", op)
		}
	}
}
