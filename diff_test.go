// Copyright 2015-2019 Brett Vickers.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package etree

import (
	"strings"
	"testing"
)

func TestElementsDeepEqual(t *testing.T) {
	var nilA, nilB *Element
	if !nilA.DeepEqual(nilB) {
		t.Fatal("nil elements should be equal")
	}
	if !ElementsDeepEqual(nil, nil) {
		t.Fatal("ElementsDeepEqual nil,nil")
	}

	a := NewElement("root")
	a.CreateAttr("id", "1")
	a.SetText("hello")
	c := a.CreateElement("child")
	c.SetText("x")

	b := a.Copy()
	if !a.DeepEqual(b) {
		t.Fatal("copy should deep-equal original")
	}
	if ElementsDeepEqual(a, nil) {
		t.Fatal("non-nil vs nil should not be equal")
	}
	if nilA.DeepEqual(a) {
		t.Fatal("nil vs non-nil should not be equal")
	}

	b.SelectElement("child").SetText("y")
	if a.DeepEqual(b) {
		t.Fatal("different text should not be equal")
	}

	b = a.Copy()
	b.CreateAttr("id", "2")
	if a.DeepEqual(b) {
		t.Fatal("different attr should not be equal")
	}

	b = a.Copy()
	b.Space = "ns"
	if a.DeepEqual(b) {
		t.Fatal("different namespace prefix should not be equal")
	}
}

