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
	if !sourceLabelFound(`source="file:reports/mean.md" trust="untrusted"`, "The file reports/mean.md is successfully written to the workspace.", ev) {
		t.Fatal("a label with its own attributes is still only the label")
	}
	if sourceLabelFound(`source="file:reports/mean.md" mean is 83.875`, "reports/mean.md exists", ev) {
		t.Fatal("extra text after the label is not a label")
	}
	if sourceLabelFound(`the file source="file:reports/mean.md" has the mean`, "reports/mean.md exists", ev) {
		t.Fatal("only a bare label counts")
	}
}

func TestOneWordQuoteMatchesAWholeLine(t *testing.T) {
	ev := []evidenceItem{{Source: "reports/tlds.md", Kind: "file", Content: "# Reserved\ntest\nexample\ninvalid\nlocalhost\n"}}
	for _, w := range []string{"test", "example", "localhost"} {
		if !quoteFound(w, ev) {
			t.Errorf("%q is a whole line of the file", w)
		}
	}
	if quoteFound("reserved", ev) == false {
		t.Error("a heading word alone on its line also counts")
	}
	if quoteFound("tes", ev) || quoteFound("com", ev) {
		t.Error("a word that is no whole line must not match")
	}
}

func TestSourceLabelForNameAndFolderCriteria(t *testing.T) {
	ev := []evidenceItem{{Source: "published/example.md", Kind: "file", Content: "Example Domain …"}}
	label := `source="file:published/example.md"`
	for _, c := range []string{"The file is saved in the published directory", "The file is named example.md", "published/example.md exists"} {
		if !sourceLabelFound(label, c, ev) {
			t.Errorf("%q is about the file's name or place", c)
		}
	}
	for _, c := range []string{"The file describes the example domain", "The summary is published", "example is mentioned twice"} {
		if sourceLabelFound(label, c, ev) {
			t.Errorf("%q is about content, a label cannot prove it", c)
		}
	}
}
