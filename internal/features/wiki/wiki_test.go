package wiki

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rainhu/ado/internal/api"
)

func TestPrint_IndentsRepliesUnderTheirParent(t *testing.T) {
	var buf bytes.Buffer
	top := api.WikiComment{ID: 10, Text: "First\nline two"}
	top.CreatedBy.DisplayName = "Rain Hu"
	Print(&buf, []api.WikiComment{top, {ID: 11, ParentID: 10, Text: "Reply"}})
	out := buf.String()
	for _, want := range []string{"#10 Rain Hu", "  line two", "    #11 ", "(reply to #10)", "      Reply"} {
		if !strings.Contains(out, want) {
			t.Errorf("output misses %q\n%s", want, out)
		}
	}
}
