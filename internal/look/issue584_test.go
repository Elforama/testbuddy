package look

import "testing"

func TestIssue584ReadAContentEditableField(t *testing.T) {
	w := web(
		nd(1, "div", rect(100, 100, 600, 140), desc("Note"), text("Buy milk"), asVal("Buy milk"), editable, click),
		nd(1, "div", rect(100, 200, 600, 260), desc("List"), asVal("a\n\nb"), editable, click),
		nd(1, "div", rect(100, 300, 600, 340), desc("Line"), text("Inner line"), editable, click),
		nd(1, "input:text", rect(100, 400, 600, 440), desc("Town"), text("Town"), editable, click),
		nd(1, "textarea", rect(100, 500, 600, 540), desc("Bio"), text("Bio"), editable, click),
	)
	expectReading(t, w, "Note", "Buy milk", "field", 1)
	expectReading(t, w, "List", "a\n\nb", "field", 1)
	expectReading(t, w, "Line", "Inner line", "field", 1)
	expectReading(t, w, "Town", "", "field", 1)
	expectReading(t, w, "Bio", "", "field", 1)
}
