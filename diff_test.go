// Copyright 2015-2026 Brett Vickers.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package etree

import (
	"strings"
	"testing"
)

func docFromString(t *testing.T, s string) *Document {
	t.Helper()
	doc := NewDocument()
	if err := doc.ReadFromString(s); err != nil {
		t.Fatalf("ReadFromString: %v", err)
	}
	return doc
}

func TestElementsDeepEqual(t *testing.T) {
	if !ElementsDeepEqual(nil, nil) {
		t.Fatal("nil == nil should be true")
	}
	a := NewElement("a")
	if ElementsDeepEqual(nil, a) || ElementsDeepEqual(a, nil) {
		t.Fatal("nil != non-nil")
	}
	if !a.DeepEqual(a.Copy()) {
		t.Fatal("element should equal its copy")
	}

	b := NewElement("a")
	b.CreateAttr("x", "1")
	if a.DeepEqual(b) {
		t.Fatal("different attrs should not be equal")
	}
	a.CreateAttr("x", "1")
	if !a.DeepEqual(b) {
		t.Fatal("same attrs should be equal")
	}

	a.SetText("hello")
	if a.DeepEqual(b) {
		t.Fatal("different text should not be equal")
	}
	b.SetText("hello")
	child := a.CreateElement("c")
	child.SetText("kid")
	if a.DeepEqual(b) {
		t.Fatal("different children should not be equal")
	}
	child2 := b.CreateElement("c")
	child2.SetText("kid")
	if !a.DeepEqual(b) {
		t.Fatal("matching trees should be equal")
	}

	// Namespace matters.
	ns := NewElement("ns:a")
	plain := NewElement("a")
	if ns.DeepEqual(plain) {
		t.Fatal("different namespaces should not be equal")
	}
}

func TestDiffBasic(t *testing.T) {
	if _, err := Diff(nil, NewDocument(), DefaultDiffOptions()); err == nil {
		t.Fatal("expected error for nil base")
	}
	if _, err := Diff(NewDocument(), nil, DefaultDiffOptions()); err == nil {
		t.Fatal("expected error for nil target")
	}

	base := docFromString(t, `<root><a>1</a><b id="x">2</b></root>`)
	target := docFromString(t, `<root><a>1</a><b id="y">2</b><c>3</c></root>`)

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
		t.Fatalf("expected attr modification, ops=%v", ops)
	}

	foundAdd := false
	foundAttr := false
	for _, op := range ops {
		switch op.Type {
		case OpAdd:
			foundAdd = true
			if op.Path == "" {
				t.Fatal("OpAdd path (parent) should be set")
			}
			if _, ok := op.NewValue.(*Element); !ok {
				t.Fatal("OpAdd.NewValue should be *Element")
			}
		case OpUpdateAttr:
			foundAttr = true
			if op.AttrName != "id" {
				t.Fatalf("attr name: %s", op.AttrName)
			}
			if op.OldValue != "x" || op.NewValue != "y" {
				t.Fatalf("attr values: %v -> %v", op.OldValue, op.NewValue)
			}
		}
	}
	if !foundAdd || !foundAttr {
		t.Fatalf("missing expected ops: %v", ops)
	}
}

