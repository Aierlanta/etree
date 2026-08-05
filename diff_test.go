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
	if ElementsDeepEqual(nil, a) || ElementsDeepEqual(a, nil) || a.DeepEqual(nil) {
		t.Fatal("nil != non-nil expected")
	}
	if !a.DeepEqual(a.Copy()) {
		t.Fatal("element should equal its copy")
	}
	b := NewElement("a")
	if !a.DeepEqual(b) {
		t.Fatal("empty same-tag elements should be equal")
	}
	a.CreateAttr("x", "1")
	if a.DeepEqual(b) {
		t.Fatal("attr difference should make unequal")
	}
	b.CreateAttr("x", "1")
	if !a.DeepEqual(b) {
		t.Fatal("same attrs should be equal")
	}
	a.SetText("hello")
	if a.DeepEqual(b) {
		t.Fatal("text difference should make unequal")
	}
	b.SetText("hello")
	a.CreateElement("child").SetText("c")
	if a.DeepEqual(b) {
		t.Fatal("child difference should make unequal")
	}
	b.CreateElement("child").SetText("c")
	if !a.DeepEqual(b) {
		t.Fatal("identical trees should be equal")
	}
	// Attribute order should not matter.
	c := NewElement("a")
	c.CreateAttr("b", "2")
	c.CreateAttr("a", "1")
	d := NewElement("a")
	d.CreateAttr("a", "1")
	d.CreateAttr("b", "2")
	if !c.DeepEqual(d) {
		t.Fatal("attr order should not matter")
	}
}

