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
	"strconv"
	"strings"
)

// ErrNilDocument is returned when a nil Document is passed to Diff,
// ApplyPatch, Merge3Way, or ReversePatch.
var ErrNilDocument = errors.New("etree: nil document")

// Patch namespace URI used by GeneratePatch.
const PatchOpsNamespace = "urn:ietf:params:xml:ns:patch-ops"

// OpType identifies the kind of a DiffOperation.
type OpType int

const (
	OpAdd OpType = iota
	OpRemove
	OpReplace
	OpMove
	OpUpdateAttr
	OpUpdateText
)

// String returns the lowercase name of the operation type.
func (t OpType) String() string {
	switch t {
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
		return fmt.Sprintf("optype(%d)", int(t))
	}
}

// DiffOperation describes a single difference between two documents.
//
// Value semantics:
//   - OpAdd.NewValue holds the *Element to append
//   - OpRemove.OldValue holds the removed *Element
//   - OpReplace OldValue/NewValue hold *Element
//   - OpUpdateText values are strings
//   - OpUpdateAttr values are attribute value strings; a nil OldValue
//     means the attribute is new; a nil NewValue means the attribute
//     was removed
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
	name := strings.ToUpper(op.Type.String())
	switch op.Type {
	case OpMove:
		return fmt.Sprintf("%s %s -> %s", name, op.OldPath, op.NewPath)
	case OpUpdateAttr:
		return fmt.Sprintf("%s %s @%s", name, op.Path, op.AttrName)
	default:
		return fmt.Sprintf("%s %s", name, op.Path)
	}
}

// IdentityMode controls how child elements are paired during a Diff.
type IdentityMode int

const (
	// IdentityPosition pairs children by index.
	IdentityPosition IdentityMode = iota
	// IdentityKeyAttribute pairs children by a key attribute value only
	// (the element tag is not part of the matching key).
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

// DefaultDiffOptions returns the default DiffOptions:
// IdentityPosition, nil keys, IgnoreWhitespace=true, IgnoreOrder=false.
func DefaultDiffOptions() DiffOptions {
	return DiffOptions{
		IdentityMode:     IdentityPosition,
		KeyAttributes:    nil,
		IgnoreAttrs:      nil,
		IgnoreWhitespace: true,
		IgnoreOrder:      false,
	}
}

// ConflictType classifies a MergeConflict.
type ConflictType int

const (
	// ConflictBothModified: both sides changed the same path with the same op types.
	ConflictBothModified ConflictType = iota
	// ConflictModifyDelete: one side modified text/attr while the other removed.
	ConflictModifyDelete
	// ConflictStructural: one side removes an element while the other
	// performs a structural add/remove under it.
	ConflictStructural
)

// String returns the conflict type name.
func (t ConflictType) String() string {
	switch t {
	case ConflictBothModified:
		return "both-modified"
	case ConflictModifyDelete:
		return "modify-delete"
	case ConflictStructural:
		return "structural"
	default:
		return fmt.Sprintf("conflict(%d)", int(t))
	}
}

// Resolution selects which side wins when resolving a merge conflict.
type Resolution int

const (
	ResolutionOurs Resolution = iota
	ResolutionTheirs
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

// Resolve marks the conflict resolved and sets Resolution according to
// the chosen Resolution strategy. For ResolutionCustom, customValue is used.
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
	DefaultResolution Resolution
	AutoResolve       bool
}

// DefaultMergeOptions returns ResolutionOurs with AutoResolve=false.
func DefaultMergeOptions() MergeOptions {
	return MergeOptions{
		DefaultResolution: ResolutionOurs,
		AutoResolve:       false,
	}
}

// DiffSummary summarizes a slice of DiffOperations.
type DiffSummary struct {
	additions     int
	removals      int
	modifications int
	moves         int
}

// NewDiffSummary builds a DiffSummary from ops.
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

// Modifications returns OpUpdateText + OpUpdateAttr + OpReplace counts.
func (s *DiffSummary) Modifications() int { return s.modifications }

// Moves returns the number of OpMove operations.
func (s *DiffSummary) Moves() int { return s.moves }

// Total returns the total number of operations.
func (s *DiffSummary) Total() int {
	return s.additions + s.removals + s.modifications + s.moves
}

// HasChanges reports whether any operations were recorded.
func (s *DiffSummary) HasChanges() bool { return s.Total() > 0 }

// String formats the summary.
func (s *DiffSummary) String() string {
	return fmt.Sprintf("%d additions, %d removals, %d modifications, %d moves",
		s.additions, s.removals, s.modifications, s.moves)
}

// DeepEqual reports whether two elements are recursively structurally equal
// (tag, namespace prefix, attributes, text, and child elements). It is
// nil-receiver safe: two nil elements are equal; nil vs non-nil are not.
func (e *Element) DeepEqual(other *Element) bool {
	return ElementsDeepEqual(e, other)
}

// ElementsDeepEqual is a standalone recursive structural comparison of two
// elements. Two nil elements are equal; nil vs non-nil are not.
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
	ignoreSet := ignoreAttrSet(ignore)
	am := filteredAttrMap(a, ignoreSet)
	bm := filteredAttrMap(b, ignoreSet)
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

func ignoreAttrSet(ignore []string) map[string]bool {
	m := make(map[string]bool, len(ignore))
	for _, k := range ignore {
		m[k] = true
	}
	return m
}

func filteredAttrMap(attrs []Attr, ignore map[string]bool) map[string]string {
	m := make(map[string]string, len(attrs))
	for _, a := range attrs {
		key := a.FullKey()
		if ignore[key] || ignore[a.Key] {
			continue
		}
		m[key] = a.Value
	}
	return m
}

// Diff compares base and target and returns the operations that transform
// base into target. Returns an error if either document is nil.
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
			Path:     elementPath(br),
			OldValue: br.Copy(),
		})
		return ops, nil
	}
	if br.Space != tr.Space || br.Tag != tr.Tag {
		ops = append(ops, DiffOperation{
			Type:     OpReplace,
			Path:     elementPath(br),
			OldValue: br.Copy(),
			NewValue: tr.Copy(),
		})
		return ops, nil
	}
	ops = append(ops, diffElements(br, tr, elementPath(br), opts)...)
	return ops, nil
}

