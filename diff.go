// Copyright 2015-2019 Brett Vickers.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package etree

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// ErrNilDocument is returned when a nil Document is passed to a function that
// requires a non-nil document.
var ErrNilDocument = errors.New("etree: nil document")

// PatchNS is the XML namespace URI used by GeneratePatch for RFC 5261-style
// patch documents.
const PatchNS = "urn:ietf:params:xml:ns:patch-ops"

// OpType identifies the kind of difference between two XML trees.
type OpType int

const (
	// OpAdd indicates a new child element should be appended under Path.
	OpAdd OpType = iota
	// OpRemove indicates the element at Path should be removed.
	OpRemove
	// OpReplace indicates the element at Path should be replaced.
	OpReplace
	// OpMove indicates an element moved from OldPath to NewPath.
	OpMove
	// OpUpdateAttr indicates an attribute was added, changed, or removed.
	OpUpdateAttr
	// OpUpdateText indicates an element's text content changed.
	OpUpdateText
)

// String returns the lowercase name of the operation type.
func (op OpType) String() string {
	switch op {
	case OpAdd:
		return "add"
	case OpRemove:
		return "remove"
	case OpReplace:
		return "replace"
	case OpMove:
		return "move"
	case OpUpdateAttr:
		return "update-attr"
	case OpUpdateText:
		return "update-text"
	default:
		return fmt.Sprintf("optype(%d)", int(op))
	}
}

// DiffOperation describes a single difference between two documents.
//
// Value semantics:
//   - OpAdd.NewValue holds the *Element to append under Path (the parent).
//   - OpUpdateText OldValue/NewValue are strings.
//   - OpUpdateAttr OldValue/NewValue are attribute value strings; a nil
//     OldValue means the attribute is new; a nil NewValue means it was removed.
//   - OpReplace.NewValue holds the replacement *Element.
//   - OpMove uses OldPath and NewPath; NewValue may hold the moved *Element.
type DiffOperation struct {
	Type     OpType
	Path     string
	OldPath  string
	NewPath  string
	AttrName string
	OldValue interface{}
	NewValue interface{}
}

// String returns a human-readable description of the operation.
func (op DiffOperation) String() string {
	switch op.Type {
	case OpMove:
		return fmt.Sprintf("MOVE %s -> %s", op.OldPath, op.NewPath)
	case OpUpdateAttr:
		return fmt.Sprintf("UPDATE-ATTR %s %s", op.Path, op.AttrName)
	default:
		return fmt.Sprintf("%s %s", strings.ToUpper(op.Type.String()), op.Path)
	}
}

// IdentityMode controls how sibling elements are paired during Diff.
type IdentityMode int

const (
	// IdentityPosition pairs children by index position.
	IdentityPosition IdentityMode = iota
	// IdentityKeyAttribute pairs children by a configured key attribute value
	// only (the element tag is not part of the matching key). Elements with
	// different tags but the same key value are paired and produce OpReplace
	// when their structure differs.
	IdentityKeyAttribute
	// IdentityContentHash pairs children by a structural content hash.
	IdentityContentHash
)

// DiffOptions configure Diff behavior.
type DiffOptions struct {
	IdentityMode     IdentityMode
	KeyAttributes    map[string]string
	IgnoreAttrs      []string
	IgnoreWhitespace bool
	IgnoreOrder      bool
}

// DefaultDiffOptions returns the default diff options: position-based
// identity, no key attributes, whitespace ignored, order significant.
func DefaultDiffOptions() DiffOptions {
	return DiffOptions{
		IdentityMode:     IdentityPosition,
		KeyAttributes:    nil,
		IgnoreAttrs:      nil,
		IgnoreWhitespace: true,
		IgnoreOrder:      false,
	}
}

// ConflictType classifies a three-way merge conflict.
type ConflictType int

