package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rainhu/ado/internal/config"
)

// Why a build failed could not be read with `ado` (tool-gaps #43): the timeline was used
// only for the running stage. Failed records come back stage, job, task, with their errors.
func TestGetBuildFailures_ListsFailedRecordsWithTheirErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/p/_apis/build/builds/40136/timeline") {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"records":[
		 {"id":"t1","parentId":"j1","type":"Task","name":"helm upgrade","order":3,"state":"completed","result":"failed",
		  "issues":[{"type":"warning","message":"slow"},{"type":"error","message":"UPGRADE FAILED: timed out"}]},
		 {"id":"s1","type":"Stage","name":"Deploy","order":4,"state":"completed","result":"failed","issues":[]},
		 {"id":"j1","parentId":"s1","type":"Job","name":"deploy_k8s","order":1,"state":"completed","result":"failed"},
		 {"id":"s0","type":"Stage","name":"Build","order":1,"state":"completed","result":"succeeded"},
		 {"id":"t2","parentId":"j1","type":"Task","name":"login","order":1,"state":"completed","result":"succeeded"}]}`))
	}))
	defer srv.Close()

	c := NewClient(&config.Config{Org: srv.URL, Project: "p", PAT: "x"})
	got, err := c.GetBuildFailures(40136)
	if err != nil {
		t.Fatalf("GetBuildFailures: %v", err)
	}
	if len(got) != 3 || got[0].Type != "Stage" || got[1].Type != "Job" || got[2].Name != "helm upgrade" {
		t.Fatalf("got = %+v", got)
	}
	if len(got[2].Errors) != 1 || got[2].Errors[0] != "UPGRADE FAILED: timed out" {
		t.Errorf("errors = %v", got[2].Errors)
	}
}