func diffElements(base, target *Element, path string, opts DiffOptions) []DiffOperation {
	var ops []DiffOperation
	ops = append(ops, diffAttrs(base, target, path, opts)...)
	ops = append(ops, diffText(base, target, path, opts)...)
	ops = append(ops, diffChildren(base, target, path, opts)...)
	return ops
}

func diffAttrs(base, target *Element, path string, opts DiffOptions) []DiffOperation {
	var ops []DiffOperation
	ignore := ignoreAttrSet(opts.IgnoreAttrs)
	baseMap := filteredAttrMap(base.Attr, ignore)
	targetMap := filteredAttrMap(target.Attr, ignore)

	// Stable iteration order for determinism.
	keys := make([]string, 0, len(baseMap)+len(targetMap))
	seen := map[string]bool{}
	for k := range baseMap {
		keys = append(keys, k)
		seen[k] = true
	}
	for k := range targetMap {
		if !seen[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	for _, k := range keys {
		bv, bok := baseMap[k]
		tv, tok := targetMap[k]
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

func diffText(base, target *Element, path string, opts DiffOptions) []DiffOperation {
	bt, tt := base.Text(), target.Text()
	if opts.IgnoreWhitespace {
		bt = normalizeWS(bt)
		tt = normalizeWS(tt)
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

func normalizeWS(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func diffChildren(base, target *Element, parentPath string, opts DiffOptions) []DiffOperation {
	baseChildren := base.ChildElements()
	targetChildren := target.ChildElements()

	pairs, unmatchedBase, unmatchedTarget := pairChildren(baseChildren, targetChildren, opts)

	var ops []DiffOperation

	for _, idx := range unmatchedBase {
		child := baseChildren[idx]
		ops = append(ops, DiffOperation{
			Type:     OpRemove,
			Path:     elementPath(child),
			OldValue: child.Copy(),
		})
	}

	for _, idx := range unmatchedTarget {
		child := targetChildren[idx]
		ops = append(ops, DiffOperation{
			Type:     OpAdd,
			Path:     parentPath,
			NewValue: child.Copy(),
		})
	}

	for _, p := range pairs {
		b, t := baseChildren[p.bi], targetChildren[p.ti]
		bPath := elementPath(b)

		if opts.IdentityMode == IdentityKeyAttribute && (b.Space != t.Space || b.Tag != t.Tag) {
			ops = append(ops, DiffOperation{
				Type:     OpReplace,
				Path:     bPath,
				OldValue: b.Copy(),
				NewValue: t.Copy(),
			})
			continue
		}

		if !opts.IgnoreOrder && opts.IdentityMode == IdentityKeyAttribute && p.bi != p.ti {
			ops = append(ops, DiffOperation{
				Type:     OpMove,
				Path:     bPath,
				OldPath:  bPath,
				NewPath:  pathWithIndex(parentPath, t.FullTag(), siblingIndex(targetChildren, p.ti)),
				OldValue: b.Copy(),
			})
		}

		childPath := bPath
		ops = append(ops, diffElements(b, t, childPath, opts)...)
	}

	return ops
}

type childPair struct{ bi, ti int }

func pairChildren(base, target []*Element, opts DiffOptions) (pairs []childPair, unmatchedBase, unmatchedTarget []int) {
	usedB := make([]bool, len(base))
	usedT := make([]bool, len(target))

	switch opts.IdentityMode {
	case IdentityKeyAttribute:
		tByKey := map[string][]int{}
		for i, e := range target {
			k := keyAttrValue(e, opts.KeyAttributes)
			if k == "" {
				continue
			}
			tByKey[k] = append(tByKey[k], i)
		}
		for i, e := range base {
			k := keyAttrValue(e, opts.KeyAttributes)
			if k == "" {
				continue
			}
			list := tByKey[k]
			if len(list) == 0 {
				continue
			}
			j := list[0]
			tByKey[k] = list[1:]
			pairs = append(pairs, childPair{i, j})
			usedB[i], usedT[j] = true, true
		}
		// Fall through: remaining unmatched pair by position if IgnoreOrder is false,
		// or leave unmatched (adds/removes).
		if !opts.IgnoreOrder {
			pairByPosition(base, target, usedB, usedT, &pairs)
		} else {
			pairByEquality(base, target, usedB, usedT, &pairs)
		}

	case IdentityContentHash:
		tByHash := map[string][]int{}
		for i, e := range target {
			h := elementHash(e, opts)
			tByHash[h] = append(tByHash[h], i)
		}
		for i, e := range base {
			h := elementHash(e, opts)
			list := tByHash[h]
			if len(list) == 0 {
				continue
			}
			j := list[0]
			tByHash[h] = list[1:]
			pairs = append(pairs, childPair{i, j})
			usedB[i], usedT[j] = true, true
		}
		if opts.IgnoreOrder {
			pairByEquality(base, target, usedB, usedT, &pairs)
		} else {
			pairByPosition(base, target, usedB, usedT, &pairs)
		}

	default: // IdentityPosition
		if opts.IgnoreOrder {
			pairByEquality(base, target, usedB, usedT, &pairs)
		} else {
			pairByPosition(base, target, usedB, usedT, &pairs)
		}
	}

	for i := range base {
		if !usedB[i] {
			unmatchedBase = append(unmatchedBase, i)
		}
	}
	for i := range target {
		if !usedT[i] {
			unmatchedTarget = append(unmatchedTarget, i)
		}
	}
	return pairs, unmatchedBase, unmatchedTarget
}

func pairByPosition(base, target []*Element, usedB, usedT []bool, pairs *[]childPair) {
	n := len(base)
	if len(target) < n {
		n = len(target)
	}
	for i := 0; i < n; i++ {
		if usedB[i] || usedT[i] {
			// Try next available at same relative slot.
			continue
		}
		*pairs = append(*pairs, childPair{i, i})
		usedB[i], usedT[i] = true, true
	}
	// Pair remaining by walking unused indices in order.
	ti := 0
	for bi := range base {
		if usedB[bi] {
			continue
		}
		for ti < len(target) && usedT[ti] {
			ti++
		}
		if ti >= len(target) {
			break
		}
		*pairs = append(*pairs, childPair{bi, ti})
		usedB[bi], usedT[ti] = true, true
		ti++
	}
}

func pairByEquality(base, target []*Element, usedB, usedT []bool, pairs *[]childPair) {
	for i, b := range base {
		if usedB[i] {
			continue
		}
		for j, t := range target {
			if usedT[j] {
				continue
			}
			if ElementsDeepEqual(b, t) || (b.Space == t.Space && b.Tag == t.Tag) {
				*pairs = append(*pairs, childPair{i, j})
				usedB[i], usedT[j] = true, true
				break
			}
		}
	}
}

func keyAttrValue(e *Element, keyAttrs map[string]string) string {
	if e == nil || keyAttrs == nil {
		return ""
	}
	attrName, ok := keyAttrs[e.FullTag()]
	if !ok {
		attrName, ok = keyAttrs[e.Tag]
	}
	if !ok {
		attrName, ok = keyAttrs["*"]
	}
	if !ok || attrName == "" {
		return ""
	}
	return e.SelectAttrValue(attrName, "")
}

func elementHash(e *Element, opts DiffOptions) string {
	h := sha256.New()
	writeElementHash(h, e, opts)
	return hex.EncodeToString(h.Sum(nil))
}

type hashWriter interface {
	Write(p []byte) (n int, err error)
}

func writeElementHash(h hashWriter, e *Element, opts DiffOptions) {
	h.Write([]byte(e.FullTag()))
	h.Write([]byte{0})
	ignore := ignoreAttrSet(opts.IgnoreAttrs)
	attrs := filteredAttrMap(e.Attr, ignore)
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
	text := e.Text()
	if opts.IgnoreWhitespace {
		text = normalizeWS(text)
	}
	h.Write([]byte(text))
	h.Write([]byte{0})
	for _, c := range e.ChildElements() {
		writeElementHash(h, c, opts)
		h.Write([]byte{0})
	}
}

// elementPath returns an absolute path with positional predicates among
// same-named siblings, e.g. /root[1]/child[2].
func elementPath(e *Element) string {
	if e == nil {
		return ""
	}
	var segs []string
	for seg := e; seg != nil && seg.Tag != ""; seg = seg.Parent() {
		idx := 1
		if p := seg.Parent(); p != nil {
			idx = sameTagIndex(p, seg) + 1
		} else {
			idx = 1
		}
		segs = append(segs, fmt.Sprintf("%s[%d]", seg.FullTag(), idx))
	}
	for i, j := 0, len(segs)-1; i < j; i, j = i+1, j-1 {
		segs[i], segs[j] = segs[j], segs[i]
	}
	return "/" + strings.Join(segs, "/")
}

func sameTagIndex(parent, child *Element) int {
	n := 0
	for _, t := range parent.Child {
		c, ok := t.(*Element)
		if !ok {
			continue
		}
		if c.Space == child.Space && c.Tag == child.Tag {
			if c == child {
				return n
			}
			n++
		}
	}
	return n
}

func siblingIndex(children []*Element, i int) int {
	if i < 0 || i >= len(children) {
		return 1
	}
	tag, space := children[i].Tag, children[i].Space
	n := 0
	for j := 0; j <= i; j++ {
		if children[j].Tag == tag && children[j].Space == space {
			n++
		}
	}
	return n
}

func pathWithIndex(parentPath, fullTag string, index int) string {
	if parentPath == "/" || parentPath == "" {
		return fmt.Sprintf("/%s[%d]", fullTag, index)
	}
	return fmt.Sprintf("%s/%s[%d]", parentPath, fullTag, index)
}

// GeneratePatch converts diff operations into an XML patch document using
// the urn:ietf:params:xml:ns:patch-ops vocabulary.
func GeneratePatch(ops []DiffOperation) *Document {
	doc := NewDocument()
	diff := doc.CreateElement("diff")
	diff.CreateAttr("xmlns", PatchOpsNamespace)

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
			sel := op.Path
			rem.CreateAttr("sel", sel)
			if el, ok := op.OldValue.(*Element); ok && el != nil {
				rem.AddChild(el.Copy())
			}

		case OpReplace:
			rep := diff.CreateElement("replace")
			rep.CreateAttr("sel", op.Path)
			if el, ok := op.NewValue.(*Element); ok && el != nil {
				rep.AddChild(el.Copy())
			} else if v, ok := op.NewValue.(string); ok {
				rep.SetText(v)
			}

		case OpUpdateText:
			rep := diff.CreateElement("replace")
			rep.CreateAttr("sel", op.Path+"/text()")
			if v, ok := op.NewValue.(string); ok {
				rep.SetText(v)
			}

		case OpUpdateAttr:
			if op.OldValue == nil {
				// New attribute.
				add := diff.CreateElement("add")
				add.CreateAttr("sel", op.Path)
				add.CreateAttr("type", "attribute")
				add.CreateAttr("name", op.AttrName)
				if v, ok := op.NewValue.(string); ok {
					add.SetText(v)
				}
			} else if op.NewValue == nil {
				rem := diff.CreateElement("remove")
				rem.CreateAttr("sel", op.Path+"/@"+op.AttrName)
			} else {
				rep := diff.CreateElement("replace")
				rep.CreateAttr("sel", op.Path+"/@"+op.AttrName)
				if v, ok := op.NewValue.(string); ok {
					rep.SetText(v)
				}
			}

		case OpMove:
			// Represent move as remove + add for patch portability.
			rem := diff.CreateElement("remove")
			rem.CreateAttr("sel", op.OldPath)
			if el, ok := op.OldValue.(*Element); ok && el != nil {
				rem.AddChild(el.Copy())
			}
			add := diff.CreateElement("add")
			parent, _ := splitParentSel(op.NewPath)
			add.CreateAttr("sel", parent)
			if el, ok := op.OldValue.(*Element); ok && el != nil {
				add.AddChild(el.Copy())
			}
		}
	}
	return doc
}

func splitParentSel(sel string) (parent, child string) {
	sel = strings.TrimSuffix(sel, "/")
	i := strings.LastIndex(sel, "/")
	if i <= 0 {
		return "/", sel
	}
	return sel[:i], sel[i+1:]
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

func applyAdd(doc *Document, op *Element, sel string) error {
	if op.SelectAttrValue("type", "") == "attribute" {
		parent, err := findBySel(doc, sel)
		if err != nil {
			return err
		}
		name := op.SelectAttrValue("name", "")
		if name == "" {
			return fmt.Errorf("etree: patch add attribute missing name")
		}
		parent.CreateAttr(name, op.Text())
		return nil
	}
	parent, err := findBySel(doc, sel)
	if err != nil {
		return err
	}
	for _, child := range op.ChildElements() {
		parent.AddChild(child.Copy())
	}
	// If add has only text (no element children), append as text.
	if len(op.ChildElements()) == 0 && op.Text() != "" {
		existing := parent.Text()
		parent.SetText(existing + op.Text())
	}
	return nil
}

func applyRemove(doc *Document, sel string) error {
	if strings.HasSuffix(sel, "/text()") {
		path := strings.TrimSuffix(sel, "/text()")
		el, err := findBySel(doc, path)
		if err != nil {
			return err
		}
		el.SetText("")
		return nil
	}
	if i := strings.LastIndex(sel, "/@"); i >= 0 {
		path, attr := sel[:i], sel[i+2:]
		el, err := findBySel(doc, path)
		if err != nil {
			return err
		}
		el.RemoveAttr(attr)
		return nil
	}
	el, err := findBySel(doc, sel)
	if err != nil {
		return err
	}
	if p := el.Parent(); p != nil {
		p.RemoveChild(el)
	} else if doc.Root() == el {
		doc.RemoveChild(el)
	}
	return nil
}

func applyReplace(doc *Document, op *Element, sel string) error {
	if strings.HasSuffix(sel, "/text()") {
		path := strings.TrimSuffix(sel, "/text()")
		el, err := findBySel(doc, path)
		if err != nil {
			return err
		}
		el.SetText(op.Text())
		return nil
	}
	if i := strings.LastIndex(sel, "/@"); i >= 0 {
		path, attr := sel[:i], sel[i+2:]
		el, err := findBySel(doc, path)
		if err != nil {
			return err
		}
		el.CreateAttr(attr, op.Text())
		return nil
	}
	el, err := findBySel(doc, sel)
	if err != nil {
		return err
	}
	children := op.ChildElements()
	if len(children) == 0 {
		// Replace element content/text only.
		el.SetText(op.Text())
		return nil
	}
	replacement := children[0].Copy()
	parent := el.Parent()
	if parent == nil {
		doc.SetRoot(replacement)
		return nil
	}
	idx := el.Index()
	parent.RemoveChildAt(idx)
	parent.InsertChildAt(idx, replacement)
	return nil
}

// findBySel resolves a positional XPath-like sel against the document.
func findBySel(doc *Document, sel string) (*Element, error) {
	sel = strings.TrimSpace(sel)
	if sel == "" || sel == "/" {
		return &doc.Element, nil
	}
	// Prefer etree path engine which understands [n] filters.
	el := doc.FindElement(sel)
	if el != nil {
		return el, nil
	}
	// Manual walk for paths like /a[1]/b[2]
	el, err := walkSel(&doc.Element, sel)
	if err != nil {
		return nil, err
	}
	if el == nil {
		return nil, fmt.Errorf("etree: patch sel not found: %s", sel)
	}
	return el, nil
}

func walkSel(from *Element, sel string) (*Element, error) {
	sel = strings.TrimPrefix(sel, "/")
	if sel == "" {
		return from, nil
	}
	parts := strings.Split(sel, "/")
	cur := from
	// If from is the document element (Tag==""), start from its children / root.
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		name, index := parseSelStep(part)
		var candidates []*Element
		if cur.Tag == "" {
			// Document node: search its child elements.
			for _, c := range cur.ChildElements() {
				if name == "*" || c.FullTag() == name || c.Tag == name {
					candidates = append(candidates, c)
				}
			}
		} else {
			for _, c := range cur.ChildElements() {
				if name == "*" || c.FullTag() == name || c.Tag == name {
					candidates = append(candidates, c)
				}
			}
		}
		if index < 1 || index > len(candidates) {
			return nil, fmt.Errorf("etree: patch sel not found at %s", part)
		}
		cur = candidates[index-1]
	}
	return cur, nil
}

func parseSelStep(step string) (name string, index int) {
	index = 1
	if i := strings.IndexByte(step, '['); i >= 0 {
		name = step[:i]
		j := strings.IndexByte(step[i:], ']')
		if j > 1 {
			if n, err := strconv.Atoi(step[i+1 : i+j]); err == nil {
				index = n
			}
		}
		return name, index
	}
	return step, 1
}

// ReversePatch returns a patch that undoes patch. Operations are reversed
// in type and emitted in reverse order. Returns an error if patch is nil.
func ReversePatch(patch *Document) (*Document, error) {
	if patch == nil {
		return nil, ErrNilDocument
	}
	out := NewDocument()
	diff := out.CreateElement("diff")
	diff.CreateAttr("xmlns", PatchOpsNamespace)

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
			} else {
				// Invert add of children: remove each added child path,
				// or remove by reconstructing sel to the new child.
				children := op.ChildElements()
				if len(children) == 0 {
					rem := diff.CreateElement("remove")
					if strings.HasSuffix(sel, "/text()") {
						// Shouldn't happen for add; treat as text remove→replace handled elsewhere.
						rem.CreateAttr("sel", sel)
					} else {
						rem.CreateAttr("sel", sel)
					}
				} else {
					for _, ch := range children {
						rem := diff.CreateElement("remove")
						// Approximate: parent sel + child tag[last]
						rem.CreateAttr("sel", sel+"/"+ch.FullTag()+"[1]")
						rem.AddChild(ch.Copy())
					}
				}
			}

		case "remove":
			if strings.HasSuffix(sel, "/text()") {
				rep := diff.CreateElement("replace")
				rep.CreateAttr("sel", sel)
				// Restore text from stored content if present.
				rep.SetText(op.Text())
				if len(op.ChildElements()) == 0 && op.Text() == "" {
					// If remove stored the old text as character data of a child copy:
					for _, t := range op.Child {
						if cd, ok := t.(*CharData); ok {
							rep.SetText(cd.Data)
							break
						}
					}
				}
			} else if i := strings.LastIndex(sel, "/@"); i >= 0 {
				// Attribute remove → attribute add.
				path, attr := sel[:i], sel[i+2:]
				add := diff.CreateElement("add")
				add.CreateAttr("sel", path)
				add.CreateAttr("type", "attribute")
				add.CreateAttr("name", attr)
				add.SetText(op.Text())
			} else {
				add := diff.CreateElement("add")
				parent, _ := splitParentSel(sel)
				add.CreateAttr("sel", parent)
				for _, ch := range op.ChildElements() {
					add.AddChild(ch.Copy())
				}
				if len(op.ChildElements()) == 0 {
					// remove may have stored the element itself as child.
					// If not, nothing to re-add.
				}
			}

		case "replace":
			rep := diff.CreateElement("replace")
			rep.CreateAttr("sel", sel)
			// Keep as replace; copy previous content if stored as children/text.
			// Without old value available, copy current replace payload inverted is best-effort:
			// leave text empty and copy no children when we can't recover old value.
			if strings.HasSuffix(sel, "/text()") || strings.Contains(sel, "/@") {
				// Old value unknown; emit empty replace placeholder.
				rep.SetText("")
			} else {
				for _, ch := range op.ChildElements() {
					rep.AddChild(ch.Copy())
				}
				if len(op.ChildElements()) == 0 {
					rep.SetText(op.Text())
				}
			}
		}
	}
	return out, nil
}

// Merge3Way performs a three-way merge of ours and theirs against base.
// The returned document's Metadata is populated with merge.base, merge.ours,
// and merge.theirs root element tags. Returns an error if any document is nil.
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
	conflictPaths := map[string]bool{}
	for i := range conflicts {
		conflictPaths[conflicts[i].Path] = true
	}

	merged := base.Copy()
	if merged.Metadata == nil {
		merged.Metadata = map[string]string{}
	}
	merged.Metadata["merge.base"] = rootTag(base)
	merged.Metadata["merge.ours"] = rootTag(ours)
	merged.Metadata["merge.theirs"] = rootTag(theirs)

	applyOps := func(ops []DiffOperation, side string) {
		for _, op := range ops {
			if conflictPaths[op.Path] || (op.Type == OpMove && (conflictPaths[op.OldPath] || conflictPaths[op.NewPath])) {
				continue
			}
			// Skip ops under a conflicted path prefix.
			if underConflict(op.Path, conflictPaths) {
				continue
			}
			_ = side
			applyDiffOp(merged, op)
		}
	}
	applyOps(oursOps, "ours")
	applyOps(theirsOps, "theirs")

	if opts.AutoResolve {
		for i := range conflicts {
			c := &conflicts[i]
			c.Resolve(opts.DefaultResolution, nil)
			// Apply winning side's ops for this conflict path.
			var winner []DiffOperation
			switch opts.DefaultResolution {
			case ResolutionTheirs:
				winner = theirsOps
			default:
				winner = oursOps
			}
			for _, op := range winner {
				if op.Path == c.Path || strings.HasPrefix(op.Path, c.Path+"/") ||
					(op.Type == OpMove && (op.OldPath == c.Path || op.NewPath == c.Path)) {
					applyDiffOp(merged, op)
				}
			}
		}
	}

	return merged, conflicts, nil
}

func rootTag(d *Document) string {
	if d == nil || d.Root() == nil {
		return ""
	}
	return d.Root().FullTag()
}

func underConflict(path string, conflictPaths map[string]bool) bool {
	for p := range conflictPaths {
		if path == p || strings.HasPrefix(path, p+"/") || strings.HasPrefix(p, path+"/") {
			return true
		}
	}
	return false
}

func detectConflicts(ours, theirs []DiffOperation) []MergeConflict {
	var conflicts []MergeConflict
	seen := map[string]bool{}

	for _, o := range ours {
		for _, t := range theirs {
			ct, ok := classifyConflict(o, t)
			if !ok {
				continue
			}
			key := o.Path + "|" + ct.String() + "|" + o.Type.String() + "|" + t.Type.String()
			if seen[key] {
				continue
			}
			seen[key] = true
			conflicts = append(conflicts, MergeConflict{
				Path:        conflictPath(o, t),
				BaseValue:   firstNonNil(o.OldValue, t.OldValue),
				OursValue:   opNewOrOld(o),
				TheirsValue: opNewOrOld(t),
				Type:        ct,
			})
		}
	}
	return conflicts
}

func conflictPath(o, t DiffOperation) string {
	// Prefer the shorter / parent path for structural conflicts.
	if strings.HasPrefix(o.Path, t.Path+"/") {
		return t.Path
	}
	if strings.HasPrefix(t.Path, o.Path+"/") {
		return o.Path
	}
	return o.Path
}

func classifyConflict(o, t DiffOperation) (ConflictType, bool) {
	oPath, tPath := o.Path, t.Path
	if o.Type == OpMove {
		oPath = o.OldPath
	}
	if t.Type == OpMove {
		tPath = t.OldPath
	}

	samePath := oPath == tPath
	related := samePath || strings.HasPrefix(oPath, tPath+"/") || strings.HasPrefix(tPath, oPath+"/")

	if !related {
		// Same attribute on same element checked via path equality only.
		if o.Type == OpUpdateAttr && t.Type == OpUpdateAttr && o.Path == t.Path && o.AttrName == t.AttrName {
			return ConflictBothModified, true
		}
		return 0, false
	}

	// Modify vs delete.
	if isModifyOp(o) && t.Type == OpRemove && (samePath || strings.HasPrefix(oPath, tPath+"/")) {
		return ConflictModifyDelete, true
	}
	if isModifyOp(t) && o.Type == OpRemove && (samePath || strings.HasPrefix(tPath, oPath+"/")) {
		return ConflictModifyDelete, true
	}

	// Structural: one removal and other structural add/remove (not text/attr).
	if o.Type == OpRemove && isStructuralOp(t) && related {
		return ConflictStructural, true
	}
	if t.Type == OpRemove && isStructuralOp(o) && related {
		return ConflictStructural, true
	}

	// Both modified same path with same op types.
	if samePath && o.Type == t.Type {
		if o.Type == OpUpdateAttr && o.AttrName != t.AttrName {
			return 0, false
		}
		return ConflictBothModified, true
	}

	// Both modified overlapping paths with modification ops.
	if samePath && isModifyOp(o) && isModifyOp(t) {
		return ConflictBothModified, true
	}

	return 0, false
}

func isModifyOp(op DiffOperation) bool {
	return op.Type == OpUpdateText || op.Type == OpUpdateAttr || op.Type == OpReplace
}

func isStructuralOp(op DiffOperation) bool {
	return op.Type == OpAdd || op.Type == OpRemove || op.Type == OpReplace || op.Type == OpMove
}

func firstNonNil(a, b interface{}) interface{} {
	if a != nil {
		return a
	}
	return b
}

func opNewOrOld(op DiffOperation) interface{} {
	if op.NewValue != nil {
		return op.NewValue
	}
	return op.OldValue
}

func applyDiffOp(doc *Document, op DiffOperation) {
	switch op.Type {
	case OpAdd:
		parent, err := findBySel(doc, op.Path)
		if err != nil || parent == nil {
			return
		}
		if el, ok := op.NewValue.(*Element); ok && el != nil {
			parent.AddChild(el.Copy())
		}
	case OpRemove:
		el, err := findBySel(doc, op.Path)
		if err != nil || el == nil {
			return
		}
		if p := el.Parent(); p != nil {
			p.RemoveChild(el)
		}
	case OpReplace:
		el, err := findBySel(doc, op.Path)
		if err != nil || el == nil {
			return
		}
		neu, ok := op.NewValue.(*Element)
		if !ok || neu == nil {
			return
		}
		replacement := neu.Copy()
		parent := el.Parent()
		if parent == nil {
			doc.SetRoot(replacement)
			return
		}
		idx := el.Index()
		parent.RemoveChildAt(idx)
		parent.InsertChildAt(idx, replacement)
	case OpUpdateText:
		el, err := findBySel(doc, op.Path)
		if err != nil || el == nil {
			return
		}
		if v, ok := op.NewValue.(string); ok {
			el.SetText(v)
		}
	case OpUpdateAttr:
		el, err := findBySel(doc, op.Path)
		if err != nil || el == nil {
			return
		}
		if op.NewValue == nil {
			el.RemoveAttr(op.AttrName)
		} else if v, ok := op.NewValue.(string); ok {
			el.CreateAttr(op.AttrName, v)
		}
	case OpMove:
		el, err := findBySel(doc, op.OldPath)
		if err != nil || el == nil {
			return
		}
		cp := el.Copy()
		if p := el.Parent(); p != nil {
			p.RemoveChild(el)
		}
		parentPath, _ := splitParentSel(op.NewPath)
		parent, err := findBySel(doc, parentPath)
		if err != nil || parent == nil {
			return
		}
		parent.AddChild(cp)
	}
}

// Diff compares this document to other and returns the operations that
// transform this document into other.
func (d *Document) Diff(other *Document, opts DiffOptions) ([]DiffOperation, error) {
	return Diff(d, other, opts)
}

// Patch applies an XML patch document to this document.
func (d *Document) Patch(patch *Document) error {
	return ApplyPatch(d, patch)
}

// Merge3Way merges ours and theirs against this document as the base.
func (d *Document) Merge3Way(ours, theirs *Document, opts MergeOptions) (*Document, []MergeConflict, error) {
	return Merge3Way(d, ours, theirs, opts)
}
