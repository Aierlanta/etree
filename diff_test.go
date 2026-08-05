// Copyright 2015-2019 Brett Vickers.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package etree

import (
	"strings"
	"testing"
)

func TestDeepEqualNilSafe(t *testing.T) {
	var a, b *Element
	if !a.DeepEqual(b) {
		t.Fatal("two nil elements should be equal")
	}
	if !ElementsDeepEqual(nil, nil) {
		t.Fatal("ElementsDeepEqual(nil, nil) should be true")
	}
	e := NewElement("x")
	if e.DeepEqual(nil) {
		t.Fatal("nil vs non-nil should not be equal")
	}
	if ElementsDeepEqual(nil, e) {
		t.Fatal("nil vs non-nil should not be equal")
	}
}

func TestDeepEqualStructural(t *testing.T) {
	a := NewElement("root")
	a.CreateAttr("id", "1")
	a.SetText("hello")
	c := a.CreateElement("child")
	c.SetText("c")

	b := a.Copy()
	if !a.DeepEqual(b) {
		t.Fatal("copy should be deep-equal")
	}

	b.CreateAttr("id", "2")
	if a.DeepEqual(b) {
		t.Fatal("different attr values should not be equal")
	}

	b = a.Copy()
	b.Tag = "other"
	if a.DeepEqual(b) {
		t.Fatal("different tags should not be equal")
	}

	b = a.Copy()
	b.Space = "ns"
	if a.DeepEqual(b) {
		t.Fatal("different namespaces should not be equal")
	}

	b = a.Copy()
	b.SetText("bye")
	if a.DeepEqual(b) {
		t.Fatal("different text should not be equal")
	}

	b = a.Copy()
	b.CreateElement("extra")
	if a.DeepEqual(b) {
		t.Fatal("different children should not be equal")
	}
}

func TestOpTypeString(t *testing.T) {
	cases := []struct {
		op OpType
		s  string
	}{
		{OpAdd, "add"},
		{OpRemove, "remove"},
		{OpReplace, "replace"},
		{OpMove, "move"},
		{OpUpdateAttr, "update-attr"},
		{OpUpdateText, "update-text"},
	}
	for _, c := range cases {
		if c.op.String() != c.s {
			t.Errorf("%v.String() = %q, want %q", c.op, c.op.String(), c.s)
		}
	}
}

func TestDiffOperationString(t *testing.T) {
	op := DiffOperation{Type: OpAdd, Path: "/root"}
	if s := op.String(); !strings.Contains(s, "ADD") || !strings.Contains(s, "/root") {
		t.Fatalf("unexpected String: %s", s)
	}
	op = DiffOperation{Type: OpMove, OldPath: "/a", NewPath: "/b"}
	if s := op.String(); !strings.Contains(s, "MOVE") || !strings.Contains(s, "/a") || !strings.Contains(s, "/b") {
		t.Fatalf("unexpected MOVE String: %s", s)
	}
	op = DiffOperation{Type: OpUpdateAttr, Path: "/root", AttrName: "id"}
	if s := op.String(); !strings.Contains(s, "UPDATE-ATTR") || !strings.Contains(s, "id") {
		t.Fatalf("unexpected UPDATE-ATTR String: %s", s)
	}
}

func TestDiffSummary(t *testing.T) {
	ops := []DiffOperation{
		{Type: OpAdd},
		{Type: OpAdd},
		{Type: OpRemove},
		{Type: OpUpdateText},
		{Type: OpUpdateAttr},
		{Type: OpReplace},
		{Type: OpMove},
	}
	s := NewDiffSummary(ops)
	if s.Additions() != 2 || s.Removals() != 1 || s.Modifications() != 3 || s.Moves() != 1 {
		t.Fatalf("counts: add=%d rem=%d mod=%d mov=%d", s.Additions(), s.Removals(), s.Modifications(), s.Moves())
	}
	if s.Total() != 7 || !s.HasChanges() {
		t.Fatal("total/hasChanges mismatch")
	}
	want := "2 additions, 1 removals, 3 modifications, 1 moves"
	if s.String() != want {
		t.Fatalf("String = %q, want %q", s.String(), want)
	}
	empty := NewDiffSummary(nil)
	if empty.HasChanges() {
		t.Fatal("empty summary should have no changes")
	}
}