const (
	// ConflictBothModified means both sides modified the same path with the
	// same kind of operation.
	ConflictBothModified ConflictType = iota
	// ConflictModifyDelete means one side modified text/attributes while the
	// other removed the element (or attribute).
	ConflictModifyDelete
	// ConflictStructural means one side removed an element while the other
	// added or removed children under it.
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
	// ResolutionOurs keeps the "ours" side of a conflict.
	ResolutionOurs Resolution = iota
	// ResolutionTheirs keeps the "theirs" side of a conflict.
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
// chosen strategy. For ResolutionCustom, customValue is stored as Resolution.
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

// MergeOptions configure Merge3Way behavior.
type MergeOptions struct {
	DefaultResolution Resolution
	AutoResolve       bool
}

// DefaultMergeOptions returns defaults: prefer ours, do not auto-resolve.
func DefaultMergeOptions() MergeOptions {
	return MergeOptions{
		DefaultResolution: ResolutionOurs,
		AutoResolve:       false,
	}
}

// DiffSummary summarizes a slice of DiffOperation values.
type DiffSummary struct {
	additions     int
	removals      int
	modifications int
	moves         int
}

// NewDiffSummary builds a DiffSummary from the given operations.
func NewDiffSummary(ops []DiffOperation) *DiffSummary {
	s := &DiffSummary{}
	for _, op := range ops {
		switch op.Type {
		case OpAdd:
			s.additions++
		case OpRemove:
			s.removals++
		case OpUpdateText, OpUpdateAttr, OpReplace:
			s.modifications++
		case OpMove:
			s.moves++
		}
	}
	return s
}

// Additions returns the number of OpAdd operations.
func (s *DiffSummary) Additions() int { return s.additions }

// Removals returns the number of OpRemove operations.
func (s *DiffSummary) Removals() int { return s.removals }

// Modifications returns the number of OpUpdateText, OpUpdateAttr, and
// OpReplace operations.
func (s *DiffSummary) Modifications() int { return s.modifications }

// Moves returns the number of OpMove operations.
func (s *DiffSummary) Moves() int { return s.moves }

// Total returns the total number of operations.
func (s *DiffSummary) Total() int {
	return s.additions + s.removals + s.modifications + s.moves
}

// HasChanges reports whether any operations are present.
func (s *DiffSummary) HasChanges() bool { return s.Total() > 0 }

// String formats the summary as
// "N additions, N removals, N modifications, N moves".
func (s *DiffSummary) String() string {
	return fmt.Sprintf("%d additions, %d removals, %d modifications, %d moves",
		s.additions, s.removals, s.modifications, s.moves)
}

// DeepEqual reports whether e and other are recursively equal in tag,
// namespace prefix, attributes, text, and child elements. It is nil-receiver
// safe: two nil elements are equal; nil versus non-nil are not.
func (e *Element) DeepEqual(other *Element) bool {
	return ElementsDeepEqual(e, other)
}

// ElementsDeepEqual reports whether a and b are recursively structurally
// equal. Two nil elements are equal; nil versus non-nil are not.
func ElementsDeepEqual(a, b *Element) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Space != b.Space || a.Tag != b.Tag {
		return false
	}
	if a.Text() != b.Text() {
		return false
	}
	if !attrsEqual(a.Attr, b.Attr, nil) {
		return false
	}
	ac, bc := a.ChildElements(), b.ChildElements()
	if len(ac) != len(bc) {
		return false
	}
	for i := range ac {
		if !ElementsDeepEqual(ac[i], bc[i]) {
			return false
		}
	}
	return true
}

func attrsEqual(a, b []Attr, ignore []string) bool {
	am := attrMap(a, ignore)
	bm := attrMap(b, ignore)
	if len(am) != len(bm) {
		return false
	}
	for k, v := range am {
		if bm[k] != v {
			return false
		}
	}
	return true
}

func attrMap(attrs []Attr, ignore []string) map[string]string {
	m := make(map[string]string, len(attrs))
	for _, a := range attrs {
		key := a.FullKey()
		if ignoreAttr(key, a.Key, ignore) {
			continue
		}
		m[key] = a.Value
	}
	return m
}

func ignoreAttr(fullKey, key string, ignore []string) bool {
	for _, ig := range ignore {
		if ig == fullKey || ig == key {
			return true
		}
	}
	return false
}

// Diff compares base to target and returns the operations that transform base
// into target. Returns an error if either document is nil.
func Diff(base, target *Document, opts DiffOptions) ([]DiffOperation, error) {
	if base == nil || target == nil {
		return nil, ErrNilDocument
	}
	var ops []DiffOperation
	br, tr := base.Root(), target.Root()
	switch {
	case br == nil && tr == nil:
		return ops, nil
	case br == nil && tr != nil:
		ops = append(ops, DiffOperation{
			Type:     OpAdd,
			Path:     "/",
			NewValue: tr.Copy(),
		})
		return ops, nil
	case br != nil && tr == nil:
		ops = append(ops, DiffOperation{
			Type: OpRemove,
			Path: elementSelPath(br),
		})
		return ops, nil
	}
	if br.Space != tr.Space || br.Tag != tr.Tag {
		ops = append(ops, DiffOperation{
			Type:     OpReplace,
			Path:     elementSelPath(br),
			OldValue: br.Copy(),
			NewValue: tr.Copy(),
		})
		return ops, nil
	}
	ops = append(ops, diffPaired(br, tr, elementSelPath(br), opts)...)
	return ops, nil
}

