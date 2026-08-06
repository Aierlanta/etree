// Copyright 2015-2026 Brett Vickers.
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

// PatchOpsNamespace is the XML namespace for IETF XML patch operations.
const PatchOpsNamespace = "urn:ietf:params:xml:ns:patch-ops"

// ErrNilDocument is returned when a required Document argument is nil.
var ErrNilDocument = errors.New("etree: document is nil")

// OpType describes the kind of difference between two documents.
type OpType int

const (
	// OpAdd indicates an element was added.
	OpAdd OpType = iota
	// OpRemove indicates an element was removed.
	OpRemove
	// OpReplace indicates an element was replaced.
	OpReplace
	// OpMove indicates an element changed position among siblings.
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
		return fmt.Sprintf("op(%d)", int(op))
	}
}

// DiffOperation describes a single difference discovered by Diff.
type DiffOperation struct {
	Type     OpType
	Path     string // for OpAdd: parent path; otherwise element path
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

// IdentityMode controls how sibling elements are paired during Diff.
type IdentityMode int

const (
	// IdentityPosition pairs children by index position.
	IdentityPosition IdentityMode = iota
	// IdentityKeyAttribute pairs children by a configured key attribute value
	// only (the element tag is not part of the matching key).
	IdentityKeyAttribute
	// IdentityContentHash pairs children by a structural content hash.
	IdentityContentHash
)

// DiffOptions configure Diff behavior.
type DiffOptions struct {
	IdentityMode     IdentityMode
	KeyAttributes    map[string]string // element tag -> attribute name used as identity key
	IgnoreAttrs      []string
	IgnoreWhitespace bool
	IgnoreOrder      bool
}

// DefaultDiffOptions returns the default DiffOptions.
func DefaultDiffOptions() DiffOptions {
	return DiffOptions{
		IdentityMode:     IdentityPosition,
		KeyAttributes:    nil,
		IgnoreWhitespace: true,
		IgnoreOrder:      false,
	}
}

// ConflictType classifies a three-way merge conflict.
type ConflictType int

const (
	// ConflictBothModified means both sides modified the same path with the same op types.
	ConflictBothModified ConflictType = iota
	// ConflictModifyDelete means one side modified text/attributes while the other removed.
	ConflictModifyDelete
	// ConflictStructural means one side removed an element while the other made
	// structural add/remove changes under it.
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
	// ResolutionOurs keeps our side's value.
	ResolutionOurs Resolution = iota
	// ResolutionTheirs keeps their side's value.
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
	}
}

// MergeOptions configure Merge3Way behavior.
type MergeOptions struct {
	DefaultResolution Resolution
	AutoResolve       bool
}

// DefaultMergeOptions returns the default MergeOptions.
func DefaultMergeOptions() MergeOptions {
	return MergeOptions{
		DefaultResolution: ResolutionOurs,
		AutoResolve:       false,
	}
}

// DiffSummary summarizes a list of DiffOperations.
type DiffSummary struct {
	additions     int
	removals      int
	modifications int
	moves         int
}

// NewDiffSummary builds a DiffSummary from a list of operations.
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

// Total returns the total number of operations.
func (s *DiffSummary) Total() int {
	return s.additions + s.removals + s.modifications + s.moves
}

// HasChanges reports whether any operations were recorded.
func (s *DiffSummary) HasChanges() bool { return s.Total() > 0 }

// String returns a human-readable summary.
func (s *DiffSummary) String() string {
	return fmt.Sprintf("%d additions, %d removals, %d modifications, %d moves",
		s.additions, s.removals, s.modifications, s.moves)
}

// DeepEqual reports whether e and other are recursively structurally equal.
// Two nil elements are equal; a nil element is not equal to a non-nil element.
func (e *Element) DeepEqual(other *Element) bool {
	return ElementsDeepEqual(e, other)
}

// ElementsDeepEqual reports whether a and b are recursively structurally equal.
// Comparison covers tag, namespace, attributes, text, and child elements.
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
	if !attrsEqual(a.Attr, b.Attr) {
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

func attrsEqual(a, b []Attr) bool {
	if len(a) != len(b) {
		return false
	}
	type key struct{ space, key, value string }
	counts := make(map[key]int, len(a))
	for _, attr := range a {
		counts[key{attr.Space, attr.Key, attr.Value}]++
	}
	for _, attr := range b {
		k := key{attr.Space, attr.Key, attr.Value}
		if counts[k] == 0 {
			return false
		}
		counts[k]--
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
	br, tr := base.Root(), target.Root()
	switch {
	case br == nil && tr == nil:
		return nil, nil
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
			Path:     positionalPath(br),
			OldValue: br.Copy(),
		})
		return ops, nil
	}
	ignore := makeIgnoreAttrSet(opts.IgnoreAttrs)
	diffElements(br, tr, positionalPath(br), &ops, opts, ignore)
	return ops, nil
}

// Diff compares this document to other using Diff.
func (d *Document) Diff(other *Document, opts DiffOptions) ([]DiffOperation, error) {
	return Diff(d, other, opts)
}

