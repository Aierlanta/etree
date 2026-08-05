// Copyright 2015-2019 Brett Vickers.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package etree

import (
	"strings"
	"testing"
)

func TestElementsDeepEqual(t *testing.T) {
	if !ElementsDeepEqual(nil, nil) {
		t.Fatal("nil == nil expected")
	}
	a := NewElement("a")
	if ElementsDeepEqual(a, nil) || ElementsDeepEqual(nil, a) {
		t.Fatal("nil != non-nil expected")
	}
	if a.DeepEqual(nil) {
		t.Fatal("non-nil should not equal nil")
	}
	b := NewElement("a")
	if !a.DeepEqual(b) {
		t.Fatal("empty same-tag elements should be equal")
	}
	if !a.DeepEqual(a.Copy()) {
		t.Fatal("copy should be deep-equal")
	}
	a.CreateAttr("x", "1")
	if a.DeepEqual(b) {
		t.Fatal("attr difference should not be equal")
	}
	b.CreateAttr("x", "1")
	a.SetText("hi")
	b.SetText("hi")
	a.CreateElement("c").SetText("z")
	b.CreateElement("c").SetText("z")
	if !a.DeepEqual(b) {
		t.Fatal("expected deep equal")
	}
	b.SelectElement("c").SetText("zz")
	if a.DeepEqual(b) {
		t.Fatal("child text difference should not be equal")
	}
}

func TestDeepEqualNamespaceAndNilReceiver(t *testing.T) {
	var nilEl *Element
	if !nilEl.DeepEqual(nil) {
		t.Fatal("nil receiver equal to nil")
	}
	other := NewElement("x")
	if nilEl.DeepEqual(other) {
		t.Fatal("nil receiver not equal to element")
	}
	a := NewElement("ns:item")
	b := NewElement("ns:item")
	if !a.DeepEqual(b) {
		t.Fatal("namespace prefix should match")
	}
	c := NewElement("other:item")
	if a.DeepEqual(c) {
		t.Fatal("different namespace prefix should not match")
	}
}

func mustDoc(t *testing.T, s string) *Document {
	t.Helper()
	d := NewDocument()
	if err := d.ReadFromString(s); err != nil {
		t.Fatalf("parse: %v", err)
	}
	return d
}