func TestDefaultOptions(t *testing.T) {
	d := DefaultDiffOptions()
	if d.IdentityMode != IdentityPosition || d.KeyAttributes != nil || !d.IgnoreWhitespace || d.IgnoreOrder {
		t.Fatalf("unexpected DefaultDiffOptions: %+v", d)
	}
	m := DefaultMergeOptions()
	if m.DefaultResolution != ResolutionOurs || m.AutoResolve {
		t.Fatalf("unexpected DefaultMergeOptions: %+v", m)
	}
}

func TestConflictTypeString(t *testing.T) {
	if ConflictBothModified.String() != "both-modified" {
		t.Fatal(ConflictBothModified.String())
	}
	if ConflictModifyDelete.String() != "modify-delete" {
		t.Fatal(ConflictModifyDelete.String())
	}
	if ConflictStructural.String() != "structural" {
		t.Fatal(ConflictStructural.String())
	}
}

func TestMergeConflictResolve(t *testing.T) {
	c := &MergeConflict{OursValue: "o", TheirsValue: "t"}
	c.Resolve(ResolutionOurs, nil)
	if !c.Resolved || c.Resolution != "o" {
		t.Fatalf("ours resolve failed: %+v", c)
	}
	c.Resolved = false
	c.Resolve(ResolutionTheirs, nil)
	if !c.Resolved || c.Resolution != "t" {
		t.Fatalf("theirs resolve failed: %+v", c)
	}
	c.Resolved = false
	c.Resolve(ResolutionCustom, "custom")
	if !c.Resolved || c.Resolution != "custom" {
		t.Fatalf("custom resolve failed: %+v", c)
	}
}