// Diff compares this document to other. See the package-level Diff function.
func (d *Document) Diff(other *Document, opts DiffOptions) ([]DiffOperation, error) {
	return Diff(d, other, opts)
}

func diffPaired(base, target *Element, path string, opts DiffOptions) []DiffOperation {
	var ops []DiffOperation
	ops = append(ops, diffAttrs(base, target, path, opts)...)
	ops = append(ops, diffText(base, target, path, opts)...)
	ops = append(ops, diffChildren(base, target, path, opts)...)
	return ops
}

func diffAttrs(base, target *Element, path string, opts DiffOptions) []DiffOperation {
	var ops []DiffOperation
	bm := attrMap(base.Attr, opts.IgnoreAttrs)
	tm := attrMap(target.Attr, opts.IgnoreAttrs)
	// Stable iteration over union of keys.
	keys := make([]string, 0, len(bm)+len(tm))
	seen := make(map[string]bool)
	for k := range bm {
		keys = append(keys, k)
		seen[k] = true
	}
	for k := range tm {
		if !seen[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		bv, bok := bm[k]
		tv, tok := tm[k]
		switch {
		case bok && tok && bv == tv:
			// unchanged
		case !bok && tok:
			ops = append(ops, DiffOperation{
				Type:     OpUpdateAttr,
				Path:     path,
				AttrName: k,
				OldValue: nil,
				NewValue: tv,
			})
		case bok && !tok:
			ops = append(ops, DiffOperation{
				Type:     OpUpdateAttr,
				Path:     path,
				AttrName: k,
				OldValue: bv,
				NewValue: nil,
			})
		default:
			ops = append(ops, DiffOperation{
				Type:     OpUpdateAttr,
				Path:     path,
				AttrName: k,
				OldValue: bv,
				NewValue: tv,
			})
		}
	}
	return ops
}

func diffText(base, target *Element, path string, opts DiffOptions) []DiffOperation {
	bt, tt := base.Text(), target.Text()
	if opts.IgnoreWhitespace {
		bt, tt = strings.TrimSpace(bt), strings.TrimSpace(tt)
	}
	if bt == tt {
		return nil
	}
	return []DiffOperation{{
		Type:     OpUpdateText,
		Path:     path,
		OldValue: base.Text(),
		NewValue: target.Text(),
	}}
}

func diffChildren(base, target *Element, path string, opts DiffOptions) []DiffOperation {
	switch opts.IdentityMode {
	case IdentityKeyAttribute:
		return diffChildrenByKey(base, target, path, opts)
	case IdentityContentHash:
		return diffChildrenByHash(base, target, path, opts)
	default:
		return diffChildrenByPosition(base, target, path, opts)
	}
}

func diffChildrenByPosition(base, target *Element, path string, opts DiffOptions) []DiffOperation {
	var ops []DiffOperation
	bc := base.ChildElements()
	tc := target.ChildElements()
	n := len(bc)
	if len(tc) < n {
		n = len(tc)
	}
	for i := 0; i < n; i++ {
		b, t := bc[i], tc[i]
		bPath := childSelPath(path, b, siblingIndex(b))
		if b.Space != t.Space || b.Tag != t.Tag {
			ops = append(ops, DiffOperation{
				Type:     OpReplace,
				Path:     bPath,
				OldValue: b.Copy(),
				NewValue: t.Copy(),
			})
			continue
		}
		ops = append(ops, diffPaired(b, t, bPath, opts)...)
	}
	// Remove extras from the end so positional paths stay valid when applied
	// in order.
	for i := len(bc) - 1; i >= n; i-- {
		b := bc[i]
		ops = append(ops, DiffOperation{
			Type:     OpRemove,
			Path:     childSelPath(path, b, siblingIndex(b)),
			OldValue: b.Copy(),
		})
	}
	for i := n; i < len(tc); i++ {
		t := tc[i]
		ops = append(ops, DiffOperation{
			Type:     OpAdd,
			Path:     path,
			NewValue: t.Copy(),
		})
	}
	return ops
}

func diffChildrenByKey(base, target *Element, path string, opts DiffOptions) []DiffOperation {
	var ops []DiffOperation
	bc := base.ChildElements()
	tc := target.ChildElements()

	type keyed struct {
		el  *Element
		idx int
		key string
	}

	baseKeys := make(map[string]keyed)
	targetKeys := make(map[string]keyed)
	var baseOrder, targetOrder []string

	for i, el := range bc {
		if k, ok := elementIdentityKey(el, opts); ok {
			baseKeys[k] = keyed{el, i, k}
			baseOrder = append(baseOrder, k)
		}
	}
	for i, el := range tc {
		if k, ok := elementIdentityKey(el, opts); ok {
			targetKeys[k] = keyed{el, i, k}
			targetOrder = append(targetOrder, k)
		}
	}

	matchedBase := make(map[int]bool)
	matchedTarget := make(map[int]bool)

	for _, k := range baseOrder {
		bk, bok := baseKeys[k]
		tk, tok := targetKeys[k]
		if !bok || !tok {
			continue
		}
		matchedBase[bk.idx] = true
		matchedTarget[tk.idx] = true

		bPath := childSelPath(path, bk.el, siblingIndex(bk.el))
		tPath := childSelPath(path, tk.el, siblingIndex(tk.el))

		if !opts.IgnoreOrder && bk.idx != tk.idx {
			ops = append(ops, DiffOperation{
				Type:     OpMove,
				Path:     bPath,
				OldPath:  bPath,
				NewPath:  tPath,
				NewValue: tk.el.Copy(),
			})
		}

		if bk.el.Space != tk.el.Space || bk.el.Tag != tk.el.Tag {
			ops = append(ops, DiffOperation{
				Type:     OpReplace,
				Path:     bPath,
				OldValue: bk.el.Copy(),
				NewValue: tk.el.Copy(),
			})
			continue
		}
		// After a move, further nested diffs use the base path (pre-move).
		ops = append(ops, diffPaired(bk.el, tk.el, bPath, opts)...)
	}

	// Unmatched base elements -> remove (highest index first).
	for i := len(bc) - 1; i >= 0; i-- {
		if matchedBase[i] {
			continue
		}
		// Also skip if it had a key that was matched — already handled.
		b := bc[i]
		ops = append(ops, DiffOperation{
			Type:     OpRemove,
			Path:     childSelPath(path, b, siblingIndex(b)),
			OldValue: b.Copy(),
		})
	}
	for i := 0; i < len(tc); i++ {
		if matchedTarget[i] {
			continue
		}
		t := tc[i]
		ops = append(ops, DiffOperation{
			Type:     OpAdd,
			Path:     path,
			NewValue: t.Copy(),
		})
	}
	return ops
}

func diffChildrenByHash(base, target *Element, path string, opts DiffOptions) []DiffOperation {
	var ops []DiffOperation
	bc := base.ChildElements()
	tc := target.ChildElements()

	type hashed struct {
		el   *Element
		idx  int
		hash string
	}

	baseHashes := make([]hashed, len(bc))
	targetHashes := make([]hashed, len(tc))
	usedTarget := make([]bool, len(tc))

	for i, el := range bc {
		baseHashes[i] = hashed{el, i, contentHash(el, opts)}
	}
	for i, el := range tc {
		targetHashes[i] = hashed{el, i, contentHash(el, opts)}
	}

	matchedBase := make([]bool, len(bc))
	for i, bh := range baseHashes {
		for j, th := range targetHashes {
			if usedTarget[j] {
				continue
			}
			if bh.hash == th.hash {
				matchedBase[i] = true
				usedTarget[j] = true
				break
			}
		}
	}

	// Unmatched pairs at same remaining positions: try to pair leftover by
	// position for deeper diff / replace.
	bi, ti := 0, 0
	for bi < len(bc) || ti < len(tc) {
		for bi < len(bc) && matchedBase[bi] {
			bi++
		}
		for ti < len(tc) && usedTarget[ti] {
			ti++
		}
		if bi < len(bc) && ti < len(tc) {
			b, t := bc[bi], tc[ti]
			bPath := childSelPath(path, b, siblingIndex(b))
			if b.Space == t.Space && b.Tag == t.Tag {
				ops = append(ops, diffPaired(b, t, bPath, opts)...)
			} else {
				ops = append(ops, DiffOperation{
					Type:     OpReplace,
					Path:     bPath,
					OldValue: b.Copy(),
					NewValue: t.Copy(),
				})
			}
			matchedBase[bi] = true
			usedTarget[ti] = true
			bi++
			ti++
			continue
		}
		break
	}

	for i := len(bc) - 1; i >= 0; i-- {
		if matchedBase[i] {
			continue
		}
		b := bc[i]
		ops = append(ops, DiffOperation{
			Type:     OpRemove,
			Path:     childSelPath(path, b, siblingIndex(b)),
			OldValue: b.Copy(),
		})
	}
	for i := 0; i < len(tc); i++ {
		if usedTarget[i] {
			continue
		}
		t := tc[i]
		ops = append(ops, DiffOperation{
			Type:     OpAdd,
			Path:     path,
			NewValue: t.Copy(),
		})
	}
	return ops
}

func elementIdentityKey(e *Element, opts DiffOptions) (string, bool) {
	if opts.KeyAttributes == nil {
		return "", false
	}
	attrName, ok := opts.KeyAttributes[e.Tag]
	if !ok {
		attrName, ok = opts.KeyAttributes[e.FullTag()]
	}
	if !ok {
		attrName, ok = opts.KeyAttributes["*"]
	}
	if !ok {
		return "", false
	}
	a := e.SelectAttr(attrName)
	if a == nil {
		return "", false
	}
	// Key is the attribute value only — not the element tag.
	return a.Value, true
}

func contentHash(e *Element, opts DiffOptions) string {
	h := sha256.New()
	writeHash(h, e, opts)
	return hex.EncodeToString(h.Sum(nil))
}

func writeHash(h interface{ Write([]byte) (int, error) }, e *Element, opts DiffOptions) {
	h.Write([]byte(e.Space))
	h.Write([]byte{0})
	h.Write([]byte(e.Tag))
	h.Write([]byte{0})
	attrs := attrMap(e.Attr, opts.IgnoreAttrs)
	keys := make([]string, 0, len(attrs))
	for k := range attrs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		h.Write([]byte(k))
		h.Write([]byte{0})
		h.Write([]byte(attrs[k]))
		h.Write([]byte{0})
	}
	text := e.Text()
	if opts.IgnoreWhitespace {
		text = strings.TrimSpace(text)
	}
	h.Write([]byte(text))
	h.Write([]byte{0})
	for _, c := range e.ChildElements() {
		writeHash(h, c, opts)
		h.Write([]byte{0})
	}
}

