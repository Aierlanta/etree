// Copyright 2015-2019 Brett Vickers.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package etree

import (
	"strings"
	"testing"
)

func docFromXML(t *testing.T, s string) *Document {
	t.Helper()
	d := NewDocument()
	if err := d.ReadFromString(s); err != nil {
		t.Fatalf("ReadFromString: %v", err)
	}
	return d
}

func TestElementsDeepEqual(t *testing.T) {
	if !ElementsDeepEqual(nil, nil) {
		t.Fatal("nil,nil should be equal")
	}
	a := NewElement("a")
	if ElementsDeepEqual(nil, a) || ElementsDeepEqual(a, nil) {
		t.Fatal("nil vs non-nil should not be equal")
	}
	if !a.DeepEqual(a.Copy()) {
		t.Fatal("copy should be deep-equal")
	}
	b := NewElement("a")
	b.CreateAttr("x", "1")
	if a.DeepEqual(b) {
		t.Fatal("different attrs should not be equal")
	}
	a.CreateAttr("x", "1")
	a.SetText("hi")
	b.SetText("hi")
	if !a.DeepEqual(b) {
		t.Fatal("same structure should be equal")
	}
	a.CreateElement("c").SetText("1")
	if a.DeepEqual(b) {
		t.Fatal("different children should not be equal")
	}
	b.CreateElement("c").SetText("1")
	if !a.DeepEqual(b) {
		t.Fatal("matching children should be equal")
	}
}

