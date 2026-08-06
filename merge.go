// Copyright 2015-2019 Brett Vickers.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package etree

import (
	"strings"
)

// ConflictType classifies a three-way merge conflict.
type ConflictType int

const (
	// ConflictBothModified indicates both sides modified the same path with
	// the same operation types.
	ConflictBothModified ConflictType = iota
	// ConflictModifyDelete indicates one side modified text/attributes while
	// the other removed the element (or text/attr).
	ConflictModifyDelete
	// ConflictStructural indicates one side removed an element while the
	// other performed structural add/remove under that element.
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
		return "unknown"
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

// MergeConflict describes a conflict discovered during a three-way merge.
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

// MergeOptions configure three-way merge behavior.
type MergeOptions struct {
	// DefaultResolution is used when AutoResolve is true.
	DefaultResolution Resolution
	// AutoResolve automatically resolves conflicts using DefaultResolution
	// and applies the winning side's changes to the merged document.
	AutoResolve bool
}

// DefaultMergeOptions returns ResolutionOurs with AutoResolve disabled.
func DefaultMergeOptions() MergeOptions {
	return MergeOptions{
		DefaultResolution: ResolutionOurs,
		AutoResolve:       false,
	}
}

// Merge3Way performs a three-way merge of ours and theirs against base.
// The returned document's Metadata is populated with merge.base, merge.ours,
// and merge.theirs set to each input's root element tag.
// Returns an error if any document is nil.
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

	conflicts := detectMergeConflicts(oursOps, theirsOps)

	merged := base.Copy()
	if merged.Metadata == nil {
		merged.Metadata = make(map[string]string)
	}
	merged.Metadata["merge.base"] = rootTag(base)
	merged.Metadata["merge.ours"] = rootTag(ours)
	merged.Metadata["merge.theirs"] = rootTag(theirs)

	oursConflicted := markConflictedOps(oursOps, conflicts)
	theirsConflicted := markConflictedOps(theirsOps, conflicts)

	applyMergeOps(merged, oursOps, oursConflicted)
	applyMergeOps(merged, theirsOps, theirsConflicted)

	if opts.AutoResolve {
		for i := range conflicts {
			c := &conflicts[i]
			c.Resolve(opts.DefaultResolution, nil)
			var winner []DiffOperation
			switch opts.DefaultResolution {
			case ResolutionOurs:
				winner = opsForConflict(oursOps, c)
			case ResolutionTheirs:
				winner = opsForConflict(theirsOps, c)
			case ResolutionCustom:
				continue
			}
			applyMergeOps(merged, winner, nil)
		}
	}

	return merged, conflicts, nil
}

// Merge3Way merges ours and theirs against this document as the base.
func (d *Document) Merge3Way(ours, theirs *Document, opts MergeOptions) (*Document, []MergeConflict, error) {
	return Merge3Way(d, ours, theirs, opts)
}

func detectMergeConflicts(ours, theirs []DiffOperation) []MergeConflict {
	var conflicts []MergeConflict
	seen := map[string]bool{}

	for _, o := range ours {
		for _, t := range theirs {
			ct, ok := classifyPair(o, t)
			if !ok {
				continue
			}
			key := conflictKey(o, t) + "|" + ct.String()
			if seen[key] {
				continue
			}
			seen[key] = true
			conflicts = append(conflicts, MergeConflict{
				Path:        conflictPath(o, t),
				BaseValue:   firstNonNil(o.OldValue, t.OldValue),
				OursValue:   valueForOp(o),
				TheirsValue: valueForOp(t),
				Type:        ct,
			})
		}
	}
	return conflicts
}

func classifyPair(o, t DiffOperation) (ConflictType, bool) {
	// Structural: one side removes an element; the other adds/removes under it.
	if o.Type == OpRemove && isStructuralUnder(t, o.Path) {
		return ConflictStructural, true
	}
	if t.Type == OpRemove && isStructuralUnder(o, t.Path) {
		return ConflictStructural, true
	}

	// Text/attr modification vs removal of the same element.
	if isTextOrAttrMod(o) && t.Type == OpRemove && sameElementPath(o.Path, t.Path) {
		return ConflictModifyDelete, true
	}
	if isTextOrAttrMod(t) && o.Type == OpRemove && sameElementPath(t.Path, o.Path) {
		return ConflictModifyDelete, true
	}
	if o.Type == OpReplace && t.Type == OpRemove && sameElementPath(o.Path, t.Path) {
		return ConflictModifyDelete, true
	}
	if t.Type == OpReplace && o.Type == OpRemove && sameElementPath(t.Path, o.Path) {
		return ConflictModifyDelete, true
	}

	// Both modified the same target.
	if sameModTarget(o, t) {
		return ConflictBothModified, true
	}

	return 0, false
}

