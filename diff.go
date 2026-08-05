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

// ErrNilDocument is returned when a nil Document is passed to Diff, ApplyPatch,
// Merge3Way, or ReversePatch.
var ErrNilDocument = errors.New("etree: nil document")

// IdentityMode selects how child elements are paired during a diff.
type IdentityMode int

const (
	// IdentityPosition pairs children by positional index.
	IdentityPosition IdentityMode = iota
	// IdentityKeyAttribute pairs children by a configured key attribute value
	// only (element tags are not part of the matching key).
	IdentityKeyAttribute
	// IdentityContentHash pairs children by a hash of their content.
	IdentityContentHash
)

// DiffOptions controls Diff behavior.
type DiffOptions struct {
	IdentityMode     IdentityMode
	KeyAttributes    map[string]string // element tag -> key attribute name
	IgnoreAttrs      []string
	IgnoreWhitespace bool
	IgnoreOrder      bool
}

// DefaultDiffOptions returns the default diff options.
func DefaultDiffOptions() DiffOptions {
	return DiffOptions{
		IdentityMode:     IdentityPosition,
		KeyAttributes:    nil,
		IgnoreWhitespace: true,
		IgnoreOrder:      false,
	}
}

// OpType is the kind of a DiffOperation.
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
		return fmt.Sprintf("op(%d)", int(op))
	}
}

// DiffOperation describes a single change between two documents.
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
		return fmt.Sprintf("%s %s -> %s", strings.ToUpper(op.Type.String()), op.OldPath, op.NewPath)
	case OpUpdateAttr:
		return fmt.Sprintf("%s %s @%s", strings.ToUpper(op.Type.String()), op.Path, op.AttrName)
	default:
		path := op.Path
		if path == "" {
			path = op.NewPath
		}
		return fmt.Sprintf("%s %s", strings.ToUpper(op.Type.String()), path)
	}
}

// DiffSummary summarizes a slice of DiffOperation values.
type DiffSummary struct {
	additions     int
	removals      int
	modifications int
	moves         int
}

// NewDiffSummary counts operations by category.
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

// Modifications returns the number of OpUpdateText, OpUpdateAttr, and OpReplace operations.
func (s *DiffSummary) Modifications() int { return s.modifications }

// Moves returns the number of OpMove operations.
func (s *DiffSummary) Moves() int { return s.moves }

// Total returns the total number of counted operations.
func (s *DiffSummary) Total() int {
	return s.additions + s.removals + s.modifications + s.moves
}

// HasChanges reports whether any operations were counted.
func (s *DiffSummary) HasChanges() bool { return s.Total() > 0 }

// String formats the summary counts.
func (s *DiffSummary) String() string {
	return fmt.Sprintf("%d additions, %d removals, %d modifications, %d moves",
		s.additions, s.removals, s.modifications, s.moves)
}

// ElementsDeepEqual reports whether two elements are recursively structurally equal.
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

// DeepEqual reports whether the receiver and other are recursively structurally
// equal (tag, namespace, attributes, text, children). It is nil-receiver safe.
func (e *Element) DeepEqual(other *Element) bool {
	return ElementsDeepEqual(e, other)
}

func attrsEqual(a, b []Attr, ignore map[string]bool) bool {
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

func attrMap(attrs []Attr, ignore map[string]bool) map[string]string {
	m := make(map[string]string, len(attrs))
	for _, a := range attrs {
		key := a.FullKey()
		if ignore != nil && (ignore[key] || ignore[a.Key]) {
			continue
		}
		m[key] = a.Value
	}
	return m
}

func ignoreAttrSet(names []string) map[string]bool {
	if len(names) == 0 {
		return nil
	}
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}

func normalizeText(s string, ignoreWS bool) string {
	if !ignoreWS {
		return s
	}
	return strings.Join(strings.Fields(s), " ")
}

// elementXPath returns an absolute path with positional predicates among
// same-named siblings, e.g. /root/child[1]/item[2].
func elementXPath(e *Element) string {
	if e == nil {
		return ""
	}
	var parts []string
	for seg := e; seg != nil && seg.Tag != ""; seg = seg.Parent() {
		parts = append(parts, fmt.Sprintf("%s[%d]", seg.FullTag(), sameTagIndex(seg)))
	}
	if len(parts) == 0 {
		return ""
	}
	for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
		parts[i], parts[j] = parts[j], parts[i]
	}
	return "/" + strings.Join(parts, "/")
}

func sameTagIndex(e *Element) int {
	parent := e.Parent()
	if parent == nil {
		return 1
	}
	n := 0
	for _, ch := range parent.Child {
		c, ok := ch.(*Element)
		if !ok {
			continue
		}
		if c.FullTag() == e.FullTag() {
			n++
			if c == e {
				return n
			}
		}
	}
	return 1
}

func contentHash(e *Element, ignore map[string]bool, ignoreWS bool) string {
	h := sha256.New()
	writeHash(h, e, ignore, ignoreWS)
	return hex.EncodeToString(h.Sum(nil))
}