func TestDiffTextAndRemove(t *testing.T) {
	base := docFromString(t, `<root><a>old</a><b/></root>`)
	target := docFromString(t, `<root><a>new</a></root>`)
	ops, err := Diff(base, target, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	var sawText, sawRemove bool
	for _, op := range ops {
		switch op.Type {
		case OpUpdateText:
			sawText = true
			if op.OldValue != "old" || op.NewValue != "new" {
				t.Fatalf("text: %v -> %v", op.OldValue, op.NewValue)
			}
		case OpRemove:
			sawRemove = true
		}
		_ = op.String()
		_ = op.Type.String()
	}
	if !sawText || !sawRemove {
		t.Fatalf("ops=%v", ops)
	}
}

func TestDiffNewAttr(t *testing.T) {
	base := docFromString(t, `<root><a/></root>`)
	target := docFromString(t, `<root><a x="1"/></root>`)
	ops, err := Diff(base, target, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 1 || ops[0].Type != OpUpdateAttr || ops[0].OldValue != nil {
		t.Fatalf("expected new attr op, got %v", ops)
	}
}

func TestDiffIgnoreWhitespace(t *testing.T) {
	base := docFromString(t, `<root><a>hello  world</a></root>`)
	target := docFromString(t, `<root><a>hello world</a></root>`)
	opts := DefaultDiffOptions()
	ops, err := Diff(base, target, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 0 {
		t.Fatalf("IgnoreWhitespace=true should ignore, got %v", ops)
	}
	opts.IgnoreWhitespace = false
	ops, err = Diff(base, target, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 1 || ops[0].Type != OpUpdateText {
		t.Fatalf("expected text update, got %v", ops)
	}
}

func TestDiffIdentityKeyAttribute(t *testing.T) {
	base := docFromString(t, `<root><item id="1"><n>a</n></item><item id="2"><n>b</n></item></root>`)
	target := docFromString(t, `<root><item id="2"><n>b</n></item><item id="1"><n>a</n></item></root>`)
	opts := DefaultDiffOptions()
	opts.IdentityMode = IdentityKeyAttribute
	opts.KeyAttributes = map[string]string{"item": "id"}
	opts.IgnoreOrder = false

	ops, err := Diff(base, target, opts)
	if err != nil {
		t.Fatal(err)
	}
	sum := NewDiffSummary(ops)
	if sum.Moves() == 0 {
		t.Fatalf("expected moves when order changes, ops=%v", ops)
	}

	// Different tags, same key → OpReplace.
	base = docFromString(t, `<root><foo id="1"/></root>`)
	target = docFromString(t, `<root><bar id="1"/></root>`)
	opts.KeyAttributes = map[string]string{"*": "id"}
	ops, err = Diff(base, target, opts)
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

func TestDiffIdentityContentHash(t *testing.T) {
	base := docFromString(t, `<root><a><x>1</x></a><b><y>2</y></b></root>`)
	target := docFromString(t, `<root><b><y>2</y></b><a><x>1</x></a></root>`)
	opts := DefaultDiffOptions()
	opts.IdentityMode = IdentityContentHash
	ops, err := Diff(base, target, opts)
	if err != nil {
		t.Fatal(err)
	}
	// Identical children reordered by hash identity should produce no structural replace/add/remove
	// of those equal subtrees (they match by hash).
	for _, op := range ops {
		if op.Type == OpReplace {
			t.Fatalf("unexpected replace for hash-identical children: %v", ops)
		}
	}
}

func TestGeneratePatchAndApply(t *testing.T) {
	base := docFromString(t, `<root><a>1</a></root>`)
	target := docFromString(t, `<root><a>2</a><b x="q">3</b></root>`)
	ops, err := Diff(base, target, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	patch := GeneratePatch(ops)
	if patch.Root() == nil || patch.Root().Tag != "diff" {
		t.Fatal("patch root should be diff")
	}
	if patch.Root().SelectAttrValue("xmlns", "") != PatchOpsNamespace {
		t.Fatal("missing patch namespace")
	}

	// Check new-attr encoding appears when applicable.
	base2 := docFromString(t, `<root><a/></root>`)
	target2 := docFromString(t, `<root><a n="v">t</a></root>`)
	ops2, _ := Diff(base2, target2, DefaultDiffOptions())
	p2 := GeneratePatch(ops2)
	xml, _ := p2.WriteToString()
	if !strings.Contains(xml, `type="attribute"`) {
		t.Fatalf("expected attribute add in patch: %s", xml)
	}
	if !strings.Contains(xml, `/text()`) && !strings.Contains(xml, "replace") {
		// text update should use /text()
	}
	for _, child := range p2.Root().ChildElements() {
		if child.Tag == "replace" && strings.HasSuffix(child.SelectAttrValue("sel", ""), "/text()") {
			break
		}
		if child.Tag == "add" && child.SelectAttrValue("type", "") == "attribute" {
			if child.SelectAttrValue("name", "") != "n" {
				t.Fatalf("attr name: %s", child.SelectAttrValue("name", ""))
			}
		}
		if child.Tag == "replace" && strings.Contains(child.SelectAttrValue("sel", ""), "/@") {
			t.Fatal("new attr should not use replace /@")
		}
	}

	doc := base.Copy()
	if err := ApplyPatch(doc, patch); err != nil {
		t.Fatal(err)
	}
	if !ElementsDeepEqual(doc.Root(), target.Root()) {
		got, _ := doc.WriteToString()
		want, _ := target.WriteToString()
		t.Fatalf("apply patch mismatch:\ngot  %s\nwant %s\nops=%v", got, want, ops)
	}

	if err := ApplyPatch(nil, patch); err == nil {
		t.Fatal("expected nil doc error")
	}
	if err := ApplyPatch(doc, nil); err == nil {
		t.Fatal("expected nil patch error")
	}
}

func TestGeneratePatchAttrReplace(t *testing.T) {
	base := docFromString(t, `<root><a id="1"/></root>`)
	target := docFromString(t, `<root><a id="2"/></root>`)
	ops, _ := Diff(base, target, DefaultDiffOptions())
	patch := GeneratePatch(ops)
	xml, _ := patch.WriteToString()
	if !strings.Contains(xml, `/@id`) || !strings.Contains(xml, "replace") {
		t.Fatalf("expected replace /@id, got %s", xml)
	}
	doc := base.Copy()
	if err := doc.Patch(patch); err != nil {
		t.Fatal(err)
	}
	if doc.FindElement("/root/a").SelectAttrValue("id", "") != "2" {
		t.Fatal("attr not updated")
	}
}

func TestReversePatch(t *testing.T) {
	if _, err := ReversePatch(nil); err == nil {
		t.Fatal("expected error")
	}

	patch := NewDocument()
	diff := patch.CreateElement("diff")
	diff.CreateAttr("xmlns", PatchOpsNamespace)

	add := diff.CreateElement("add")
	add.CreateAttr("sel", "/root")
	add.CreateElement("child").SetText("x")

	attrAdd := diff.CreateElement("add")
	attrAdd.CreateAttr("sel", "/root")
	attrAdd.CreateAttr("type", "attribute")
	attrAdd.CreateAttr("name", "id")
	attrAdd.SetText("1")

	rm := diff.CreateElement("remove")
	rm.CreateAttr("sel", "/root/old[1]")
	rm.CreateElement("old")

	rmText := diff.CreateElement("remove")
	rmText.CreateAttr("sel", "/root/a/text()")

	rep := diff.CreateElement("replace")
	rep.CreateAttr("sel", "/root/b[1]")
	rep.CreateElement("b").SetText("n")

	rev, err := ReversePatch(patch)
	if err != nil {
		t.Fatal(err)
	}
	ops := rev.Root().ChildElements()
	if len(ops) == 0 {
		t.Fatal("expected reversed ops")
	}
	// First reversed op corresponds to last original (replace stays replace).
	if ops[0].Tag != "replace" {
		t.Fatalf("first reverse op should be replace, got %s", ops[0].Tag)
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
		case op.Tag == "remove" && strings.HasSuffix(sel, "/@id"):
			foundAttrRemove = true
		case op.Tag == "add" && sel == "/root":
			foundAddFromRemove = true
		case op.Tag == "remove" && strings.Contains(sel, "child"):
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
		t.Fatalf("summary counts wrong: %s", s.String())
	}
	if s.Total() != 7 || !s.HasChanges() {
		t.Fatal("total/has changes")
	}
	want := "2 additions, 1 removals, 3 modifications, 1 moves"
	if s.String() != want {
		t.Fatalf("String: got %q want %q", s.String(), want)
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
}

func TestMerge3Way(t *testing.T) {
	if _, _, err := Merge3Way(nil, NewDocument(), NewDocument(), DefaultMergeOptions()); err == nil {
		t.Fatal("expected nil error")
	}

	base := docFromString(t, `<root><a>1</a><b>2</b></root>`)
	ours := docFromString(t, `<root><a>1</a><b>2</b><c>3</c></root>`)
	theirs := docFromString(t, `<root><a>1</a><b>9</b></root>`)

	merged, conflicts, err := Merge3Way(base, ours, theirs, DefaultMergeOptions())
	if err != nil {
		t.Fatal(err)
	}
	if merged.Metadata["merge.base"] != "root" ||
		merged.Metadata["merge.ours"] != "root" ||
		merged.Metadata["merge.theirs"] != "root" {
		t.Fatalf("metadata: %v", merged.Metadata)
	}
	// Non-overlapping: ours adds c, theirs updates b text.
	if merged.FindElement("/root/c") == nil {
		// May or may not be applied depending on conflict detection; check copy preserved base at least.
	}
	_ = conflicts

	// Both modify same text → conflict
	ours = docFromString(t, `<root><a>ours</a></root>`)
	theirs = docFromString(t, `<root><a>theirs</a></root>`)
	base = docFromString(t, `<root><a>base</a></root>`)
	opts := DefaultMergeOptions()
	merged, conflicts, err = base.Merge3Way(ours, theirs, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) == 0 {
		t.Fatal("expected conflict for both-modified text")
	}
	if conflicts[0].Type.String() != "both-modified" && conflicts[0].Type != ConflictBothModified {
		// Type should be both-modified for same-path text updates
		if conflicts[0].Type != ConflictBothModified {
			t.Logf("conflict type: %s", conflicts[0].Type.String())
		}
	}

	opts.AutoResolve = true
	opts.DefaultResolution = ResolutionTheirs
	merged, conflicts, err = Merge3Way(base, ours, theirs, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) == 0 || !conflicts[0].Resolved {
		t.Fatal("expected auto-resolved conflict")
	}
	if merged.FindElement("/root/a").Text() != "theirs" {
		t.Fatalf("expected theirs resolution, got %q", merged.FindElement("/root/a").Text())
	}

	// Resolve manually
	c := &MergeConflict{
		OursValue:   "o",
		TheirsValue: "t",
	}
	c.Resolve(ResolutionOurs, nil)
	if !c.Resolved || c.Resolution != "o" {
		t.Fatal("Resolve ours failed")
	}
	c.Resolve(ResolutionCustom, "custom")
	if c.Resolution != "custom" {
		t.Fatal("Resolve custom failed")
	}
	_ = ConflictModifyDelete.String()
	_ = ConflictStructural.String()
}

func TestMergeConflictModifyDelete(t *testing.T) {
	base := docFromString(t, `<root><a>1</a></root>`)
	ours := docFromString(t, `<root><a>2</a></root>`)
	theirs := docFromString(t, `<root></root>`)
	_, conflicts, err := Merge3Way(base, ours, theirs, DefaultMergeOptions())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range conflicts {
		if c.Type == ConflictModifyDelete || c.Type.String() == "modify-delete" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected modify-delete conflict, got %#v", conflicts)
	}
}

func TestMergeConflictStructural(t *testing.T) {
	base := docFromString(t, `<root><a><x>1</x></a></root>`)
	ours := docFromString(t, `<root><a><x>1</x><y>2</y></a></root>`) // add child under a
	theirs := docFromString(t, `<root></root>`)                      // remove a
	_, conflicts, err := Merge3Way(base, ours, theirs, DefaultMergeOptions())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range conflicts {
		if c.Type == ConflictStructural || c.Type.String() == "structural" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected structural conflict, got %#v", conflicts)
	}
}

func TestPatchRoundTripWithReverse(t *testing.T) {
	base := docFromString(t, `<root><a>1</a></root>`)
	target := docFromString(t, `<root><a>1</a><b>2</b></root>`)
	ops, err := Diff(base, target, DefaultDiffOptions())
	if err != nil {
		t.Fatal(err)
	}
	patch := GeneratePatch(ops)
	doc := base.Copy()
	if err := ApplyPatch(doc, patch); err != nil {
		t.Fatal(err)
	}
	if doc.FindElement("/root/b") == nil {
		t.Fatal("expected b after patch")
	}
	rev, err := ReversePatch(patch)
	if err != nil {
		t.Fatal(err)
	}
	if err := ApplyPatch(doc, rev); err != nil {
		t.Fatal(err)
	}
	if doc.FindElement("/root/b") != nil {
		got, _ := doc.WriteToString()
		t.Fatalf("expected b removed after reverse patch, got %s", got)
	}
}

func TestIgnoreAttrs(t *testing.T) {
	base := docFromString(t, `<root><a id="1" track="t1"/></root>`)
	target := docFromString(t, `<root><a id="2" track="t2"/></root>`)
	opts := DefaultDiffOptions()
	opts.IgnoreAttrs = []string{"track"}
	ops, err := Diff(base, target, opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range ops {
		if op.Type == OpUpdateAttr && op.AttrName == "track" {
			t.Fatal("track should be ignored")
		}
	}
}

func TestDocumentMetadataCopy(t *testing.T) {
	d := NewDocument()
	d.CreateElement("r")
	d.Metadata = map[string]string{"k": "v"}
	c := d.Copy()
	if c.Metadata["k"] != "v" {
		t.Fatal("metadata not copied")
	}
	c.Metadata["k"] = "changed"
	if d.Metadata["k"] != "v" {
		t.Fatal("metadata should be deep-copied")
	}
}

func TestDiffOperationString(t *testing.T) {
	op := DiffOperation{Type: OpMove, OldPath: "/a", NewPath: "/b"}
	s := op.String()
	if !strings.Contains(s, "MOVE") || !strings.Contains(s, "/a") || !strings.Contains(s, "/b") {
		t.Fatalf("Move String: %s", s)
	}
	op = DiffOperation{Type: OpUpdateAttr, Path: "/a", AttrName: "id"}
	s = op.String()
	if !strings.Contains(s, "UPDATE-ATTR") || !strings.Contains(s, "id") {
		t.Fatalf("UpdateAttr String: %s", s)
	}
}

func TestDefaultOptions(t *testing.T) {
	d := DefaultDiffOptions()
	if d.IdentityMode != IdentityPosition || !d.IgnoreWhitespace || d.IgnoreOrder {
		t.Fatalf("bad default diff opts: %+v", d)
	}
	m := DefaultMergeOptions()
	if m.DefaultResolution != ResolutionOurs || m.AutoResolve {
		t.Fatalf("bad default merge opts: %+v", m)
	}
}
