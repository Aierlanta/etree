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

// ErrNilDocument is returned when a nil Document is passed to Diff,
// ApplyPatch, Merge3Way, or ReversePatch.
var ErrNilDocument = errors.New("etree: nil document")

// OpType identifies the kind of difference between two XML trees.
type OpType int

const (
	// OpAdd indicates a child element was added.
	OpAdd OpType = iota
	// OpRemove indicates an element was removed.
	OpRemove
	// OpReplace indicates an element was replaced wholesale.
	OpReplace
	// OpMove indicates an element changed position among its siblings.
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
//   - OpRemove.OldValue holds the removed *Element when available.
//   - OpReplace OldValue/NewValue hold *Element values.
//   - OpUpdateText OldValue/NewValue are strings.
//   - OpUpdateAttr OldValue/NewValue are attribute value strings;
//     OldValue is nil when the attribute is newly added, and NewValue is nil
//     when the attribute is removed.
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
		return fmt.Sprintf("UPDATE-ATTR %s @%s", op.Path, op.AttrName)
	case OpAdd:
		return fmt.Sprintf("ADD %s", op.Path)
	case OpRemove:
		return fmt.Sprintf("REMOVE %s", op.Path)
	case OpReplace:
		return fmt.Sprintf("REPLACE %s", op.Path)
	case OpUpdateText:
		return fmt.Sprintf("UPDATE-TEXT %s", op.Path)
	default:
		return fmt.Sprintf("%s %s", strings.ToUpper(op.Type.String()), op.Path)
	}
}

// IdentityMode controls how sibling elements are paired during a Diff.
type IdentityMode int

const (
	// IdentityPosition pairs children by index position.
	IdentityPosition IdentityMode = iota
	// IdentityKeyAttribute pairs children by a configured key attribute
	// value only (the element tag is not part of the matching key).
	IdentityKeyAttribute
	// IdentityContentHash pairs children by a structural content hash.
	IdentityContentHash
)

// DiffOptions configure Diff behavior.
type DiffOptions struct {
	// IdentityMode selects how sibling elements are matched.
	IdentityMode IdentityMode
	// KeyAttributes maps an element tag (or "*") to the attribute name used
	// as the identity key when IdentityMode is IdentityKeyAttribute.
	KeyAttributes map[string]string
	// IgnoreAttrs lists attribute names to ignore during comparison.
	IgnoreAttrs []string
	// IgnoreWhitespace collapses/trims whitespace when comparing text.
	IgnoreWhitespace bool
	// IgnoreOrder suppresses OpMove emission and matches without regard to
	// sibling order when using key or hash identity.
	IgnoreOrder bool
}

// DefaultDiffOptions returns the default Diff options:
// IdentityPosition, nil KeyAttributes, IgnoreWhitespace=true, IgnoreOrder=false.
func DefaultDiffOptions() DiffOptions {
	return DiffOptions{
		IdentityMode:     IdentityPosition,
		KeyAttributes:    nil,
		IgnoreAttrs:      nil,
		IgnoreWhitespace: true,
		IgnoreOrder:      false,
	}
}

// DiffSummary aggregates counts of DiffOperation kinds.
type DiffSummary struct {
	additions     int
	removals      int
	modifications int
	moves         int
}

// NewDiffSummary builds a DiffSummary from a slice of operations.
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

// HasChanges reports whether any operations were recorded.
func (s *DiffSummary) HasChanges() bool { return s.Total() > 0 }

// String formats the summary as
// "N additions, N removals, N modifications, N moves".
func (s *DiffSummary) String() string {
	return fmt.Sprintf("%d additions, %d removals, %d modifications, %d moves",
		s.additions, s.removals, s.modifications, s.moves)
}

// DeepEqual reports whether e and other are recursively structurally equal
// (tag, namespace prefix, attributes, text, and child elements). It is
// nil-receiver safe: two nil elements are equal; nil vs non-nil are not.
func (e *Element) DeepEqual(other *Element) bool {
	return ElementsDeepEqual(e, other)
}

// ElementsDeepEqual is a standalone nil-safe recursive structural comparison
// of two elements (tag, namespace prefix, attributes, text, children).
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
	ac := a.ChildElements()
	bc := b.ChildElements()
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
		if isIgnoredAttr(key, ignore) {
			continue
		}
		m[key] = a.Value
	}
	return m
}