func isTextOrAttrMod(op DiffOperation) bool {
	return op.Type == OpUpdateText || op.Type == OpUpdateAttr
}

func isModOrReplace(op DiffOperation) bool {
	return isTextOrAttrMod(op) || op.Type == OpReplace
}

func sameElementPath(a, b string) bool {
	return normalizeMergePath(a) == normalizeMergePath(b)
}

func sameModTarget(o, t DiffOperation) bool {
	if !isModOrReplace(o) || !isModOrReplace(t) {
		return false
	}
	if !sameElementPath(o.Path, t.Path) {
		return false
	}
	if o.Type == OpUpdateAttr && t.Type == OpUpdateAttr {
		return o.AttrName == t.AttrName
	}
	if o.Type == OpUpdateAttr || t.Type == OpUpdateAttr {
		return o.Type == t.Type
	}
	return true
}

// isStructuralUnder reports whether op is a structural add/remove under the
// removed element path (not a text/attr modification).
func isStructuralUnder(op DiffOperation, removedPath string) bool {
	removedPath = normalizeMergePath(removedPath)
	switch op.Type {
	case OpAdd:
		// OpAdd.Path is the parent path of the added element.
		return sameElementPath(op.Path, removedPath) || isUnderPath(op.Path, removedPath)
	case OpRemove:
		return isUnderPath(op.Path, removedPath)
	default:
		return false
	}
}

func conflictPath(o, t DiffOperation) string {
	if o.Type == OpRemove && (t.Type == OpAdd || t.Type == OpRemove || isTextOrAttrMod(t) || t.Type == OpReplace) {
		return o.Path
	}
	if t.Type == OpRemove {
		return t.Path
	}
	return firstNonEmpty(o.Path, t.Path)
}

func markConflictedOps(ops []DiffOperation, conflicts []MergeConflict) []bool {
	flags := make([]bool, len(ops))
	for i, op := range ops {
		for _, c := range conflicts {
			if opInvolvedInConflict(op, c) {
				flags[i] = true
				break
			}
		}
	}
	return flags
}

func opInvolvedInConflict(op DiffOperation, c MergeConflict) bool {
	opPath := normalizeMergePath(op.Path)
	cPath := normalizeMergePath(c.Path)
	if opPath == cPath {
		// OpAdd on a parent path should only be conflicted for structural
		// conflicts on that parent, not for unrelated sibling adds.
		if op.Type == OpAdd && c.Type != ConflictStructural {
			return false
		}
		return true
	}
	if op.Type == OpMove && normalizeMergePath(op.OldPath) == cPath {
		return true
	}
	if c.Type == ConflictStructural {
		if op.Type == OpAdd && (sameElementPath(op.Path, c.Path) || isUnderPath(op.Path, c.Path)) {
			return true
		}
		if isUnderPath(op.Path, c.Path) {
			return true
		}
	}
	return false
}

func opsForConflict(ops []DiffOperation, c *MergeConflict) []DiffOperation {
	var out []DiffOperation
	for _, op := range ops {
		if opInvolvedInConflict(op, *c) {
			out = append(out, op)
		}
	}
	return out
}

func applyMergeOps(doc *Document, ops []DiffOperation, skip []bool) {
	patchOps := make([]DiffOperation, 0, len(ops))
	for i, op := range ops {
		if skip != nil && i < len(skip) && skip[i] {
			continue
		}
		patchOps = append(patchOps, op)
	}
	if len(patchOps) == 0 {
		return
	}
	patch := GeneratePatch(patchOps)
	_ = ApplyPatch(doc, patch)
}

func valueForOp(op DiffOperation) interface{} {
	switch op.Type {
	case OpAdd, OpReplace, OpUpdateText, OpUpdateAttr:
		if op.NewValue != nil {
			return op.NewValue
		}
		return op
	case OpRemove:
		return op.OldValue
	default:
		return op
	}
}

func normalizeMergePath(p string) string {
	p = strings.TrimSuffix(p, "/text()")
	if i := strings.LastIndex(p, "/@"); i >= 0 {
		p = p[:i]
	}
	return p
}

func isUnderPath(path, ancestor string) bool {
	path = normalizeMergePath(path)
	ancestor = normalizeMergePath(ancestor)
	if ancestor == "" || path == "" {
		return false
	}
	if path == ancestor {
		return false
	}
	return strings.HasPrefix(path, ancestor+"/")
}

func conflictKey(o, t DiffOperation) string {
	return o.Type.String() + "|" + t.Type.String() + "|" + firstNonEmpty(o.Path, t.Path) + "|" + o.AttrName + "|" + t.AttrName
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func firstNonNil(a, b interface{}) interface{} {
	if a != nil {
		return a
	}
	return b
}