func makeIgnoreAttrSet(attrs []string) map[string]bool {
	if len(attrs) == 0 {
		return nil
	}
	m := make(map[string]bool, len(attrs))
	for _, a := range attrs {
		m[a] = true
	}
	return m
}

func normalizeText(s string, ignoreWS bool) string {
	if !ignoreWS {
		return s
	}
	return strings.Join(strings.Fields(s), " ")
}

func attrFullName(a Attr) string {
	if a.Space == "" {
		return a.Key
	}
	return a.Space + ":" + a.Key
}

func shouldIgnoreAttr(name string, ignore map[string]bool) bool {
	if ignore == nil {
		return false
	}
	if ignore[name] {
		return true
	}
	// Also check local name without prefix.
	_, key := spaceDecompose(name)
	return ignore[key]
}

func positionalPath(e *Element) string {
	if e == nil {
		return ""
	}
	var parts []string
	for seg := e; seg != nil && seg.Tag != ""; seg = seg.Parent() {
		parts = append(parts, positionalSegment(seg))
	}
	for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
		parts[i], parts[j] = parts[j], parts[i]
	}
	return "/" + strings.Join(parts, "/")
}

func positionalSegment(e *Element) string {
	tag := e.FullTag()
	parent := e.Parent()
	if parent == nil {
		return tag + "[1]"
	}
	index := 0
	for _, c := range parent.ChildElements() {
		if c.FullTag() == tag {
			index++
			if c == e {
				break
			}
		}
	}
	if index == 0 {
		index = 1
	}
	return tag + "[" + strconv.Itoa(index) + "]"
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

func diffElements(base, target *Element, path string, ops *[]DiffOperation, opts DiffOptions, ignore map[string]bool) {
	if base.Space != target.Space || base.Tag != target.Tag {
		*ops = append(*ops, DiffOperation{
			Type:     OpReplace,
			Path:     path,
			OldValue: base.Copy(),
			NewValue: target.Copy(),
		})
		return
	}

	diffAttrs(base, target, path, ops, ignore)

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

	switch opts.IdentityMode {
	case IdentityKeyAttribute:
		diffChildrenByKey(base, target, path, ops, opts, ignore)
	case IdentityContentHash:
		diffChildrenByHash(base, target, path, ops, opts, ignore)
	default:
		diffChildrenByPosition(base, target, path, ops, opts, ignore)
	}
}

func diffAttrs(base, target *Element, path string, ops *[]DiffOperation, ignore map[string]bool) {
	baseMap := make(map[string]string, len(base.Attr))
	for _, a := range base.Attr {
		name := attrFullName(a)
		if shouldIgnoreAttr(name, ignore) {
			continue
		}
		baseMap[name] = a.Value
	}
	targetMap := make(map[string]string, len(target.Attr))
	for _, a := range target.Attr {
		name := attrFullName(a)
		if shouldIgnoreAttr(name, ignore) {
			continue
		}
		targetMap[name] = a.Value
	}

	// Stable order for deterministic output.
	var names []string
	seen := make(map[string]bool)
	for name := range baseMap {
		names = append(names, name)
		seen[name] = true
	}
	for name := range targetMap {
		if !seen[name] {
			names = append(names, name)
		}
	}
	sort.Strings(names)

	for _, name := range names {
		bv, bok := baseMap[name]
		tv, tok := targetMap[name]
		switch {
		case !bok && tok:
			*ops = append(*ops, DiffOperation{
				Type:     OpUpdateAttr,
				Path:     path,
				AttrName: name,
				OldValue: nil,
				NewValue: tv,
			})
		case bok && !tok:
			*ops = append(*ops, DiffOperation{
				Type:     OpUpdateAttr,
				Path:     path,
				AttrName: name,
				OldValue: bv,
				NewValue: nil,
			})
		case bok && tok && bv != tv:
			*ops = append(*ops, DiffOperation{
				Type:     OpUpdateAttr,
				Path:     path,
				AttrName: name,
				OldValue: bv,
				NewValue: tv,
			})
		}
	}
}

func diffChildrenByPosition(base, target *Element, path string, ops *[]DiffOperation, opts DiffOptions, ignore map[string]bool) {
	bc := base.ChildElements()
	tc := target.ChildElements()
	n := len(bc)
	if len(tc) < n {
		n = len(tc)
	}
	for i := 0; i < n; i++ {
		if bc[i].Space != tc[i].Space || bc[i].Tag != tc[i].Tag {
			*ops = append(*ops, DiffOperation{
				Type:     OpReplace,
				Path:     positionalPathFromParent(path, bc[i], i, bc),
				OldValue: bc[i].Copy(),
				NewValue: tc[i].Copy(),
			})
			continue
		}
		diffElements(bc[i], tc[i], positionalPathFromParent(path, tc[i], i, tc), ops, opts, ignore)
	}
	for i := n; i < len(bc); i++ {
		*ops = append(*ops, DiffOperation{
			Type:     OpRemove,
			Path:     positionalPathFromParent(path, bc[i], i, bc),
			OldValue: bc[i].Copy(),
		})
	}
	for i := n; i < len(tc); i++ {
		*ops = append(*ops, DiffOperation{
			Type:     OpAdd,
			Path:     path,
			NewValue: tc[i].Copy(),
		})
	}
}

func positionalPathFromParent(parentPath string, child *Element, index int, siblings []*Element) string {
	tag := child.FullTag()
	pos := 0
	for i := 0; i <= index && i < len(siblings); i++ {
		if siblings[i].FullTag() == tag {
			pos++
		}
	}
	if pos == 0 {
		pos = 1
	}
	if parentPath == "/" {
		return "/" + tag + "[" + strconv.Itoa(pos) + "]"
	}
	return parentPath + "/" + tag + "[" + strconv.Itoa(pos) + "]"
}

func keyAttrName(e *Element, keys map[string]string) string {
	if keys == nil {
		return ""
	}
	if name, ok := keys[e.FullTag()]; ok {
		return name
	}
	if name, ok := keys[e.Tag]; ok {
		return name
	}
	if name, ok := keys["*"]; ok {
		return name
	}
	return ""
}

func elementKeyValue(e *Element, keys map[string]string) (string, bool) {
	attrName := keyAttrName(e, keys)
	if attrName == "" {
		return "", false
	}
	a := e.SelectAttr(attrName)
	if a == nil {
		return "", false
	}
	return a.Value, true
}

func diffChildrenByKey(base, target *Element, path string, ops *[]DiffOperation, opts DiffOptions, ignore map[string]bool) {
	bc := base.ChildElements()
	tc := target.ChildElements()

	type keyed struct {
		el    *Element
		index int
		key   string
	}

	baseByKey := make(map[string]keyed)
	var baseOrder []string
	var baseUnkeyed []keyed
	for i, c := range bc {
		if k, ok := elementKeyValue(c, opts.KeyAttributes); ok {
			baseByKey[k] = keyed{c, i, k}
			baseOrder = append(baseOrder, k)
		} else {
			baseUnkeyed = append(baseUnkeyed, keyed{c, i, ""})
		}
	}

	targetByKey := make(map[string]keyed)
	var targetOrder []string
	var targetUnkeyed []keyed
	for i, c := range tc {
		if k, ok := elementKeyValue(c, opts.KeyAttributes); ok {
			targetByKey[k] = keyed{c, i, k}
			targetOrder = append(targetOrder, k)
		} else {
			targetUnkeyed = append(targetUnkeyed, keyed{c, i, ""})
		}
	}

	matchedBase := make(map[string]bool)
	matchedTarget := make(map[string]bool)

	for _, k := range baseOrder {
		bk := baseByKey[k]
		tk, ok := targetByKey[k]
		if !ok {
			continue
		}
		matchedBase[k] = true
		matchedTarget[k] = true
		bPath := positionalPathFromParent(path, bk.el, bk.index, bc)
		tPath := positionalPathFromParent(path, tk.el, tk.index, tc)

		if !opts.IgnoreOrder && bk.index != tk.index {
			*ops = append(*ops, DiffOperation{
				Type:     OpMove,
				Path:     bPath,
				OldPath:  bPath,
				NewPath:  tPath,
				OldValue: bk.el.Copy(),
				NewValue: tk.el.Copy(),
			})
		}

		if bk.el.Space != tk.el.Space || bk.el.Tag != tk.el.Tag {
			// Same key value but different tags → OpReplace.
			*ops = append(*ops, DiffOperation{
				Type:     OpReplace,
				Path:     bPath,
				OldValue: bk.el.Copy(),
				NewValue: tk.el.Copy(),
			})
			continue
		}
		diffElements(bk.el, tk.el, tPath, ops, opts, ignore)
	}

	for _, k := range baseOrder {
		if matchedBase[k] {
			continue
		}
		bk := baseByKey[k]
		*ops = append(*ops, DiffOperation{
			Type:     OpRemove,
			Path:     positionalPathFromParent(path, bk.el, bk.index, bc),
			OldValue: bk.el.Copy(),
		})
	}
	for _, k := range targetOrder {
		if matchedTarget[k] {
			continue
		}
		tk := targetByKey[k]
		*ops = append(*ops, DiffOperation{
			Type:     OpAdd,
			Path:     path,
			NewValue: tk.el.Copy(),
		})
	}

	// Unkeyed children fall back to positional comparison.
	n := len(baseUnkeyed)
	if len(targetUnkeyed) < n {
		n = len(targetUnkeyed)
	}
	for i := 0; i < n; i++ {
		b := baseUnkeyed[i]
		t := targetUnkeyed[i]
		bPath := positionalPathFromParent(path, b.el, b.index, bc)
		tPath := positionalPathFromParent(path, t.el, t.index, tc)
		if b.el.Space != t.el.Space || b.el.Tag != t.el.Tag {
			*ops = append(*ops, DiffOperation{
				Type:     OpReplace,
				Path:     bPath,
				OldValue: b.el.Copy(),
				NewValue: t.el.Copy(),
			})
			continue
		}
		diffElements(b.el, t.el, tPath, ops, opts, ignore)
	}
	for i := n; i < len(baseUnkeyed); i++ {
		b := baseUnkeyed[i]
		*ops = append(*ops, DiffOperation{
			Type:     OpRemove,
			Path:     positionalPathFromParent(path, b.el, b.index, bc),
			OldValue: b.el.Copy(),
		})
	}
	for i := n; i < len(targetUnkeyed); i++ {
		t := targetUnkeyed[i]
		*ops = append(*ops, DiffOperation{
			Type:     OpAdd,
			Path:     path,
			NewValue: t.el.Copy(),
		})
	}
}

func contentHash(e *Element) string {
	h := sha256.New()
	writeHash(h, e)
	return hex.EncodeToString(h.Sum(nil))
}

func writeHash(h interface{ Write([]byte) (int, error) }, e *Element) {
	h.Write([]byte(e.Space))
	h.Write([]byte{0})
	h.Write([]byte(e.Tag))
	h.Write([]byte{0})
	attrs := append([]Attr(nil), e.Attr...)
	sort.Slice(attrs, func(i, j int) bool {
		ai, aj := attrFullName(attrs[i]), attrFullName(attrs[j])
		if ai != aj {
			return ai < aj
		}
		return attrs[i].Value < attrs[j].Value
	})
	for _, a := range attrs {
		h.Write([]byte(attrFullName(a)))
		h.Write([]byte{0})
		h.Write([]byte(a.Value))
		h.Write([]byte{0})
	}
	h.Write([]byte(e.Text()))
	h.Write([]byte{0})
	for _, c := range e.ChildElements() {
		writeHash(h, c)
	}
}

func diffChildrenByHash(base, target *Element, path string, ops *[]DiffOperation, opts DiffOptions, ignore map[string]bool) {
	bc := base.ChildElements()
	tc := target.ChildElements()

	type hashed struct {
		el    *Element
		index int
		hash  string
	}

	baseHashes := make([]hashed, len(bc))
	baseByHash := make(map[string][]int)
	for i, c := range bc {
		hash := contentHash(c)
		baseHashes[i] = hashed{c, i, hash}
		baseByHash[hash] = append(baseByHash[hash], i)
	}

	targetUsed := make([]bool, len(tc))
	baseUsed := make([]bool, len(bc))

	for ti, tchild := range tc {
		th := contentHash(tchild)
		candidates := baseByHash[th]
		for _, bi := range candidates {
			if baseUsed[bi] {
				continue
			}
			baseUsed[bi] = true
			targetUsed[ti] = true
			// Identical content hash means structurally equal; no further ops.
			_ = path
			break
		}
	}

	// Remaining unpaired: try recursive compare by leftover positional pairing,
	// then remove/add.
	var remainBase []hashed
	for i, h := range baseHashes {
		if !baseUsed[i] {
			remainBase = append(remainBase, h)
		}
	}
	var remainTarget []hashed
	for i, c := range tc {
		if !targetUsed[i] {
			remainTarget = append(remainTarget, hashed{c, i, contentHash(c)})
		}
	}

	n := len(remainBase)
	if len(remainTarget) < n {
		n = len(remainTarget)
	}
	for i := 0; i < n; i++ {
		b := remainBase[i]
		t := remainTarget[i]
		bPath := positionalPathFromParent(path, b.el, b.index, bc)
		tPath := positionalPathFromParent(path, t.el, t.index, tc)
		if b.el.Space != t.el.Space || b.el.Tag != t.el.Tag {
			*ops = append(*ops, DiffOperation{
				Type:     OpReplace,
				Path:     bPath,
				OldValue: b.el.Copy(),
				NewValue: t.el.Copy(),
			})
			continue
		}
		diffElements(b.el, t.el, tPath, ops, opts, ignore)
	}
	for i := n; i < len(remainBase); i++ {
		b := remainBase[i]
		*ops = append(*ops, DiffOperation{
			Type:     OpRemove,
			Path:     positionalPathFromParent(path, b.el, b.index, bc),
			OldValue: b.el.Copy(),
		})
	}
	for i := n; i < len(remainTarget); i++ {
		t := remainTarget[i]
		*ops = append(*ops, DiffOperation{
			Type:     OpAdd,
			Path:     path,
			NewValue: t.el.Copy(),
		})
	}
}

// GeneratePatch converts DiffOperations into an IETF XML patch document.
func GeneratePatch(ops []DiffOperation) *Document {
	doc := NewDocument()
	diff := doc.CreateElement("diff")
	diff.CreateAttr("xmlns", PatchOpsNamespace)

	for _, op := range ops {
		switch op.Type {
		case OpAdd:
			el := diff.CreateElement("add")
			el.CreateAttr("sel", op.Path)
			if child, ok := op.NewValue.(*Element); ok && child != nil {
				el.AddChild(child.Copy())
			}
		case OpRemove:
			el := diff.CreateElement("remove")
			el.CreateAttr("sel", op.Path)
			if child, ok := op.OldValue.(*Element); ok && child != nil {
				el.AddChild(child.Copy())
			}
		case OpReplace:
			el := diff.CreateElement("replace")
			el.CreateAttr("sel", op.Path)
			if child, ok := op.NewValue.(*Element); ok && child != nil {
				el.AddChild(child.Copy())
			}
		case OpUpdateText:
			el := diff.CreateElement("replace")
			el.CreateAttr("sel", op.Path+"/text()")
			if v, ok := op.NewValue.(string); ok {
				el.SetText(v)
			}
		case OpUpdateAttr:
			if op.OldValue == nil {
				// New attribute.
				el := diff.CreateElement("add")
				el.CreateAttr("sel", op.Path)
				el.CreateAttr("type", "attribute")
				el.CreateAttr("name", op.AttrName)
				if v, ok := op.NewValue.(string); ok {
					el.SetText(v)
				}
			} else if op.NewValue == nil {
				// Attribute removed.
				el := diff.CreateElement("remove")
				el.CreateAttr("sel", op.Path+"/@"+op.AttrName)
			} else {
				el := diff.CreateElement("replace")
				el.CreateAttr("sel", op.Path+"/@"+op.AttrName)
				if v, ok := op.NewValue.(string); ok {
					el.SetText(v)
				}
			}
		case OpMove:
			// Represent moves as remove + add for patch compatibility.
			if op.OldPath != "" {
				rm := diff.CreateElement("remove")
				rm.CreateAttr("sel", op.OldPath)
				if child, ok := op.OldValue.(*Element); ok && child != nil {
					rm.AddChild(child.Copy())
				}
			}
			if op.NewPath != "" {
				parent := parentPathOf(op.NewPath)
				ad := diff.CreateElement("add")
				ad.CreateAttr("sel", parent)
				if child, ok := op.NewValue.(*Element); ok && child != nil {
					ad.AddChild(child.Copy())
				} else if child, ok := op.OldValue.(*Element); ok && child != nil {
					ad.AddChild(child.Copy())
				}
			}
		}
	}
	return doc
}

// ApplyPatch applies an IETF XML patch document to doc.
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
		if err := applyPatchOp(doc, op); err != nil {
			return err
		}
	}
	return nil
}

