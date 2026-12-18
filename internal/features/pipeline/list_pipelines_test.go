package pipeline

import (
	"strings"
	"testing"
	"time"

	"github.com/rainhu/ado/internal/api"
)

func TestDefinitionRow_ShowsTheDefinitionIDThatDashIExpects(t *testing.T) {
	fin := time.Date(2026, 12, 18, 1, 53, 0, 0, time.UTC)
	b := api.Build{ID: 40084, Status: "completed", Result: "partiallySucceeded", SourceBranch: "refs/heads/release/v1.2.3", FinishTime: &fin}
	row := definitionRow(api.PipelineDefinition{ID: 512, Name: "[SIT] weda_core_data_stream"}, &b)
	if row.id != "512" || row.build != "#40084" || row.finished != "2026-12-18 01:53Z" {
		t.Errorf("row = %+v", row)
	}
	if none := definitionRow(api.PipelineDefinition{ID: 7, Name: "x"}, nil); none.id != "7" || none.build != "-" || none.finished != "-" {
		t.Errorf("no build: %+v", none)
	}
}

func TestBuildRow_ShowsWhenTheBuildFinished(t *testing.T) {
	fin := time.Date(2026, 12, 17, 11, 40, 0, 0, time.FixedZone("TW", 8*3600))
	row := buildRow(api.Build{ID: 1, DefinitionID: 512, FinishTime: &fin})
	if row.id != "512" || row.finished != "2026-12-17 03:40Z" {
		t.Errorf("row = %+v", row)
	}
	if running := buildRow(api.Build{ID: 2, Status: "inProgress"}); running.finished != "-" {
		t.Errorf("running = %+v", running)
	}
}

func TestHandle_RunWithoutADefinitionIsRefusedBeforeAnyCall(t *testing.T) {
	h := &ListPipelinesHandler{} // no client: a call would panic
	err := h.Handle(nil, &ListPipelinesRequest{RunBranch: "release/v1.3.0"}, nil)
	if err == nil || !strings.Contains(err.Error(), "-i") {
		t.Errorf("err = %v", err)
	}
}

func TestWriteFailures_ShowsEachFailedRecordAndItsErrors(t *testing.T) {
	var b strings.Builder
	writeFailures(&b, 40136, []api.BuildFailure{{Type: "Stage", Name: "Deploy"}, {Type: "Task", Name: "helm", Errors: []string{"timed out"}}})
	if out := b.String(); !strings.Contains(out, "Failed in build #40136") || !strings.Contains(out, "Deploy") || !strings.Contains(out, "! timed out") {
		t.Errorf("out = %q", out)
	}
	b.Reset()
	writeFailures(&b, 1, nil)
	if !strings.Contains(b.String(), "no failed") {
		t.Errorf("out = %q", b.String())
	}
}
