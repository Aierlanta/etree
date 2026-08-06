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

// OpType identifies the kind of difference between two XML trees.
type OpType int

const (
	// OpAdd indicates a child element was added.
	OpAdd OpType = iota
	// OpRemove indicates an element was removed.
	OpRemove
	// OpReplace indicates an element was replaced.
	OpReplace
	// OpMove indicates an element changed position among its siblings.
	OpMove
	// OpUpdateAttr indicates an attribute was added or modified.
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
//   - OpAdd.NewValue holds the *Element to append
//   - OpRemove.OldValue holds the removed *Element
//   - OpReplace.OldValue/NewValue hold *Element values
//   - OpUpdateText values are strings
//   - OpUpdateAttr values are attribute value strings; OldValue is nil when
//     the attribute is newly added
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
	typ := strings.ToUpper(op.Type.String())
	switch op.Type {
	case OpMove:
		return fmt.Sprintf("%s %s -> %s", typ, op.OldPath, op.NewPath)
	case OpUpdateAttr:
		return fmt.Sprintf("%s %s @%s", typ, op.Path, op.AttrName)
	default:
		return fmt.Sprintf("%s %s", typ, op.Path)
	}
}

// IdentityMode controls how sibling elements are paired during a diff.
type IdentityMode int

const (
	// IdentityPosition pairs child elements by index order.
	IdentityPosition IdentityMode = iota
	// IdentityKeyAttribute pairs children by a key attribute value only
	// (the element tag is not part of the matching key). Elements with
	// different tags but the same key value are paired and produce OpReplace.
	IdentityKeyAttribute
	// IdentityContentHash pairs children by a structural content hash.
	IdentityContentHash
)

// DiffOptions configure Diff behavior.
type DiffOptions struct {
	// IdentityMode selects how sibling elements are matched.
	IdentityMode IdentityMode

	// KeyAttributes maps an element tag to the attribute name used as that
	// element's identity key when IdentityMode is IdentityKeyAttribute.
	// A "*" entry applies to all tags without a more specific mapping.
	KeyAttributes map[string]string

	// IgnoreAttrs lists attribute names that should be ignored during
	// comparison.
	IgnoreAttrs []string

	// IgnoreWhitespace normalizes whitespace when comparing text.
	IgnoreWhitespace bool

	// IgnoreOrder ignores sibling order differences. OpMove is only produced
	// when IgnoreOrder is false, IdentityMode is IdentityKeyAttribute, and an
	// element's position changes.
	IgnoreOrder bool
}

// DefaultDiffOptions returns the default diff options:
// IdentityPosition, nil key attributes, IgnoreWhitespace true, IgnoreOrder false.
func DefaultDiffOptions() DiffOptions {
	return DiffOptions{
		IdentityMode:     IdentityPosition,
		KeyAttributes:    nil,
		IgnoreAttrs:      nil,
		IgnoreWhitespace: true,
		IgnoreOrder:      false,
	}
}

// DiffSummary summarizes a list of diff operations by category.
type DiffSummary struct {
	additions     int
	removals      int
	modifications int
	moves         int
}

// NewDiffSummary counts operations in ops by category.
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

// DeepEqual reports whether e and other are structurally equal: matching
// tag, namespace prefix, attributes, text, and child elements recursively.
// It is nil-receiver safe: two nil elements are equal; nil vs non-nil are not.
func (e *Element) DeepEqual(other *Element) bool {
	return ElementsDeepEqual(e, other)
}