// Patch applies patch to this document.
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
		return fmt.Errorf("etree: unknown patch operation %q", op.FullTag())
	}
}

func applyAdd(doc *Document, op *Element, sel string) error {
	if op.SelectAttrValue("type", "") == "attribute" {
		name := op.SelectAttrValue("name", "")
		parent, err := findElementBySel(doc, sel)
		if err != nil {
			return err
		}
		if parent == nil {
			return fmt.Errorf("etree: add attribute: element not found: %s", sel)
		}
		parent.CreateAttr(name, op.Text())
		return nil
	}

	if strings.HasSuffix(sel, "/text()") {
		parentSel := strings.TrimSuffix(sel, "/text()")
		parent, err := findElementBySel(doc, parentSel)
		if err != nil {
			return err
		}
		if parent == nil {
			return fmt.Errorf("etree: add text: element not found: %s", parentSel)
		}
		parent.SetText(parent.Text() + op.Text())
		return nil
	}

	parent, err := findElementBySel(doc, sel)
	if err != nil {
		return err
	}
	if parent == nil {
		// Adding root.
		if sel == "/" || sel == "" {
			for _, c := range op.ChildElements() {
				doc.SetRoot(c.Copy())
			}
			return nil
		}
		return fmt.Errorf("etree: add: element not found: %s", sel)
	}
	for _, c := range op.ChildElements() {
		parent.AddChild(c.Copy())
	}
	// Also allow character data adds into element.
	if len(op.ChildElements()) == 0 && op.Text() != "" {
		parent.CreateText(op.Text())
	}
	return nil
}