// elementSelPath returns an absolute XPath-like path with positional
// predicates for same-named siblings, e.g. /root[1]/item[2].
func elementSelPath(e *Element) string {
	if e == nil {
		return ""
	}
	var parts []string
	for seg := e; seg != nil && seg.Tag != ""; seg = seg.Parent() {
		parts = append(parts, fmt.Sprintf("%s[%d]", seg.FullTag(), siblingIndex(seg)))
	}
	for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
		parts[i], parts[j] = parts[j], parts[i]
	}
	return "/" + strings.Join(parts, "/")
}

func childSelPath(parentPath string, child *Element, index int) string {
	return parentPath + "/" + fmt.Sprintf("%s[%d]", child.FullTag(), index)
}

// siblingIndex returns the 1-based index of e among siblings that share the
// same Space and Tag.
func siblingIndex(e *Element) int {
	if e == nil {
		return 0
	}
	parent := e.Parent()
	if parent == nil {
		return 1
	}
	n := 0
	for _, c := range parent.Child {
		ce, ok := c.(*Element)
		if !ok {
			continue
		}
		if ce.Space == e.Space && ce.Tag == e.Tag {
			n++
			if ce == e {
				return n
			}
		}
	}
	return n
}

// GeneratePatch converts diff operations into an RFC 5261-style patch
// document with root element <diff xmlns="urn:ietf:params:xml:ns:patch-ops">.
func GeneratePatch(ops []DiffOperation) *Document {
	doc := NewDocument()
	diff := doc.CreateElement("diff")
	diff.CreateAttr("xmlns", PatchNS)

	for _, op := range ops {
		switch op.Type {
		case OpAdd:
			add := diff.CreateElement("add")
			add.CreateAttr("sel", op.Path)
			if el, ok := op.NewValue.(*Element); ok && el != nil {
				add.AddChild(el.Copy())
			}
		case OpRemove:
			rem := diff.CreateElement("remove")
			rem.CreateAttr("sel", op.Path)
		case OpReplace:
			rep := diff.CreateElement("replace")
			rep.CreateAttr("sel", op.Path)
			if el, ok := op.NewValue.(*Element); ok && el != nil {
				rep.AddChild(el.Copy())
			} else if s, ok := op.NewValue.(string); ok {
				rep.SetText(s)
			}
		case OpMove:
			// Represent moves as remove + add.
			if op.OldPath != "" {
				rem := diff.CreateElement("remove")
				rem.CreateAttr("sel", op.OldPath)
			}
			if el, ok := op.NewValue.(*Element); ok && el != nil {
				parent := parentPathOf(op.NewPath)
				add := diff.CreateElement("add")
				add.CreateAttr("sel", parent)
				add.AddChild(el.Copy())
			}
		case OpUpdateAttr:
			if op.OldValue == nil {
				// New attribute.
				add := diff.CreateElement("add")
				add.CreateAttr("sel", op.Path)
				add.CreateAttr("type", "attribute")
				add.CreateAttr("name", op.AttrName)
				if s, ok := op.NewValue.(string); ok {
					add.SetText(s)
				}
			} else if op.NewValue == nil {
				rem := diff.CreateElement("remove")
				rem.CreateAttr("sel", op.Path+"/@"+op.AttrName)
			} else {
				rep := diff.CreateElement("replace")
				rep.CreateAttr("sel", op.Path+"/@"+op.AttrName)
				if s, ok := op.NewValue.(string); ok {
					rep.SetText(s)
				}
			}
		case OpUpdateText:
			rep := diff.CreateElement("replace")
			rep.CreateAttr("sel", op.Path+"/text()")
			if s, ok := op.NewValue.(string); ok {
				rep.SetText(s)
			}
		}
	}
	return doc
}

