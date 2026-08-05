// Copyright 2015-2019 Brett Vickers.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package etree

import (
	"fmt"
	"strings"
)

// PatchNS is the XML namespace URI for IETF XML patch operations.
const PatchNS = "urn:ietf:params:xml:ns:patch-ops"

// GeneratePatch converts a list of diff operations into an XML patch document
// with root element <diff xmlns="urn:ietf:params:xml:ns:patch-ops">.
func GeneratePatch(ops []DiffOperation) *Document {
	doc := NewDocument()
	diff := doc.CreateElement("diff")
	diff.CreateAttr("xmlns", PatchNS)

	for _, op := range ops {
		switch op.Type {
		case OpAdd:
			add := diff.CreateElement("add")
			add.CreateAttr("sel", op.Path)
			if elem, ok := op.NewValue.(*Element); ok && elem != nil {
				add.AddChild(elem.Copy())
			}

		case OpRemove:
			rem := diff.CreateElement("remove")
			sel := op.Path
			if isTextPath(sel) {
				// already has /text()
			} else if _, ok := op.OldValue.(string); ok {
				sel = sel + "/text()"
			}
			rem.CreateAttr("sel", sel)
			if elem, ok := op.OldValue.(*Element); ok && elem != nil {
				rem.AddChild(elem.Copy())
			} else if s, ok := op.OldValue.(string); ok {
				rem.SetText(s)
			}

		case OpReplace:
			rep := diff.CreateElement("replace")
			rep.CreateAttr("sel", op.Path)
			if elem, ok := op.NewValue.(*Element); ok && elem != nil {
				rep.AddChild(elem.Copy())
			} else if s, ok := op.NewValue.(string); ok {
				rep.SetText(s)
			}

		case OpUpdateAttr:
			if op.OldValue == nil {
				// New attribute → <add sel="path" type="attribute" name="attr">value</add>
				add := diff.CreateElement("add")
				add.CreateAttr("sel", op.Path)
				add.CreateAttr("type", "attribute")
				add.CreateAttr("name", op.AttrName)
				if op.NewValue != nil {
					add.SetText(fmt.Sprint(op.NewValue))
				}
			} else if op.NewValue == nil {
				// Attribute removed → <remove sel="path/@attr"/>
				rem := diff.CreateElement("remove")
				rem.CreateAttr("sel", op.Path+"/@"+op.AttrName)
				if s, ok := op.OldValue.(string); ok {
					rem.SetText(s)
				}
			} else {
				// Existing attribute updated → <replace sel="path/@attr">value</replace>
				rep := diff.CreateElement("replace")
				rep.CreateAttr("sel", op.Path+"/@"+op.AttrName)
				rep.SetText(fmt.Sprint(op.NewValue))
			}

		case OpUpdateText:
			rep := diff.CreateElement("replace")
			sel := op.Path
			if !isTextPath(sel) {
				sel = sel + "/text()"
			}
			rep.CreateAttr("sel", sel)
			if op.NewValue != nil {
				rep.SetText(fmt.Sprint(op.NewValue))
			}

		case OpMove:
			// Represent moves as remove + add for patch compatibility.
			if op.OldValue != nil {
				if elem, ok := op.OldValue.(*Element); ok && elem != nil {
					rem := diff.CreateElement("remove")
					rem.CreateAttr("sel", op.OldPath)
					rem.AddChild(elem.Copy())
					add := diff.CreateElement("add")
					parent := parentSel(op.NewPath)
					add.CreateAttr("sel", parent)
					add.AddChild(elem.Copy())
				}
			}
		}
	}
	return doc
}

// ApplyPatch applies an IETF XML patch document to doc. Returns an error if
// either document is nil.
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

// Patch applies the given patch document to this document.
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
		return fmt.Errorf("etree: unknown patch operation %q", op.Tag)
	}
}

func applyAdd(doc *Document, op *Element, sel string) error {
	if op.SelectAttrValue("type", "") == "attribute" {
		name := op.SelectAttrValue("name", "")
		elem := findBySel(doc, sel)
		if elem == nil {
			return fmt.Errorf("etree: patch add attribute: element not found: %s", sel)
		}
		elem.CreateAttr(name, op.Text())
		return nil
	}

	// Element (or text) children appended under sel.
	parent := findBySel(doc, sel)
	if parent == nil {
		// Adding a new root when sel is "/" and document has no root.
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
		parent.AddChild(child.Copy())
	}
	if len(op.ChildElements()) == 0 && op.Text() != "" {
		parent.SetText(parent.Text() + op.Text())
	}
	return nil
}

func applyRemove(doc *Document, sel string) error {
	if attrPath, attrName, ok := splitAttrSel(sel); ok {
		elem := findBySel(doc, attrPath)
		if elem == nil {
			return fmt.Errorf("etree: patch remove attribute: element not found: %s", attrPath)
		}
		elem.RemoveAttr(attrName)
		return nil
	}
	if textPath, ok := splitTextSel(sel); ok {
		elem := findBySel(doc, textPath)
		if elem == nil {
			return fmt.Errorf("etree: patch remove text: element not found: %s", textPath)
		}
		elem.SetText("")
		return nil
	}
	elem := findBySel(doc, sel)
	if elem == nil {
		return fmt.Errorf("etree: patch remove: element not found: %s", sel)
	}
	if elem.Parent() != nil {
		elem.Parent().RemoveChild(elem)
	} else if doc.Root() == elem {
		doc.SetRoot(NewElement(""))
		// Clear fake root — remove empty placeholder.
		if r := doc.Root(); r != nil && r.Tag == "" {
			doc.RemoveChild(r)
		}
	}
	return nil
}

