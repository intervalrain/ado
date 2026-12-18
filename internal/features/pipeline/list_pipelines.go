package pipeline

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/rainhu/ado/internal/api"
	"github.com/rainhu/ado/internal/cqrs"
	"github.com/rainhu/ado/internal/util"
)

const ListRequestName = "ListPipelines"

type ListPipelinesRequest struct {
	DefinitionID int    // 0 means list all definitions with latest build
	Top          int    // number of recent builds to show (used with DefinitionID)
	RunBranch    string // with DefinitionID: queue a run on this branch
	FailuresOf   int    // a build number: show its failed records
}

func (r *ListPipelinesRequest) RequestName() string { return ListRequestName }

type ListPipelinesHandler struct {
	client *api.Client
}

func NewListPipelinesHandler(client *api.Client) *ListPipelinesHandler {
	return &ListPipelinesHandler{client: client}
}

type pipelineRow struct {
	id, pipeline, build, branch, status, result, duration, finished, triggeredBy, stages string
}

var headerRow = pipelineRow{"ID", "Pipeline", "Build", "Branch", "Status", "Result", "Duration", "Finished", "Triggered By", "Stages"}

func (r pipelineRow) columns() []string {
	return []string{r.id, r.pipeline, r.build, r.branch, r.status, r.result, r.duration, r.finished, r.triggeredBy, r.stages}
}

// finishedLabel is the build's finish time in UTC, "-" while it runs.
func finishedLabel(b api.Build) string {
	if b.FinishTime == nil {
		return "-"
	}
	return b.FinishTime.UTC().Format("2006-01-02 15:04Z")
}

// buildRow describes one build; id is its definition, the value `ado pipeline -i` takes.
func buildRow(b api.Build) pipelineRow {
	return pipelineRow{
		id:          strconv.Itoa(b.DefinitionID),
		pipeline:    b.DefinitionName,
		build:       fmt.Sprintf("#%d", b.ID),
		branch:      b.BranchName(),
		status:      b.StatusLabel(),
		result:      fmt.Sprintf("%s %s", b.ResultIcon(), b.ResultLabel()),
		duration:    b.Duration(),
		finished:    finishedLabel(b),
		triggeredBy: b.RequestedBy,
		stages:      b.StagesLabel(),
	}
}

// definitionRow describes a definition by its latest build, or by dashes when it has none.
func definitionRow(def api.PipelineDefinition, latest *api.Build) pipelineRow {
	if latest == nil {
		return pipelineRow{strconv.Itoa(def.ID), def.Name, "-", "-", "-", "-", "-", "-", "-", "-"}
	}
	row := buildRow(*latest)
	row.id, row.pipeline = strconv.Itoa(def.ID), def.Name
	return row
}

func (h *ListPipelinesHandler) Handle(ctx context.Context, req cqrs.Request, w io.Writer) error {
	r := req.(*ListPipelinesRequest)

	if r.FailuresOf > 0 {
		failures, err := h.client.GetBuildFailures(r.FailuresOf)
		if err != nil {
			return err
		}
		writeFailures(w, r.FailuresOf, failures)
		return nil
	}
	if strings.TrimSpace(r.RunBranch) != "" {
		if r.DefinitionID <= 0 {
			return fmt.Errorf("--run needs the pipeline definition: -i <id>")
		}
		run, err := h.client.RunPipeline(r.DefinitionID, r.RunBranch)
		if err != nil {
			return err
		}
		fmt.Fprintf(w, "Queued run #%d %s (%s) of definition %d\n", run.ID, run.Name, run.State, r.DefinitionID)
		return nil
	}
	if r.DefinitionID > 0 {
		return h.showBuilds(w, r.DefinitionID, r.Top)
	}
	return h.showDefinitions(w)
}

func (h *ListPipelinesHandler) showDefinitions(w io.Writer) error {
	defs, err := h.client.ListPipelineDefinitions()
	if err != nil {
		return err
	}
	if len(defs) == 0 {
		fmt.Fprintln(w, "No pipeline definitions found.")
		return nil
	}

	// Collect definition IDs and fetch latest builds
	ids := make([]int, len(defs))
	for i, d := range defs {
		ids[i] = d.ID
	}

	latest, err := h.client.GetLatestBuilds(ids)
	if err != nil {
		return err
	}

	// Fetch stage progress for running builds
	for defID, b := range latest {
		if strings.EqualFold(b.Status, "inProgress") {
			if sp, err := h.client.GetBuildTimeline(b.ID); err == nil && sp != nil {
				b.Stages = sp
				latest[defID] = b
			}
		}
	}

	fmt.Fprintf(w, "Found %d pipeline(s):\n\n", len(defs))

	rows := []pipelineRow{headerRow}
	for _, def := range defs {
		var b *api.Build
		if lb, ok := latest[def.ID]; ok {
			b = &lb
		}
		rows = append(rows, definitionRow(def, b))
	}

	printTable(w, rows)
	return nil
}

func (h *ListPipelinesHandler) showBuilds(w io.Writer, definitionID int, top int) error {
	if top <= 0 {
		top = 5
	}

	builds, err := h.client.ListBuilds([]int{definitionID}, top)
	if err != nil {
		return err
	}
	if len(builds) == 0 {
		fmt.Fprintf(w, "No builds found for definition %d.\n", definitionID)
		return nil
	}

	fmt.Fprintf(w, "Recent builds for %s (definition %d):\n\n", builds[0].DefinitionName, definitionID)

	rows := []pipelineRow{headerRow}
	for _, b := range builds {
		// Fetch stage progress for running builds
		if strings.EqualFold(b.Status, "inProgress") {
			if sp, err := h.client.GetBuildTimeline(b.ID); err == nil && sp != nil {
				b.Stages = sp
			}
		}
		if b.DefinitionID == 0 {
			b.DefinitionID = definitionID
		}
		rows = append(rows, buildRow(b))
	}

	printTable(w, rows)
	return nil
}

func printTable(w io.Writer, rows []pipelineRow) {
	colCount := len(headerRow.columns())
	widths := make([]int, colCount)
	for _, r := range rows {
		for i, c := range r.columns() {
			dw := util.DisplayWidth(c)
			if dw > widths[i] {
				widths[i] = dw
			}
		}
	}

	// Print header
	printPipelineRow(w, widths, rows[0])

	// Print separator
	var sep strings.Builder
	for i, width := range widths {
		if i > 0 {
			sep.WriteString("  ")
		}
		sep.WriteString(strings.Repeat("-", width))
	}
	sep.WriteString("\n")
	fmt.Fprint(w, sep.String())

	// Print data rows
	for _, r := range rows[1:] {
		printPipelineRow(w, widths, r)
	}
}

func printPipelineRow(w io.Writer, widths []int, r pipelineRow) {
	cols := r.columns()
	for i, c := range cols {
		if i > 0 {
			fmt.Fprint(w, "  ")
		}
		fmt.Fprint(w, util.PadRight(c, widths[i]))
	}
	fmt.Fprint(w, "\n")
}

func writeFailures(w io.Writer, buildID int, failures []api.BuildFailure) {
	if len(failures) == 0 {
		fmt.Fprintf(w, "Build #%d has no failed stage, job or task.\n", buildID)
		return
	}
	fmt.Fprintf(w, "Failed in build #%d:\n", buildID)
	for _, f := range failures {
		fmt.Fprintf(w, "  %-8s %s\n", f.Type, f.Name)
		for _, e := range f.Errors {
			fmt.Fprintf(w, "           ! %s\n", e)
		}
	}
}