func parentPathOf(path string) string {
	if path == "" || path == "/" {
		return "/"
	}
	i := strings.LastIndex(path, "/")
	if i <= 0 {
		return "/"
	}
	return path[:i]
}

// ApplyPatch applies an RFC 5261-style patch document to doc.
// Returns an error if either document is nil.
func ApplyPatch(doc, patch *Document) error {
	if doc == nil || patch == nil {
		return ErrNilDocument
	}
	root := patch.Root()
	if root == nil {
		return nil
	}
	for _, op := range root.ChildElements() {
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

// Patch applies patch to this document. See ApplyPatch.
func (d *Document) Patch(patch *Document) error {
	return ApplyPatch(d, patch)
}

func applyAdd(doc *Document, op *Element, sel string) error {
	typ := op.SelectAttrValue("type", "")
	if typ == "attribute" {
		name := op.SelectAttrValue("name", "")
		el := findElement(doc, sel)
		if el == nil {
			return fmt.Errorf("etree: patch add attribute: element not found: %s", sel)
		}
		el.CreateAttr(name, op.Text())
		return nil
	}
	parent := findElement(doc, sel)
	if parent == nil {
		// Allow adding under document when sel is "/".
		if sel == "/" || sel == "" {
			for _, c := range op.ChildElements() {
				doc.AddChild(c.Copy())
			}
			return nil
		}
		return fmt.Errorf("etree: patch add: element not found: %s", sel)
	}
	for _, c := range op.ChildElements() {
		parent.AddChild(c.Copy())
	}
	// Text-only add content (no element children).
	if len(op.ChildElements()) == 0 {
		if t := op.Text(); t != "" {
			parent.SetText(parent.Text() + t)
		}
	}
	return nil
}

func applyRemove(doc *Document, sel string) error {
	if strings.HasSuffix(sel, "/text()") {
		path := strings.TrimSuffix(sel, "/text()")
		el := findElement(doc, path)
		if el == nil {
			return fmt.Errorf("etree: patch remove text: element not found: %s", path)
		}
		el.SetText("")
		return nil
	}
	if attrPath, attrName, ok := splitAttrSel(sel); ok {
		el := findElement(doc, attrPath)
		if el == nil {
			return fmt.Errorf("etree: patch remove attr: element not found: %s", attrPath)
		}
		el.RemoveAttr(attrName)
		return nil
	}
	el := findElement(doc, sel)
	if el == nil {
		return fmt.Errorf("etree: patch remove: element not found: %s", sel)
	}
	if p := el.Parent(); p != nil {
		p.RemoveChild(el)
	}
	return nil
}

func applyReplace(doc *Document, op *Element, sel string) error {
	if strings.HasSuffix(sel, "/text()") {
		path := strings.TrimSuffix(sel, "/text()")
		el := findElement(doc, path)
		if el == nil {
			return fmt.Errorf("etree: patch replace text: element not found: %s", path)
		}
		el.SetText(op.Text())
		return nil
	}
	if attrPath, attrName, ok := splitAttrSel(sel); ok {
		el := findElement(doc, attrPath)
		if el == nil {
			return fmt.Errorf("etree: patch replace attr: element not found: %s", attrPath)
		}
		el.CreateAttr(attrName, op.Text())
		return nil
	}
	el := findElement(doc, sel)
	if el == nil {
		return fmt.Errorf("etree: patch replace: element not found: %s", sel)
	}
	parent := el.Parent()
	if parent == nil {
		return fmt.Errorf("etree: patch replace: element has no parent: %s", sel)
	}
	idx := el.Index()
	parent.RemoveChildAt(idx)
	children := op.ChildElements()
	if len(children) > 0 {
		parent.InsertChildAt(idx, children[0].Copy())
		for i := 1; i < len(children); i++ {
			parent.InsertChildAt(idx+i, children[i].Copy())
		}
	} else if t := op.Text(); t != "" {
		// Replace element with text on parent — unusual; set text on a
		// placeholder is not applicable. Treat as no-op element replace with
		// just text meaning replace element's text... Prefer replacing with
		// nothing if no child elements.
	}
	return nil
}

func splitAttrSel(sel string) (path, attr string, ok bool) {
	i := strings.LastIndex(sel, "/@")
	if i < 0 {
		return "", "", false
	}
	return sel[:i], sel[i+2:], true
}

// findElement locates an element by absolute path. Positional predicates are
// supported via etree's path language. The path "/" refers to the document
// root element when present.
func findElement(doc *Document, sel string) *Element {
	if doc == nil {
		return nil
	}
	if sel == "" || sel == "/" {
		return doc.Root()
	}
	// Document embeds Element; absolute paths start from the document node.
	return doc.FindElement(sel)
}

// ReversePatch returns a patch that undoes patch when applied in reverse
// operation order. Returns an error if patch is nil.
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
				name := op.SelectAttrValue("name", "")
				rem := diff.CreateElement("remove")
				rem.CreateAttr("sel", sel+"/@"+name)
				continue
			}
			rem := diff.CreateElement("remove")
			rem.CreateAttr("sel", sel)
		case "remove":
			if strings.HasSuffix(sel, "/text()") {
				rep := diff.CreateElement("replace")
				rep.CreateAttr("sel", sel)
				continue
			}
			if attrPath, attrName, ok := splitAttrSel(sel); ok {
				add := diff.CreateElement("add")
				add.CreateAttr("sel", attrPath)
				add.CreateAttr("type", "attribute")
				add.CreateAttr("name", attrName)
				continue
			}
			add := diff.CreateElement("add")
			add.CreateAttr("sel", sel)
			for _, c := range op.ChildElements() {
				add.AddChild(c.Copy())
			}
			if t := op.Text(); t != "" && len(op.ChildElements()) == 0 {
				add.SetText(t)
			}
		case "replace":
			rep := diff.CreateElement("replace")
			rep.CreateAttr("sel", sel)
			for _, c := range op.ChildElements() {
				rep.AddChild(c.Copy())
			}
			if t := op.Text(); t != "" && len(op.ChildElements()) == 0 {
				rep.SetText(t)
			}
		}
	}
	return out, nil
}