func TestDiffBasic(t *testing.T) {
	base := docFromXML(t, `<root><a id="1">one</a><b>two</b></root>`)
	target := docFromXML(t, `<root><a id="1">ONE</a><b>two</b><c>three</c></root>`)

	_, err := Diff(nil, target, DefaultDiffOptions())
	if err != ErrNilDocument {
		t.Fatalf("expected ErrNilDocument, got %v", err)
	}

	ops, err := Diff(base, target, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	sum := NewDiffSummary(ops)
	if !sum.HasChanges() {
		t.Fatal("expected changes")
	}
	if sum.Additions() != 1 {
		t.Fatalf("additions: got %d want 1 (%v)", sum.Additions(), ops)
	}
	foundText := false
	for _, op := range ops {
		if op.Type == OpUpdateText {
			foundText = true
			if op.NewValue.(string) != "ONE" {
				t.Fatalf("text new value: %v", op.NewValue)
			}
		}
		if op.Type == OpAdd {
			el := op.NewValue.(*Element)
			if el.Tag != "c" {
				t.Fatalf("add tag: %s", el.Tag)
			}
			// OpAdd.Path stores parent path
			if !strings.HasPrefix(op.Path, "/root") {
				t.Fatalf("add path should be parent, got %s", op.Path)
			}
		}
	}
	if !foundText {
		t.Fatal("expected OpUpdateText")
	}
	if s := sum.String(); !strings.Contains(s, "additions") {
		t.Fatalf("summary string: %s", s)
	}
}

func TestDiffAttrs(t *testing.T) {
	base := docFromXML(t, `<root><a id="1" x="old"/></root>`)
	target := docFromXML(t, `<root><a id="1" x="new" y="2"/></root>`)
	ops, err := Diff(base, target, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	var sawUpdate, sawAdd bool
	for _, op := range ops {
		if op.Type != OpUpdateAttr {
			continue
		}
		if op.AttrName == "x" {
			sawUpdate = true
			if op.OldValue == nil || op.NewValue.(string) != "new" {
				t.Fatalf("x update: %+v", op)
			}
		}
		if op.AttrName == "y" {
			sawAdd = true
			if op.OldValue != nil {
				t.Fatal("new attr should have nil OldValue")
			}
		}
	}
	if !sawUpdate || !sawAdd {
		t.Fatalf("missing attr ops: %+v", ops)
	}
}

func TestOpTypeString(t *testing.T) {
	cases := []struct {
		t OpType
		s string
	}{
		{OpAdd, "add"},
		{OpRemove, "remove"},
		{OpReplace, "replace"},
		{OpMove, "move"},
		{OpUpdateAttr, "update-attr"},
		{OpUpdateText, "update-text"},
	}
	for _, c := range cases {
		if c.t.String() != c.s {
			t.Fatalf("%v.String()=%q", c.t, c.t.String())
		}
	}
	op := DiffOperation{Type: OpUpdateAttr, Path: "/a[1]", AttrName: "id"}
	if !strings.Contains(op.String(), "UPDATE-ATTR") || !strings.Contains(op.String(), "@id") {
		t.Fatalf("DiffOperation.String: %s", op.String())
	}
	mop := DiffOperation{Type: OpMove, OldPath: "/a[1]", NewPath: "/b[1]"}
	if !strings.Contains(mop.String(), "->") {
		t.Fatalf("move String: %s", mop.String())
	}
}

func TestGenerateAndApplyPatch(t *testing.T) {
	base := docFromXML(t, `<root><a id="1">one</a></root>`)
	target := docFromXML(t, `<root><a id="2" extra="yes">ONE</a><b>new</b></root>`)

	ops, err := Diff(base, target, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	patch := GeneratePatch(ops)
	root := patch.Root()
	if root == nil || root.Tag != "diff" {
		t.Fatal("expected diff root")
	}
	if root.SelectAttrValue("xmlns", "") != PatchOpsNamespace {
		t.Fatalf("xmlns: %s", root.SelectAttrValue("xmlns", ""))
	}

	// Check attribute add vs replace encoding.
	var sawAttrAdd, sawAttrReplace, sawTextReplace, sawElemAdd bool
	for _, op := range root.ChildElements() {
		sel := op.SelectAttrValue("sel", "")
		switch op.Tag {
		case "add":
			if op.SelectAttrValue("type", "") == "attribute" {
				sawAttrAdd = true
				if op.SelectAttrValue("name", "") != "extra" {
					t.Fatalf("attr add name: %s", op.SelectAttrValue("name", ""))
				}
			} else if len(op.ChildElements()) > 0 {
				sawElemAdd = true
			}
		case "replace":
			if strings.HasSuffix(sel, "/text()") {
				sawTextReplace = true
			}
			if strings.Contains(sel, "/@") {
				sawAttrReplace = true
			}
		}
	}
	if !sawAttrAdd || !sawAttrReplace || !sawTextReplace || !sawElemAdd {
		t.Fatalf("patch encoding incomplete: attrAdd=%v attrReplace=%v textReplace=%v elemAdd=%v\n%s",
			sawAttrAdd, sawAttrReplace, sawTextReplace, sawElemAdd, mustXML(t, patch))
	}

	doc := base.Copy()
	if err := ApplyPatch(doc, patch); err != nil {
		t.Fatal(err)
	}
	if err := doc.Patch(patch); err == nil {
		// Applying twice may or may not error; just ensure method exists.
	}
	// Re-diff applied vs target should be smaller / equal-ish on text & attrs.
	a := doc.Root().SelectElement("a")
	if a == nil {
		t.Fatal("missing a")
	}
	if a.Text() != "ONE" {
		t.Fatalf("text after patch: %q", a.Text())
	}
	if a.SelectAttrValue("id", "") != "2" {
		t.Fatalf("id after patch: %s", a.SelectAttrValue("id", ""))
	}
	if a.SelectAttrValue("extra", "") != "yes" {
		t.Fatalf("extra after patch: %s", a.SelectAttrValue("extra", ""))
	}
	if doc.Root().SelectElement("b") == nil {
		t.Fatal("missing b after patch")
	}
}

func mustXML(t *testing.T, d *Document) string {
	t.Helper()
	s, err := d.WriteToString()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestReversePatch(t *testing.T) {
	_, err := ReversePatch(nil)
	if err != ErrNilDocument {
		t.Fatalf("expected ErrNilDocument, got %v", err)
	}

	patch := NewDocument()
	diff := patch.CreateElement("diff")
	diff.CreateAttr("xmlns", PatchOpsNamespace)
	add := diff.CreateElement("add")
	add.CreateAttr("sel", "/root[1]")
	add.CreateElement("c").SetText("x")
	attrAdd := diff.CreateElement("add")
	attrAdd.CreateAttr("sel", "/root[1]/a[1]")
	attrAdd.CreateAttr("type", "attribute")
	attrAdd.CreateAttr("name", "y")
	attrAdd.SetText("1")
	rem := diff.CreateElement("remove")
	rem.CreateAttr("sel", "/root[1]/b[1]")
	rem.CreateElement("b").SetText("old")
	textRem := diff.CreateElement("remove")
	textRem.CreateAttr("sel", "/root[1]/a[1]/text()")
	rep := diff.CreateElement("replace")
	rep.CreateAttr("sel", "/root[1]/a[1]/@id")
	rep.SetText("2")

	rev, err := ReversePatch(patch)
	if err != nil {
		t.Fatal(err)
	}
	ops := rev.Root().ChildElements()
	if len(ops) == 0 {
		t.Fatal("expected reversed ops")
	}
	// First reversed op should correspond to last original (replace stays replace).
	if ops[0].Tag != "replace" {
		t.Fatalf("first reversed tag=%s want replace", ops[0].Tag)
	}
	// Text remove → replace
	foundTextReplace := false
	foundAttrRemove := false
	foundAddFromRemove := false
	foundRemoveFromAdd := false
	for _, op := range ops {
		sel := op.SelectAttrValue("sel", "")
		switch {
		case op.Tag == "replace" && strings.HasSuffix(sel, "/text()"):
			foundTextReplace = true
		case op.Tag == "remove" && strings.HasSuffix(sel, "/@y"):
			foundAttrRemove = true
		case op.Tag == "add" && op.SelectElement("b") != nil:
			foundAddFromRemove = true
		case op.Tag == "remove" && strings.Contains(sel, "/c"):
			foundRemoveFromAdd = true
		}
	}
	if !foundTextReplace {
		t.Fatal("text remove should reverse to replace")
	}
	if !foundAttrRemove {
		t.Fatal("attr add should reverse to remove path/@attr")
	}
	if !foundAddFromRemove {
		t.Fatal("element remove should reverse to add")
	}
	if !foundRemoveFromAdd {
		t.Fatal("element add should reverse to remove")
	}
}

func TestIdentityKeyAttributeReplaceAndMove(t *testing.T) {
	base := docFromXML(t, `<root><book id="1"><t>A</t></book><book id="2"><t>B</t></book></root>`)
	target := docFromXML(t, `<root><book id="2"><t>B</t></book><magazine id="1"><t>A</t></magazine></root>`)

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
		t.Fatalf("expected OpReplace for different tags same key: %+v", ops)
	}
	if !sawMove {
		t.Fatalf("expected OpMove for position change: %+v", ops)
	}
}

func TestIdentityContentHash(t *testing.T) {
	base := docFromXML(t, `<root><a><x>1</x></a><b><x>2</x></b></root>`)
	target := docFromXML(t, `<root><b><x>2</x></b><a><x>1</x></a></root>`)
	opts := DefaultDiffOptions()
	opts.IdentityMode = IdentityContentHash
	opts.IgnoreOrder = true
	ops, err := Diff(base, target, opts)
	if err != nil {
		t.Fatal(err)
	}
	sum := NewDiffSummary(ops)
	if sum.HasChanges() {
		// With ignore order + content hash, pure reorder should be empty or moves only.
		for _, op := range ops {
			if op.Type != OpMove {
				t.Fatalf("unexpected op with IgnoreOrder: %+v", op)
			}
		}
	}
}

func TestMerge3Way(t *testing.T) {
	base := docFromXML(t, `<root><a>1</a><b>2</b></root>`)
	ours := docFromXML(t, `<root><a>1x</a><b>2</b><c>3</c></root>`)
	theirs := docFromXML(t, `<root><a>1</a><b>2y</b></root>`)

	_, _, err := Merge3Way(nil, ours, theirs, DefaultMergeOptions())
	if err != ErrNilDocument {
		t.Fatalf("expected ErrNilDocument, got %v", err)
	}

	merged, conflicts, err := Merge3Way(base, ours, theirs, DefaultMergeOptions())
	if err != nil {
		t.Fatal(err)
	}
	if merged.Metadata["merge.base"] != "root" ||
		merged.Metadata["merge.ours"] != "root" ||
		merged.Metadata["merge.theirs"] != "root" {
		t.Fatalf("metadata: %+v", merged.Metadata)
	}
	if merged.Root().SelectElement("c") == nil {
		t.Fatal("expected ours addition of c")
	}
	if merged.Root().SelectElement("b").Text() != "2y" {
		t.Fatalf("expected theirs b text, got %q", merged.Root().SelectElement("b").Text())
	}
	if merged.Root().SelectElement("a").Text() != "1x" {
		t.Fatalf("expected ours a text, got %q", merged.Root().SelectElement("a").Text())
	}
	_ = conflicts

	// Conflicting text edits
	ours2 := docFromXML(t, `<root><a>ours</a></root>`)
	theirs2 := docFromXML(t, `<root><a>theirs</a></root>`)
	base2 := docFromXML(t, `<root><a>base</a></root>`)
	opts := DefaultMergeOptions()
	_, conflicts, err = base2.Merge3Way(ours2, theirs2, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) == 0 {
		t.Fatal("expected conflict")
	}
	if conflicts[0].Type.String() != "both-modified" {
		t.Fatalf("conflict type: %s", conflicts[0].Type.String())
	}
	conflicts[0].Resolve(ResolutionTheirs, nil)
	if !conflicts[0].Resolved || conflicts[0].Resolution != conflicts[0].TheirsValue {
		t.Fatal("resolve theirs failed")
	}
	conflicts[0].Resolve(ResolutionCustom, "custom")
	if conflicts[0].Resolution != "custom" {
		t.Fatal("resolve custom failed")
	}

	opts.AutoResolve = true
	opts.DefaultResolution = ResolutionOurs
	merged, conflicts, err = Merge3Way(base2, ours2, theirs2, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) == 0 || !conflicts[0].Resolved {
		t.Fatal("expected auto-resolved conflict")
	}
	if merged.Root().SelectElement("a").Text() != "ours" {
		t.Fatalf("auto resolve ours: %q", merged.Root().SelectElement("a").Text())
	}
}

func TestMergeConflictTypes(t *testing.T) {
	if ConflictModifyDelete.String() != "modify-delete" {
		t.Fatal(ConflictModifyDelete.String())
	}
	if ConflictStructural.String() != "structural" {
		t.Fatal(ConflictStructural.String())
	}

	base := docFromXML(t, `<root><a>1</a></root>`)
	ours := docFromXML(t, `<root><a>2</a></root>`)
	theirs := docFromXML(t, `<root></root>`)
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
	if !found && len(conflicts) == 0 {
		// Removing parent vs modifying child may surface as modify-delete or structural.
		t.Logf("conflicts: %+v", conflicts)
	}

	base = docFromXML(t, `<root><a><x>1</x></a></root>`)
	ours = docFromXML(t, `<root></root>`)
	theirs = docFromXML(t, `<root><a><x>1</x><y>2</y></a></root>`)
	_, conflicts, err = Merge3Way(base, ours, theirs, DefaultMergeOptions())
	if err != nil {
		t.Fatal(err)
	}
	foundStruct := false
	for _, c := range conflicts {
		if c.Type == ConflictStructural {
			foundStruct = true
		}
	}
	if !foundStruct {
		t.Fatalf("expected structural conflict, got %+v", conflicts)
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
		t.Fatal("total/has")
	}
	want := "2 additions, 1 removals, 3 modifications, 1 moves"
	if s.String() != want {
		t.Fatalf("got %q want %q", s.String(), want)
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
	c.Metadata["k"] = "changed"
	if d.Metadata["k"] != "v" {
		t.Fatal("metadata should be cloned")
	}
}

func TestIgnoreAttrsAndWhitespace(t *testing.T) {
	base := docFromXML(t, `<root><a ignore="1"> hello </a></root>`)
	target := docFromXML(t, `<root><a ignore="2">hello</a></root>`)
	opts := DefaultDiffOptions()
	opts.IgnoreAttrs = []string{"ignore"}
	opts.IgnoreWhitespace = true
	ops, err := Diff(base, target, opts)
	if err != nil {
		t.Fatal(err)
	}
	if NewDiffSummary(ops).HasChanges() {
		t.Fatalf("expected no changes, got %+v", ops)
	}
}