func TestDiffBasic(t *testing.T) {
	base := NewDocument()
	base.CreateElement("root").CreateElement("a").SetText("1")

	target := NewDocument()
	r := target.CreateElement("root")
	r.CreateElement("a").SetText("2")
	r.CreateElement("b").SetText("3")

	ops, err := Diff(base, target, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	sum := NewDiffSummary(ops)
	if !sum.HasChanges() {
		t.Fatal("expected changes")
	}
	if sum.Additions() != 1 {
		t.Fatalf("additions=%d want 1; ops=%v", sum.Additions(), ops)
	}
	foundText := false
	for _, op := range ops {
		if op.Type == OpUpdateText {
			foundText = true
			if op.NewValue.(string) != "2" {
				t.Fatalf("text new=%v", op.NewValue)
			}
		}
		if op.Type == OpAdd {
			el := op.NewValue.(*Element)
			if el.Tag != "b" {
				t.Fatalf("add tag=%s", el.Tag)
			}
			if op.Path == "" {
				t.Fatal("OpAdd path (parent) empty")
			}
		}
	}
	if !foundText {
		t.Fatalf("expected OpUpdateText; ops=%v", ops)
	}
}

func TestDiffNilDocuments(t *testing.T) {
	doc := NewDocument()
	if _, err := Diff(nil, doc, DefaultDiffOptions()); err != ErrNilDocument {
		t.Fatalf("err=%v", err)
	}
	if _, err := Diff(doc, nil, DefaultDiffOptions()); err != ErrNilDocument {
		t.Fatalf("err=%v", err)
	}
	if err := ApplyPatch(nil, doc); err != ErrNilDocument {
		t.Fatalf("err=%v", err)
	}
	if err := ApplyPatch(doc, nil); err != ErrNilDocument {
		t.Fatalf("err=%v", err)
	}
	if _, err := ReversePatch(nil); err != ErrNilDocument {
		t.Fatalf("err=%v", err)
	}
	if _, _, err := Merge3Way(nil, doc, doc, DefaultMergeOptions()); err != ErrNilDocument {
		t.Fatalf("err=%v", err)
	}
}

func TestGenerateAndApplyPatch(t *testing.T) {
	base := NewDocument()
	root := base.CreateElement("root")
	root.CreateElement("a").SetText("old")
	root.CreateAttr("id", "1")

	target := NewDocument()
	tr := target.CreateElement("root")
	tr.CreateElement("a").SetText("new")
	tr.CreateElement("b")
	tr.CreateAttr("id", "2")
	tr.CreateAttr("x", "y")

	ops, err := base.Diff(target, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	patch := GeneratePatch(ops)
	diffRoot := patch.Root()
	if diffRoot == nil || diffRoot.Tag != "diff" {
		t.Fatal("expected <diff> root")
	}
	if diffRoot.SelectAttrValue("xmlns", "") != PatchNS {
		t.Fatalf("xmlns=%q", diffRoot.SelectAttrValue("xmlns", ""))
	}

	// Check attribute add vs replace encoding.
	foundAttrAdd, foundAttrReplace, foundTextReplace, foundAdd := false, false, false, false
	for _, c := range diffRoot.ChildElements() {
		sel := c.SelectAttrValue("sel", "")
		switch c.Tag {
		case "add":
			if c.SelectAttrValue("type", "") == "attribute" {
				foundAttrAdd = true
				if c.SelectAttrValue("name", "") != "x" {
					t.Fatalf("attr name=%s", c.SelectAttrValue("name", ""))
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
	if !foundAttrAdd || !foundAttrReplace || !foundTextReplace || !foundAdd {
		s, _ := patch.WriteToString()
		t.Fatalf("patch missing ops: attrAdd=%v attrRepl=%v text=%v add=%v\n%s",
			foundAttrAdd, foundAttrReplace, foundTextReplace, foundAdd, s)
	}

	doc := base.Copy()
	if err := doc.Patch(patch); err != nil {
		t.Fatal(err)
	}
	if !ElementsDeepEqual(doc.Root(), target.Root()) {
		got, _ := doc.WriteToString()
		want, _ := target.WriteToString()
		t.Fatalf("patched != target\ngot:  %s\nwant: %s", got, want)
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
			t.Fatalf("%v.String()=%q want %q", c.op, c.op.String(), c.want)
		}
	}
}

func TestDiffOperationString(t *testing.T) {
	op := DiffOperation{Type: OpAdd, Path: "/root[1]"}
	if s := op.String(); s != "ADD /root[1]" {
		t.Fatalf("got %q", s)
	}
	op = DiffOperation{Type: OpMove, OldPath: "/a[1]", NewPath: "/b[1]"}
	if s := op.String(); s != "MOVE /a[1] -> /b[1]" {
		t.Fatalf("got %q", s)
	}
	op = DiffOperation{Type: OpUpdateAttr, Path: "/root[1]", AttrName: "id"}
	if s := op.String(); s != "UPDATE-ATTR /root[1] id" {
		t.Fatalf("got %q", s)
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
		t.Fatalf("summary counts wrong: %+v add=%d rem=%d mod=%d mov=%d",
			s, s.Additions(), s.Removals(), s.Modifications(), s.Moves())
	}
	if s.Total() != 7 || !s.HasChanges() {
		t.Fatal("total/hasChanges")
	}
	want := "2 additions, 1 removals, 3 modifications, 1 moves"
	if s.String() != want {
		t.Fatalf("String=%q want %q", s.String(), want)
	}
}

func TestReversePatch(t *testing.T) {
	patch := NewDocument()
	diff := patch.CreateElement("diff")
	diff.CreateAttr("xmlns", PatchNS)

	add := diff.CreateElement("add")
	add.CreateAttr("sel", "/root[1]")
	add.CreateElement("child")

	attrAdd := diff.CreateElement("add")
	attrAdd.CreateAttr("sel", "/root[1]")
	attrAdd.CreateAttr("type", "attribute")
	attrAdd.CreateAttr("name", "id")
	attrAdd.SetText("1")

	rem := diff.CreateElement("remove")
	rem.CreateAttr("sel", "/root[1]/a[1]")

	textRem := diff.CreateElement("remove")
	textRem.CreateAttr("sel", "/root[1]/text()")

	rep := diff.CreateElement("replace")
	rep.CreateAttr("sel", "/root[1]/b[1]")
	rep.CreateElement("b")

	rev, err := ReversePatch(patch)
	if err != nil {
		t.Fatal(err)
	}
	ops := rev.Root().ChildElements()
	if len(ops) != 5 {
		t.Fatalf("len=%d", len(ops))
	}
	// Reverse order: last original op first.
	if ops[0].Tag != "replace" {
		t.Fatalf("op0=%s", ops[0].Tag)
	}
	if ops[1].Tag != "replace" || !strings.HasSuffix(ops[1].SelectAttrValue("sel", ""), "/text()") {
		t.Fatalf("op1=%s sel=%s", ops[1].Tag, ops[1].SelectAttrValue("sel", ""))
	}
	if ops[2].Tag != "add" {
		t.Fatalf("op2=%s", ops[2].Tag)
	}
	if ops[3].Tag != "remove" || !strings.Contains(ops[3].SelectAttrValue("sel", ""), "/@id") {
		t.Fatalf("op3=%s sel=%s", ops[3].Tag, ops[3].SelectAttrValue("sel", ""))
	}
	if ops[4].Tag != "remove" {
		t.Fatalf("op4=%s", ops[4].Tag)
	}
}

func TestMerge3WayMetadataAndConflicts(t *testing.T) {
	base := NewDocument()
	br := base.CreateElement("root")
	br.CreateElement("a").SetText("base")

	ours := NewDocument()
	or := ours.CreateElement("root")
	or.CreateElement("a").SetText("ours")

	theirs := NewDocument()
	tr := theirs.CreateElement("root")
	tr.CreateElement("a").SetText("theirs")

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
		t.Fatal("expected conflict on same text path")
	}
	found := false
	for _, c := range conflicts {
		if c.Type == ConflictBothModified {
			found = true
			if c.Resolved {
				t.Fatal("should not be auto-resolved")
			}
			c.Resolve(ResolutionTheirs, nil)
			if !c.Resolved || c.Resolution != c.TheirsValue {
				t.Fatal("Resolve failed")
			}
		}
	}
	if !found {
		t.Fatalf("expected ConflictBothModified; got %#v", conflicts)
	}

	// AutoResolve with ours.
	merged2, conflicts2, err := Merge3Way(base, ours, theirs, MergeOptions{
		DefaultResolution: ResolutionOurs,
		AutoResolve:       true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts2) == 0 || !conflicts2[0].Resolved {
		t.Fatal("expected resolved conflicts")
	}
	if merged2.Root().SelectElement("a").Text() != "ours" {
		t.Fatalf("text=%q", merged2.Root().SelectElement("a").Text())
	}
}

func TestMergeModifyDeleteConflict(t *testing.T) {
	base := NewDocument()
	br := base.CreateElement("root")
	br.CreateElement("a").SetText("base")

	ours := NewDocument()
	or := ours.CreateElement("root")
	or.CreateElement("a").SetText("ours")

	theirs := NewDocument()
	theirs.CreateElement("root") // removed <a>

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
		t.Fatalf("expected ConflictModifyDelete; got %#v", conflicts)
	}
}

func TestIdentityKeyAttributeReplaceAndMove(t *testing.T) {
	base := NewDocument()
	br := base.CreateElement("root")
	e1 := br.CreateElement("item")
	e1.CreateAttr("id", "1")
	e1.SetText("a")
	e2 := br.CreateElement("item")
	e2.CreateAttr("id", "2")
	e2.SetText("b")

	// Swap order + change tag of id=1 -> should OpMove and OpReplace.
	target := NewDocument()
	tr := target.CreateElement("root")
	t2 := tr.CreateElement("item")
	t2.CreateAttr("id", "2")
	t2.SetText("b")
	t1 := tr.CreateElement("other")
	t1.CreateAttr("id", "1")
	t1.SetText("a")

	opts := DefaultDiffOptions()
	opts.IdentityMode = IdentityKeyAttribute
	opts.KeyAttributes = map[string]string{"item": "id", "other": "id", "*": "id"}
	opts.IgnoreOrder = false

	ops, err := Diff(base, target, opts)
	if err != nil {
		t.Fatal(err)
	}
	var hasMove, hasReplace bool
	for _, op := range ops {
		if op.Type == OpMove {
			hasMove = true
		}
		if op.Type == OpReplace {
			hasReplace = true
		}
	}
	if !hasMove {
		t.Fatalf("expected OpMove; ops=%v", ops)
	}
	if !hasReplace {
		t.Fatalf("expected OpReplace for different tags same key; ops=%v", ops)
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
		t.Fatal("metadata not deep-copied")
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

func TestIgnoreWhitespace(t *testing.T) {
	base := NewDocument()
	base.CreateElement("root").SetText("  a  ")
	target := NewDocument()
	target.CreateElement("root").SetText("a")
	ops, err := Diff(base, target, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range ops {
		if op.Type == OpUpdateText {
			t.Fatal("whitespace should be ignored")
		}
	}
}

func TestMergeStructuralConflict(t *testing.T) {
	base := NewDocument()
	br := base.CreateElement("root")
	a := br.CreateElement("a")
	a.CreateElement("x")

	ours := NewDocument()
	ours.CreateElement("root") // removed <a> entirely

	theirs := NewDocument()
	ta := theirs.CreateElement("root").CreateElement("a")
	ta.CreateElement("x")
	ta.CreateElement("y") // added child under a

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
		t.Fatalf("expected ConflictStructural; got %#v", conflicts)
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

	opts := DefaultDiffOptions()
	opts.IdentityMode = IdentityContentHash
	opts.IgnoreOrder = true
	ops, err := Diff(base, target, opts)
	if err != nil {
		t.Fatal(err)
	}
	sum := NewDiffSummary(ops)
	if sum.HasChanges() {
		t.Fatalf("same children different order should match by hash; ops=%v", ops)
	}
}

func TestRemoveElementPatch(t *testing.T) {
	base := NewDocument()
	r := base.CreateElement("root")
	r.CreateElement("a")
	r.CreateElement("b")

	target := NewDocument()
	target.CreateElement("root").CreateElement("a")

	ops, err := Diff(base, target, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	doc := base.Copy()
	if err := ApplyPatch(doc, GeneratePatch(ops)); err != nil {
		t.Fatal(err)
	}
	if !ElementsDeepEqual(doc.Root(), target.Root()) {
		got, _ := doc.WriteToString()
		want, _ := target.WriteToString()
		t.Fatalf("got %s want %s", got, want)
	}
}
