package content

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"unicode/utf8"
)

// globalGuidanceLimit is the size budget of the always-loaded global guidance.
// Each session and each role child loads it whole, and each prune before this
// budget existed grew back within weeks, so a new rule goes to a leaf and the
// core keeps only what must act unread. A loading budget, not a host limit: no
// supported host cuts the core at this size, and it changes only by the user's
// decision, never in the change that needs the room.
const globalGuidanceLimit = 30000

// globalGuidanceSizeProblem returns the failure for a global core of size
// bytes, or "" when it fits, naming where a new rule goes.
func globalGuidanceSizeProblem(label string, size int64) string {
	if size <= globalGuidanceLimit {
		return ""
	}
	return fmt.Sprintf("%s: %d bytes, over the %d-byte budget: move the rule's procedure to a rule leaf or its skill and keep in the global core only its invariant, when it must act without the leaf being read (AGENTS.md «Guidance structure»); raising the budget is the user's decision", label, size, globalGuidanceLimit)
}

// globalGuidanceProblem measures root/content/guidance/global.md and returns
// its size and, when it exceeds the budget, the problem message.
func globalGuidanceProblem(root string) (int, string, error) {
	data, err := os.ReadFile(filepath.Join(root, "content", "guidance", "global.md"))
	if err != nil {
		return 0, "", err
	}
	return len(data), globalGuidanceSizeProblem("content/guidance/global.md", int64(len(data))), nil
}

// TestGlobalGuidanceSize enforces the budget and reports the size. Source size
// does not establish host loading or actual token use; the plan/build reading
// ceiling is checked by TestRequiredProcedureReadingFootprint.
func TestGlobalGuidanceSize(t *testing.T) {
	size, problem, err := globalGuidanceProblem("../..")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile("../../content/guidance/global.md")
	t.Logf("content/guidance/global.md: %d bytes, %d characters", size, utf8.RuneCount(data))
	if problem != "" {
		t.Error(problem)
	}
}