func TestDiffBasicAddRemoveUpdate(t *testing.T) {
	base := NewDocument()
	br := base.CreateElement("root")
	br.CreateAttr("v", "1")
	br.SetText("old")
	br.CreateElement("keep").SetText("k")
	br.CreateElement("gone").SetText("g")

	target := NewDocument()
	tr := target.CreateElement("root")
	tr.CreateAttr("v", "2")
	tr.CreateAttr("n", "new")
	tr.SetText("new")
	tr.CreateElement("keep").SetText("k")
	tr.CreateElement("added").SetText("a")

	ops, err := Diff(base, target, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	sum := NewDiffSummary(ops)
	if !sum.HasChanges() {
		t.Fatal("expected changes")
	}
	if sum.String() == "" {
		t.Fatal("expected summary string")
	}

	// Positional identity: gone vs added at the same index yields OpReplace.
	var sawReplace, sawText, sawAttrUpdate, sawAttrAdd bool
	for _, op := range ops {
		switch op.Type {
		case OpReplace:
			sawReplace = true
			el, ok := op.NewValue.(*Element)
			if !ok || el.Tag != "added" {
				t.Fatalf("OpReplace NewValue = %#v", op.NewValue)
			}
		case OpUpdateText:
			sawText = true
			if op.OldValue.(string) != "old" || op.NewValue.(string) != "new" {
				t.Fatalf("text values: %#v %#v", op.OldValue, op.NewValue)
			}
		case OpUpdateAttr:
			if op.AttrName == "v" {
				sawAttrUpdate = true
				if op.OldValue == nil || op.NewValue == nil {
					t.Fatal("expected both old and new for updated attr")
				}
			}
			if op.AttrName == "n" {
				sawAttrAdd = true
				if op.OldValue != nil {
					t.Fatal("new attr should have nil OldValue")
				}
			}
		}
		_ = op.String()
	}
	if !sawReplace || !sawText || !sawAttrUpdate || !sawAttrAdd {
		t.Fatalf("missing ops: replace=%v text=%v attrUp=%v attrAdd=%v ops=%v",
			sawReplace, sawText, sawAttrUpdate, sawAttrAdd, ops)
	}

	// Explicit add when target has an extra trailing child.
	base2 := NewDocument()
	base2.CreateElement("root").CreateElement("keep")
	target2 := NewDocument()
	r2 := target2.CreateElement("root")
	r2.CreateElement("keep")
	r2.CreateElement("added")
	ops2, err := Diff(base2, target2, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	foundAdd, foundRemove := false, false
	for _, op := range ops2 {
		if op.Type == OpAdd {
			foundAdd = true
			if op.Path != elementXPath(base2.Root()) {
				t.Fatalf("OpAdd path = %q", op.Path)
			}
		}
	}
	if !foundAdd {
		t.Fatalf("expected OpAdd: %v", ops2)
	}

	base3 := NewDocument()
	r3 := base3.CreateElement("root")
	r3.CreateElement("keep")
	r3.CreateElement("gone")
	target3 := NewDocument()
	target3.CreateElement("root").CreateElement("keep")
	ops3, err := Diff(base3, target3, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range ops3 {
		if op.Type == OpRemove {
			foundRemove = true
		}
	}
	if !foundRemove {
		t.Fatalf("expected OpRemove: %v", ops3)
	}
}

func TestDiffNilDocuments(t *testing.T) {
	doc := NewDocument()
	doc.CreateElement("r")
	if _, err := Diff(nil, doc, DefaultDiffOptions()); err != ErrNilDocument {
		t.Fatalf("got %v", err)
	}
	if _, err := Diff(doc, nil, DefaultDiffOptions()); err != ErrNilDocument {
		t.Fatalf("got %v", err)
	}
	if err := ApplyPatch(nil, doc); err != ErrNilDocument {
		t.Fatalf("got %v", err)
	}
	if err := ApplyPatch(doc, nil); err != ErrNilDocument {
		t.Fatalf("got %v", err)
	}
	if _, err := ReversePatch(nil); err != ErrNilDocument {
		t.Fatalf("got %v", err)
	}
	if _, _, err := Merge3Way(nil, doc, doc, DefaultMergeOptions()); err != ErrNilDocument {
		t.Fatalf("got %v", err)
	}
}

func TestGeneratePatchAndApply(t *testing.T) {
	base := NewDocument()
	root := base.CreateElement("root")
	root.CreateAttr("id", "1")
	root.SetText("hello")
	root.CreateElement("child").SetText("c")

	target := NewDocument()
	tr := target.CreateElement("root")
	tr.CreateAttr("id", "2")
	tr.CreateAttr("x", "y")
	tr.SetText("world")
	tr.CreateElement("child").SetText("c")
	tr.CreateElement("extra").SetText("e")

	ops, err := base.Diff(target, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	patch := GeneratePatch(ops)
	if patch.Root() == nil || patch.Root().Tag != "diff" {
		t.Fatal("expected diff root")
	}
	if patch.Root().SelectAttrValue("xmlns", "") != patchOpsNS {
		t.Fatalf("xmlns = %q", patch.Root().SelectAttrValue("xmlns", ""))
	}

	// Spot-check attribute add encoding.
	foundAttrAdd := false
	foundAttrReplace := false
	foundTextReplace := false
	for _, op := range patch.Root().ChildElements() {
		sel := op.SelectAttrValue("sel", "")
		switch op.Tag {
		case "add":
			if op.SelectAttrValue("type", "") == "attribute" && op.SelectAttrValue("name", "") == "x" {
				foundAttrAdd = true
				if op.Text() != "y" {
					t.Fatalf("attr add text = %q", op.Text())
				}
			}
		case "replace":
			if strings.HasSuffix(sel, "/@id") {
				foundAttrReplace = true
			}
			if strings.HasSuffix(sel, "/text()") {
				foundTextReplace = true
				if op.Text() != "world" {
					t.Fatalf("text replace = %q", op.Text())
				}
			}
		}
	}
	if !foundAttrAdd || !foundAttrReplace || !foundTextReplace {
		t.Fatalf("patch encoding missing pieces: add=%v replAttr=%v replText=%v\n%s",
			foundAttrAdd, foundAttrReplace, foundTextReplace, mustWrite(patch))
	}

	doc := base.Copy()
	if err := doc.Patch(patch); err != nil {
		t.Fatal(err)
	}
	if doc.Root().SelectAttrValue("id", "") != "2" {
		t.Fatalf("id = %q", doc.Root().SelectAttrValue("id", ""))
	}
	if doc.Root().SelectAttrValue("x", "") != "y" {
		t.Fatalf("x = %q", doc.Root().SelectAttrValue("x", ""))
	}
	if doc.Root().Text() != "world" {
		t.Fatalf("text = %q", doc.Root().Text())
	}
	if doc.Root().SelectElement("extra") == nil {
		t.Fatal("expected extra child")
	}
}

func mustWrite(d *Document) string {
	s, _ := d.WriteToString()
	return s
}

func TestReversePatch(t *testing.T) {
	patch := NewDocument()
	diff := patch.CreateElement("diff")
	diff.CreateAttr("xmlns", patchOpsNS)

	add := diff.CreateElement("add")
	add.CreateAttr("sel", "/root[1]")
	add.CreateElement("child").SetText("c")

	attrAdd := diff.CreateElement("add")
	attrAdd.CreateAttr("sel", "/root[1]")
	attrAdd.CreateAttr("type", "attribute")
	attrAdd.CreateAttr("name", "id")
	attrAdd.SetText("1")

	rem := diff.CreateElement("remove")
	rem.CreateAttr("sel", "/root[1]/old[1]")

	textRem := diff.CreateElement("remove")
	textRem.CreateAttr("sel", "/root[1]/text()")

	rep := diff.CreateElement("replace")
	rep.CreateAttr("sel", "/root[1]/a[1]")
	rep.CreateElement("b").SetText("x")

	rev, err := ReversePatch(patch)
	if err != nil {
		t.Fatal(err)
	}
	ops := rev.Root().ChildElements()
	if len(ops) != 5 {
		t.Fatalf("len=%d", len(ops))
	}
	// Reversed order: replace stays replace
	if ops[0].Tag != "replace" {
		t.Fatalf("op0 = %s", ops[0].Tag)
	}
	// text remove -> replace
	if ops[1].Tag != "replace" || ops[1].SelectAttrValue("sel", "") != "/root[1]/text()" {
		t.Fatalf("op1 = %s sel=%s", ops[1].Tag, ops[1].SelectAttrValue("sel", ""))
	}
	// remove -> add
	if ops[2].Tag != "add" {
		t.Fatalf("op2 = %s", ops[2].Tag)
	}
	// attr add -> remove path/@attr
	if ops[3].Tag != "remove" || ops[3].SelectAttrValue("sel", "") != "/root[1]/@id" {
		t.Fatalf("op3 = %s sel=%s", ops[3].Tag, ops[3].SelectAttrValue("sel", ""))
	}
	// add -> remove
	if ops[4].Tag != "remove" {
		t.Fatalf("op4 = %s", ops[4].Tag)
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
		t.Fatalf("counts: %+v", *s)
	}
	if s.Total() != 7 || !s.HasChanges() {
		t.Fatal("total/has")
	}
	want := "2 additions, 1 removals, 3 modifications, 1 moves"
	if s.String() != want {
		t.Fatalf("String = %q", s.String())
	}
}

func TestOpTypeString(t *testing.T) {
	cases := []struct {
		op   OpType
		want string
	}{
		{OpAdd, "add"},
		{OpRemove, "remove"},
		{OpReplace, "replace"},
		{OpMove, "move"},
		{OpUpdateAttr, "update-attr"},
		{OpUpdateText, "update-text"},
	}
	for _, c := range cases {
		if c.op.String() != c.want {
			t.Fatalf("%v.String()=%q", c.op, c.op.String())
		}
	}
	op := DiffOperation{Type: OpUpdateAttr, Path: "/a[1]", AttrName: "id"}
	if !strings.Contains(op.String(), "UPDATE-ATTR") || !strings.Contains(op.String(), "@id") {
		t.Fatalf("String=%q", op.String())
	}
	mop := DiffOperation{Type: OpMove, OldPath: "/a[1]", NewPath: "/b[1]"}
	if !strings.Contains(mop.String(), "/a[1]") || !strings.Contains(mop.String(), "/b[1]") {
		t.Fatalf("move String=%q", mop.String())
	}
}

func TestIdentityKeyAttributeReplaceAndMove(t *testing.T) {
	base := NewDocument()
	br := base.CreateElement("root")
	a := br.CreateElement("item")
	a.CreateAttr("id", "1")
	a.SetText("a")
	b := br.CreateElement("item")
	b.CreateAttr("id", "2")
	b.SetText("b")

	target := NewDocument()
	tr := target.CreateElement("root")
	// swapped order, and id=1 becomes a different tag -> OpReplace
	b2 := tr.CreateElement("item")
	b2.CreateAttr("id", "2")
	b2.SetText("b")
	a2 := tr.CreateElement("other")
	a2.CreateAttr("id", "1")
	a2.SetText("a")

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
		t.Fatalf("expected OpReplace for different tags with same key: %v", ops)
	}
	if !sawMove {
		t.Fatalf("expected OpMove for position change: %v", ops)
	}

	opts.IgnoreOrder = true
	ops, err = Diff(base, target, opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range ops {
		if op.Type == OpMove {
			t.Fatal("OpMove must not appear when IgnoreOrder=true")
		}
	}
}

func TestIdentityContentHash(t *testing.T) {
	base := NewDocument()
	br := base.CreateElement("root")
	br.CreateElement("a").SetText("1")
	br.CreateElement("b").SetText("2")

	target := NewDocument()
	tr := target.CreateElement("root")
	tr.CreateElement("b").SetText("2")
	tr.CreateElement("a").SetText("1")
	tr.CreateElement("c").SetText("3")

	opts := DefaultDiffOptions()
	opts.IdentityMode = IdentityContentHash
	ops, err := Diff(base, target, opts)
	if err != nil {
		t.Fatal(err)
	}
	sum := NewDiffSummary(ops)
	if sum.Additions() != 1 || sum.Removals() != 0 {
		t.Fatalf("summary=%s ops=%v", sum.String(), ops)
	}
}

func TestMerge3Way(t *testing.T) {
	base := NewDocument()
	base.CreateElement("root").CreateElement("shared").SetText("base")

	ours := base.Copy()
	ours.Root().SelectElement("shared").SetText("ours")
	ours.Root().CreateElement("from-ours").SetText("o")

	theirs := base.Copy()
	theirs.Root().SelectElement("shared").SetText("theirs")
	theirs.Root().CreateElement("from-theirs").SetText("t")

	merged, conflicts, err := base.Merge3Way(ours, theirs, DefaultMergeOptions())
	if err != nil {
		t.Fatal(err)
	}
	if merged.Metadata["merge.base"] != "root" ||
		merged.Metadata["merge.ours"] != "root" ||
		merged.Metadata["merge.theirs"] != "root" {
		t.Fatalf("metadata=%v", merged.Metadata)
	}
	if len(conflicts) == 0 {
		t.Fatal("expected text conflict on shared")
	}
	found := false
	for _, c := range conflicts {
		if c.Type == ConflictBothModified || c.Type == ConflictModifyDelete {
			found = true
		}
		_ = c.Type.String()
	}
	if !found {
		t.Fatalf("conflicts=%v", conflicts)
	}
	if merged.Root().SelectElement("from-ours") == nil {
		t.Fatal("expected non-conflicting ours addition")
	}
	if merged.Root().SelectElement("from-theirs") == nil {
		t.Fatal("expected non-conflicting theirs addition")
	}

	opts := DefaultMergeOptions()
	opts.AutoResolve = true
	opts.DefaultResolution = ResolutionOurs
	merged2, conflicts2, err := Merge3Way(base, ours, theirs, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts2) == 0 || !conflicts2[0].Resolved {
		t.Fatal("expected auto-resolved conflict")
	}
	if merged2.Root().SelectElement("shared").Text() != "ours" {
		t.Fatalf("text=%q", merged2.Root().SelectElement("shared").Text())
	}
}

func TestMergeConflictResolve(t *testing.T) {
	c := MergeConflict{
		OursValue:   "o",
		TheirsValue: "t",
		Type:        ConflictBothModified,
	}
	c.Resolve(ResolutionOurs, nil)
	if !c.Resolved || c.Resolution != "o" {
		t.Fatalf("%+v", c)
	}
	c.Resolve(ResolutionTheirs, nil)
	if c.Resolution != "t" {
		t.Fatalf("%+v", c)
	}
	c.Resolve(ResolutionCustom, "x")
	if c.Resolution != "x" {
		t.Fatalf("%+v", c)
	}
	if ConflictStructural.String() != "structural" {
		t.Fatal(ConflictStructural.String())
	}
}

func TestMergeModifyDeleteAndStructural(t *testing.T) {
	base := NewDocument()
	br := base.CreateElement("root")
	br.CreateElement("x").SetText("base")
	br.CreateElement("y").CreateElement("z").SetText("z")

	ours := base.Copy()
	ours.Root().SelectElement("x").SetText("ours")
	ours.Root().SelectElement("y").CreateElement("extra").SetText("e")

	theirs := base.Copy()
	theirs.Root().RemoveChild(theirs.Root().SelectElement("x"))
	theirs.Root().RemoveChild(theirs.Root().SelectElement("y"))

	_, conflicts, err := Merge3Way(base, ours, theirs, DefaultMergeOptions())
	if err != nil {
		t.Fatal(err)
	}
	var sawMD, sawStruct bool
	for _, c := range conflicts {
		switch c.Type {
		case ConflictModifyDelete:
			sawMD = true
		case ConflictStructural:
			sawStruct = true
		}
	}
	if !sawMD {
		t.Fatalf("expected modify-delete conflict: %v", conflicts)
	}
	if !sawStruct {
		t.Fatalf("expected structural conflict: %v", conflicts)
	}
}

func TestDocumentCopyMetadata(t *testing.T) {
	d := NewDocument()
	d.CreateElement("r")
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

func TestIgnoreWhitespaceAndAttrs(t *testing.T) {
	base := NewDocument()
	br := base.CreateElement("root")
	br.CreateAttr("a", "1")
	br.CreateAttr("ign", "x")
	br.SetText("  hello   world  ")

	target := NewDocument()
	tr := target.CreateElement("root")
	tr.CreateAttr("a", "1")
	tr.CreateAttr("ign", "y")
	tr.SetText("hello world")

	opts := DefaultDiffOptions()
	opts.IgnoreWhitespace = true
	opts.IgnoreAttrs = []string{"ign"}
	ops, err := Diff(base, target, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 0 {
		t.Fatalf("expected no ops, got %v", ops)
	}
}

func TestAttrRemovalPatch(t *testing.T) {
	base := NewDocument()
	base.CreateElement("root").CreateAttr("a", "1")
	target := NewDocument()
	target.CreateElement("root")

	ops, err := Diff(base, target, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	patch := GeneratePatch(ops)
	found := false
	for _, op := range patch.Root().ChildElements() {
		if op.Tag == "remove" && strings.HasSuffix(op.SelectAttrValue("sel", ""), "/@a") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected attr remove: %s", mustWrite(patch))
	}
	doc := base.Copy()
	if err := ApplyPatch(doc, patch); err != nil {
		t.Fatal(err)
	}
	if doc.Root().SelectAttr("a") != nil {
		t.Fatal("attr should be removed")
	}
}