func applyRemove(doc *Document, sel string) error {
	if strings.HasSuffix(sel, "/text()") {
		parentSel := strings.TrimSuffix(sel, "/text()")
		parent, err := findElementBySel(doc, parentSel)
		if err != nil {
			return err
		}
		if parent == nil {
			return fmt.Errorf("etree: remove text: element not found: %s", parentSel)
		}
		parent.SetText("")
		return nil
	}
	if i := strings.LastIndex(sel, "/@"); i >= 0 {
		parentSel := sel[:i]
		attrName := sel[i+2:]
		parent, err := findElementBySel(doc, parentSel)
		if err != nil {
			return err
		}
		if parent == nil {
			return fmt.Errorf("etree: remove attribute: element not found: %s", parentSel)
		}
		parent.RemoveAttr(attrName)
		return nil
	}
	el, err := findElementBySel(doc, sel)
	if err != nil {
		return err
	}
	if el == nil {
		return fmt.Errorf("etree: remove: element not found: %s", sel)
	}
	if el.Parent() == nil || el.Parent() == &doc.Element {
		// Removing root: clear document children elements.
		if r := doc.Root(); r == el {
			doc.RemoveChild(el)
		}
		return nil
	}
	el.Parent().RemoveChild(el)
	return nil
}

func applyReplace(doc *Document, op *Element, sel string) error {
	if strings.HasSuffix(sel, "/text()") {
		parentSel := strings.TrimSuffix(sel, "/text()")
		parent, err := findElementBySel(doc, parentSel)
		if err != nil {
			return err
		}
		if parent == nil {
			return fmt.Errorf("etree: replace text: element not found: %s", parentSel)
		}
		parent.SetText(op.Text())
		return nil
	}
	if i := strings.LastIndex(sel, "/@"); i >= 0 {
		parentSel := sel[:i]
		attrName := sel[i+2:]
		parent, err := findElementBySel(doc, parentSel)
		if err != nil {
			return err
		}
		if parent == nil {
			return fmt.Errorf("etree: replace attribute: element not found: %s", parentSel)
		}
		parent.CreateAttr(attrName, op.Text())
		return nil
	}
	el, err := findElementBySel(doc, sel)
	if err != nil {
		return err
	}
	if el == nil {
		return fmt.Errorf("etree: replace: element not found: %s", sel)
	}
	children := op.ChildElements()
	if len(children) == 0 {
		return fmt.Errorf("etree: replace: no replacement content for %s", sel)
	}
	replacement := children[0].Copy()
	parent := el.Parent()
	if parent == nil {
		return fmt.Errorf("etree: replace: element has no parent: %s", sel)
	}
	idx := el.Index()
	parent.RemoveChildAt(idx)
	parent.InsertChildAt(idx, replacement)
	return nil
}

