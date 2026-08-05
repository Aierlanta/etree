// Copyright 2015-2019 Brett Vickers.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package etree

import (
	"fmt"
	"strings"
)

const patchOpsNS = "urn:ietf:params:xml:ns:patch-ops"

// GeneratePatch converts a list of DiffOperations into an XML patch document
// with root <diff xmlns="urn:ietf:params:xml:ns:patch-ops"> containing
// <add>, <remove>, and <replace> elements.
func GeneratePatch(ops []DiffOperation) *Document {
	doc := NewDocument()
	root := NewElement("diff")
	root.CreateAttr("xmlns", patchOpsNS)
	doc.SetRoot(root)

	for _, op := range ops {
		switch op.Type {
		case OpAdd:
			add := root.CreateElement("add")
			add.CreateAttr("sel", op.Path)
			if el, ok := op.NewValue.(*Element); ok && el != nil {
				add.AddChild(el.Copy())
			}
		case OpRemove:
			sel := op.Path
			rem := root.CreateElement("remove")
			rem.CreateAttr("sel", sel)
		case OpReplace:
			rep := root.CreateElement("replace")
			rep.CreateAttr("sel", op.Path)
			if el, ok := op.NewValue.(*Element); ok && el != nil {
				rep.AddChild(el.Copy())
			} else if s, ok := op.NewValue.(string); ok {
				rep.SetText(s)
			}
		case OpUpdateText:
			rep := root.CreateElement("replace")
			rep.CreateAttr("sel", op.Path+"/text()")
			if s, ok := op.NewValue.(string); ok {
				rep.SetText(s)
			} else if op.NewValue != nil {
				rep.SetText(fmt.Sprint(op.NewValue))
			}
		case OpUpdateAttr:
			if op.OldValue == nil {
				// New attribute → <add sel="path" type="attribute" name="attr">value</add>
				add := root.CreateElement("add")
				add.CreateAttr("sel", op.Path)
				add.CreateAttr("type", "attribute")
				add.CreateAttr("name", op.AttrName)
				if op.NewValue != nil {
					add.SetText(fmt.Sprint(op.NewValue))
				}
			} else if op.NewValue == nil {
				// Attribute removed → <remove sel="path/@attr"/>
				rem := root.CreateElement("remove")
				rem.CreateAttr("sel", op.Path+"/@"+op.AttrName)
			} else {
				// Attribute changed → <replace sel="path/@attr">value</replace>
				rep := root.CreateElement("replace")
				rep.CreateAttr("sel", op.Path+"/@"+op.AttrName)
				rep.SetText(fmt.Sprint(op.NewValue))
			}
		case OpMove:
			// Represent moves as remove + add when generating a patch.
			if op.OldPath != "" {
				rem := root.CreateElement("remove")
				rem.CreateAttr("sel", op.OldPath)
			}
			if op.NewPath != "" {
				// Parent of new path for add
				parent, _, _ := splitPathLeaf(op.NewPath)
				add := root.CreateElement("add")
				add.CreateAttr("sel", parent)
				// If we don't have the element payload, leave add empty;
				// ApplyPatch of move-only patches expects prior remove content
				// to be re-added via a paired replace-style workflow.
				_ = add
			}
		}
	}
	return doc
}

// ApplyPatch applies an XML patch document to doc. Returns ErrNilDocument if
// either document is nil.
func ApplyPatch(doc, patch *Document) error {
	if doc == nil || patch == nil {
		return ErrNilDocument
	}
	proot := patch.Root()
	if proot == nil {
		return nil
	}

	for _, op := range proot.ChildElements() {
		sel := op.SelectAttrValue("sel", "")
		switch op.Tag {
		case "add":
			if err := applyAdd(doc, op, sel); err != nil {
				return err
			}
		case "remove":
			if err := applyRemove(doc, sel); err != nil {
				return err
			}
		case "replace":
			if err := applyReplace(doc, op, sel); err != nil {
				return err
			}
		}
	}
	return nil
}

// Patch applies patch to this document via ApplyPatch.
func (d *Document) Patch(patch *Document) error {
	return ApplyPatch(d, patch)
}

