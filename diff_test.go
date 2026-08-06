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
		t.Fatal("nil == nil should be true")
	}
	a := NewElement("a")
	if ElementsDeepEqual(nil, a) || ElementsDeepEqual(a, nil) {
		t.Fatal("nil vs non-nil should be false")
	}
	if a.DeepEqual(nil) {
		t.Fatal("non-nil.DeepEqual(nil) should be false")
	}
	var n *Element
	if !n.DeepEqual(nil) {
		t.Fatal("nil receiver DeepEqual(nil) should be true")
	}

	b := NewElement("a")
	a.CreateAttr("x", "1")
	b.CreateAttr("x", "1")
	a.SetText("hello")
	b.SetText("hello")
	a.CreateElement("c").SetText("z")
	b.CreateElement("c").SetText("z")
	if !a.DeepEqual(b) {
		t.Fatal("equal trees should compare equal")
	}

	b.SelectElement("c").SetText("changed")
	if a.DeepEqual(b) {
		t.Fatal("different text in child should not be equal")
	}

	// Attribute order independence
	c1 := NewElement("n")
	c1.CreateAttr("a", "1")
	c1.CreateAttr("b", "2")
	c2 := NewElement("n")
	c2.CreateAttr("b", "2")
	c2.CreateAttr("a", "1")
	if !c1.DeepEqual(c2) {
		t.Fatal("attribute order should not matter")
	}

	// Namespace prefix matters
	d1 := NewElement("p:x")
	d2 := NewElement("x")
	if d1.DeepEqual(d2) {
		t.Fatal("different namespace prefixes should not be equal")
	}
}

func TestDiffBasic(t *testing.T) {
	base := NewDocument()
	root := base.CreateElement("root")
	root.CreateElement("a").SetText("1")
	root.CreateElement("b").SetText("2")

	target := NewDocument()
	tr := target.CreateElement("root")
	tr.CreateElement("a").SetText("1")
	tr.CreateElement("b").SetText("changed")
	tr.CreateElement("c").SetText("3")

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
	if sum.Modifications() < 1 {
		t.Fatalf("expected text modification, ops=%v", ops)
	}
	want := "1 additions, 0 removals, 1 modifications, 0 moves"
	// removals may be 0; modifications should include update-text
	if sum.Removals() != 0 || sum.Moves() != 0 {
		t.Fatalf("summary unexpected: %s", sum.String())
	}
	_ = want
	if !strings.Contains(sum.String(), "additions") {
		t.Fatalf("bad String: %s", sum.String())
	}
}

func TestDiffNilDocuments(t *testing.T) {
	doc := NewDocument()
	doc.CreateElement("r")
	if _, err := Diff(nil, doc, DefaultDiffOptions()); err != ErrNilDocument {
		t.Fatalf("expected ErrNilDocument, got %v", err)
	}
	if _, err := Diff(doc, nil, DefaultDiffOptions()); err != ErrNilDocument {
		t.Fatalf("expected ErrNilDocument, got %v", err)
	}
	if err := ApplyPatch(nil, doc); err != ErrNilDocument {
		t.Fatalf("expected ErrNilDocument, got %v", err)
	}
	if err := ApplyPatch(doc, nil); err != ErrNilDocument {
		t.Fatalf("expected ErrNilDocument, got %v", err)
	}
	if _, err := ReversePatch(nil); err != ErrNilDocument {
		t.Fatalf("expected ErrNilDocument, got %v", err)
	}
	if _, _, err := Merge3Way(nil, doc, doc, DefaultMergeOptions()); err != ErrNilDocument {
		t.Fatalf("expected ErrNilDocument, got %v", err)
	}
}