func findElementBySel(doc *Document, sel string) (*Element, error) {
	if sel == "" || sel == "/" || sel == "." {
		return doc.Root(), nil
	}
	// Strip attribute / text suffixes are handled by callers.
	path, err := CompilePath(sel)
	if err != nil {
		return nil, err
	}
	return doc.FindElementPath(path), nil
}

// ReversePatch returns a patch that undoes the given patch.
// Operations are emitted in reverse order. Returns an error if patch is nil.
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
		reversePatchOp(diff, ops[i])
	}
	return out, nil
}

func reversePatchOp(diff, op *Element) {
	sel := op.SelectAttrValue("sel", "")
	switch op.Tag {
	case "add":
		if op.SelectAttrValue("type", "") == "attribute" {
			name := op.SelectAttrValue("name", "")
			el := diff.CreateElement("remove")
			el.CreateAttr("sel", sel+"/@"+name)
			return
		}
		// Element add → remove of each added child under sel.
		children := op.ChildElements()
		if len(children) == 0 {
			el := diff.CreateElement("remove")
			el.CreateAttr("sel", sel)
			return
		}
		// Emit removes in reverse child order so applying reverse undoes adds.
		tagCounts := make(map[string]int)
		for _, c := range children {
			tagCounts[c.FullTag()]++
		}
		// Positions among siblings of same tag within the add payload,
		// assuming they were appended in order onto an empty relative slot.
		seen := make(map[string]int)
		positions := make([]int, len(children))
		for i, c := range children {
			tag := c.FullTag()
			seen[tag]++
			positions[i] = seen[tag]
		}
		for i := len(children) - 1; i >= 0; i-- {
			c := children[i]
			el := diff.CreateElement("remove")
			childSel := sel
			if childSel == "/" {
				childSel = "/" + c.FullTag() + "[" + strconv.Itoa(positions[i]) + "]"
			} else {
				childSel = sel + "/" + c.FullTag() + "[" + strconv.Itoa(positions[i]) + "]"
			}
			el.CreateAttr("sel", childSel)
			el.AddChild(c.Copy())
		}
	case "remove":
		if strings.HasSuffix(sel, "/text()") {
			el := diff.CreateElement("replace")
			el.CreateAttr("sel", sel)
			if len(op.ChildElements()) == 0 {
				el.SetText(op.Text())
			}
			return
		}
		if i := strings.LastIndex(sel, "/@"); i >= 0 {
			parentSel := sel[:i]
			attrName := sel[i+2:]
			el := diff.CreateElement("add")
			el.CreateAttr("sel", parentSel)
			el.CreateAttr("type", "attribute")
			el.CreateAttr("name", attrName)
			el.SetText(op.Text())
			return
		}
		// Element remove → add under parent.
		parent := parentPathOf(sel)
		el := diff.CreateElement("add")
		el.CreateAttr("sel", parent)
		for _, c := range op.ChildElements() {
			el.AddChild(c.Copy())
		}
	case "replace":
		el := diff.CreateElement("replace")
		el.CreateAttr("sel", sel)
		for _, c := range op.ChildElements() {
			el.AddChild(c.Copy())
		}
		if len(op.ChildElements()) == 0 {
			el.SetText(op.Text())
		}
	}
}