func writeHash(h interface{ Write([]byte) (int, error) }, e *Element, ignore map[string]bool, ignoreWS bool) {
	if e == nil {
		return
	}
	h.Write([]byte(e.Space))
	h.Write([]byte{0})
	h.Write([]byte(e.Tag))
	h.Write([]byte{0})
	h.Write([]byte(normalizeText(e.Text(), ignoreWS)))
	h.Write([]byte{0})
	keys := make([]string, 0, len(e.Attr))
	am := attrMap(e.Attr, ignore)
	for k := range am {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		h.Write([]byte(k))
		h.Write([]byte{0})
		h.Write([]byte(am[k]))
		h.Write([]byte{0})
	}
	for _, c := range e.ChildElements() {
		writeHash(h, c, ignore, ignoreWS)
	}
}

func keyAttrFor(e *Element, keys map[string]string) string {
	if keys == nil || e == nil {
		return ""
	}
	if name, ok := keys[e.Tag]; ok {
		return name
	}
	if name, ok := keys[e.FullTag()]; ok {
		return name
	}
	if name, ok := keys["*"]; ok {
		return name
	}
	return ""
}

func elementKeyValue(e *Element, keys map[string]string) (string, bool) {
	name := keyAttrFor(e, keys)
	if name == "" {
		return "", false
	}
	a := e.SelectAttr(name)
	if a == nil {
		return "", false
	}
	return a.Value, true
}

// Diff computes the list of operations transforming base into target.
func Diff(base, target *Document, opts DiffOptions) ([]DiffOperation, error) {
	if base == nil || target == nil {
		return nil, ErrNilDocument
	}
	ignore := ignoreAttrSet(opts.IgnoreAttrs)
	var ops []DiffOperation
	br, tr := base.Root(), target.Root()
	switch {
	case br == nil && tr == nil:
		return nil, nil
	case br == nil:
		ops = append(ops, DiffOperation{
			Type:     OpAdd,
			Path:     "/",
			NewValue: tr.Copy(),
		})
	case tr == nil:
		ops = append(ops, DiffOperation{
			Type:     OpRemove,
			Path:     elementXPath(br),
			OldValue: br.Copy(),
		})
	default:
		diffPair(br, tr, elementXPath(br), elementXPath(tr), opts, ignore, &ops)
	}
	return ops, nil
}

// Diff compares this document to other.
func (d *Document) Diff(other *Document, opts DiffOptions) ([]DiffOperation, error) {
	return Diff(d, other, opts)
}

func diffPair(base, target *Element, basePath, targetPath string, opts DiffOptions, ignore map[string]bool, ops *[]DiffOperation) {
	if base.Space != target.Space || base.Tag != target.Tag {
		*ops = append(*ops, DiffOperation{
			Type:     OpReplace,
			Path:     basePath,
			OldValue: base.Copy(),
			NewValue: target.Copy(),
		})
		return
	}

	path := targetPath
	if path == "" {
		path = basePath
	}
	diffAttributes(base, target, path, ignore, ops)
	diffText(base, target, path, opts, ops)
	diffChildren(base, target, path, opts, ignore, ops)
}

func diffAttributes(base, target *Element, path string, ignore map[string]bool, ops *[]DiffOperation) {
	bm := attrMap(base.Attr, ignore)
	tm := attrMap(target.Attr, ignore)
	seen := make(map[string]bool)
	for k, tv := range tm {
		seen[k] = true
		bv, ok := bm[k]
		if !ok {
			*ops = append(*ops, DiffOperation{
				Type:     OpUpdateAttr,
				Path:     path,
				AttrName: k,
				OldValue: nil,
				NewValue: tv,
			})
			continue
		}
		if bv != tv {
			*ops = append(*ops, DiffOperation{
				Type:     OpUpdateAttr,
				Path:     path,
				AttrName: k,
				OldValue: bv,
				NewValue: tv,
			})
		}
	}
	for k, bv := range bm {
		if seen[k] {
			continue
		}
		*ops = append(*ops, DiffOperation{
			Type:     OpUpdateAttr,
			Path:     path,
			AttrName: k,
			OldValue: bv,
			NewValue: nil,
		})
	}
}

func diffText(base, target *Element, path string, opts DiffOptions, ops *[]DiffOperation) {
	bt := normalizeText(base.Text(), opts.IgnoreWhitespace)
	tt := normalizeText(target.Text(), opts.IgnoreWhitespace)
	if bt != tt {
		*ops = append(*ops, DiffOperation{
			Type:     OpUpdateText,
			Path:     path,
			OldValue: base.Text(),
			NewValue: target.Text(),
		})
	}
}

func diffChildren(base, target *Element, parentPath string, opts DiffOptions, ignore map[string]bool, ops *[]DiffOperation) {
	bc := base.ChildElements()
	tc := target.ChildElements()
	switch opts.IdentityMode {
	case IdentityKeyAttribute:
		diffChildrenByKey(bc, tc, parentPath, opts, ignore, ops)
	case IdentityContentHash:
		diffChildrenByHash(bc, tc, parentPath, opts, ignore, ops)
	default:
		diffChildrenByPosition(bc, tc, parentPath, opts, ignore, ops)
	}
}

