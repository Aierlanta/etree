// Copyright 2015-2019 Brett Vickers.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package etree

import (
	"fmt"
	"strings"
)

// ConflictType classifies a three-way merge conflict.
type ConflictType int

const (
	// ConflictBothModified indicates both sides modified the same path with
	// the same operation types.
	ConflictBothModified ConflictType = iota
	// ConflictModifyDelete indicates one side modified text/attributes while
	// the other removed the element (or attribute/text).
	ConflictModifyDelete
	// ConflictStructural indicates one side removes an element while the other
	// performs structural add/remove under it.
	ConflictStructural
)

// String returns the conflict type name.
func (c ConflictType) String() string {
	switch c {
	case ConflictBothModified:
		return "both-modified"
	case ConflictModifyDelete:
		return "modify-delete"
	case ConflictStructural:
		return "structural"
	default:
		return fmt.Sprintf("conflict(%d)", int(c))
	}
}

// Resolution selects which side wins when resolving a merge conflict.
type Resolution int

const (
	// ResolutionOurs keeps the "ours" side value.
	ResolutionOurs Resolution = iota
	// ResolutionTheirs keeps the "theirs" side value.
	ResolutionTheirs
	// ResolutionCustom uses a caller-supplied custom value.
	ResolutionCustom
)

// MergeConflict describes a conflict discovered during Merge3Way.
type MergeConflict struct {
	Path        string
	BaseValue   interface{}
	OursValue   interface{}
	TheirsValue interface{}
	Resolution  interface{}
	Type        ConflictType
	Resolved    bool
}

// Resolve marks the conflict resolved and sets Resolution according to the
// chosen strategy. For ResolutionCustom, customValue is stored.
func (c *MergeConflict) Resolve(resolution Resolution, customValue interface{}) {
	c.Resolved = true
	switch resolution {
	case ResolutionOurs:
		c.Resolution = c.OursValue
	case ResolutionTheirs:
		c.Resolution = c.TheirsValue
	case ResolutionCustom:
		c.Resolution = customValue
	}
}

// MergeOptions configure Merge3Way behavior.
type MergeOptions struct {
	// DefaultResolution is used when AutoResolve is true.
	DefaultResolution Resolution
	// AutoResolve resolves conflicts using DefaultResolution, applies the
	// winning side's changes to the merged document, and returns conflicts
	// with Resolved=true.
	AutoResolve bool
}

// DefaultMergeOptions returns DefaultResolution=ResolutionOurs and
// AutoResolve=false.
func DefaultMergeOptions() MergeOptions {
	return MergeOptions{
		DefaultResolution: ResolutionOurs,
		AutoResolve:       false,
	}
}

// Merge3Way performs a three-way merge of ours and theirs against base.
// The returned document's Metadata is populated with "merge.base",
// "merge.ours", and "merge.theirs" set to each input's root element tag.
// Returns ErrNilDocument if any document is nil.
func Merge3Way(base, ours, theirs *Document, opts MergeOptions) (*Document, []MergeConflict, error) {
	if base == nil || ours == nil || theirs == nil {
		return nil, nil, ErrNilDocument
	}

	diffOpts := DefaultDiffOptions()
	oursOps, err := Diff(base, ours, diffOpts)
	if err != nil {
		return nil, nil, err
	}
	theirsOps, err := Diff(base, theirs, diffOpts)
	if err != nil {
		return nil, nil, err
	}

	conflicts := detectConflicts(oursOps, theirsOps)

	merged := base.Copy()
	if merged.Metadata == nil {
		merged.Metadata = make(map[string]string)
	}
	merged.Metadata["merge.base"] = rootTag(base)
	merged.Metadata["merge.ours"] = rootTag(ours)
	merged.Metadata["merge.theirs"] = rootTag(theirs)

	if opts.AutoResolve {
		for i := range conflicts {
			conflicts[i].Resolve(opts.DefaultResolution, nil)
		}
	}

	conflictIndex := make(map[string]*MergeConflict, len(conflicts))
	for i := range conflicts {
		conflictIndex[conflicts[i].Path] = &conflicts[i]
	}

	// Non-conflicting: apply both sides. Conflicting paths are applied from the
	// winning side only when resolved (including AutoResolve).
	oursFiltered, theirsFiltered := partitionOps(oursOps, theirsOps, conflictIndex)

	if err := applyOps(merged, oursFiltered); err != nil {
		return merged, conflicts, err
	}
	if err := applyOps(merged, theirsFiltered); err != nil {
		return merged, conflicts, err
	}

	for i := range conflicts {
		c := &conflicts[i]
		if !c.Resolved {
			continue
		}
		switch {
		case c.Resolution == c.OursValue:
			if err := applyDiffOp(merged, findOpForPath(oursOps, c.Path)); err != nil {
				return merged, conflicts, err
			}
		case c.Resolution == c.TheirsValue:
			if err := applyDiffOp(merged, findOpForPath(theirsOps, c.Path)); err != nil {
				return merged, conflicts, err
			}
		default:
			if err := applyResolvedCustom(merged, c); err != nil {
				return merged, conflicts, err
			}
		}
	}

	return merged, conflicts, nil
}