func isIgnoredAttr(name string, ignore []string) bool {
	for _, ig := range ignore {
		if ig == name {
			return true
		}
		// Also match unprefixed forms.
		_, key := spaceDecompose(name)
		if ig == key {
			return true
		}
	}
	return false
}

// Diff compares base and target and returns the list of operations that
// transform base into target. Returns ErrNilDocument if either document is nil.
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
			Type:     OpRemove,
			Path:      elementXPath(br),
			OldValue: br.Copy(),
		})
		return ops, nil
	}
	ops = diffElements(br, tr, opts, ops)
	return ops, nil
}

// Diff compares this document to other using Diff.
func (d *Document) Diff(other *Document, opts DiffOptions) ([]DiffOperation, error) {
	return Diff(d, other, opts)
}

func diffElements(base, target *Element, opts DiffOptions, ops []DiffOperation) []DiffOperation {
	if base == nil || target == nil {
		return ops
	}

	bPath := elementXPath(base)

	// Attributes
	ops = diffAttrs(base, target, bPath, opts, ops)

	// Text
	ops = diffText(base, target, bPath, opts, ops)

	// Children
	bc := base.ChildElements()
	tc := target.ChildElements()
	ops = diffChildren(base, target, bc, tc, opts, ops)
	return ops
}

func diffAttrs(base, target *Element, path string, opts DiffOptions, ops []DiffOperation) []DiffOperation {
	bm := attrMap(base.Attr, opts.IgnoreAttrs)
	tm := attrMap(target.Attr, opts.IgnoreAttrs)

	// Collect keys
	keys := make(map[string]struct{}, len(bm)+len(tm))
	for k := range bm {
		keys[k] = struct{}{}
	}
	for k := range tm {
		keys[k] = struct{}{}
	}
	sorted := make([]string, 0, len(keys))
	for k := range keys {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)

	for _, k := range sorted {
		bv, bok := bm[k]
		tv, tok := tm[k]
		switch {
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
		case bok && tok && bv != tv:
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

func normalizeText(s string, ignoreWS bool) string {
	if !ignoreWS {
		return s
	}
	return strings.Join(strings.Fields(s), " ")
}

func diffText(base, target *Element, path string, opts DiffOptions, ops []DiffOperation) []DiffOperation {
	bt := normalizeText(base.Text(), opts.IgnoreWhitespace)
	tt := normalizeText(target.Text(), opts.IgnoreWhitespace)
	if bt != tt {
		ops = append(ops, DiffOperation{
			Type:     OpUpdateText,
			Path:     path,
			OldValue: base.Text(),
			NewValue: target.Text(),
		})
	}
	return ops
}

func diffChildren(parentBase, parentTarget *Element, bc, tc []*Element, opts DiffOptions, ops []DiffOperation) []DiffOperation {
	parentPath := elementXPath(parentBase)

	switch opts.IdentityMode {
	case IdentityKeyAttribute:
		return diffChildrenByKey(parentBase, parentTarget, bc, tc, parentPath, opts, ops)
	case IdentityContentHash:
		return diffChildrenByHash(parentBase, parentTarget, bc, tc, parentPath, opts, ops)
	default:
		return diffChildrenByPosition(parentBase, parentTarget, bc, tc, parentPath, opts, ops)
	}
}

func diffChildrenByPosition(parentBase, parentTarget *Element, bc, tc []*Element, parentPath string, opts DiffOptions, ops []DiffOperation) []DiffOperation {
	n := len(bc)
	if len(tc) > n {
		n = len(tc)
	}
	for i := 0; i < n; i++ {
		var b, t *Element
		if i < len(bc) {
			b = bc[i]
		}
		if i < len(tc) {
			t = tc[i]
		}
		switch {
		case b == nil && t != nil:
			ops = append(ops, DiffOperation{
				Type:     OpAdd,
				Path:     parentPath,
				NewValue: t.Copy(),
			})
		case b != nil && t == nil:
			ops = append(ops, DiffOperation{
				Type:     OpRemove,
				Path:     elementXPath(b),
				OldValue: b.Copy(),
			})
		case b != nil && t != nil:
			if b.Space != t.Space || b.Tag != t.Tag {
				ops = append(ops, DiffOperation{
					Type:     OpReplace,
					Path:     elementXPath(b),
					OldValue: b.Copy(),
					NewValue: t.Copy(),
				})
			} else {
				ops = diffElements(b, t, opts, ops)
			}
		}
	}
	return ops
}

func keyAttrName(e *Element, keys map[string]string) string {
	if keys == nil || e == nil {
		return ""
	}
	if v, ok := keys[e.Tag]; ok {
		return v
	}
	if v, ok := keys[e.FullTag()]; ok {
		return v
	}
	if v, ok := keys["*"]; ok {
		return v
	}
	return ""
}

func elementKeyValue(e *Element, keys map[string]string) (string, bool) {
	attr := keyAttrName(e, keys)
	if attr == "" {
		return "", false
	}
	for _, a := range e.Attr {
		if a.FullKey() == attr || a.Key == attr {
			return a.Value, true
		}
	}
	return "", false
}

func diffChildrenByKey(parentBase, parentTarget *Element, bc, tc []*Element, parentPath string, opts DiffOptions, ops []DiffOperation) []DiffOperation {
	type keyed struct {
		el  *Element
		idx int
		key string
	}

	baseKeyed := make([]keyed, 0, len(bc))
	baseByKey := make(map[string]keyed, len(bc))
	for i, e := range bc {
		k, ok := elementKeyValue(e, opts.KeyAttributes)
		if !ok {
			// Fall back to position for unmatched keys: treat as unique by index path.
			k = fmt.Sprintf("__pos:%d", i)
		}
		item := keyed{el: e, idx: i, key: k}
		baseKeyed = append(baseKeyed, item)
		baseByKey[k] = item
	}

	targetKeyed := make([]keyed, 0, len(tc))
	targetByKey := make(map[string]keyed, len(tc))
	for i, e := range tc {
		k, ok := elementKeyValue(e, opts.KeyAttributes)
		if !ok {
			k = fmt.Sprintf("__pos:%d", i)
		}
		item := keyed{el: e, idx: i, key: k}
		targetKeyed = append(targetKeyed, item)
		targetByKey[k] = item
	}

	matchedBase := make(map[string]bool)
	matchedTarget := make(map[string]bool)

	// Pair by key value only (tag not included).
	for k, tk := range targetByKey {
		if bk, ok := baseByKey[k]; ok {
			matchedBase[k] = true
			matchedTarget[k] = true
			b, t := bk.el, tk.el
			if b.Space != t.Space || b.Tag != t.Tag {
				ops = append(ops, DiffOperation{
					Type:     OpReplace,
					Path:     elementXPath(b),
					OldValue: b.Copy(),
					NewValue: t.Copy(),
				})
				continue
			}
			if !opts.IgnoreOrder && bk.idx != tk.idx {
				ops = append(ops, DiffOperation{
					Type:    OpMove,
					Path:    elementXPath(b),
					OldPath: elementXPath(b),
					NewPath: elementXPathAmong(parentTarget, t),
				})
			}
			ops = diffElements(b, t, opts, ops)
		}
	}

	// Removals
	for _, bk := range baseKeyed {
		if !matchedBase[bk.key] {
			ops = append(ops, DiffOperation{
				Type:     OpRemove,
				Path:     elementXPath(bk.el),
				OldValue: bk.el.Copy(),
			})
		}
	}

	// Additions
	for _, tk := range targetKeyed {
		if !matchedTarget[tk.key] {
			ops = append(ops, DiffOperation{
				Type:     OpAdd,
				Path:     parentPath,
				NewValue: tk.el.Copy(),
			})
		}
	}

	return ops
}

func diffChildrenByHash(parentBase, parentTarget *Element, bc, tc []*Element, parentPath string, opts DiffOptions, ops []DiffOperation) []DiffOperation {
	type hashed struct {
		el   *Element
		idx  int
		hash string
	}

	baseList := make([]hashed, 0, len(bc))
	baseByHash := map[string][]hashed{}
	for i, e := range bc {
		h := contentHash(e, opts)
		item := hashed{el: e, idx: i, hash: h}
		baseList = append(baseList, item)
		baseByHash[h] = append(baseByHash[h], item)
	}

	targetList := make([]hashed, 0, len(tc))
	usedBase := make(map[*Element]bool)
	usedTarget := make(map[*Element]bool)

	for i, e := range tc {
		h := contentHash(e, opts)
		item := hashed{el: e, idx: i, hash: h}
		targetList = append(targetList, item)
		if cands, ok := baseByHash[h]; ok {
			for _, c := range cands {
				if usedBase[c.el] {
					continue
				}
				usedBase[c.el] = true
				usedTarget[e] = true
				// OpMove is only emitted for IdentityKeyAttribute (not hash).
				ops = diffElements(c.el, e, opts, ops)
				break
			}
		}
	}

	for _, b := range baseList {
		if !usedBase[b.el] {
			ops = append(ops, DiffOperation{
				Type:     OpRemove,
				Path:     elementXPath(b.el),
				OldValue: b.el.Copy(),
			})
		}
	}
	for _, t := range targetList {
		if !usedTarget[t.el] {
			ops = append(ops, DiffOperation{
				Type:     OpAdd,
				Path:     parentPath,
				NewValue: t.el.Copy(),
			})
		}
	}
	return ops
}

func contentHash(e *Element, opts DiffOptions) string {
	h := sha256.New()
	var walk func(*Element)
	walk = func(el *Element) {
		if el == nil {
			return
		}
		h.Write([]byte(el.Space))
		h.Write([]byte{0})
		h.Write([]byte(el.Tag))
		h.Write([]byte{0})
		h.Write([]byte(normalizeText(el.Text(), opts.IgnoreWhitespace)))
		h.Write([]byte{0})
		attrs := attrMap(el.Attr, opts.IgnoreAttrs)
		keys := make([]string, 0, len(attrs))
		for k := range attrs {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			h.Write([]byte(k))
			h.Write([]byte{'='})
			h.Write([]byte(attrs[k]))
			h.Write([]byte{0})
		}
		for _, c := range el.ChildElements() {
			walk(c)
		}
		h.Write([]byte{0xff})
	}
	walk(e)
	return hex.EncodeToString(h.Sum(nil))
}

// elementXPath returns an absolute path with positional predicates among
// same-named sibling elements, e.g. /root[1]/item[2].
func elementXPath(e *Element) string {
	if e == nil {
		return ""
	}
	parts := []string{}
	for seg := e; seg != nil && seg.Tag != ""; seg = seg.Parent() {
		idx := sameTagIndex(seg)
		parts = append(parts, fmt.Sprintf("%s[%d]", seg.FullTag(), idx))
	}
	for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
		parts[i], parts[j] = parts[j], parts[i]
	}
	return "/" + strings.Join(parts, "/")
}

// elementXPathAmong returns the path for element e assuming it is (or will be)
// a child of parent, using parent's child list for indexing when e is not yet
// linked under parent.
func elementXPathAmong(parent, e *Element) string {
	if e == nil {
		return ""
	}
	if e.Parent() == parent {
		return elementXPath(e)
	}
	// Compute index among parent's children with same tag, including e if present.
	idx := 1
	found := false
	for _, c := range parent.ChildElements() {
		if c.FullTag() == e.FullTag() {
			if c == e {
				found = true
				break
			}
			idx++
		}
	}
	if !found {
		// Count how many same-tag children exist; e would be next or matched by identity.
		idx = 1
		for _, c := range parent.ChildElements() {
			if c.FullTag() == e.FullTag() {
				idx++
			}
		}
	}
	parentPath := elementXPath(parent)
	if parentPath == "" {
		return fmt.Sprintf("/%s[%d]", e.FullTag(), idx)
	}
	return fmt.Sprintf("%s/%s[%d]", parentPath, e.FullTag(), idx)
}

func sameTagIndex(e *Element) int {
	p := e.Parent()
	if p == nil {
		return 1
	}
	idx := 0
	for _, c := range p.ChildElements() {
		if c.FullTag() == e.FullTag() {
			idx++
			if c == e {
				return idx
			}
		}
	}
	return 1
}
