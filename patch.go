// Copyright 2015-2019 Brett Vickers.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package etree

import (
	"fmt"
	"strings"
)

const patchOpsNS = "urn:ietf:params:xml:ns:patch-ops"

// GeneratePatch builds an XML patch document from a list of diff operations.
// The root element is <diff xmlns="urn:ietf:params:xml:ns:patch-ops">.
func GeneratePatch(ops []DiffOperation) *Document {
	doc := NewDocument()
	diff := NewElement("diff")
	diff.CreateAttr("xmlns", patchOpsNS)
	doc.SetRoot(diff)

	for _, op := range ops {
		switch op.Type {
		case OpAdd:
			add := diff.CreateElement("add")
			add.CreateAttr("sel", op.Path)
			if el, ok := op.NewValue.(*Element); ok && el != nil {
				add.AddChild(el.Copy())
			}
		case OpRemove:
			sel := op.Path
			rem := diff.CreateElement("remove")
			rem.CreateAttr("sel", sel)
		case OpReplace:
			rep := diff.CreateElement("replace")
			rep.CreateAttr("sel", op.Path)
			if el, ok := op.NewValue.(*Element); ok && el != nil {
				rep.AddChild(el.Copy())
			}
		case OpMove:
			// XML patch-ops has no move primitive. OpMove is retained in
			// DiffOperation for DiffSummary; GeneratePatch skips it so that
			// subsequent content ops still target the original element path.
		case OpUpdateAttr:
			if op.NewValue == nil {
				rem := diff.CreateElement("remove")
				rem.CreateAttr("sel", op.Path+"/@"+op.AttrName)
				continue
			}
			val, _ := op.NewValue.(string)
			if op.OldValue == nil {
				add := diff.CreateElement("add")
				add.CreateAttr("sel", op.Path)
				add.CreateAttr("type", "attribute")
				add.CreateAttr("name", op.AttrName)
				add.SetText(val)
			} else {
				rep := diff.CreateElement("replace")
				rep.CreateAttr("sel", op.Path+"/@"+op.AttrName)
				rep.SetText(val)
			}
		case OpUpdateText:
			rep := diff.CreateElement("replace")
			rep.CreateAttr("sel", op.Path+"/text()")
			if op.NewValue != nil {
				rep.SetText(fmt.Sprint(op.NewValue))
			}
		}
	}
	return doc
}

func parentPathOf(path string) string {
	path = strings.TrimSuffix(path, "/")
	if path == "" || path == "/" {
		return "/"
	}
	i := strings.LastIndex(path, "/")
	if i <= 0 {
		return "/"
	}
	return path[:i]
}

// ApplyPatch applies an XML patch document to doc.
func ApplyPatch(doc, patch *Document) error {
	if doc == nil || patch == nil {
		return ErrNilDocument
	}
	root := patch.Root()
	if root == nil {
		return nil
	}
	for _, op := range root.ChildElements() {
		if err := applyPatchOp(doc, op); err != nil {
			return err
		}
	}
	return nil
}

// Patch applies an XML patch document to the receiver.
func (d *Document) Patch(patch *Document) error {
	return ApplyPatch(d, patch)
}

func applyPatchOp(doc *Document, op *Element) error {
	sel := op.SelectAttrValue("sel", "")
	switch op.Tag {
	case "add":
		return applyAdd(doc, op, sel)
	case "remove":
		return applyRemove(doc, sel)
	case "replace":
		return applyReplace(doc, op, sel)
	default:
		return fmt.Errorf("etree: unknown patch operation %q", op.FullTag())
	}
}

func applyAdd(doc *Document, op *Element, sel string) error {
	if op.SelectAttrValue("type", "") == "attribute" {
		name := op.SelectAttrValue("name", "")
		el, err := selectElement(doc, sel)
		if err != nil {
			return err
		}
		if el == nil {
			return fmt.Errorf("etree: patch add attribute: element not found: %s", sel)
		}
		el.CreateAttr(name, op.Text())
		return nil
	}
	el, err := selectElement(doc, sel)
	if err != nil {
		return err
	}
	if el == nil {
		// Adding a document root when sel is "/".
		if sel == "/" || sel == "" {
			for _, child := range op.ChildElements() {
				doc.SetRoot(child.Copy())
				break
			}
			return nil
		}
		return fmt.Errorf("etree: patch add: element not found: %s", sel)
	}
	for _, child := range op.ChildElements() {
		el.AddChild(child.Copy())
	}
	return nil
}

func applyRemove(doc *Document, sel string) error {
	if strings.HasSuffix(sel, "/text()") {
		path := strings.TrimSuffix(sel, "/text()")
		el, err := selectElement(doc, path)
		if err != nil {
			return err
		}
		if el == nil {
			return fmt.Errorf("etree: patch remove text: element not found: %s", path)
		}
		el.SetText("")
		return nil
	}
	if attrPath, attrName, ok := splitAttrSel(sel); ok {
		el, err := selectElement(doc, attrPath)
		if err != nil {
			return err
		}
		if el == nil {
			return fmt.Errorf("etree: patch remove attribute: element not found: %s", attrPath)
		}
		el.RemoveAttr(attrName)
		return nil
	}
	el, err := selectElement(doc, sel)
	if err != nil {
		return err
	}
	if el == nil {
		return fmt.Errorf("etree: patch remove: element not found: %s", sel)
	}
	if el.Parent() != nil {
		el.Parent().RemoveChild(el)
	} else if doc.Root() == el {
		doc.RemoveChild(el)
	}
	return nil
}