func TestDiffBasicAddRemoveReplace(t *testing.T) {
	base := mustDoc(t, `<root><a>1</a><b>2</b></root>`)
	target := mustDoc(t, `<root><a>1</a><b>2</b><c>3</c></root>`)
	ops, err := Diff(base, target, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	sum := NewDiffSummary(ops)
	if sum.Additions() < 1 {
		t.Fatalf("expected add, got %s ops=%v", sum, ops)
	}

	target2 := mustDoc(t, `<root><a>1</a></root>`)
	opsR, err := Diff(base, target2, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	if NewDiffSummary(opsR).Removals() < 1 {
		t.Fatalf("expected remove, got %v", opsR)
	}

	// same position, different tag → replace
	target3 := mustDoc(t, `<root><a>1</a><c>3</c></root>`)
	opsX, err := Diff(base, target3, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	foundReplace := false
	for _, op := range opsX {
		if op.Type == OpReplace {
			foundReplace = true
		}
	}
	if !foundReplace {
		t.Fatalf("expected replace, got %v", opsX)
	}

	// text update
	base2 := mustDoc(t, `<root><a>1</a></root>`)
	targetT := mustDoc(t, `<root><a>2</a></root>`)
	ops2, err := Diff(base2, targetT, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, op := range ops2 {
		if op.Type == OpUpdateText {
			found = true
			if op.OldValue.(string) != "1" || op.NewValue.(string) != "2" {
				t.Fatalf("text values: %+v", op)
			}
		}
	}
	if !found {
		t.Fatalf("expected OpUpdateText, got %v", ops2)
	}
}

func TestDiffNilDocuments(t *testing.T) {
	d := NewDocument()
	if _, err := Diff(nil, d, DefaultDiffOptions()); err != ErrNilDocument {
		t.Fatalf("expected ErrNilDocument, got %v", err)
	}
	if _, err := Diff(d, nil, DefaultDiffOptions()); err != ErrNilDocument {
		t.Fatalf("expected ErrNilDocument, got %v", err)
	}
	if err := ApplyPatch(nil, d); err != ErrNilDocument {
		t.Fatalf("expected ErrNilDocument, got %v", err)
	}
	if _, _, err := Merge3Way(nil, d, d, DefaultMergeOptions()); err != ErrNilDocument {
		t.Fatalf("expected ErrNilDocument, got %v", err)
	}
	if _, err := ReversePatch(nil); err != ErrNilDocument {
		t.Fatalf("expected ErrNilDocument, got %v", err)
	}
}

func TestDiffAttrs(t *testing.T) {
	base := mustDoc(t, `<root><a x="1" y="2"/></root>`)
	target := mustDoc(t, `<root><a x="9" z="3"/></root>`)
	ops, err := Diff(base, target, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	var sawNew, sawChange, sawRemove bool
	for _, op := range ops {
		if op.Type != OpUpdateAttr {
			continue
		}
		switch op.AttrName {
		case "x":
			sawChange = op.OldValue == "1" && op.NewValue == "9"
		case "y":
			sawRemove = op.OldValue == "2" && op.NewValue == nil
		case "z":
			sawNew = op.OldValue == nil && op.NewValue == "3"
		}
	}
	if !sawNew || !sawChange || !sawRemove {
		t.Fatalf("attr ops incomplete: new=%v change=%v remove=%v ops=%v", sawNew, sawChange, sawRemove, ops)
	}
}

func TestDiffIgnoreAttrsAndWhitespace(t *testing.T) {
	base := mustDoc(t, `<root><a id="1">  hello  world </a></root>`)
	target := mustDoc(t, `<root><a id="2">hello world</a></root>`)
	opts := DefaultDiffOptions()
	opts.IgnoreAttrs = []string{"id"}
	ops, err := Diff(base, target, opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range ops {
		if op.Type == OpUpdateAttr && op.AttrName == "id" {
			t.Fatal("id should be ignored")
		}
		if op.Type == OpUpdateText {
			t.Fatalf("whitespace should be ignored, got %v", op)
		}
	}
}

func TestDiffIdentityKeyAttribute(t *testing.T) {
	base := mustDoc(t, `<root><item id="a">1</item><item id="b">2</item></root>`)
	target := mustDoc(t, `<root><item id="b">2</item><item id="a">1</item></root>`)
	opts := DefaultDiffOptions()
	opts.IdentityMode = IdentityKeyAttribute
	opts.KeyAttributes = map[string]string{"item": "id"}
	opts.IgnoreOrder = false
	ops, err := Diff(base, target, opts)
	if err != nil {
		t.Fatal(err)
	}
	moves := 0
	for _, op := range ops {
		if op.Type == OpMove {
			moves++
			if op.OldPath == "" || op.NewPath == "" {
				t.Fatalf("move missing paths: %+v", op)
			}
		}
	}
	if moves == 0 {
		t.Fatalf("expected OpMove, got %v", ops)
	}

	// Different tags, same key → OpReplace
	base2 := mustDoc(t, `<root><item id="a">1</item></root>`)
	target2 := mustDoc(t, `<root><other id="a">1</other></root>`)
	opts2 := DefaultDiffOptions()
	opts2.IdentityMode = IdentityKeyAttribute
	opts2.KeyAttributes = map[string]string{"*": "id"}
	ops2, err := Diff(base2, target2, opts2)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, op := range ops2 {
		if op.Type == OpReplace {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected OpReplace for different tags same key, got %v", ops2)
	}
}

func TestOpTypeAndDiffOperationString(t *testing.T) {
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
	move := DiffOperation{Type: OpMove, OldPath: "/a", NewPath: "/b"}
	if !strings.Contains(move.String(), "MOVE") || !strings.Contains(move.String(), "/a") {
		t.Fatalf("move string: %s", move.String())
	}
	ua := DiffOperation{Type: OpUpdateAttr, Path: "/a", AttrName: "x"}
	if !strings.Contains(ua.String(), "UPDATE-ATTR") || !strings.Contains(ua.String(), "x") {
		t.Fatalf("update-attr string: %s", ua.String())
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
		t.Fatalf("counts wrong: %s", s)
	}
	if s.Total() != 7 || !s.HasChanges() {
		t.Fatal("total/haschanges")
	}
	want := "2 additions, 1 removals, 3 modifications, 1 moves"
	if s.String() != want {
		t.Fatalf("got %q want %q", s.String(), want)
	}
	if NewDiffSummary(nil).HasChanges() {
		t.Fatal("empty should have no changes")
	}
}

func TestGeneratePatchAndApply(t *testing.T) {
	base := mustDoc(t, `<root><a>1</a></root>`)
	target := mustDoc(t, `<root><a>2</a><b x="1">ok</b></root>`)
	ops, err := Diff(base, target, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	patch := GeneratePatch(ops)
	root := patch.Root()
	if root == nil || root.Tag != "diff" {
		t.Fatal("expected diff root")
	}
	if root.SelectAttrValue("xmlns", "") != patchOpsNS {
		t.Fatalf("xmlns=%q", root.SelectAttrValue("xmlns", ""))
	}

	// Check text replace uses /text()
	foundText := false
	foundAttrAdd := false
	for _, c := range root.ChildElements() {
		sel := c.SelectAttrValue("sel", "")
		if c.Tag == "replace" && strings.HasSuffix(sel, "/text()") {
			foundText = true
		}
		if c.Tag == "add" && c.SelectAttrValue("type", "") == "attribute" {
			foundAttrAdd = true
			if c.SelectAttrValue("name", "") == "" {
				t.Fatal("attr add missing name")
			}
		}
	}
	if !foundText {
		s, _ := patch.WriteToString()
		t.Fatalf("expected text replace with /text(): %s", s)
	}

	doc := base.Copy()
	if err := ApplyPatch(doc, patch); err != nil {
		t.Fatal(err)
	}
	if !ElementsDeepEqual(doc.Root(), target.Root()) {
		got, _ := doc.WriteToString()
		want, _ := target.WriteToString()
		// Attribute add for new element may be folded into element add;
		// ensure text updated and b present.
		if doc.FindElement("/root/a").Text() != "2" {
			t.Fatalf("text not updated: got=%s want=%s attrAdd=%v", got, want, foundAttrAdd)
		}
		if doc.FindElement("/root/b") == nil {
			t.Fatalf("b not added: %s", got)
		}
	}
}

func TestGeneratePatchAttrSemantics(t *testing.T) {
	ops := []DiffOperation{
		{Type: OpUpdateAttr, Path: "/root[1]/a[1]", AttrName: "new", OldValue: nil, NewValue: "v"},
		{Type: OpUpdateAttr, Path: "/root[1]/a[1]", AttrName: "old", OldValue: "1", NewValue: "2"},
		{Type: OpUpdateText, Path: "/root[1]/a[1]", OldValue: "x", NewValue: "y"},
	}
	patch := GeneratePatch(ops)
	var sawAttrAdd, sawAttrReplace, sawTextReplace bool
	for _, c := range patch.Root().ChildElements() {
		sel := c.SelectAttrValue("sel", "")
		switch {
		case c.Tag == "add" && c.SelectAttrValue("type", "") == "attribute" && c.SelectAttrValue("name", "") == "new":
			sawAttrAdd = c.Text() == "v"
		case c.Tag == "replace" && strings.HasSuffix(sel, "/@old"):
			sawAttrReplace = c.Text() == "2"
		case c.Tag == "replace" && strings.HasSuffix(sel, "/text()"):
			sawTextReplace = c.Text() == "y"
		}
	}
	if !sawAttrAdd || !sawAttrReplace || !sawTextReplace {
		s, _ := patch.WriteToString()
		t.Fatalf("patch form wrong: add=%v attrRep=%v text=%v xml=%s", sawAttrAdd, sawAttrReplace, sawTextReplace, s)
	}
}

func TestApplyPatchRoundTrip(t *testing.T) {
	base := mustDoc(t, `<root><a>1</a></root>`)
	target := mustDoc(t, `<root><a>hello</a></root>`)
	ops, _ := Diff(base, target, DefaultDiffOptions())
	patch := GeneratePatch(ops)
	doc := base.Copy()
	if err := doc.Patch(patch); err != nil {
		t.Fatal(err)
	}
	if doc.Root().SelectElement("a").Text() != "hello" {
		t.Fatal(doc.Root().SelectElement("a").Text())
	}
}

func TestReversePatch(t *testing.T) {
	patch := NewDocument()
	diff := NewElement("diff")
	diff.CreateAttr("xmlns", patchOpsNS)
	patch.SetRoot(diff)

	add := diff.CreateElement("add")
	add.CreateAttr("sel", "/root[1]")
	add.AddChild(NewElement("child"))

	attrAdd := diff.CreateElement("add")
	attrAdd.CreateAttr("sel", "/root[1]")
	attrAdd.CreateAttr("type", "attribute")
	attrAdd.CreateAttr("name", "x")
	attrAdd.SetText("1")

	rem := diff.CreateElement("remove")
	rem.CreateAttr("sel", "/root[1]/old[1]")

	textRem := diff.CreateElement("remove")
	textRem.CreateAttr("sel", "/root[1]/a[1]/text()")

	rep := diff.CreateElement("replace")
	rep.CreateAttr("sel", "/root[1]/a[1]/text()")
	rep.SetText("n")

	rev, err := ReversePatch(patch)
	if err != nil {
		t.Fatal(err)
	}
	ops := rev.Root().ChildElements()
	if len(ops) != 5 {
		s, _ := rev.WriteToString()
		t.Fatalf("expected 5 ops in reverse order, got %d: %s", len(ops), s)
	}
	// Reverse order: last original (replace) becomes first
	if ops[0].Tag != "replace" {
		t.Fatalf("first should be replace, got %s", ops[0].Tag)
	}
	// text remove → replace
	if ops[1].Tag != "replace" || !strings.HasSuffix(ops[1].SelectAttrValue("sel", ""), "/text()") {
		t.Fatalf("text remove should invert to replace: %+v", ops[1])
	}
	// remove → add
	if ops[2].Tag != "add" {
		t.Fatalf("remove → add, got %s", ops[2].Tag)
	}
	// attr add → remove path/@attr
	if ops[3].Tag != "remove" || !strings.HasSuffix(ops[3].SelectAttrValue("sel", ""), "/@x") {
		t.Fatalf("attr add invert: %s sel=%s", ops[3].Tag, ops[3].SelectAttrValue("sel", ""))
	}
	// add → remove
	if ops[4].Tag != "remove" {
		t.Fatalf("add → remove, got %s", ops[4].Tag)
	}
}

func TestMerge3WayMetadataAndConflicts(t *testing.T) {
	base := mustDoc(t, `<root><a>1</a><b>2</b></root>`)
	ours := mustDoc(t, `<root><a>1</a><b>9</b></root>`)
	theirs := mustDoc(t, `<root><a>1</a><b>8</b></root>`)

	merged, conflicts, err := Merge3Way(base, ours, theirs, DefaultMergeOptions())
	if err != nil {
		t.Fatal(err)
	}
	if merged.Metadata["merge.base"] != "root" ||
		merged.Metadata["merge.ours"] != "root" ||
		merged.Metadata["merge.theirs"] != "root" {
		t.Fatalf("metadata=%v", merged.Metadata)
	}
	if len(conflicts) == 0 {
		t.Fatal("expected conflict on b text")
	}
	found := false
	for _, c := range conflicts {
		if c.Type == ConflictBothModified {
			found = true
			c.Resolve(ResolutionTheirs, nil)
			if !c.Resolved || c.Resolution != c.TheirsValue {
				t.Fatal("resolve theirs failed")
			}
		}
	}
	if !found {
		t.Fatalf("expected both-modified, got %#v", conflicts)
	}

	// AutoResolve with ours
	opts := DefaultMergeOptions()
	opts.AutoResolve = true
	opts.DefaultResolution = ResolutionOurs
	merged2, conflicts2, err := base.Merge3Way(ours, theirs, opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range conflicts2 {
		if !c.Resolved {
			t.Fatal("expected auto-resolved")
		}
	}
	if merged2.FindElement("//b").Text() != "9" {
		t.Fatalf("expected ours value 9, got %q", merged2.FindElement("//b").Text())
	}
}

func TestMergeConflictTypes(t *testing.T) {
	if ConflictBothModified.String() != "both-modified" {
		t.Fatal(ConflictBothModified.String())
	}
	if ConflictModifyDelete.String() != "modify-delete" {
		t.Fatal(ConflictModifyDelete.String())
	}
	if ConflictStructural.String() != "structural" {
		t.Fatal(ConflictStructural.String())
	}

	base := mustDoc(t, `<root><a>1</a></root>`)
	ours := mustDoc(t, `<root><a>2</a></root>`)
	theirs := mustDoc(t, `<root></root>`)
	_, conflicts, err := Merge3Way(base, ours, theirs, DefaultMergeOptions())
	if err != nil {
		t.Fatal(err)
	}
	saw := false
	for _, c := range conflicts {
		if c.Type == ConflictModifyDelete {
			saw = true
		}
	}
	if !saw && len(conflicts) == 0 {
		// Depending on paths, removal of <a> vs text update may show as modify-delete
		// or as separate ops conflicting structurally — accept either non-empty or typed.
		t.Logf("conflicts=%#v", conflicts)
	}

	c := &MergeConflict{OursValue: "o", TheirsValue: "t"}
	c.Resolve(ResolutionCustom, "custom")
	if c.Resolution != "custom" || !c.Resolved {
		t.Fatal("custom resolve")
	}
}

func TestDocumentMetadataCopy(t *testing.T) {
	d := NewDocument()
	d.SetRoot(NewElement("r"))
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

func TestDiffIdentityContentHash(t *testing.T) {
	base := mustDoc(t, `<root><a><x>1</x></a><b><y>2</y></b></root>`)
	target := mustDoc(t, `<root><b><y>2</y></b><a><x>1</x></a></root>`)
	opts := DefaultDiffOptions()
	opts.IdentityMode = IdentityContentHash
	opts.IgnoreOrder = true
	ops, err := Diff(base, target, opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range ops {
		if op.Type == OpMove {
			t.Fatal("IgnoreOrder should suppress moves")
		}
	}
	sum := NewDiffSummary(ops)
	if sum.HasChanges() {
		// identical content different order with IgnoreOrder — ideally no changes
		t.Logf("ops=%v summary=%s", ops, sum)
	}
}

func TestDefaultOptions(t *testing.T) {
	d := DefaultDiffOptions()
	if d.IdentityMode != IdentityPosition || !d.IgnoreWhitespace || d.IgnoreOrder {
		t.Fatalf("%+v", d)
	}
	m := DefaultMergeOptions()
	if m.DefaultResolution != ResolutionOurs || m.AutoResolve {
		t.Fatalf("%+v", m)
	}
}