func docFromString(t *testing.T, s string) *Document {
	t.Helper()
	d := NewDocument()
	if err := d.ReadFromString(s); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestDiffNilDocuments(t *testing.T) {
	d := NewDocument()
	if _, err := Diff(nil, d, DefaultDiffOptions()); err == nil {
		t.Fatal("expected error for nil base")
	}
	if _, err := Diff(d, nil, DefaultDiffOptions()); err == nil {
		t.Fatal("expected error for nil target")
	}
	if err := ApplyPatch(nil, d); err == nil {
		t.Fatal("expected error for nil doc")
	}
	if err := ApplyPatch(d, nil); err == nil {
		t.Fatal("expected error for nil patch")
	}
	if _, err := ReversePatch(nil); err == nil {
		t.Fatal("expected error for nil patch")
	}
	if _, _, err := Merge3Way(nil, d, d, DefaultMergeOptions()); err == nil {
		t.Fatal("expected error for nil base")
	}
	if _, _, err := Merge3Way(d, nil, d, DefaultMergeOptions()); err == nil {
		t.Fatal("expected error for nil ours")
	}
	if _, _, err := Merge3Way(d, d, nil, DefaultMergeOptions()); err == nil {
		t.Fatal("expected error for nil theirs")
	}
}

func TestDiffAddRemoveTextAttr(t *testing.T) {
	base := docFromString(t, `<root><a id="1">old</a></root>`)
	target := docFromString(t, `<root><a id="2" neu="x">new</a><b/></root>`)

	ops, err := Diff(base, target, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	var sawText, sawAttrUpdate, sawAttrAdd, sawAdd bool
	for _, op := range ops {
		switch op.Type {
		case OpUpdateText:
			sawText = true
			if op.OldValue != "old" || op.NewValue != "new" {
				t.Fatalf("text values: %+v", op)
			}
		case OpUpdateAttr:
			if op.AttrName == "id" {
				sawAttrUpdate = true
				if op.OldValue != "1" || op.NewValue != "2" {
					t.Fatalf("id attr: %+v", op)
				}
			}
			if op.AttrName == "neu" {
				sawAttrAdd = true
				if op.OldValue != nil {
					t.Fatalf("new attr OldValue should be nil: %+v", op)
				}
			}
		case OpAdd:
			sawAdd = true
			if e, ok := op.NewValue.(*Element); !ok || e.Tag != "b" {
				t.Fatalf("add value: %+v", op.NewValue)
			}
			// OpAdd.Path is parent path
			if !strings.Contains(op.Path, "root") {
				t.Fatalf("add path should be parent: %s", op.Path)
			}
		}
	}
	if !sawText || !sawAttrUpdate || !sawAttrAdd || !sawAdd {
		t.Fatalf("missing ops: text=%v attrUp=%v attrAdd=%v add=%v ops=%v", sawText, sawAttrUpdate, sawAttrAdd, sawAdd, ops)
	}
}

func TestGeneratePatchAndApply(t *testing.T) {
	base := docFromString(t, `<root><a id="1">old</a></root>`)
	target := docFromString(t, `<root><a id="2">new</a><b>x</b></root>`)

	ops, err := base.Diff(target, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	patch := GeneratePatch(ops)
	root := patch.Root()
	if root == nil || root.Tag != "diff" {
		t.Fatal("patch root should be diff")
	}
	if root.SelectAttrValue("xmlns", "") != patchNS {
		t.Fatalf("xmlns = %q", root.SelectAttrValue("xmlns", ""))
	}

	// Check attr add/replace encoding
	foundNewAttrAdd := false
	foundAttrReplace := false
	foundTextReplace := false
	for _, op := range root.ChildElements() {
		sel := op.SelectAttrValue("sel", "")
		switch op.Tag {
		case "add":
			if op.SelectAttrValue("type", "") == "attribute" {
				foundNewAttrAdd = true
			}
		case "replace":
			if strings.HasSuffix(sel, "/@id") {
				foundAttrReplace = true
			}
			if strings.HasSuffix(sel, "/text()") {
				foundTextReplace = true
			}
		}
	}
	_ = foundNewAttrAdd
	if !foundAttrReplace {
		t.Fatal("expected replace for existing attribute with /@attr")
	}
	if !foundTextReplace {
		t.Fatal("expected replace with /text() for text update")
	}

	doc := base.Copy()
	if err := doc.Patch(patch); err != nil {
		t.Fatal(err)
	}
	if !ElementsDeepEqual(doc.Root(), target.Root()) {
		ds, _ := doc.WriteToString()
		ts, _ := target.WriteToString()
		t.Fatalf("patched != target\npatched: %s\ntarget: %s", ds, ts)
	}
}

func TestGeneratePatchNewAttribute(t *testing.T) {
	ops := []DiffOperation{{
		Type:     OpUpdateAttr,
		Path:     "/root[1]",
		AttrName: "x",
		OldValue: nil,
		NewValue: "v",
	}}
	patch := GeneratePatch(ops)
	add := patch.Root().SelectElement("add")
	if add == nil {
		t.Fatal("expected add")
	}
	if add.SelectAttrValue("type", "") != "attribute" || add.SelectAttrValue("name", "") != "x" {
		t.Fatalf("add attrs: type=%s name=%s", add.SelectAttrValue("type", ""), add.SelectAttrValue("name", ""))
	}
	if add.Text() != "v" {
		t.Fatalf("add text = %q", add.Text())
	}
}

func TestReversePatch(t *testing.T) {
	// Build a patch manually
	patch := NewDocument()
	diff := patch.CreateElement("diff")
	diff.CreateAttr("xmlns", patchNS)

	add := diff.CreateElement("add")
	add.CreateAttr("sel", "/root[1]")
	add.CreateElement("child")

	attrAdd := diff.CreateElement("add")
	attrAdd.CreateAttr("sel", "/root[1]")
	attrAdd.CreateAttr("type", "attribute")
	attrAdd.CreateAttr("name", "id")
	attrAdd.SetText("1")

	rm := diff.CreateElement("remove")
	rm.CreateAttr("sel", "/root[1]/old[1]")
	rm.CreateElement("old")

	textRm := diff.CreateElement("remove")
	textRm.CreateAttr("sel", "/root[1]/text()")

	rep := diff.CreateElement("replace")
	rep.CreateAttr("sel", "/root[1]/a[1]")
	rep.CreateElement("a")

	rev, err := ReversePatch(patch)
	if err != nil {
		t.Fatal(err)
	}
	ops := rev.Root().ChildElements()
	if len(ops) != 5 {
		t.Fatalf("expected 5 reversed ops, got %d", len(ops))
	}
	// Reverse order: last original op first
	if ops[0].Tag != "replace" {
		t.Fatalf("first reversed should be replace, got %s", ops[0].Tag)
	}
	if ops[1].Tag != "replace" { // text remove → replace
		t.Fatalf("text remove should become replace, got %s", ops[1].Tag)
	}
	if !strings.HasSuffix(ops[1].SelectAttrValue("sel", ""), "/text()") {
		t.Fatalf("text reverse sel: %s", ops[1].SelectAttrValue("sel", ""))
	}
	if ops[2].Tag != "add" { // remove → add
		t.Fatalf("remove should become add, got %s", ops[2].Tag)
	}
	if ops[3].Tag != "remove" { // attr add → remove with /@
		t.Fatalf("attr add should become remove, got %s", ops[3].Tag)
	}
	if !strings.HasSuffix(ops[3].SelectAttrValue("sel", ""), "/@id") {
		t.Fatalf("attr reverse sel: %s", ops[3].SelectAttrValue("sel", ""))
	}
	if ops[4].Tag != "remove" { // element add → remove
		t.Fatalf("add should become remove, got %s", ops[4].Tag)
	}
}

func TestIdentityKeyAttributeReplaceAndMove(t *testing.T) {
	base := docFromString(t, `<root><item id="a"/><item id="b"/></root>`)
	// Same keys, different tags → OpReplace; order swapped → OpMove
	target := docFromString(t, `<root><other id="b"/><item id="a"/></root>`)

	opts := DefaultDiffOptions()
	opts.IdentityMode = IdentityKeyAttribute
	opts.KeyAttributes = map[string]string{"*": "id"}
	opts.IgnoreOrder = false

	ops, err := Diff(base, target, opts)
	if err != nil {
		t.Fatal(err)
	}
	var sawReplace, sawMove bool
	for _, op := range ops {
		if op.Type == OpReplace {
			sawReplace = true
		}
		if op.Type == OpMove {
			sawMove = true
		}
	}
	if !sawReplace {
		t.Fatalf("expected OpReplace for different tags same key; ops=%v", ops)
	}
	if !sawMove {
		t.Fatalf("expected OpMove for position change; ops=%v", ops)
	}

	opts.IgnoreOrder = true
	ops, err = Diff(base, target, opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range ops {
		if op.Type == OpMove {
			t.Fatal("OpMove should not appear when IgnoreOrder=true")
		}
	}
}

func TestIdentityContentHash(t *testing.T) {
	base := docFromString(t, `<root><a>1</a><b>2</b></root>`)
	target := docFromString(t, `<root><b>2</b><a>1</a><c>3</c></root>`)
	opts := DefaultDiffOptions()
	opts.IdentityMode = IdentityContentHash
	ops, err := Diff(base, target, opts)
	if err != nil {
		t.Fatal(err)
	}
	// a and b identical by hash → only add c
	s := NewDiffSummary(ops)
	if s.Additions() != 1 || s.Removals() != 0 {
		t.Fatalf("expected 1 add: %v", ops)
	}
}

func TestMerge3WayMetadataAndAutoResolve(t *testing.T) {
	base := docFromString(t, `<root><a>1</a><b>2</b></root>`)
	ours := docFromString(t, `<root><a>1x</a><b>2</b></root>`)
	theirs := docFromString(t, `<root><a>1</a><b>2y</b></root>`)

	merged, conflicts, err := base.Merge3Way(ours, theirs, DefaultMergeOptions())
	if err != nil {
		t.Fatal(err)
	}
	if merged.Metadata["merge.base"] != "root" ||
		merged.Metadata["merge.ours"] != "root" ||
		merged.Metadata["merge.theirs"] != "root" {
		t.Fatalf("metadata: %+v", merged.Metadata)
	}
	// Non-overlapping changes should merge cleanly
	if len(conflicts) != 0 {
		t.Fatalf("unexpected conflicts: %+v", conflicts)
	}
	if merged.FindElement("//a").Text() != "1x" || merged.FindElement("//b").Text() != "2y" {
		t.Fatalf("merge result wrong")
	}

	// Conflicting text change
	ours2 := docFromString(t, `<root><a>ours</a></root>`)
	theirs2 := docFromString(t, `<root><a>theirs</a></root>`)
	base2 := docFromString(t, `<root><a>base</a></root>`)
	_, conflicts, err = Merge3Way(base2, ours2, theirs2, DefaultMergeOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) == 0 {
		t.Fatal("expected conflict")
	}
	if conflicts[0].Type != ConflictBothModified {
		t.Fatalf("want both-modified, got %s", conflicts[0].Type)
	}

	opts := DefaultMergeOptions()
	opts.AutoResolve = true
	opts.DefaultResolution = ResolutionOurs
	merged, conflicts, err = Merge3Way(base2, ours2, theirs2, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) == 0 || !conflicts[0].Resolved {
		t.Fatal("expected auto-resolved conflict")
	}
	if merged.FindElement("//a").Text() != "ours" {
		t.Fatalf("auto-resolve ours failed: %s", merged.FindElement("//a").Text())
	}
}

func TestMergeModifyDeleteConflict(t *testing.T) {
	base := docFromString(t, `<root><a>1</a></root>`)
	ours := docFromString(t, `<root><a>2</a></root>`)
	theirs := docFromString(t, `<root></root>`)
	_, conflicts, err := Merge3Way(base, ours, theirs, DefaultMergeOptions())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range conflicts {
		if c.Type == ConflictModifyDelete {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected modify-delete conflict, got %+v", conflicts)
	}
}

func TestMergeStructuralConflict(t *testing.T) {
	base := docFromString(t, `<root><a><b>1</b></a></root>`)
	ours := docFromString(t, `<root></root>`)                          // removes a
	theirs := docFromString(t, `<root><a><b>1</b><c>2</c></a></root>`) // adds child under a
	_, conflicts, err := Merge3Way(base, ours, theirs, DefaultMergeOptions())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range conflicts {
		if c.Type == ConflictStructural {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected structural conflict, got %+v", conflicts)
	}
}

func TestDocumentMetadataCopy(t *testing.T) {
	d := NewDocument()
	d.CreateElement("root")
	d.Metadata = map[string]string{"k": "v"}
	c := d.Copy()
	if c.Metadata["k"] != "v" {
		t.Fatal("metadata not copied")
	}
	c.Metadata["k"] = "other"
	if d.Metadata["k"] != "v" {
		t.Fatal("metadata should be cloned")
	}
}

func TestIgnoreWhitespace(t *testing.T) {
	base := docFromString(t, `<root><a>hello world</a></root>`)
	target := docFromString(t, `<root><a>hello   world</a></root>`)
	ops, err := Diff(base, target, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range ops {
		if op.Type == OpUpdateText {
			t.Fatal("IgnoreWhitespace should suppress text diff")
		}
	}
}