// Merge3Way merges ours and theirs against this document (the base).
func (d *Document) Merge3Way(ours, theirs *Document, opts MergeOptions) (*Document, []MergeConflict, error) {
	return Merge3Way(d, ours, theirs, opts)
}

func rootTag(d *Document) string {
	if d == nil {
		return ""
	}
	r := d.Root()
	if r == nil {
		return ""
	}
	return r.Tag
}

func opPath(op DiffOperation) string {
	if op.Type == OpMove {
		if op.OldPath != "" {
			return op.OldPath
		}
		return op.Path
	}
	return op.Path
}

func detectConflicts(ours, theirs []DiffOperation) []MergeConflict {
	oursByPath := indexOps(ours)
	theirsByPath := indexOps(theirs)
	var conflicts []MergeConflict

	seen := map[string]bool{}
	consider := func(path string) {
		if path == "" || seen[path] {
			return
		}
		oOps := oursByPath[path]
		tOps := theirsByPath[path]
		if len(oOps) == 0 || len(tOps) == 0 {
			return
		}
		seen[path] = true
		o, t := oOps[0], tOps[0]
		ctype := classifyConflict(o, t)
		conflicts = append(conflicts, MergeConflict{
			Path:        path,
			BaseValue:   firstValue(o.OldValue, t.OldValue),
			OursValue:   sideValue(o),
			TheirsValue: sideValue(t),
			Type:        ctype,
		})
	}

	for _, op := range ours {
		consider(opPath(op))
	}
	for _, op := range theirs {
		consider(opPath(op))
	}

	// Structural: removals vs descendant structural changes
	for _, op := range ours {
		if op.Type != OpRemove {
			continue
		}
		for _, top := range theirs {
			if isUnderPath(opPath(top), op.Path) && isStructuralOp(top) {
				p := op.Path
				if seen[p] {
					continue
				}
				seen[p] = true
				conflicts = append(conflicts, MergeConflict{
					Path:        p,
					BaseValue:   op.OldValue,
					OursValue:   sideValue(op),
					TheirsValue: sideValue(top),
					Type:        ConflictStructural,
				})
			}
		}
	}
	for _, op := range theirs {
		if op.Type != OpRemove {
			continue
		}
		for _, oop := range ours {
			if isUnderPath(opPath(oop), op.Path) && isStructuralOp(oop) {
				p := op.Path
				if seen[p] {
					continue
				}
				seen[p] = true
				conflicts = append(conflicts, MergeConflict{
					Path:        p,
					BaseValue:   op.OldValue,
					OursValue:   sideValue(oop),
					TheirsValue: sideValue(op),
					Type:        ConflictStructural,
				})
			}
		}
	}

	return conflicts
}

func classifyConflict(o, t DiffOperation) ConflictType {
	oMod := o.Type == OpUpdateText || o.Type == OpUpdateAttr
	tMod := t.Type == OpUpdateText || t.Type == OpUpdateAttr
	oRem := o.Type == OpRemove
	tRem := t.Type == OpRemove

	if (oMod && tRem) || (tMod && oRem) {
		return ConflictModifyDelete
	}
	if (oRem && isStructuralOp(t)) || (tRem && isStructuralOp(o)) {
		return ConflictStructural
	}
	if o.Type == t.Type {
		return ConflictBothModified
	}
	// Different op types on same path — treat as both-modified.
	return ConflictBothModified
}

func isStructuralOp(op DiffOperation) bool {
	return op.Type == OpAdd || op.Type == OpRemove || op.Type == OpReplace || op.Type == OpMove
}

func isUnderPath(child, parent string) bool {
	if child == "" || parent == "" || child == parent {
		return false
	}
	return strings.HasPrefix(child, parent+"/")
}

func indexOps(ops []DiffOperation) map[string][]DiffOperation {
	m := make(map[string][]DiffOperation)
	for _, op := range ops {
		p := opPath(op)
		m[p] = append(m[p], op)
	}
	return m
}