// ElementsDeepEqual reports whether a and b are structurally equal.
// Two nil elements are equal; nil vs non-nil are not.
func ElementsDeepEqual(a, b *Element) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if a.Space != b.Space || a.Tag != b.Tag {
		return false
	}
	if a.Text() != b.Text() {
		return false
	}
	if !attrsDeepEqual(a.Attr, b.Attr, nil) {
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

// Diff compares base and target and returns the operations that transform
// base into target. Returns an error if either document is nil.
func Diff(base, target *Document, opts DiffOptions) ([]DiffOperation, error) {
	if base == nil || target == nil {
		return nil, ErrNilDocument
	}
	var ops []DiffOperation
	diffElements(base.Root(), target.Root(), "", &ops, opts)
	return ops, nil
}

// Diff compares this document to other using the given options.
func (d *Document) Diff(other *Document, opts DiffOptions) ([]DiffOperation, error) {
	return Diff(d, other, opts)
}

func diffElements(base, target *Element, parentPath string, ops *[]DiffOperation, opts DiffOptions) {
	switch {
	case base == nil && target == nil:
		return
	case base == nil && target != nil:
		// Adding a root (or unmatched) element: path is the parent.
		*ops = append(*ops, DiffOperation{
			Type:     OpAdd,
			Path:     parentPathOrRoot(parentPath),
			NewValue: target.Copy(),
		})
		return
	case base != nil && target == nil:
		*ops = append(*ops, DiffOperation{
			Type:     OpRemove,
			Path:     elementSelPath(base),
			OldValue: base.Copy(),
		})
		return
	}

	path := elementSelPath(base)

	// Different identity at this node → replace.
	if base.Space != target.Space || base.Tag != target.Tag {
		*ops = append(*ops, DiffOperation{
			Type:     OpReplace,
			Path:     path,
			OldValue: base.Copy(),
			NewValue: target.Copy(),
		})
		return
	}

	diffAttributes(base, target, path, ops, opts)
	diffText(base, target, path, ops, opts)
	diffChildren(base, target, path, ops, opts)
}

func parentPathOrRoot(parentPath string) string {
	if parentPath == "" {
		return "/"
	}
	return parentPath
}

func diffAttributes(base, target *Element, path string, ops *[]DiffOperation, opts DiffOptions) {
	ignore := ignoreAttrSet(opts.IgnoreAttrs)

	baseAttrs := map[string]string{}
	for _, a := range base.Attr {
		key := attrFullKey(a)
		if ignore[key] || ignore[a.Key] {
			continue
		}
		// Skip xmlns declarations for structural comparison stability.
		if a.Key == "xmlns" || a.Space == "xmlns" {
			continue
		}
		baseAttrs[key] = a.Value
	}

	targetAttrs := map[string]string{}
	for _, a := range target.Attr {
		key := attrFullKey(a)
		if ignore[key] || ignore[a.Key] {
			continue
		}
		if a.Key == "xmlns" || a.Space == "xmlns" {
			continue
		}
		targetAttrs[key] = a.Value
	}

	// Deterministic order for stable diffs.
	keys := make([]string, 0, len(baseAttrs)+len(targetAttrs))
	seen := map[string]bool{}
	for k := range baseAttrs {
		keys = append(keys, k)
		seen[k] = true
	}
	for k := range targetAttrs {
		if !seen[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	for _, k := range keys {
		bv, bok := baseAttrs[k]
		tv, tok := targetAttrs[k]
		switch {
		case !bok && tok:
			*ops = append(*ops, DiffOperation{
				Type:     OpUpdateAttr,
				Path:     path,
				AttrName: k,
				OldValue: nil,
				NewValue: tv,
			})
		case bok && !tok:
			*ops = append(*ops, DiffOperation{
				Type:     OpUpdateAttr,
				Path:     path,
				AttrName: k,
				OldValue: bv,
				NewValue: nil,
			})
		case bok && tok && bv != tv:
			*ops = append(*ops, DiffOperation{
				Type:     OpUpdateAttr,
				Path:     path,
				AttrName: k,
				OldValue: bv,
				NewValue: tv,
			})
		}
	}
}

func diffText(base, target *Element, path string, ops *[]DiffOperation, opts DiffOptions) {
	bt, tt := base.Text(), target.Text()
	if opts.IgnoreWhitespace {
		bt = normalizeWS(bt)
		tt = normalizeWS(tt)
	}
	if bt != tt {
		*ops = append(*ops, DiffOperation{
			Type:     OpUpdateText,
			Path:     path,
			OldValue: base.Text(),
			NewValue: target.Text(),
		})
	}
}

func diffChildren(base, target *Element, path string, ops *[]DiffOperation, opts DiffOptions) {
	bc := base.ChildElements()
	tc := target.ChildElements()

	switch opts.IdentityMode {
	case IdentityKeyAttribute:
		diffChildrenByKey(base, target, bc, tc, path, ops, opts)
	case IdentityContentHash:
		diffChildrenByHash(bc, tc, path, ops, opts)
	default:
		diffChildrenByPosition(bc, tc, path, ops, opts)
	}
}

func diffChildrenByPosition(bc, tc []*Element, parentPath string, ops *[]DiffOperation, opts DiffOptions) {
	n := len(bc)
	if len(tc) < n {
		n = len(tc)
	}
	for i := 0; i < n; i++ {
		if bc[i].Space != tc[i].Space || bc[i].Tag != tc[i].Tag {
			*ops = append(*ops, DiffOperation{
				Type:     OpReplace,
				Path:     elementSelPath(bc[i]),
				OldValue: bc[i].Copy(),
				NewValue: tc[i].Copy(),
			})
			continue
		}
		diffElements(bc[i], tc[i], parentPath, ops, opts)
	}
	for i := n; i < len(bc); i++ {
		*ops = append(*ops, DiffOperation{
			Type:     OpRemove,
			Path:     elementSelPath(bc[i]),
			OldValue: bc[i].Copy(),
		})
	}
	for i := n; i < len(tc); i++ {
		*ops = append(*ops, DiffOperation{
			Type:     OpAdd,
			Path:     parentPathOrRoot(parentPath),
			NewValue: tc[i].Copy(),
		})
	}
}

func diffChildrenByKey(base, target *Element, bc, tc []*Element, parentPath string, ops *[]DiffOperation, opts DiffOptions) {
	type keyed struct {
		elem  *Element
		index int
		key   string
	}

	baseKeys := make([]keyed, 0, len(bc))
	baseByKey := map[string]keyed{}
	for i, e := range bc {
		k, ok := elementKeyValue(e, opts.KeyAttributes)
		if !ok {
			// Fall back to position for unkeyed elements later.
			baseKeys = append(baseKeys, keyed{e, i, ""})
			continue
		}
		baseKeys = append(baseKeys, keyed{e, i, k})
		baseByKey[k] = keyed{e, i, k}
	}

	targetKeys := make([]keyed, 0, len(tc))
	targetByKey := map[string]keyed{}
	matchedBase := map[string]bool{}
	matchedTarget := map[int]bool{}

	for i, e := range tc {
		k, ok := elementKeyValue(e, opts.KeyAttributes)
		if !ok {
			targetKeys = append(targetKeys, keyed{e, i, ""})
			continue
		}
		targetKeys = append(targetKeys, keyed{e, i, k})
		targetByKey[k] = keyed{e, i, k}
	}

	// Pair by key value only (tag not included).
	for k, tk := range targetByKey {
		bk, ok := baseByKey[k]
		if !ok {
			continue
		}
		matchedBase[k] = true
		matchedTarget[tk.index] = true

		if !opts.IgnoreOrder && bk.index != tk.index {
			*ops = append(*ops, DiffOperation{
				Type:    OpMove,
				Path:    elementSelPath(bk.elem),
				OldPath: elementSelPath(bk.elem),
				NewPath: elementSelPathWithParent(target, tk.elem, tk.index),
			})
		}

		if bk.elem.Space != tk.elem.Space || bk.elem.Tag != tk.elem.Tag {
			*ops = append(*ops, DiffOperation{
				Type:     OpReplace,
				Path:     elementSelPath(bk.elem),
				OldValue: bk.elem.Copy(),
				NewValue: tk.elem.Copy(),
			})
			continue
		}
		diffElements(bk.elem, tk.elem, parentPath, ops, opts)
	}

	// Removals: base keys not matched.
	for k, bk := range baseByKey {
		if matchedBase[k] {
			continue
		}
		*ops = append(*ops, DiffOperation{
			Type:     OpRemove,
			Path:     elementSelPath(bk.elem),
			OldValue: bk.elem.Copy(),
		})
	}

	// Additions: target keys not matched.
	for k, tk := range targetByKey {
		if matchedBase[k] {
			continue
		}
		*ops = append(*ops, DiffOperation{
			Type:     OpAdd,
			Path:     parentPathOrRoot(parentPath),
			NewValue: tk.elem.Copy(),
		})
	}

	// Unkeyed leftovers: compare by remaining positional order.
	var unkeyedBase, unkeyedTarget []*Element
	for _, bk := range baseKeys {
		if bk.key == "" {
			unkeyedBase = append(unkeyedBase, bk.elem)
		}
	}
	for _, tk := range targetKeys {
		if tk.key == "" {
			unkeyedTarget = append(unkeyedTarget, tk.elem)
		}
	}
	if len(unkeyedBase) > 0 || len(unkeyedTarget) > 0 {
		diffChildrenByPosition(unkeyedBase, unkeyedTarget, parentPath, ops, opts)
	}
}

func diffChildrenByHash(bc, tc []*Element, parentPath string, ops *[]DiffOperation, opts DiffOptions) {
	type hashed struct {
		elem  *Element
		index int
		hash  string
	}

	baseList := make([]hashed, len(bc))
	baseByHash := map[string][]int{}
	for i, e := range bc {
		h := contentHash(e, opts)
		baseList[i] = hashed{e, i, h}
		baseByHash[h] = append(baseByHash[h], i)
	}

	matchedBase := make([]bool, len(bc))
	matchedTarget := make([]bool, len(tc))

	for i, e := range tc {
		h := contentHash(e, opts)
		idxs := baseByHash[h]
		found := -1
		for _, bi := range idxs {
			if !matchedBase[bi] {
				found = bi
				break
			}
		}
		if found < 0 {
			continue
		}
		matchedBase[found] = true
		matchedTarget[i] = true
		// Identical by hash — no further diff needed.
		_ = baseList[found]
	}

	for i, e := range bc {
		if matchedBase[i] {
			continue
		}
		*ops = append(*ops, DiffOperation{
			Type:     OpRemove,
			Path:     elementSelPath(e),
			OldValue: e.Copy(),
		})
	}
	for i, e := range tc {
		if matchedTarget[i] {
			continue
		}
		*ops = append(*ops, DiffOperation{
			Type:     OpAdd,
			Path:     parentPathOrRoot(parentPath),
			NewValue: e.Copy(),
		})
	}
}

func elementKeyValue(e *Element, keyAttrs map[string]string) (string, bool) {
	if e == nil || keyAttrs == nil {
		return "", false
	}
	attrName, ok := keyAttrs[e.Tag]
	if !ok {
		attrName, ok = keyAttrs[e.FullTag()]
	}
	if !ok {
		attrName, ok = keyAttrs["*"]
	}
	if !ok || attrName == "" {
		return "", false
	}
	a := e.SelectAttr(attrName)
	if a == nil {
		return "", false
	}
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

	ignore := ignoreAttrSet(opts.IgnoreAttrs)
	attrs := append([]Attr(nil), e.Attr...)
	sort.Slice(attrs, func(i, j int) bool {
		return attrFullKey(attrs[i]) < attrFullKey(attrs[j])
	})
	for _, a := range attrs {
		key := attrFullKey(a)
		if ignore[key] || ignore[a.Key] {
			continue
		}
		if a.Key == "xmlns" || a.Space == "xmlns" {
			continue
		}
		h.Write([]byte(key))
		h.Write([]byte{0})
		h.Write([]byte(a.Value))
		h.Write([]byte{0})
	}

	text := e.Text()
	if opts.IgnoreWhitespace {
		text = normalizeWS(text)
	}
	h.Write([]byte(text))
	h.Write([]byte{0})

	for _, c := range e.ChildElements() {
		writeHash(h, c, opts)
	}
}

func attrsDeepEqual(a, b []Attr, ignore map[string]bool) bool {
	am := map[string]string{}
	bm := map[string]string{}
	for _, attr := range a {
		key := attrFullKey(attr)
		if ignore != nil && (ignore[key] || ignore[attr.Key]) {
			continue
		}
		am[key] = attr.Value
	}
	for _, attr := range b {
		key := attrFullKey(attr)
		if ignore != nil && (ignore[key] || ignore[attr.Key]) {
			continue
		}
		bm[key] = attr.Value
	}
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

func attrFullKey(a Attr) string {
	if a.Space == "" {
		return a.Key
	}
	return a.Space + ":" + a.Key
}

func ignoreAttrSet(names []string) map[string]bool {
	m := map[string]bool{}
	for _, n := range names {
		m[n] = true
	}
	return m
}

func normalizeWS(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// elementSelPath returns an absolute XPath-like selector for e using
// positional predicates among same-tag siblings (1-based).
func elementSelPath(e *Element) string {
	if e == nil {
		return ""
	}
	var parts []string
	for seg := e; seg != nil; seg = seg.Parent() {
		if seg.Tag == "" {
			continue // document wrapper
		}
		parts = append(parts, fmt.Sprintf("%s[%d]", seg.FullTag(), sameTagIndex(seg)))
	}
	for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
		parts[i], parts[j] = parts[j], parts[i]
	}
	if len(parts) == 0 {
		return "/"
	}
	return "/" + strings.Join(parts, "/")
}

// elementSelPathWithParent builds a selector for elem as if it were a child
// of parent at the given child-element index (among all child elements).
func elementSelPathWithParent(parent, elem *Element, childElemIndex int) string {
	parentPath := elementSelPath(parent)
	// Count same-tag index among target siblings up to childElemIndex.
	count := 0
	siblings := parent.ChildElements()
	for i := 0; i <= childElemIndex && i < len(siblings); i++ {
		if siblings[i].FullTag() == elem.FullTag() {
			count++
		}
	}
	if count == 0 {
		count = 1
	}
	seg := fmt.Sprintf("%s[%d]", elem.FullTag(), count)
	if parentPath == "/" || parentPath == "" {
		return "/" + seg
	}
	return parentPath + "/" + seg
}

func sameTagIndex(e *Element) int {
	p := e.Parent()
	if p == nil {
		return 1
	}
	count := 0
	for _, c := range p.ChildElements() {
		if c.FullTag() == e.FullTag() {
			count++
			if c == e {
				return count
			}
		}
	}
	return 1
}

// rootTag returns the local tag of the document root, or "" if absent.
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