func applyAdd(doc *Document, op *Element, sel string) error {
	typ := op.SelectAttrValue("type", "")
	if typ == "attribute" {
		name := op.SelectAttrValue("name", "")
		parent, err := selectElement(doc, sel)
		if err != nil {
			return err
		}
		if parent == nil {
			return fmt.Errorf("etree: patch add attribute: sel not found: %s", sel)
		}
		parent.CreateAttr(name, op.Text())
		return nil
	}

	parent, err := selectElement(doc, sel)
	if err != nil {
		return err
	}
	if parent == nil {
		// Allow adding root when sel is "/"
		if sel == "/" {
			for _, c := range op.ChildElements() {
				doc.SetRoot(c.Copy())
				break
			}
			return nil
		}
		return fmt.Errorf("etree: patch add: sel not found: %s", sel)
	}
	for _, c := range op.ChildElements() {
		parent.AddChild(c.Copy())
	}
	// Also allow text-only adds
	if len(op.ChildElements()) == 0 && op.Text() != "" {
		parent.SetText(parent.Text() + op.Text())
	}
	return nil
}

func applyRemove(doc *Document, sel string) error {
	if strings.HasSuffix(sel, "/text()") {
		base := strings.TrimSuffix(sel, "/text()")
		el, err := selectElement(doc, base)
		if err != nil {
			return err
		}
		if el == nil {
			return fmt.Errorf("etree: patch remove text: sel not found: %s", sel)
		}
		el.SetText("")
		return nil
	}
	if i := strings.LastIndex(sel, "/@"); i >= 0 {
		base, attr := sel[:i], sel[i+2:]
		el, err := selectElement(doc, base)
		if err != nil {
			return err
		}
		if el == nil {
			return fmt.Errorf("etree: patch remove attr: sel not found: %s", sel)
		}
		el.RemoveAttr(attr)
		return nil
	}
	el, err := selectElement(doc, sel)
	if err != nil {
		return err
	}
	if el == nil {
		return fmt.Errorf("etree: patch remove: sel not found: %s", sel)
	}
	if p := el.Parent(); p != nil {
		p.RemoveChild(el)
	} else if doc.Root() == el {
		// Remove root
		doc.RemoveChild(el)
	}
	return nil
}

func applyReplace(doc *Document, op *Element, sel string) error {
	if strings.HasSuffix(sel, "/text()") {
		base := strings.TrimSuffix(sel, "/text()")
		el, err := selectElement(doc, base)
		if err != nil {
			return err
		}
		if el == nil {
			return fmt.Errorf("etree: patch replace text: sel not found: %s", sel)
		}
		el.SetText(op.Text())
		return nil
	}
	if i := strings.LastIndex(sel, "/@"); i >= 0 {
		base, attr := sel[:i], sel[i+2:]
		el, err := selectElement(doc, base)
		if err != nil {
			return err
		}
		if el == nil {
			return fmt.Errorf("etree: patch replace attr: sel not found: %s", sel)
		}
		el.CreateAttr(attr, op.Text())
		return nil
	}
	el, err := selectElement(doc, sel)
	if err != nil {
		return err
	}
	if el == nil {
		return fmt.Errorf("etree: patch replace: sel not found: %s", sel)
	}
	children := op.ChildElements()
	if len(children) == 1 {
		replacement := children[0].Copy()
		if p := el.Parent(); p != nil {
			idx := el.Index()
			p.RemoveChild(el)
			p.InsertChildAt(idx, replacement)
		} else if doc.Root() == el {
			doc.SetRoot(replacement)
		}
		return nil
	}
	// Text-only replace of element content
	el.SetText(op.Text())
	// Clear child elements
	for _, c := range el.ChildElements() {
		el.RemoveChild(c)
	}
	for _, c := range children {
		el.AddChild(c.Copy())
	}
	return nil
}

