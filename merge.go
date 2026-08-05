// Copyright 2015-2019 Brett Vickers.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package etree

import "fmt"

// ConflictType classifies a three-way merge conflict.
type ConflictType int

const (
	// ConflictBothModified means both sides made the same kind of change at the same path.
	ConflictBothModified ConflictType = iota
	// ConflictModifyDelete means one side modified text/attributes while the other removed.
	ConflictModifyDelete
	// ConflictStructural means one side removed an element while the other changed its structure.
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
	ResolutionOurs Resolution = iota
	ResolutionTheirs
	ResolutionCustom
)

// MergeOptions controls Merge3Way behavior.
type MergeOptions struct {
	DefaultResolution Resolution
	AutoResolve       bool
}

// DefaultMergeOptions returns the default merge options.
func DefaultMergeOptions() MergeOptions {
	return MergeOptions{
		DefaultResolution: ResolutionOurs,
		AutoResolve:       false,
	}
}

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

// Resolve marks the conflict resolved and sets Resolution according to resolution.
func (c *MergeConflict) Resolve(resolution Resolution, customValue interface{}) {
	c.Resolved = true
	switch resolution {
	case ResolutionOurs:
		c.Resolution = c.OursValue
	case ResolutionTheirs:
		c.Resolution = c.TheirsValue
	case ResolutionCustom:
		c.Resolution = customValue
	default:
		c.Resolution = customValue
	}
}

// Merge3Way merges ours and theirs against a common base document.
// The returned document's Metadata includes merge.base, merge.ours, and
// merge.theirs set to each input's root element tag.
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

	conflictPaths := make(map[string]bool)
	for i := range conflicts {
		conflictPaths[conflicts[i].Path] = true
	}

	if opts.AutoResolve {
		for i := range conflicts {
			conflicts[i].Resolve(opts.DefaultResolution, nil)
			var applyOps []DiffOperation
			switch opts.DefaultResolution {
			case ResolutionTheirs:
				applyOps = opsForPath(theirsOps, conflicts[i].Path)
			default:
				applyOps = opsForPath(oursOps, conflicts[i].Path)
			}
			if err := applyOperations(merged, applyOps); err != nil {
				return nil, conflicts, err
			}
		}
		// Apply non-conflicting ops from both sides.
		if err := applyOperations(merged, filterNonConflictOps(oursOps, conflictPaths)); err != nil {
			return nil, conflicts, err
		}
		if err := applyOperations(merged, filterNonConflictOps(theirsOps, conflictPaths)); err != nil {
			return nil, conflicts, err
		}
		return merged, conflicts, nil
	}

	// Without auto-resolve: apply only non-conflicting operations from both sides.
	if err := applyOperations(merged, filterNonConflictOps(oursOps, conflictPaths)); err != nil {
		return nil, conflicts, err
	}
	if err := applyOperations(merged, filterNonConflictOps(theirsOps, conflictPaths)); err != nil {
		return nil, conflicts, err
	}
	return merged, conflicts, nil
}

// Merge3Way merges ours and theirs against the receiver as the common base.
func (d *Document) Merge3Way(ours, theirs *Document, opts MergeOptions) (*Document, []MergeConflict, error) {
	return Merge3Way(d, ours, theirs, opts)
}

func rootTag(d *Document) string {
	if d == nil || d.Root() == nil {
		return ""
	}
	return d.Root().Tag
}

func opPath(op DiffOperation) string {
	if op.Type == OpMove {
		if op.OldPath != "" {
			return op.OldPath
		}
		return op.Path
	}
	if op.Path != "" {
		return op.Path
	}
	return op.NewPath
}

func detectConflicts(ours, theirs []DiffOperation) []MergeConflict {
	var conflicts []MergeConflict
	for _, o := range ours {
		opath := opPath(o)
		for _, t := range theirs {
			tpath := opPath(t)
			ct, ok := classifyConflict(o, t, opath, tpath)
			if !ok {
				continue
			}
			conflicts = append(conflicts, MergeConflict{
				Path:        preferredConflictPath(opath, tpath),
				BaseValue:   firstNonNil(o.OldValue, t.OldValue),
				OursValue:   valueForSide(o),
				TheirsValue: valueForSide(t),
				Type:        ct,
			})
		}
	}
	return dedupeConflicts(conflicts)
}