// Merge3Way performs a three-way merge of ours and theirs against base.
// The returned document's Metadata is populated with merge.base, merge.ours,
// and merge.theirs set to each input's root element tag. Returns an error if
// any document is nil.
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
		}
		winning := oursOps
		if opts.DefaultResolution == ResolutionTheirs {
			winning = theirsOps
		}
		// Apply all ops from the non-winning side that are not in conflict,
		// then all winning-side ops (including conflict winners).
		losing := theirsOps
		if opts.DefaultResolution == ResolutionTheirs {
			losing = oursOps
		}
		applyOpsFiltered(merged, losing, conflictPaths)
		applyOpsFiltered(merged, winning, nil)
	} else {
		oursConflict := opsInConflict(oursOps, conflictPaths)
		theirsConflict := opsInConflict(theirsOps, conflictPaths)
		_ = oursConflict
		_ = theirsConflict
		applyOpsFiltered(merged, oursOps, conflictPaths)
		applyOpsFiltered(merged, theirsOps, conflictPaths)
	}

	return merged, conflicts, nil
}

// Merge3Way merges ours and theirs against this (base) document.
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

func applyOpsFiltered(doc *Document, ops []DiffOperation, skipPaths map[string]bool) {
	filtered := make([]DiffOperation, 0, len(ops))
	for _, op := range ops {
		p := op.Path
		if op.Type == OpMove {
			p = op.OldPath
		}
		if skipPaths != nil && pathAffected(p, skipPaths) {
			continue
		}
		filtered = append(filtered, op)
	}
	patch := GeneratePatch(filtered)
	_ = ApplyPatch(doc, patch)
}