// Merge3Way performs a three-way merge of ours and theirs against base.
// Returns an error if any document is nil. The returned document's Metadata
// is populated with merge.base, merge.ours, and merge.theirs root tags.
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

	conflictPaths := make(map[string]bool)
	for _, c := range conflicts {
		conflictPaths[c.Path] = true
	}

	// Apply non-conflicting ops from both sides. For conflicts, apply the
	// resolved side when AutoResolve (or already Resolved).
	applyMergedOps(merged, oursOps, theirsOps, conflicts, opts)

	return merged, conflicts, nil
}

// Merge3Way merges ours and theirs against this document as the base.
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

func opPathKey(op DiffOperation) string {
	switch op.Type {
	case OpMove:
		if op.OldPath != "" {
			return op.OldPath
		}
		return op.Path
	case OpUpdateAttr:
		return op.Path + "/@" + op.AttrName
	case OpUpdateText:
		return op.Path + "/text()"
	default:
		return op.Path
	}
}

func detectConflicts(ours, theirs []DiffOperation) []MergeConflict {
	oursByPath := indexOpsByPath(ours)
	theirsByPath := indexOpsByPath(theirs)

	var conflicts []MergeConflict
	seen := make(map[string]bool)

	for path, oList := range oursByPath {
		tList, ok := theirsByPath[path]
		if !ok {
			// Check structural: ours removes something theirs modifies under.
			continue
		}
		for _, o := range oList {
			for _, t := range tList {
				key := path + "|" + o.Type.String() + "|" + t.Type.String()
				if seen[key] {
					continue
				}
				ct, conflict := classifyConflict(o, t)
				if !conflict {
					// Same change on both sides is not a conflict.
					if opsEquivalent(o, t) {
						continue
					}
					// Different non-conflicting? still conflict if both modify.
					if o.Type == t.Type {
						ct = ConflictBothModified
					} else {
						continue
					}
				}
				seen[key] = true
				conflicts = append(conflicts, MergeConflict{
					Path:        path,
					BaseValue:   o.OldValue,
					OursValue:   o.NewValue,
					TheirsValue: t.NewValue,
					Type:        ct,
				})
			}
		}
	}

	// Structural conflicts: one side removes an element, the other
	// adds/removes children under that path.
	conflicts = append(conflicts, detectStructuralConflicts(ours, theirs)...)
	conflicts = append(conflicts, detectStructuralConflicts(theirs, ours)...)

	// Deduplicate by path+type.
	return dedupeConflicts(conflicts)
}

