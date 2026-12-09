package engine

import "testing"

func TestNoOtherFilesCriterion(t *testing.T) {
	for _, c := range []string{"No other files are written.", "No other files were modified or created.", "no other file is created in the workspace",
		"No other files written, created or modified"} {
		if !noOtherFilesCriterion(c) {
			t.Errorf("%q not recognized", c)
		}
	}
	for _, c := range []string{"No other files are written except the report", "Other files are written", "No errors are written."} {
		if noOtherFilesCriterion(c) {
			t.Errorf("%q wrongly recognized", c)
		}
	}
}

func TestSourceLabelFound(t *testing.T) {
	ev := []evidenceItem{{Source: "reports/mean.md", Kind: "file", Content: "Mean: 83.875"}, {Source: "https://www.rfc-editor.org/rfc/rfc2606.txt", Kind: "observation", Content: "…"}}
	if !sourceLabelFound(`source="file:reports/mean.md"`, "reports/mean.md exists in the workspace.", ev) {
		t.Fatal("a label of a written file proves a criterion about that file")
	}
	if !sourceLabelFound(`source="file:reports/mean.md"`, "The file path is exactly reports/mean.md.", ev) {
		t.Fatal("path criterion")
	}
	if sourceLabelFound(`source="file:reports/mean.md"`, "The average score is computed correctly from data/scores.json.", ev) {
		t.Fatal("a label must never prove a claim about content")
	}
	if sourceLabelFound(`source="file:reports/other.md"`, "reports/other.md exists", ev) {
		t.Fatal("a file the task did not write")
	}
	if sourceLabelFound(`source="observation:reports/mean.md"`, "reports/mean.md exists", ev) {
		t.Fatal("kind must match")
	}
	if sourceLabelFound(`the file source="file:reports/mean.md" has the mean`, "reports/mean.md exists", ev) {
		t.Fatal("only a bare label counts")
	}
}