func pathAffected(path string, skip map[string]bool) bool {
	if skip[path] {
		return true
	}
	for sp := range skip {
		if sp == path || strings.HasPrefix(path, sp+"/") || strings.HasPrefix(sp, path+"/") {
			return true
		}
	}
	return false
}

func opsInConflict(ops []DiffOperation, conflictPaths map[string]bool) []DiffOperation {
	var out []DiffOperation
	for _, op := range ops {
		p := op.Path
		if op.Type == OpMove {
			p = op.OldPath
		}
		if pathAffected(p, conflictPaths) {
			out = append(out, op)
		}
	}
	return out
}

func detectConflicts(ours, theirs []DiffOperation) []MergeConflict {
	var conflicts []MergeConflict

	type opKey struct {
		path string
		attr string
		typ  OpType
	}

	oursByPath := indexOps(ours)
	theirsByPath := indexOps(theirs)

	seen := make(map[string]bool)

	for _, o := range ours {
		for _, t := range theirs {
			c, ok := classifyConflict(o, t)
			if !ok {
				continue
			}
			key := c.Path + "|" + c.Type.String()
			if o.AttrName != "" {
				key += "|" + o.AttrName
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			conflicts = append(conflicts, c)
		}
	}

	_ = oursByPath
	_ = theirsByPath
	_ = opKey{}
	return conflicts
}

func indexOps(ops []DiffOperation) map[string][]DiffOperation {
	m := make(map[string][]DiffOperation)
	for _, op := range ops {
		p := op.Path
		if op.Type == OpMove {
			p = op.OldPath
		}
		m[p] = append(m[p], op)
	}
	return m
}

func classifyConflict(o, t DiffOperation) (MergeConflict, bool) {
	oPath := o.Path
	if o.Type == OpMove {
		oPath = o.OldPath
	}
	tPath := t.Path
	if t.Type == OpMove {
		tPath = t.OldPath
	}

	// ConflictBothModified: same path, same op types.
	if oPath == tPath && o.Type == t.Type {
		if o.Type == OpUpdateAttr && o.AttrName != t.AttrName {
			return MergeConflict{}, false
		}
		if o.Type == OpAdd || o.Type == OpRemove {
			// Same-type add/remove at same path may still conflict.
		}
		switch o.Type {
		case OpUpdateText, OpUpdateAttr, OpReplace, OpAdd:
			return MergeConflict{
				Path:        oPath,
				BaseValue:   o.OldValue,
				OursValue:   o.NewValue,
				TheirsValue: t.NewValue,
				Type:        ConflictBothModified,
			}, true
		}
	}

	// ConflictModifyDelete: text/attr modification vs removal.
	if isModifyOp(o) && t.Type == OpRemove && (oPath == tPath || strings.HasPrefix(oPath, tPath+"/")) {
		return MergeConflict{
			Path:        tPath,
			BaseValue:   o.OldValue,
			OursValue:   o.NewValue,
			TheirsValue: nil,
			Type:        ConflictModifyDelete,
		}, true
	}
	if isModifyOp(t) && o.Type == OpRemove && (tPath == oPath || strings.HasPrefix(tPath, oPath+"/")) {
		return MergeConflict{
			Path:        oPath,
			BaseValue:   t.OldValue,
			OursValue:   nil,
			TheirsValue: t.NewValue,
			Type:        ConflictModifyDelete,
		}, true
	}

	// ConflictStructural: one side removes an element while the other
	// adds/removes children under it (not text/attr).
	// OpAdd.Path is the parent path, so an add under the removed element has
	// Path equal to the remove path.
	underOrAt := func(child, parent string) bool {
		return child == parent || strings.HasPrefix(child, parent+"/")
	}
	if o.Type == OpRemove && isStructuralOp(t) && t.Type != OpRemove && underOrAt(tPath, oPath) {
		return MergeConflict{
			Path:        oPath,
			OursValue:   o.OldValue,
			TheirsValue: t.NewValue,
			Type:        ConflictStructural,
		}, true
	}
	if t.Type == OpRemove && isStructuralOp(o) && o.Type != OpRemove && underOrAt(oPath, tPath) {
		return MergeConflict{
			Path:        tPath,
			OursValue:   o.NewValue,
			TheirsValue: t.OldValue,
			Type:        ConflictStructural,
		}, true
	}
	// Both remove/add structural changes under the same removed subtree:
	// remove vs remove-of-child.
	if o.Type == OpRemove && t.Type == OpRemove {
		if strings.HasPrefix(tPath, oPath+"/") || strings.HasPrefix(oPath, tPath+"/") {
			parent := oPath
			if strings.HasPrefix(oPath, tPath+"/") {
				parent = tPath
			}
			return MergeConflict{
				Path:        parent,
				OursValue:   o.OldValue,
				TheirsValue: t.OldValue,
				Type:        ConflictStructural,
			}, true
		}
	}

	return MergeConflict{}, false
}

func isModifyOp(op DiffOperation) bool {
	return op.Type == OpUpdateText || op.Type == OpUpdateAttr
}

func isStructuralOp(op DiffOperation) bool {
	return op.Type == OpAdd || op.Type == OpRemove || op.Type == OpReplace || op.Type == OpMove
}