func applyReplace(doc *Document, op *Element, sel string) error {
	if attrPath, attrName, ok := splitAttrSel(sel); ok {
		elem := findBySel(doc, attrPath)
		if elem == nil {
			return fmt.Errorf("etree: patch replace attribute: element not found: %s", attrPath)
		}
		elem.CreateAttr(attrName, op.Text())
		return nil
	}
	if textPath, ok := splitTextSel(sel); ok {
		elem := findBySel(doc, textPath)
		if elem == nil {
			return fmt.Errorf("etree: patch replace text: element not found: %s", textPath)
		}
		elem.SetText(op.Text())
		return nil
	}
	elem := findBySel(doc, sel)
	if elem == nil {
		return fmt.Errorf("etree: patch replace: element not found: %s", sel)
	}
	children := op.ChildElements()
	if len(children) == 0 {
		elem.SetText(op.Text())
		return nil
	}
	replacement := children[0].Copy()
	parent := elem.Parent()
	if parent == nil {
		doc.SetRoot(replacement)
		return nil
	}
	idx := elem.Index()
	parent.RemoveChild(elem)
	parent.InsertChildAt(idx, replacement)
	return nil
}

// ReversePatch returns a new patch document that inverts the operations in
// patch. Operations are emitted in reverse order. Returns an error if patch
// is nil.
//
// Inversions:
//   - <add> → <remove> (attribute adds become <remove sel="path/@attr"/>)
//   - <remove> → <add> (text removals with sel ending /text() become <replace>)
//   - <replace> → <replace>
func ReversePatch(patch *Document) (*Document, error) {
	if patch == nil {
		return nil, ErrNilDocument
	}
	out := NewDocument()
	diff := out.CreateElement("diff")
	diff.CreateAttr("xmlns", PatchNS)

	root := patch.Root()
	if root == nil {
		return out, nil
	}

	ops := root.ChildElements()
	for i := len(ops) - 1; i >= 0; i-- {
		op := ops[i]
		sel := op.SelectAttrValue("sel", "")
		switch op.Tag {
		case "add":
			if op.SelectAttrValue("type", "") == "attribute" {
				rem := diff.CreateElement("remove")
				name := op.SelectAttrValue("name", "")
				rem.CreateAttr("sel", sel+"/@"+name)
			} else {
				rem := diff.CreateElement("remove")
				// Point remove at the added child when possible.
				remSel := sel
				if kids := op.ChildElements(); len(kids) > 0 {
					child := kids[0]
					if sel == "/" || sel == "" {
						remSel = "/" + child.FullTag() + "[1]"
					} else {
						remSel = sel + "/" + child.FullTag() + "[1]"
					}
				}
				rem.CreateAttr("sel", remSel)
				for _, c := range op.ChildElements() {
					rem.AddChild(c.Copy())
				}
			}

		case "remove":
			if isTextPath(sel) {
				rep := diff.CreateElement("replace")
				rep.CreateAttr("sel", sel)
				rep.SetText(op.Text())
				for _, c := range op.ChildElements() {
					rep.AddChild(c.Copy())
				}
			} else if _, _, isAttr := splitAttrSel(sel); isAttr {
				// Attribute remove → attribute add
				attrPath, attrName, _ := splitAttrSel(sel)
				add := diff.CreateElement("add")
				add.CreateAttr("sel", attrPath)
				add.CreateAttr("type", "attribute")
				add.CreateAttr("name", attrName)
				add.SetText(op.Text())
			} else {
				add := diff.CreateElement("add")
				add.CreateAttr("sel", parentSel(sel))
				for _, c := range op.ChildElements() {
					add.AddChild(c.Copy())
				}
				if len(op.ChildElements()) == 0 && op.Text() != "" {
					add.SetText(op.Text())
				}
			}

		case "replace":
			rep := diff.CreateElement("replace")
			rep.CreateAttr("sel", sel)
			for _, c := range op.ChildElements() {
				rep.AddChild(c.Copy())
			}
			if len(op.ChildElements()) == 0 {
				rep.SetText(op.Text())
			}

		default:
			// Preserve unknown ops as-is (still reverse order).
			diff.AddChild(op.Copy())
		}
	}
	return out, nil
}

func findBySel(doc *Document, sel string) *Element {
	if doc == nil {
		return nil
	}
	sel = strings.TrimSpace(sel)
	if sel == "" || sel == "/" || sel == "." {
		return doc.Root()
	}
	// Prefer document-absolute search from the document element.
	if strings.HasPrefix(sel, "/") {
		if e := doc.FindElement(sel); e != nil {
			return e
		}
		// Try from root with relative path.
		if r := doc.Root(); r != nil {
			rel := "." + sel
			// If sel is /root[1]/..., FindElement from doc should work;
			// also try without the leading root tag when rooted at r.
			if e := r.FindElement(sel); e != nil {
				return e
			}
			_ = rel
		}
		return nil
	}
	if r := doc.Root(); r != nil {
		return r.FindElement(sel)
	}
	return nil
}

func isTextPath(sel string) bool {
	return strings.HasSuffix(sel, "/text()")
}

func splitTextSel(sel string) (string, bool) {
	if !isTextPath(sel) {
		return "", false
	}
	return strings.TrimSuffix(sel, "/text()"), true
}

func splitAttrSel(sel string) (elemPath, attrName string, ok bool) {
	idx := strings.LastIndex(sel, "/@")
	if idx < 0 {
		return "", "", false
	}
	return sel[:idx], sel[idx+2:], true
}

func parentSel(sel string) string {
	if sel == "" || sel == "/" {
		return "/"
	}
	if p, _, ok := splitAttrSel(sel); ok {
		return p
	}
	if p, ok := splitTextSel(sel); ok {
		return p
	}
	idx := strings.LastIndex(sel, "/")
	if idx <= 0 {
		return "/"
	}
	return sel[:idx]
}