func sideValue(op DiffOperation) interface{} {
	if op.NewValue != nil {
		return op.NewValue
	}
	return op.OldValue
}

func firstValue(a, b interface{}) interface{} {
	if a != nil {
		return a
	}
	return b
}

func partitionOps(ours, theirs []DiffOperation, conflicts map[string]*MergeConflict) (oOut, tOut []DiffOperation) {
	conflictPath := func(path string) bool {
		if _, ok := conflicts[path]; ok {
			return true
		}
		for p := range conflicts {
			if isUnderPath(path, p) || isUnderPath(p, path) || path == p {
				return true
			}
		}
		return false
	}
	for _, op := range ours {
		if !conflictPath(opPath(op)) {
			oOut = append(oOut, op)
		}
	}
	for _, op := range theirs {
		if !conflictPath(opPath(op)) {
			tOut = append(tOut, op)
		}
	}
	return oOut, tOut
}

func findOpForPath(ops []DiffOperation, path string) DiffOperation {
	for _, op := range ops {
		if opPath(op) == path {
			return op
		}
	}
	return DiffOperation{}
}

func applyOps(doc *Document, ops []DiffOperation) error {
	for _, op := range ops {
		if err := applyDiffOp(doc, op); err != nil {
			return err
		}
	}
	return nil
}

func applyResolvedCustom(doc *Document, c *MergeConflict) error {
	if c.Resolution == nil {
		return nil
	}
	if el, ok := c.Resolution.(*Element); ok {
		target, err := selectElement(doc, c.Path)
		if err != nil || target == nil {
			return err
		}
		if p := target.Parent(); p != nil {
			idx := target.Index()
			p.RemoveChild(target)
			p.InsertChildAt(idx, el.Copy())
		}
	}
	return nil
}

func applyDiffOp(doc *Document, op DiffOperation) error {
	if op.Path == "" && op.OldPath == "" && op.Type != OpAdd {
		return nil
	}
	switch op.Type {
	case OpAdd:
		parent, err := selectElement(doc, op.Path)
		if err != nil {
			return err
		}
		if parent == nil && op.Path == "/" {
			if el, ok := op.NewValue.(*Element); ok {
				doc.SetRoot(el.Copy())
			}
			return nil
		}
		if parent == nil {
			return fmt.Errorf("etree: merge apply add: path not found: %s", op.Path)
		}
		if el, ok := op.NewValue.(*Element); ok {
			parent.AddChild(el.Copy())
		}
	case OpRemove:
		el, err := selectElement(doc, op.Path)
		if err != nil {
			return err
		}
		if el == nil {
			return nil
		}
		if p := el.Parent(); p != nil {
			p.RemoveChild(el)
		} else if doc.Root() == el {
			doc.RemoveChild(el)
		}
	case OpReplace:
		el, err := selectElement(doc, op.Path)
		if err != nil {
			return err
		}
		if el == nil {
			return fmt.Errorf("etree: merge apply replace: path not found: %s", op.Path)
		}
		if neu, ok := op.NewValue.(*Element); ok {
			if p := el.Parent(); p != nil {
				idx := el.Index()
				p.RemoveChild(el)
				p.InsertChildAt(idx, neu.Copy())
			} else if doc.Root() == el {
				doc.SetRoot(neu.Copy())
			}
		}
	case OpUpdateText:
		el, err := selectElement(doc, op.Path)
		if err != nil {
			return err
		}
		if el == nil {
			return fmt.Errorf("etree: merge apply update-text: path not found: %s", op.Path)
		}
		if s, ok := op.NewValue.(string); ok {
			el.SetText(s)
		}
	case OpUpdateAttr:
		el, err := selectElement(doc, op.Path)
		if err != nil {
			return err
		}
		if el == nil {
			return fmt.Errorf("etree: merge apply update-attr: path not found: %s", op.Path)
		}
		if op.NewValue == nil {
			el.RemoveAttr(op.AttrName)
		} else {
			el.CreateAttr(op.AttrName, fmt.Sprint(op.NewValue))
		}
	case OpMove:
		// Best-effort: remove from old path; caller typically also has content ops.
		if op.OldPath != "" {
			el, err := selectElement(doc, op.OldPath)
			if err != nil {
				return err
			}
			if el != nil {
				if p := el.Parent(); p != nil {
					p.RemoveChild(el)
					// Re-add under new parent if NewPath given
					if op.NewPath != "" {
						parent, _, ok := splitPathLeaf(op.NewPath)
						if ok {
							np, _ := selectElement(doc, parent)
							if np != nil {
								np.AddChild(el)
							}
						}
					}
				}
			}
		}
	}
	return nil
}