func indexOpsByPath(ops []DiffOperation) map[string][]DiffOperation {
	m := make(map[string][]DiffOperation)
	for _, op := range ops {
		key := op.Path
		if op.Type == OpUpdateAttr {
			key = op.Path
		}
		m[key] = append(m[key], op)
		m[opPathKey(op)] = append(m[opPathKey(op)], op)
	}
	return m
}

func opsEquivalent(a, b DiffOperation) bool {
	if a.Type != b.Type {
		return false
	}
	switch a.Type {
	case OpUpdateText, OpUpdateAttr:
		return a.AttrName == b.AttrName && a.NewValue == b.NewValue
	case OpAdd, OpReplace:
		ae, aok := a.NewValue.(*Element)
		be, bok := b.NewValue.(*Element)
		if aok && bok {
			return ElementsDeepEqual(ae, be)
		}
		return false
	case OpRemove:
		return a.Path == b.Path
	default:
		return a.Path == b.Path && a.NewValue == b.NewValue
	}
}

func classifyConflict(o, t DiffOperation) (ConflictType, bool) {
	if opsEquivalent(o, t) {
		return 0, false
	}

	oMod := o.Type == OpUpdateText || o.Type == OpUpdateAttr
	tMod := t.Type == OpUpdateText || t.Type == OpUpdateAttr
	oDel := o.Type == OpRemove
	tDel := t.Type == OpRemove

	if (oMod && tDel) || (tMod && oDel) {
		return ConflictModifyDelete, true
	}
	if o.Type == t.Type {
		return ConflictBothModified, true
	}
	// Structural: removal vs structural add/remove (not text/attr).
	if (oDel && isStructuralOp(t)) || (tDel && isStructuralOp(o)) {
		return ConflictStructural, true
	}
	if oMod && tMod {
		return ConflictBothModified, true
	}
	return ConflictBothModified, true
}

func isStructuralOp(op DiffOperation) bool {
	return op.Type == OpAdd || op.Type == OpRemove || op.Type == OpReplace || op.Type == OpMove
}

func detectStructuralConflicts(sideA, sideB []DiffOperation) []MergeConflict {
	var conflicts []MergeConflict
	for _, a := range sideA {
		if a.Type != OpRemove {
			continue
		}
		for _, b := range sideB {
			if !isStructuralOp(b) || b.Type == OpUpdateText || b.Type == OpUpdateAttr {
				// Only structural add/remove under removed path.
			}
			if b.Type != OpAdd && b.Type != OpRemove {
				continue
			}
			// b operates under a.Path (child of removed element) or same path add.
			if b.Path == a.Path || strings.HasPrefix(b.Path, a.Path+"/") {
				if b.Type == OpRemove && b.Path == a.Path {
					continue // same remove
				}
				conflicts = append(conflicts, MergeConflict{
					Path:        a.Path,
					BaseValue:   a.OldValue,
					OursValue:   a.NewValue,
					TheirsValue: b.NewValue,
					Type:        ConflictStructural,
				})
			}
		}
	}
	return conflicts
}

func dedupeConflicts(in []MergeConflict) []MergeConflict {
	type key struct {
		path string
		typ  ConflictType
	}
	seen := make(map[key]bool)
	var out []MergeConflict
	for _, c := range in {
		k := key{c.Path, c.Type}
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, c)
	}
	return out
}