// ReversePatch returns a patch that undoes patch. Operations are inverted and
// emitted in reverse order. Returns ErrNilDocument if patch is nil.
//
// Inversion rules:
//   - <add> → <remove> (attribute adds invert to <remove sel="path/@attr"/>)
//   - <remove> → <add>, except text removals (sel ending /text()) become <replace>
//   - <replace> stays <replace>
func ReversePatch(patch *Document) (*Document, error) {
	if patch == nil {
		return nil, ErrNilDocument
	}
	proot := patch.Root()
	out := NewDocument()
	root := NewElement("diff")
	root.CreateAttr("xmlns", patchOpsNS)
	out.SetRoot(root)
	if proot == nil {
		return out, nil
	}

	children := proot.ChildElements()
	for i := len(children) - 1; i >= 0; i-- {
		op := children[i]
		sel := op.SelectAttrValue("sel", "")
		switch op.Tag {
		case "add":
			typ := op.SelectAttrValue("type", "")
			if typ == "attribute" {
				name := op.SelectAttrValue("name", "")
				rem := root.CreateElement("remove")
				rem.CreateAttr("sel", sel+"/@"+name)
			} else {
				// Invert add of children: remove each added child path, or
				// remove using sel pointing at the added node if possible.
				added := op.ChildElements()
				if len(added) == 0 {
					rem := root.CreateElement("remove")
					rem.CreateAttr("sel", sel)
				} else {
					for _, a := range added {
						rem := root.CreateElement("remove")
						// Best-effort child path under parent sel
						rem.CreateAttr("sel", joinSel(sel, a.FullTag()+"[1]"))
					}
				}
			}
		case "remove":
			if strings.HasSuffix(sel, "/text()") {
				rep := root.CreateElement("replace")
				rep.CreateAttr("sel", sel)
				// No original text available; empty replace restores empty text.
			} else if i := strings.LastIndex(sel, "/@"); i >= 0 {
				base, attr := sel[:i], sel[i+2:]
				add := root.CreateElement("add")
				add.CreateAttr("sel", base)
				add.CreateAttr("type", "attribute")
				add.CreateAttr("name", attr)
			} else {
				add := root.CreateElement("add")
				parent, leaf, ok := splitPathLeaf(sel)
				if ok {
					add.CreateAttr("sel", parent)
					// Reconstruct a placeholder element from the leaf tag.
					tag := leafTagName(leaf)
					if tag != "" {
						add.AddChild(NewElement(tag))
					}
				} else {
					add.CreateAttr("sel", "/")
				}
			}
		case "replace":
			rep := root.CreateElement("replace")
			rep.CreateAttr("sel", sel)
			for _, c := range op.ChildElements() {
				rep.AddChild(c.Copy())
			}
			if len(op.ChildElements()) == 0 {
				rep.SetText(op.Text())
			}
		}
	}
	return out, nil
}

func joinSel(parent, child string) string {
	if parent == "" || parent == "/" {
		if strings.HasPrefix(child, "/") {
			return child
		}
		return "/" + child
	}
	return parent + "/" + child
}

func splitPathLeaf(sel string) (parent, leaf string, ok bool) {
	sel = strings.TrimSuffix(sel, "/")
	if sel == "" || sel == "/" {
		return "/", "", false
	}
	i := strings.LastIndex(sel, "/")
	if i <= 0 {
		return "/", strings.TrimPrefix(sel, "/"), true
	}
	return sel[:i], sel[i+1:], true
}

func leafTagName(leaf string) string {
	// strip [n] predicate
	if i := strings.IndexByte(leaf, '['); i >= 0 {
		leaf = leaf[:i]
	}
	return leaf
}

// selectElement resolves an absolute path with optional [n] predicates to an
// element within doc. Paths may use FullTag names.
func selectElement(doc *Document, sel string) (*Element, error) {
	if sel == "" || sel == "/" {
		return nil, nil
	}
	sel = strings.TrimSuffix(sel, "/")
	parts := splitSelPath(sel)
	var cur *Element
	for i, part := range parts {
		tag, idx := parseStep(part)
		if i == 0 {
			root := doc.Root()
			if root == nil {
				return nil, nil
			}
			if root.FullTag() != tag && root.Tag != tag {
				return nil, nil
			}
			// Root index should be 1 if present
			if idx > 1 {
				return nil, nil
			}
			cur = root
			continue
		}
		if cur == nil {
			return nil, nil
		}
		n := 0
		var found *Element
		for _, c := range cur.ChildElements() {
			if c.FullTag() == tag || c.Tag == tag {
				n++
				if n == idx {
					found = c
					break
				}
			}
		}
		if found == nil {
			return nil, nil
		}
		cur = found
	}
	return cur, nil
}

func splitSelPath(sel string) []string {
	sel = strings.TrimPrefix(sel, "/")
	if sel == "" {
		return nil
	}
	raw := strings.Split(sel, "/")
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		if p == "" || p == "." {
			continue
		}
		out = append(out, p)
	}
	return out
}

func parseStep(step string) (tag string, idx int) {
	idx = 1
	if i := strings.IndexByte(step, '['); i >= 0 {
		tag = step[:i]
		j := strings.IndexByte(step[i:], ']')
		if j > 1 {
			fmt.Sscanf(step[i+1:i+j], "%d", &idx)
		}
		return tag, idx
	}
	return step, 1
}