func applyReplace(doc *Document, op *Element, sel string) error {
	if strings.HasSuffix(sel, "/text()") {
		path := strings.TrimSuffix(sel, "/text()")
		el, err := selectElement(doc, path)
		if err != nil {
			return err
		}
		if el == nil {
			return fmt.Errorf("etree: patch replace text: element not found: %s", path)
		}
		el.SetText(op.Text())
		return nil
	}
	if attrPath, attrName, ok := splitAttrSel(sel); ok {
		el, err := selectElement(doc, attrPath)
		if err != nil {
			return err
		}
		if el == nil {
			return fmt.Errorf("etree: patch replace attribute: element not found: %s", attrPath)
		}
		el.CreateAttr(attrName, op.Text())
		return nil
	}
	el, err := selectElement(doc, sel)
	if err != nil {
		return err
	}
	if el == nil {
		return fmt.Errorf("etree: patch replace: element not found: %s", sel)
	}
	parent := el.Parent()
	if parent == nil {
		children := op.ChildElements()
		if len(children) == 0 {
			return fmt.Errorf("etree: patch replace: no replacement element")
		}
		doc.SetRoot(children[0].Copy())
		return nil
	}
	idx := el.Index()
	parent.RemoveChild(el)
	children := op.ChildElements()
	if len(children) == 0 {
		return nil
	}
	parent.InsertChildAt(idx, children[0].Copy())
	return nil
}

func splitAttrSel(sel string) (path, attr string, ok bool) {
	i := strings.LastIndex(sel, "/@")
	if i < 0 {
		return "", "", false
	}
	return sel[:i], sel[i+2:], true
}

func selectElement(doc *Document, sel string) (*Element, error) {
	sel = strings.TrimSpace(sel)
	if sel == "" || sel == "/" || sel == "." {
		return doc.Root(), nil
	}
	// etree paths use [n] filters; ensure leading slash paths start from root.
	el := doc.FindElement(sel)
	if el != nil {
		return el, nil
	}
	// Try without redundant [1] on the first segment for single-root docs.
	alt := stripFirstPositional(sel)
	if alt != sel {
		return doc.FindElement(alt), nil
	}
	return nil, nil
}

func stripFirstPositional(sel string) string {
	if !strings.HasPrefix(sel, "/") {
		return sel
	}
	rest := sel[1:]
	i := strings.Index(rest, "/")
	var first, tail string
	if i < 0 {
		first, tail = rest, ""
	} else {
		first, tail = rest[:i], rest[i:]
	}
	if strings.HasSuffix(first, "[1]") {
		first = strings.TrimSuffix(first, "[1]")
		if tail == "" {
			return "/" + first
		}
		return "/" + first + tail
	}
	return sel
}

// ReversePatch returns a patch that undoes patch.
func ReversePatch(patch *Document) (*Document, error) {
	if patch == nil {
		return nil, ErrNilDocument
	}
	out := NewDocument()
	diff := NewElement("diff")
	diff.CreateAttr("xmlns", patchOpsNS)
	out.SetRoot(diff)

	root := patch.Root()
	if root == nil {
		return out, nil
	}
	ops := root.ChildElements()
	for i := len(ops) - 1; i >= 0; i-- {
		rev := reversePatchOp(ops[i])
		if rev != nil {
			diff.AddChild(rev)
		}
	}
	return out, nil
}

func reversePatchOp(op *Element) *Element {
	sel := op.SelectAttrValue("sel", "")
	switch op.Tag {
	case "add":
		if op.SelectAttrValue("type", "") == "attribute" {
			name := op.SelectAttrValue("name", "")
			rem := NewElement("remove")
			rem.CreateAttr("sel", sel+"/@"+name)
			return rem
		}
		rem := NewElement("remove")
		// Prefer removing the added child path when a single child is present.
		children := op.ChildElements()
		if len(children) == 1 {
			rem.CreateAttr("sel", joinChildSel(sel, children[0]))
		} else {
			rem.CreateAttr("sel", sel)
		}
		return rem
	case "remove":
		if strings.HasSuffix(sel, "/text()") {
			rep := NewElement("replace")
			rep.CreateAttr("sel", sel)
			rep.SetText(op.Text())
			return rep
		}
		add := NewElement("add")
		if attrPath, attrName, ok := splitAttrSel(sel); ok {
			add.CreateAttr("sel", attrPath)
			add.CreateAttr("type", "attribute")
			add.CreateAttr("name", attrName)
			add.SetText(op.Text())
			return add
		}
		add.CreateAttr("sel", parentPathOf(sel))
		for _, c := range op.ChildElements() {
			add.AddChild(c.Copy())
		}
		return add
	case "replace":
		rep := NewElement("replace")
		rep.CreateAttr("sel", sel)
		rep.SetText(op.Text())
		for _, c := range op.ChildElements() {
			rep.AddChild(c.Copy())
		}
		// Copy attributes other than sel if needed — keep content as-is.
		return rep
	default:
		return op.Copy()
	}
}

func joinChildSel(parentSel string, child *Element) string {
	if parentSel == "/" || parentSel == "" {
		return "/" + child.FullTag() + "[1]"
	}
	return parentSel + "/" + child.FullTag() + "[1]"
}