func TestDiffOptionsDefaults(t *testing.T) {
	o := DefaultDiffOptions()
	if o.IdentityMode != IdentityPosition {
		t.Fatal("default identity should be position")
	}
	if o.KeyAttributes != nil {
		t.Fatal("default keys should be nil")
	}
	if !o.IgnoreWhitespace {
		t.Fatal("default IgnoreWhitespace should be true")
	}
	if o.IgnoreOrder {
		t.Fatal("default IgnoreOrder should be false")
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
			t.Fatalf("%v.String()=%q want %q", c.op, c.op.String(), c.want)
		}
	}

	op := DiffOperation{Type: OpAdd, Path: "/root[1]"}
	if s := op.String(); s != "ADD /root[1]" {
		t.Fatalf("got %q", s)
	}
	op = DiffOperation{Type: OpMove, OldPath: "/a[1]", NewPath: "/b[1]"}
	if s := op.String(); s != "MOVE /a[1] -> /b[1]" {
		t.Fatalf("got %q", s)
	}
	op = DiffOperation{Type: OpUpdateAttr, Path: "/root[1]", AttrName: "id"}
	if s := op.String(); s != "UPDATE-ATTR /root[1] @id" {
		t.Fatalf("got %q", s)
	}
}

func TestGeneratePatchAndApply(t *testing.T) {
	base := NewDocument()
	root := base.CreateElement("root")
	root.CreateElement("a").SetText("1")
	b := root.CreateElement("b")
	b.SetText("2")
	b.CreateAttr("id", "x")

	target := base.Copy()
	tr := target.Root()
	tr.SelectElement("a").SetText("one")
	tr.SelectElement("b").CreateAttr("id", "y") // update existing
	tr.SelectElement("b").CreateAttr("lang", "en") // new attr
	tr.CreateElement("c").SetText("3")

	ops, err := Diff(base, target, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	patch := GeneratePatch(ops)
	if patch.Root() == nil || patch.Root().Tag != "diff" {
		t.Fatal("patch root should be diff")
	}
	if patch.Root().SelectAttrValue("xmlns", "") != PatchNS {
		t.Fatalf("xmlns=%q", patch.Root().SelectAttrValue("xmlns", ""))
	}

	// Check attribute add vs replace encoding
	foundAttrAdd, foundAttrReplace, foundTextReplace, foundAdd := false, false, false, false
	for _, op := range patch.Root().ChildElements() {
		sel := op.SelectAttrValue("sel", "")
		switch op.Tag {
		case "add":
			if op.SelectAttrValue("type", "") == "attribute" {
				foundAttrAdd = true
				if op.SelectAttrValue("name", "") != "lang" {
					t.Fatalf("attr add name=%q", op.SelectAttrValue("name", ""))
				}
			} else {
				foundAdd = true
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
	if !foundAttrAdd {
		t.Fatal("expected attribute add in patch")
	}
	if !foundAttrReplace {
		t.Fatal("expected attribute replace in patch")
	}
	if !foundTextReplace {
		t.Fatal("expected text replace in patch")
	}
	if !foundAdd {
		t.Fatal("expected element add in patch")
	}

	doc := base.Copy()
	if err := ApplyPatch(doc, patch); err != nil {
		t.Fatal(err)
	}
	if !doc.Root().DeepEqual(target.Root()) {
		got, _ := doc.WriteToString()
		want, _ := target.WriteToString()
		t.Fatalf("patched doc mismatch\ngot:  %s\nwant: %s\nops: %v", got, want, ops)
	}
}

func TestReversePatch(t *testing.T) {
	patch := NewDocument()
	diff := patch.CreateElement("diff")
	diff.CreateAttr("xmlns", PatchNS)

	add := diff.CreateElement("add")
	add.CreateAttr("sel", "/root[1]")
	add.CreateElement("c").SetText("3")

	attrAdd := diff.CreateElement("add")
	attrAdd.CreateAttr("sel", "/root[1]/b[1]")
	attrAdd.CreateAttr("type", "attribute")
	attrAdd.CreateAttr("name", "lang")
	attrAdd.SetText("en")

	rem := diff.CreateElement("remove")
	rem.CreateAttr("sel", "/root[1]/a[1]")
	rem.CreateElement("a").SetText("1")

	textRem := diff.CreateElement("remove")
	textRem.CreateAttr("sel", "/root[1]/b[1]/text()")
	textRem.SetText("old")

	rep := diff.CreateElement("replace")
	rep.CreateAttr("sel", "/root[1]/b[1]/@id")
	rep.SetText("y")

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
		t.Fatalf("text replace sel=%q", ops[1].SelectAttrValue("sel", ""))
	}
	if ops[2].Tag != "add" { // element remove → add
		t.Fatalf("remove should become add, got %s", ops[2].Tag)
	}
	if ops[3].Tag != "remove" { // attr add → remove path/@attr
		t.Fatalf("attr add should become remove, got %s", ops[3].Tag)
	}
	if ops[3].SelectAttrValue("sel", "") != "/root[1]/b[1]/@lang" {
		t.Fatalf("attr remove sel=%q", ops[3].SelectAttrValue("sel", ""))
	}
	if ops[4].Tag != "remove" { // element add → remove
		t.Fatalf("add should become remove, got %s", ops[4].Tag)
	}
}

func TestDiffKeyAttributeAndMove(t *testing.T) {
	base := NewDocument()
	root := base.CreateElement("root")
	e1 := root.CreateElement("item")
	e1.CreateAttr("id", "1")
	e1.SetText("a")
	e2 := root.CreateElement("item")
	e2.CreateAttr("id", "2")
	e2.SetText("b")

	target := NewDocument()
	tr := target.CreateElement("root")
	t2 := tr.CreateElement("item")
	t2.CreateAttr("id", "2")
	t2.SetText("b")
	t1 := tr.CreateElement("item")
	t1.CreateAttr("id", "1")
	t1.SetText("a")

	opts := DefaultDiffOptions()
	opts.IdentityMode = IdentityKeyAttribute
	opts.KeyAttributes = map[string]string{"item": "id"}
	opts.IgnoreOrder = false

	ops, err := Diff(base, target, opts)
	if err != nil {
		t.Fatal(err)
	}
	sum := NewDiffSummary(ops)
	if sum.Moves() < 1 {
		t.Fatalf("expected move, ops=%v", ops)
	}

	opts.IgnoreOrder = true
	ops2, _ := Diff(base, target, opts)
	if NewDiffSummary(ops2).Moves() != 0 {
		t.Fatalf("IgnoreOrder=true should not emit moves: %v", ops2)
	}
}

func TestDiffKeyAttributeReplaceDifferentTags(t *testing.T) {
	base := NewDocument()
	root := base.CreateElement("root")
	a := root.CreateElement("book")
	a.CreateAttr("id", "1")
	a.SetText("x")

	target := NewDocument()
	tr := target.CreateElement("root")
	b := tr.CreateElement("magazine")
	b.CreateAttr("id", "1")
	b.SetText("x")

	opts := DefaultDiffOptions()
	opts.IdentityMode = IdentityKeyAttribute
	opts.KeyAttributes = map[string]string{"*": "id"}

	ops, err := Diff(base, target, opts)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, op := range ops {
		if op.Type == OpReplace {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected OpReplace for different tags same key, ops=%v", ops)
	}
}

func TestDiffContentHash(t *testing.T) {
	base := NewDocument()
	root := base.CreateElement("root")
	root.CreateElement("a").SetText("1")
	root.CreateElement("b").SetText("2")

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
		t.Fatalf("hash identity should only add c: %s ops=%v", sum.String(), ops)
	}
}

func TestDiffIgnoreWhitespaceAndAttrs(t *testing.T) {
	base := NewDocument()
	root := base.CreateElement("root")
	root.SetText("  hello   world  ")
	root.CreateAttr("id", "1")
	root.CreateAttr("noise", "x")

	target := NewDocument()
	tr := target.CreateElement("root")
	tr.SetText("hello world")
	tr.CreateAttr("id", "1")
	tr.CreateAttr("noise", "y")

	opts := DefaultDiffOptions()
	opts.IgnoreWhitespace = true
	opts.IgnoreAttrs = []string{"noise"}
	ops, err := Diff(base, target, opts)
	if err != nil {
		t.Fatal(err)
	}
	if NewDiffSummary(ops).HasChanges() {
		t.Fatalf("expected no changes, got %v", ops)
	}
}

func TestMerge3Way(t *testing.T) {
	base := NewDocument()
	br := base.CreateElement("root")
	br.CreateElement("a").SetText("1")
	br.CreateElement("b").SetText("2")

	ours := base.Copy()
	ours.Root().SelectElement("a").SetText("1-ours")
	ours.Root().CreateElement("c").SetText("ours")

	theirs := base.Copy()
	theirs.Root().SelectElement("b").SetText("2-theirs")
	theirs.Root().CreateElement("d").SetText("theirs")

	merged, conflicts, err := Merge3Way(base, ours, theirs, DefaultMergeOptions())
	if err != nil {
		t.Fatal(err)
	}
	if merged.Metadata["merge.base"] != "root" ||
		merged.Metadata["merge.ours"] != "root" ||
		merged.Metadata["merge.theirs"] != "root" {
		t.Fatalf("metadata=%v", merged.Metadata)
	}
	// Non-overlapping changes should apply without conflicts
	if len(conflicts) != 0 {
		t.Fatalf("unexpected conflicts: %+v", conflicts)
	}
	if merged.Root().SelectElement("a").Text() != "1-ours" {
		t.Fatalf("a=%q", merged.Root().SelectElement("a").Text())
	}
	if merged.Root().SelectElement("b").Text() != "2-theirs" {
		t.Fatalf("b=%q", merged.Root().SelectElement("b").Text())
	}
	if merged.Root().SelectElement("c") == nil || merged.Root().SelectElement("d") == nil {
		t.Fatal("expected both additions")
	}
}

func TestMerge3WayConflictBothModified(t *testing.T) {
	base := NewDocument()
	base.CreateElement("root").CreateElement("a").SetText("1")

	ours := base.Copy()
	ours.Root().SelectElement("a").SetText("ours")

	theirs := base.Copy()
	theirs.Root().SelectElement("a").SetText("theirs")

	_, conflicts, err := Merge3Way(base, ours, theirs, DefaultMergeOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) == 0 {
		t.Fatal("expected conflict")
	}
	if conflicts[0].Type != ConflictBothModified {
		t.Fatalf("type=%s", conflicts[0].Type)
	}
	if conflicts[0].Type.String() != "both-modified" {
		t.Fatalf("String=%q", conflicts[0].Type.String())
	}

	c := conflicts[0]
	c.Resolve(ResolutionTheirs, nil)
	if !c.Resolved || c.Resolution != c.TheirsValue {
		t.Fatal("Resolve(Theirs) failed")
	}
	c.Resolve(ResolutionCustom, "custom")
	if c.Resolution != "custom" {
		t.Fatal("Resolve(Custom) failed")
	}
}

func TestMerge3WayAutoResolve(t *testing.T) {
	base := NewDocument()
	base.CreateElement("root").CreateElement("a").SetText("1")

	ours := base.Copy()
	ours.Root().SelectElement("a").SetText("ours")

	theirs := base.Copy()
	theirs.Root().SelectElement("a").SetText("theirs")

	opts := DefaultMergeOptions()
	opts.AutoResolve = true
	opts.DefaultResolution = ResolutionOurs

	merged, conflicts, err := Merge3Way(base, ours, theirs, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) == 0 || !conflicts[0].Resolved {
		t.Fatalf("expected resolved conflict: %+v", conflicts)
	}
	if merged.Root().SelectElement("a").Text() != "ours" {
		t.Fatalf("got %q", merged.Root().SelectElement("a").Text())
	}
}

func TestMerge3WayModifyDelete(t *testing.T) {
	base := NewDocument()
	base.CreateElement("root").CreateElement("a").SetText("1")

	ours := base.Copy()
	ours.Root().SelectElement("a").SetText("ours")

	theirs := base.Copy()
	theirs.Root().RemoveChild(theirs.Root().SelectElement("a"))

	_, conflicts, err := Merge3Way(base, ours, theirs, DefaultMergeOptions())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range conflicts {
		if c.Type == ConflictModifyDelete {
			found = true
			if c.Type.String() != "modify-delete" {
				t.Fatalf("String=%q", c.Type.String())
			}
		}
	}
	if !found {
		t.Fatalf("expected modify-delete conflict, got %+v", conflicts)
	}
}

func TestDocumentConvenienceMethods(t *testing.T) {
	base := NewDocument()
	base.CreateElement("root").CreateElement("a").SetText("1")
	other := base.Copy()
	other.Root().SelectElement("a").SetText("2")

	ops, err := base.Diff(other, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	patch := GeneratePatch(ops)
	doc := base.Copy()
	if err := doc.Patch(patch); err != nil {
		t.Fatal(err)
	}
	if doc.Root().SelectElement("a").Text() != "2" {
		t.Fatal("Patch convenience failed")
	}

	ours := base.Copy()
	ours.Root().CreateElement("x")
	theirs := base.Copy()
	theirs.Root().CreateElement("y")
	merged, _, err := base.Merge3Way(ours, theirs, DefaultMergeOptions())
	if err != nil {
		t.Fatal(err)
	}
	if merged.Root().SelectElement("x") == nil || merged.Root().SelectElement("y") == nil {
		t.Fatal("Merge3Way convenience failed")
	}
}

func TestDocumentMetadataCopy(t *testing.T) {
	d := NewDocument()
	d.CreateElement("root")
	d.Metadata = map[string]string{"k": "v"}
	cp := d.Copy()
	if cp.Metadata["k"] != "v" {
		t.Fatal("metadata not copied")
	}
	cp.Metadata["k"] = "changed"
	if d.Metadata["k"] != "v" {
		t.Fatal("metadata should be deep-copied")
	}
}

func TestDefaultMergeOptions(t *testing.T) {
	o := DefaultMergeOptions()
	if o.DefaultResolution != ResolutionOurs || o.AutoResolve {
		t.Fatalf("%+v", o)
	}
}

func TestConflictTypeStructuralString(t *testing.T) {
	if ConflictStructural.String() != "structural" {
		t.Fatal(ConflictStructural.String())
	}
}

func TestMerge3WayStructuralConflict(t *testing.T) {
	base := NewDocument()
	root := base.CreateElement("root")
	parent := root.CreateElement("parent")
	parent.CreateElement("child").SetText("1")

	ours := base.Copy()
	ours.Root().RemoveChild(ours.Root().SelectElement("parent"))

	theirs := base.Copy()
	theirs.Root().SelectElement("parent").CreateElement("extra").SetText("x")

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

func TestElementSelPathPositional(t *testing.T) {
	doc := NewDocument()
	root := doc.CreateElement("root")
	root.CreateElement("item").SetText("1")
	root.CreateElement("item").SetText("2")
	second := root.ChildElements()[1]
	path := elementSelPath(second)
	if path != "/root[1]/item[2]" {
		t.Fatalf("path=%q", path)
	}
	found := doc.FindElement(path)
	if found != second {
		t.Fatalf("FindElement(%s) failed", path)
	}
}

func TestDiffRemoveAndReplace(t *testing.T) {
	base := NewDocument()
	root := base.CreateElement("root")
	root.CreateElement("a").SetText("1")
	root.CreateElement("b").SetText("2")

	target := NewDocument()
	tr := target.CreateElement("root")
	tr.CreateElement("z").SetText("9") // replace a by position
	tr.CreateElement("b").SetText("2")

	ops, err := Diff(base, target, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	hasReplace := false
	for _, op := range ops {
		if op.Type == OpReplace {
			hasReplace = true
		}
	}
	if !hasReplace {
		t.Fatalf("expected replace, ops=%v", ops)
	}

	doc := base.Copy()
	if err := ApplyPatch(doc, GeneratePatch(ops)); err != nil {
		t.Fatal(err)
	}
	if !doc.Root().DeepEqual(target.Root()) {
		got, _ := doc.WriteToString()
		want, _ := target.WriteToString()
		t.Fatalf("mismatch\ngot %s\nwant %s", got, want)
	}
}