func diffChildrenByPosition(bc, tc []*Element, parentPath string, opts DiffOptions, ignore map[string]bool, ops *[]DiffOperation) {
	n := len(bc)
	if len(tc) > n {
		n = len(tc)
	}
	for i := 0; i < n; i++ {
		switch {
		case i >= len(bc):
			*ops = append(*ops, DiffOperation{
				Type:     OpAdd,
				Path:     parentPath,
				NewValue: tc[i].Copy(),
			})
		case i >= len(tc):
			*ops = append(*ops, DiffOperation{
				Type:     OpRemove,
				Path:     elementXPath(bc[i]),
				OldValue: bc[i].Copy(),
			})
		default:
			bp := elementXPath(bc[i])
			tp := elementXPath(tc[i])
			if opts.IgnoreOrder {
				// Still compare by aligned position when using IdentityPosition.
			}
			diffPair(bc[i], tc[i], bp, tp, opts, ignore, ops)
		}
	}
}

func diffChildrenByKey(bc, tc []*Element, parentPath string, opts DiffOptions, ignore map[string]bool, ops *[]DiffOperation) {
	type keyed struct {
		el    *Element
		index int
		key   string
	}
	baseKeys := make(map[string]keyed)
	targetKeys := make(map[string]keyed)
	var baseRest, targetRest []*Element

	for i, e := range bc {
		if kv, ok := elementKeyValue(e, opts.KeyAttributes); ok {
			baseKeys[kv] = keyed{e, i, kv}
		} else {
			baseRest = append(baseRest, e)
		}
	}
	for i, e := range tc {
		if kv, ok := elementKeyValue(e, opts.KeyAttributes); ok {
			targetKeys[kv] = keyed{e, i, kv}
		} else {
			targetRest = append(targetRest, e)
		}
	}

	matchedTarget := make(map[string]bool)
	for kv, bk := range baseKeys {
		tk, ok := targetKeys[kv]
		if !ok {
			*ops = append(*ops, DiffOperation{
				Type:     OpRemove,
				Path:     elementXPath(bk.el),
				OldValue: bk.el.Copy(),
			})
			continue
		}
		matchedTarget[kv] = true
		bp := elementXPath(bk.el)
		tp := elementXPath(tk.el)
		if !opts.IgnoreOrder && bk.index != tk.index {
			*ops = append(*ops, DiffOperation{
				Type:     OpMove,
				Path:     bp,
				OldPath:  bp,
				NewPath:  tp,
				OldValue: bk.el.Copy(),
				NewValue: tk.el.Copy(),
			})
		}
		if bk.el.Space != tk.el.Space || bk.el.Tag != tk.el.Tag {
			*ops = append(*ops, DiffOperation{
				Type:     OpReplace,
				Path:     bp,
				OldValue: bk.el.Copy(),
				NewValue: tk.el.Copy(),
			})
			continue
		}
		diffPair(bk.el, tk.el, bp, tp, opts, ignore, ops)
	}
	for kv, tk := range targetKeys {
		if matchedTarget[kv] {
			continue
		}
		*ops = append(*ops, DiffOperation{
			Type:     OpAdd,
			Path:     parentPath,
			NewValue: tk.el.Copy(),
		})
	}

	// Unkeyed leftovers compared by position.
	diffChildrenByPosition(baseRest, targetRest, parentPath, opts, ignore, ops)
}

func diffChildrenByHash(bc, tc []*Element, parentPath string, opts DiffOptions, ignore map[string]bool, ops *[]DiffOperation) {
	type hashed struct {
		el    *Element
		index int
		hash  string
	}
	baseMap := make(map[string][]hashed)
	for i, e := range bc {
		h := contentHash(e, ignore, opts.IgnoreWhitespace)
		baseMap[h] = append(baseMap[h], hashed{e, i, h})
	}
	usedBase := make(map[*Element]bool)
	usedTarget := make(map[*Element]bool)

	for i, e := range tc {
		h := contentHash(e, ignore, opts.IgnoreWhitespace)
		list := baseMap[h]
		found := false
		for _, candidate := range list {
			if usedBase[candidate.el] {
				continue
			}
			usedBase[candidate.el] = true
			usedTarget[e] = true
			found = true
			// Identical content: no further ops (order ignored unless needed).
			_ = i
			break
		}
		if !found {
			continue
		}
	}

	for _, e := range bc {
		if usedBase[e] {
			continue
		}
		*ops = append(*ops, DiffOperation{
			Type:     OpRemove,
			Path:     elementXPath(e),
			OldValue: e.Copy(),
		})
	}
	for _, e := range tc {
		if usedTarget[e] {
			continue
		}
		*ops = append(*ops, DiffOperation{
			Type:     OpAdd,
			Path:     parentPath,
			NewValue: e.Copy(),
		})
	}
}