func applyMergedOps(merged *Document, oursOps, theirsOps []DiffOperation, conflicts []MergeConflict, opts MergeOptions) {
	conflictExact := make(map[string]*MergeConflict)
	for i := range conflicts {
		conflictExact[conflicts[i].Path] = &conflicts[i]
	}

	isConflicted := func(op DiffOperation) (*MergeConflict, bool) {
		if c, ok := conflictExact[op.Path]; ok {
			return c, true
		}
		if c, ok := conflictExact[opPathKey(op)]; ok {
			return c, true
		}
		// Prefix: structural under conflict path.
		for p, c := range conflictExact {
			if strings.HasPrefix(op.Path, p+"/") || strings.HasPrefix(p, op.Path+"/") {
				return c, true
			}
		}
		return nil, false
	}

	// Skip theirs ops that are equivalent to an ours op (already applied).
	oursKeys := make(map[string]DiffOperation, len(oursOps))
	for _, op := range oursOps {
		oursKeys[opPathKey(op)] = op
	}

	applySide := func(ops []DiffOperation, oursSide bool) {
		for _, op := range ops {
			if !oursSide {
				if o, ok := oursKeys[opPathKey(op)]; ok && opsEquivalent(o, op) {
					continue
				}
			}
			c, conflicted := isConflicted(op)
			if !conflicted {
				_ = applyDiffOp(merged, op)
				continue
			}
			if !c.Resolved {
				continue
			}
			// Apply only the winning side's op.
			winOurs := c.Resolution == c.OursValue
			if c.Resolution == c.TheirsValue {
				winOurs = false
			} else if opts.DefaultResolution == ResolutionOurs && c.Resolution == c.OursValue {
				winOurs = true
			} else if opts.DefaultResolution == ResolutionTheirs && c.Resolution == c.TheirsValue {
				winOurs = false
			} else if opts.DefaultResolution == ResolutionCustom {
				applyResolutionValue(merged, op, c.Resolution)
				continue
			}
			// Fall back to DefaultResolution when Resolution equals neither side pointer-wise.
			if c.Resolution != c.OursValue && c.Resolution != c.TheirsValue {
				winOurs = opts.DefaultResolution == ResolutionOurs
				if opts.DefaultResolution == ResolutionCustom {
					applyResolutionValue(merged, op, c.Resolution)
					continue
				}
			}
			if winOurs == oursSide {
				_ = applyDiffOp(merged, op)
			}
		}
	}

	applySide(oursOps, true)
	applySide(theirsOps, false)
}

func applyResolutionValue(doc *Document, op DiffOperation, value interface{}) {
	switch op.Type {
	case OpUpdateText:
		if s, ok := value.(string); ok {
			if el := doc.FindElement(op.Path); el != nil {
				el.SetText(s)
			}
		}
	case OpUpdateAttr:
		if s, ok := value.(string); ok {
			if el := doc.FindElement(op.Path); el != nil {
				el.CreateAttr(op.AttrName, s)
			}
		}
	case OpAdd, OpReplace:
		if el, ok := value.(*Element); ok {
			op.NewValue = el
			_ = applyDiffOp(doc, op)
		}
	}
}

func applyDiffOp(doc *Document, op DiffOperation) error {
	switch op.Type {
	case OpAdd:
		parent, err := findElementBySel(doc, op.Path)
		if err != nil {
			return err
		}
		child, _ := op.NewValue.(*Element)
		if child == nil {
			return nil
		}
		if parent == nil {
			if op.Path == "/" {
				doc.SetRoot(child.Copy())
			}
			return nil
		}
		parent.AddChild(child.Copy())
	case OpRemove:
		el, err := findElementBySel(doc, op.Path)
		if err != nil || el == nil {
			return err
		}
		if el.Parent() != nil {
			el.Parent().RemoveChild(el)
		}
	case OpReplace:
		el, err := findElementBySel(doc, op.Path)
		if err != nil || el == nil {
			return err
		}
		repl, _ := op.NewValue.(*Element)
		if repl == nil || el.Parent() == nil {
			return nil
		}
		idx := el.Index()
		parent := el.Parent()
		parent.RemoveChildAt(idx)
		parent.InsertChildAt(idx, repl.Copy())
	case OpUpdateText:
		el, err := findElementBySel(doc, op.Path)
		if err != nil || el == nil {
			return err
		}
		if s, ok := op.NewValue.(string); ok {
			el.SetText(s)
		}
	case OpUpdateAttr:
		el, err := findElementBySel(doc, op.Path)
		if err != nil || el == nil {
			return err
		}
		if op.NewValue == nil {
			el.RemoveAttr(op.AttrName)
		} else if s, ok := op.NewValue.(string); ok {
			el.CreateAttr(op.AttrName, s)
		}
	case OpMove:
		// Remove from old path and add under new parent.
		if op.OldPath != "" {
			el, err := findElementBySel(doc, op.OldPath)
			if err == nil && el != nil && el.Parent() != nil {
				el.Parent().RemoveChild(el)
			}
		}
		parent := parentPathOf(op.NewPath)
		p, err := findElementBySel(doc, parent)
		if err != nil || p == nil {
			return err
		}
		var child *Element
		if v, ok := op.NewValue.(*Element); ok && v != nil {
			child = v.Copy()
		} else if v, ok := op.OldValue.(*Element); ok && v != nil {
			child = v.Copy()
		}
		if child != nil {
			p.AddChild(child)
		}
	}
	return nil
}