func preferredConflictPath(a, b string) string {
	if len(a) <= len(b) {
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

func valueForSide(op DiffOperation) interface{} {
	if op.NewValue != nil {
		return op.NewValue
	}
	return op.OldValue
}

func classifyConflict(o, t DiffOperation, opath, tpath string) (ConflictType, bool) {
	if opath == tpath {
		if o.Type == OpAdd && t.Type == OpAdd {
			if !addedElementsConflict(o.NewValue, t.NewValue) {
				return 0, false
			}
			return ConflictBothModified, true
		}
		if isModify(o) && t.Type == OpRemove || isModify(t) && o.Type == OpRemove {
			return ConflictModifyDelete, true
		}
		if o.Type == t.Type {
			return ConflictBothModified, true
		}
		if (o.Type == OpRemove && isStructural(t)) || (t.Type == OpRemove && isStructural(o)) {
			return ConflictStructural, true
		}
		if o.Type != t.Type {
			// Distinct op types on same path still conflict as both-modified.
			return ConflictBothModified, true
		}
	}

	// Structural: one removes an element while the other adds/removes under it.
	if o.Type == OpRemove && isUnder(opath, tpath) && isStructural(t) {
		return ConflictStructural, true
	}
	if t.Type == OpRemove && isUnder(tpath, opath) && isStructural(o) {
		return ConflictStructural, true
	}
	if o.Type == OpRemove && tpath == opath && isStructural(t) {
		return ConflictStructural, true
	}
	if t.Type == OpRemove && opath == tpath && isStructural(o) {
		return ConflictStructural, true
	}
	return 0, false
}

func addedElementsConflict(a, b interface{}) bool {
	ea, oka := a.(*Element)
	eb, okb := b.(*Element)
	if !oka || !okb || ea == nil || eb == nil {
		return true
	}
	return ea.Space == eb.Space && ea.Tag == eb.Tag
}

func isModify(op DiffOperation) bool {
	return op.Type == OpUpdateText || op.Type == OpUpdateAttr
}

func isStructural(op DiffOperation) bool {
	return op.Type == OpAdd || op.Type == OpRemove || op.Type == OpReplace || op.Type == OpMove
}

func isUnder(parent, path string) bool {
	if parent == "" || path == "" || parent == path {
		return false
	}
	if path == parent {
		return false
	}
	return len(path) > len(parent) && path[:len(parent)] == parent && (parent == "/" || path[len(parent)] == '/')
}

func dedupeConflicts(in []MergeConflict) []MergeConflict {
	seen := make(map[string]bool)
	var out []MergeConflict
	for _, c := range in {
		key := c.Type.String() + "|" + c.Path
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, c)
	}
	return out
}

func opsForPath(ops []DiffOperation, path string) []DiffOperation {
	var out []DiffOperation
	for _, op := range ops {
		p := opPath(op)
		if p == path || isUnder(path, p) {
			out = append(out, op)
		}
	}
	return out
}

func filterNonConflictOps(ops []DiffOperation, conflictPaths map[string]bool) []DiffOperation {
	var out []DiffOperation
	for _, op := range ops {
		p := opPath(op)
		if conflictPaths[p] {
			continue
		}
		skip := false
		for cp := range conflictPaths {
			// Skip ops beneath a conflicted node; keep sibling/parent-level ops.
			if isUnder(cp, p) {
				skip = true
				break
			}
		}
		if skip {
			continue
		}
		out = append(out, op)
	}
	return out
}

func applyOperations(doc *Document, ops []DiffOperation) error {
	if len(ops) == 0 {
		return nil
	}
	patch := GeneratePatch(ops)
	return ApplyPatch(doc, patch)
}
