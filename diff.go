// Copyright 2015-2019 Brett Vickers.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package etree

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
)

const patchNS = "urn:ietf:params:xml:ns:patch-ops"

// ErrNilDocument is returned when a Document argument is nil.
var ErrNilDocument = errors.New("etree: nil document")

// OpType identifies the kind of difference between two XML trees.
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
func (o OpType) String() string {
	switch o {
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
		return fmt.Sprintf("optype(%d)", int(o))
	}
}

// DiffOperation describes a single change that transforms a base document
// into a target document.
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

// IdentityMode controls how child elements are matched during a Diff.
type IdentityMode int

const (
	// IdentityPosition matches children by their positional index.
	IdentityPosition IdentityMode = iota
	// IdentityKeyAttribute matches children by a configured key attribute
	// value only (the element tag is not part of the matching key).
	IdentityKeyAttribute
	// IdentityContentHash matches children by a hash of their content.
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
	ConflictBothModified ConflictType = iota
	ConflictModifyDelete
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

// Resolve marks the conflict resolved and records the chosen value.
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

// Modifications returns the number of OpUpdateText, OpUpdateAttr and OpReplace
// operations.
func (s *DiffSummary) Modifications() int { return s.modifications }

// Moves returns the number of OpMove operations.
func (s *DiffSummary) Moves() int { return s.moves }

// Total returns the total number of operations.
func (s *DiffSummary) Total() int {
	return s.additions + s.removals + s.modifications + s.moves
}

// HasChanges reports whether any operations are present.
func (s *DiffSummary) HasChanges() bool { return s.Total() > 0 }

// String formats the summary counts.
func (s *DiffSummary) String() string {
	return fmt.Sprintf("%d additions, %d removals, %d modifications, %d moves",
		s.additions, s.removals, s.modifications, s.moves)
}

// DeepEqual reports whether e and other are recursively equal in tag,
// namespace, attributes, text and child elements. It is nil-receiver safe:
// two nil elements are equal; a nil and non-nil element are not.
func (e *Element) DeepEqual(other *Element) bool {
	return ElementsDeepEqual(e, other)
}

// ElementsDeepEqual reports whether a and b are recursively structurally
// equal. Two nil elements are equal; nil versus non-nil is not.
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
	type key struct{ space, key string }
	am := make(map[key]string, len(a))
	for _, attr := range a {
		if ignoreAttr(attr.FullKey(), ignore) {
			continue
		}
		am[key{attr.Space, attr.Key}] = attr.Value
	}
	bm := make(map[key]string, len(b))
	for _, attr := range b {
		if ignoreAttr(attr.FullKey(), ignore) {
			continue
		}
		bm[key{attr.Space, attr.Key}] = attr.Value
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

func ignoreAttr(fullKey string, ignore []string) bool {
	for _, ig := range ignore {
		if ig == fullKey {
			return true
		}
		_, key := spaceDecompose(fullKey)
		_, ikey := spaceDecompose(ig)
		if key == ig || key == ikey {
			return true
		}
	}
	return false
}

// Diff compares base and target and returns the operations that transform
// base into target.
func Diff(base, target *Document, opts DiffOptions) ([]DiffOperation, error) {
	if base == nil || target == nil {
		return nil, ErrNilDocument
	}
	var ops []DiffOperation
	br, tr := base.Root(), target.Root()
	if br == nil && tr == nil {
		return nil, nil
	}
	if br == nil {
		ops = append(ops, DiffOperation{
			Type:     OpAdd,
			Path:     "/",
			NewValue: tr.Copy(),
		})
		return ops, nil
	}
	if tr == nil {
		ops = append(ops, DiffOperation{
			Type:     OpRemove,
			Path:     elementPath(br),
			OldValue: br.Copy(),
		})
		return ops, nil
	}
	diffElements(br, tr, &ops, opts)
	return ops, nil
}

// Diff compares this document to other.
func (d *Document) Diff(other *Document, opts DiffOptions) ([]DiffOperation, error) {
	return Diff(d, other, opts)
}

func diffElements(base, target *Element, ops *[]DiffOperation, opts DiffOptions) {
	if base.Space != target.Space || base.Tag != target.Tag {
		*ops = append(*ops, DiffOperation{
			Type:     OpReplace,
			Path:     elementPath(base),
			OldValue: base.Copy(),
			NewValue: target.Copy(),
		})
		return
	}

	diffAttrs(base, target, ops, opts)
	diffText(base, target, ops, opts)
	diffChildren(base, target, ops, opts)
}

func diffAttrs(base, target *Element, ops *[]DiffOperation, opts DiffOptions) {
	type key struct{ space, key string }
	baseMap := map[key]string{}
	for _, a := range base.Attr {
		if ignoreAttr(a.FullKey(), opts.IgnoreAttrs) {
			continue
		}
		baseMap[key{a.Space, a.Key}] = a.Value
	}
	targetMap := map[key]string{}
	for _, a := range target.Attr {
		if ignoreAttr(a.FullKey(), opts.IgnoreAttrs) {
			continue
		}
		targetMap[key{a.Space, a.Key}] = a.Value
	}

	path := elementPath(base)
	for k, tv := range targetMap {
		name := attrFullKey(k.space, k.key)
		bv, ok := baseMap[k]
		if !ok {
			*ops = append(*ops, DiffOperation{
				Type:     OpUpdateAttr,
				Path:     path,
				AttrName: name,
				OldValue: nil,
				NewValue: tv,
			})
		} else if bv != tv {
			*ops = append(*ops, DiffOperation{
				Type:     OpUpdateAttr,
				Path:     path,
				AttrName: name,
				OldValue: bv,
				NewValue: tv,
			})
		}
	}
	for k, bv := range baseMap {
		if _, ok := targetMap[k]; !ok {
			name := attrFullKey(k.space, k.key)
			*ops = append(*ops, DiffOperation{
				Type:     OpUpdateAttr,
				Path:     path,
				AttrName: name,
				OldValue: bv,
				NewValue: nil,
			})
		}
	}
}

func attrFullKey(space, key string) string {
	if space == "" {
		return key
	}
	return space + ":" + key
}

func diffText(base, target *Element, ops *[]DiffOperation, opts DiffOptions) {
	bt, tt := base.Text(), target.Text()
	if opts.IgnoreWhitespace {
		bt = normalizeWS(bt)
		tt = normalizeWS(tt)
	}
	if bt != tt {
		*ops = append(*ops, DiffOperation{
			Type:     OpUpdateText,
			Path:     elementPath(base),
			OldValue: base.Text(),
			NewValue: target.Text(),
		})
	}
}

func normalizeWS(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func diffChildren(base, target *Element, ops *[]DiffOperation, opts DiffOptions) {
	bc := base.ChildElements()
	tc := target.ChildElements()

	switch opts.IdentityMode {
	case IdentityKeyAttribute:
		diffChildrenByKey(base, bc, tc, ops, opts)
	case IdentityContentHash:
		diffChildrenByHash(base, bc, tc, ops, opts)
	default:
		diffChildrenByPosition(base, bc, tc, ops, opts)
	}
}

func diffChildrenByPosition(parent *Element, bc, tc []*Element, ops *[]DiffOperation, opts DiffOptions) {
	n := min(len(bc), len(tc))
	for i := 0; i < n; i++ {
		diffElements(bc[i], tc[i], ops, opts)
	}
	for i := n; i < len(tc); i++ {
		*ops = append(*ops, DiffOperation{
			Type:     OpAdd,
			Path:     elementPath(parent),
			NewValue: tc[i].Copy(),
		})
	}
	for i := n; i < len(bc); i++ {
		*ops = append(*ops, DiffOperation{
			Type:     OpRemove,
			Path:     elementPath(bc[i]),
			OldValue: bc[i].Copy(),
		})
	}
}

func keyAttrName(e *Element, opts DiffOptions) string {
	if opts.KeyAttributes == nil {
		return ""
	}
	if v, ok := opts.KeyAttributes[e.FullTag()]; ok {
		return v
	}
	if v, ok := opts.KeyAttributes[e.Tag]; ok {
		return v
	}
	if v, ok := opts.KeyAttributes["*"]; ok {
		return v
	}
	return ""
}

func elementKeyValue(e *Element, opts DiffOptions) (string, bool) {
	name := keyAttrName(e, opts)
	if name == "" {
		return "", false
	}
	a := e.SelectAttr(name)
	if a == nil {
		return "", false
	}
	return a.Value, true
}

func diffChildrenByKey(parent *Element, bc, tc []*Element, ops *[]DiffOperation, opts DiffOptions) {
	type pair struct {
		b  *Element
		t  *Element
		bi int
		ti int
	}

	usedB := make([]bool, len(bc))
	usedT := make([]bool, len(tc))
	var pairs []pair

	// Match by key attribute value only (tag not part of key).
	for ti, t := range tc {
		tv, tok := elementKeyValue(t, opts)
		if !tok {
			continue
		}
		for bi, b := range bc {
			if usedB[bi] {
				continue
			}
			bv, bok := elementKeyValue(b, opts)
			if !bok || bv != tv {
				continue
			}
			usedB[bi] = true
			usedT[ti] = true
			pairs = append(pairs, pair{b, t, bi, ti})
			break
		}
	}

	for _, p := range pairs {
		if p.b.Space != p.t.Space || p.b.Tag != p.t.Tag {
			*ops = append(*ops, DiffOperation{
				Type:     OpReplace,
				Path:     elementPath(p.b),
				OldValue: p.b.Copy(),
				NewValue: p.t.Copy(),
			})
			continue
		}
		if !opts.IgnoreOrder && p.bi != p.ti {
			*ops = append(*ops, DiffOperation{
				Type:    OpMove,
				OldPath: elementPath(p.b),
				NewPath: elementPathAt(parent, p.t, p.ti),
				Path:    elementPath(p.b),
			})
		}
		diffAttrs(p.b, p.t, ops, opts)
		diffText(p.b, p.t, ops, opts)
		diffChildren(p.b, p.t, ops, opts)
	}

	for ti, t := range tc {
		if usedT[ti] {
			continue
		}
		*ops = append(*ops, DiffOperation{
			Type:     OpAdd,
			Path:     elementPath(parent),
			NewValue: t.Copy(),
		})
	}
	for bi, b := range bc {
		if usedB[bi] {
			continue
		}
		*ops = append(*ops, DiffOperation{
			Type:     OpRemove,
			Path:     elementPath(b),
			OldValue: b.Copy(),
		})
	}
}

func diffChildrenByHash(parent *Element, bc, tc []*Element, ops *[]DiffOperation, opts DiffOptions) {
	usedB := make([]bool, len(bc))
	usedT := make([]bool, len(tc))

	type pair struct{ b, t *Element }
	var pairs []pair

	thashes := make([]string, len(tc))
	for i, t := range tc {
		thashes[i] = elementHash(t, opts)
	}
	for bi, b := range bc {
		bh := elementHash(b, opts)
		for ti, t := range tc {
			if usedT[ti] {
				continue
			}
			if bh == thashes[ti] {
				usedB[bi] = true
				usedT[ti] = true
				pairs = append(pairs, pair{b, t})
				break
			}
		}
	}

	for _, p := range pairs {
		// Identical by hash: no further diff needed.
		_ = p
	}
	for ti, t := range tc {
		if usedT[ti] {
			continue
		}
		// Try to pair unmatched by position/tag for finer-grained diffs.
		matched := false
		for bi, b := range bc {
			if usedB[bi] {
				continue
			}
			if b.FullTag() == t.FullTag() {
				usedB[bi] = true
				usedT[ti] = true
				diffElements(b, t, ops, opts)
				matched = true
				break
			}
		}
		if !matched {
			*ops = append(*ops, DiffOperation{
				Type:     OpAdd,
				Path:     elementPath(parent),
				NewValue: t.Copy(),
			})
		}
	}
	for bi, b := range bc {
		if usedB[bi] {
			continue
		}
		*ops = append(*ops, DiffOperation{
			Type:     OpRemove,
			Path:     elementPath(b),
			OldValue: b.Copy(),
		})
	}
}

func elementHash(e *Element, opts DiffOptions) string {
	h := sha256.New()
	var walk func(*Element)
	walk = func(el *Element) {
		h.Write([]byte(el.Space))
		h.Write([]byte{0})
		h.Write([]byte(el.Tag))
		h.Write([]byte{0})
		text := el.Text()
		if opts.IgnoreWhitespace {
			text = normalizeWS(text)
		}
		h.Write([]byte(text))
		h.Write([]byte{0})
		attrs := append([]Attr(nil), el.Attr...)
		slices.SortFunc(attrs, func(a, b Attr) int {
			if v := strings.Compare(a.Space, b.Space); v != 0 {
				return v
			}
			return strings.Compare(a.Key, b.Key)
		})
		for _, a := range attrs {
			if ignoreAttr(a.FullKey(), opts.IgnoreAttrs) {
				continue
			}
			h.Write([]byte(a.Space))
			h.Write([]byte{0})
			h.Write([]byte(a.Key))
			h.Write([]byte{0})
			h.Write([]byte(a.Value))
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

// elementPath returns an absolute path with positional predicates.
func elementPath(e *Element) string {
	if e == nil {
		return ""
	}
	var segs []string
	for seg := e; seg != nil; seg = seg.Parent() {
		if seg.Tag == "" {
			continue // skip document's embedded element
		}
		idx := siblingIndex(seg)
		segs = append(segs, fmt.Sprintf("%s[%d]", seg.FullTag(), idx))
	}
	for i, j := 0, len(segs)-1; i < j; i, j = i+1, j-1 {
		segs[i], segs[j] = segs[j], segs[i]
	}
	return "/" + strings.Join(segs, "/")
}

// elementPathAt builds a path for target as if it were at sibling index ti
// under parent (0-based among child elements with the same tag).
func elementPathAt(parent, target *Element, ti int) string {
	// Count among same-tag siblings up to ti in parent's target-side children.
	// ti is index among all child elements; convert to same-tag 1-based index.
	children := parent.ChildElements()
	same := 0
	for i := 0; i <= ti && i < len(children); i++ {
		if children[i].FullTag() == target.FullTag() {
			same++
		}
	}
	if same == 0 {
		same = 1
	}
	return elementPath(parent) + "/" + fmt.Sprintf("%s[%d]", target.FullTag(), same)
}

func siblingIndex(e *Element) int {
	p := e.Parent()
	if p == nil {
		return 1
	}
	n := 0
	for _, c := range p.Child {
		el, ok := c.(*Element)
		if !ok {
			continue
		}
		if el.FullTag() == e.FullTag() {
			n++
			if el == e {
				return n
			}
		}
	}
	return 1
}

// GeneratePatch converts diff operations into an XML patch document using the
// urn:ietf:params:xml:ns:patch-ops vocabulary.
func GeneratePatch(ops []DiffOperation) *Document {
	doc := NewDocument()
	diff := doc.CreateElement("diff")
	diff.CreateAttr("xmlns", patchNS)

	for _, op := range ops {
		switch op.Type {
		case OpAdd:
			el := diff.CreateElement("add")
			el.CreateAttr("sel", op.Path)
			if e, ok := op.NewValue.(*Element); ok && e != nil {
				el.AddChild(e.Copy())
			}
		case OpRemove:
			el := diff.CreateElement("remove")
			el.CreateAttr("sel", op.Path)
			if e, ok := op.OldValue.(*Element); ok && e != nil {
				el.AddChild(e.Copy())
			}
		case OpReplace:
			el := diff.CreateElement("replace")
			el.CreateAttr("sel", op.Path)
			if e, ok := op.NewValue.(*Element); ok && e != nil {
				el.AddChild(e.Copy())
			} else if s, ok := op.NewValue.(string); ok {
				el.SetText(s)
			}
		case OpUpdateAttr:
			if op.OldValue == nil {
				// New attribute.
				el := diff.CreateElement("add")
				el.CreateAttr("sel", op.Path)
				el.CreateAttr("type", "attribute")
				el.CreateAttr("name", op.AttrName)
				if s, ok := op.NewValue.(string); ok {
					el.SetText(s)
				}
			} else if op.NewValue == nil {
				// Attribute removed.
				el := diff.CreateElement("remove")
				el.CreateAttr("sel", op.Path+"/@"+op.AttrName)
			} else {
				el := diff.CreateElement("replace")
				el.CreateAttr("sel", op.Path+"/@"+op.AttrName)
				if s, ok := op.NewValue.(string); ok {
					el.SetText(s)
				}
			}
		case OpUpdateText:
			el := diff.CreateElement("replace")
			el.CreateAttr("sel", op.Path+"/text()")
			if s, ok := op.NewValue.(string); ok {
				el.SetText(s)
			}
		case OpMove:
			// Represent move as remove + add using stored paths.
			rm := diff.CreateElement("remove")
			rm.CreateAttr("sel", op.OldPath)
			ad := diff.CreateElement("add")
			ad.CreateAttr("sel", parentPath(op.NewPath))
		}
	}
	return doc
}

func parentPath(path string) string {
	path = strings.TrimSuffix(path, "/")
	i := strings.LastIndex(path, "/")
	if i <= 0 {
		return "/"
	}
	return path[:i]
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
		return fmt.Errorf("etree: unknown patch operation %q", op.Tag)
	}
}

func applyAdd(doc *Document, op *Element, sel string) error {
	if op.SelectAttrValue("type", "") == "attribute" {
		name := op.SelectAttrValue("name", "")
		el := findBySel(doc, sel)
		if el == nil {
			return fmt.Errorf("etree: patch add attribute: element not found: %s", sel)
		}
		el.CreateAttr(name, op.Text())
		return nil
	}
	parent := findBySel(doc, sel)
	if parent == nil {
		// Allow sel="/" to mean the document itself for root add.
		if sel == "/" {
			for _, c := range op.ChildElements() {
				doc.SetRoot(c.Copy())
			}
			return nil
		}
		return fmt.Errorf("etree: patch add: parent not found: %s", sel)
	}
	for _, c := range op.ChildElements() {
		parent.AddChild(c.Copy())
	}
	if text := strings.TrimSpace(op.Text()); text != "" && len(op.ChildElements()) == 0 {
		// Adding text node content — append as text if no element children.
		existing := parent.Text()
		parent.SetText(existing + op.Text())
	}
	return nil
}

func applyRemove(doc *Document, sel string) error {
	if strings.HasSuffix(sel, "/text()") {
		el := findBySel(doc, strings.TrimSuffix(sel, "/text()"))
		if el == nil {
			return fmt.Errorf("etree: patch remove text: element not found: %s", sel)
		}
		el.SetText("")
		return nil
	}
	if attr, path, ok := splitAttrSel(sel); ok {
		el := findBySel(doc, path)
		if el == nil {
			return fmt.Errorf("etree: patch remove attr: element not found: %s", path)
		}
		el.RemoveAttr(attr)
		return nil
	}
	el := findBySel(doc, sel)
	if el == nil {
		return fmt.Errorf("etree: patch remove: element not found: %s", sel)
	}
	if el.Parent() != nil {
		el.Parent().RemoveChild(el)
	} else if doc.Root() == el {
		doc.RemoveChild(el)
	}
	return nil
}

func applyReplace(doc *Document, op *Element, sel string) error {
	if strings.HasSuffix(sel, "/text()") {
		el := findBySel(doc, strings.TrimSuffix(sel, "/text()"))
		if el == nil {
			return fmt.Errorf("etree: patch replace text: element not found: %s", sel)
		}
		el.SetText(op.Text())
		return nil
	}
	if attr, path, ok := splitAttrSel(sel); ok {
		el := findBySel(doc, path)
		if el == nil {
			return fmt.Errorf("etree: patch replace attr: element not found: %s", path)
		}
		el.CreateAttr(attr, op.Text())
		return nil
	}
	el := findBySel(doc, sel)
	if el == nil {
		return fmt.Errorf("etree: patch replace: element not found: %s", sel)
	}
	parent := el.Parent()
	if parent == nil {
		return fmt.Errorf("etree: patch replace: element has no parent: %s", sel)
	}
	idx := el.Index()
	parent.RemoveChild(el)
	for _, c := range op.ChildElements() {
		parent.InsertChildAt(idx, c.Copy())
		idx++
	}
	return nil
}

func splitAttrSel(sel string) (attr, path string, ok bool) {
	i := strings.LastIndex(sel, "/@")
	if i < 0 {
		return "", "", false
	}
	return sel[i+2:], sel[:i], true
}

func findBySel(doc *Document, sel string) *Element {
	if sel == "" || sel == "." {
		return doc.Root()
	}
	sel = strings.TrimSuffix(sel, "/")
	if strings.HasSuffix(sel, "/text()") {
		sel = strings.TrimSuffix(sel, "/text()")
	}
	if attr, path, ok := splitAttrSel(sel); ok {
		_ = attr
		sel = path
	}
	root := doc.Root()
	if root == nil {
		return nil
	}
	// Try as absolute path from document.
	if el := doc.FindElement(sel); el != nil {
		return el
	}
	// Try from root with leading slash stripped to relative.
	if strings.HasPrefix(sel, "/") {
		if el := root.FindElement("." + sel); el != nil {
			return el
		}
		// Match root itself: /tag[1] or /tag
		if matchesRootPath(root, sel) {
			return root
		}
	}
	return doc.FindElement(sel)
}

func matchesRootPath(root *Element, sel string) bool {
	sel = strings.TrimPrefix(sel, "/")
	if sel == "" {
		return false
	}
	if i := strings.Index(sel, "/"); i >= 0 {
		sel = sel[:i]
	}
	tag := sel
	if i := strings.Index(sel, "["); i >= 0 {
		tag = sel[:i]
	}
	return root.FullTag() == tag || root.Tag == tag
}

// ReversePatch returns a patch that undoes the given patch. Operations are
// inverted and emitted in reverse order.
func ReversePatch(patch *Document) (*Document, error) {
	if patch == nil {
		return nil, ErrNilDocument
	}
	src := patch.Root()
	if src == nil {
		doc := NewDocument()
		diff := doc.CreateElement("diff")
		diff.CreateAttr("xmlns", patchNS)
		return doc, nil
	}

	doc := NewDocument()
	diff := doc.CreateElement("diff")
	diff.CreateAttr("xmlns", patchNS)

	ops := src.ChildElements()
	for i := len(ops) - 1; i >= 0; i-- {
		op := ops[i]
		sel := op.SelectAttrValue("sel", "")
		switch op.Tag {
		case "add":
			if op.SelectAttrValue("type", "") == "attribute" {
				name := op.SelectAttrValue("name", "")
				el := diff.CreateElement("remove")
				el.CreateAttr("sel", sel+"/@"+name)
			} else {
				el := diff.CreateElement("remove")
				// For element adds, sel is the parent; reverse remove targets
				// each added child under that parent when possible.
				children := op.ChildElements()
				if len(children) == 1 {
					el.CreateAttr("sel", sel+"/"+children[0].FullTag()+"[1]")
				} else {
					el.CreateAttr("sel", sel)
				}
			}
		case "remove":
			if strings.HasSuffix(sel, "/text()") {
				el := diff.CreateElement("replace")
				el.CreateAttr("sel", sel)
				// Preserve any stored text content for restoration.
				if len(op.ChildElements()) == 0 {
					el.SetText(op.Text())
				}
				for _, c := range op.ChildElements() {
					el.AddChild(c.Copy())
				}
			} else if _, _, ok := splitAttrSel(sel); ok {
				// Attribute remove → attribute add.
				attr, path, _ := splitAttrSel(sel)
				el := diff.CreateElement("add")
				el.CreateAttr("sel", path)
				el.CreateAttr("type", "attribute")
				el.CreateAttr("name", attr)
				el.SetText(op.Text())
			} else {
				el := diff.CreateElement("add")
				el.CreateAttr("sel", parentPath(sel))
				for _, c := range op.ChildElements() {
					el.AddChild(c.Copy())
				}
				if len(op.ChildElements()) == 0 && op.Text() != "" {
					el.SetText(op.Text())
				}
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
	return doc, nil
}

// Merge3Way performs a three-way merge of ours and theirs against base.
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

	conflictPaths := map[string]bool{}
	for i := range conflicts {
		conflictPaths[conflicts[i].Path] = true
		if opts.AutoResolve {
			conflicts[i].Resolve(opts.DefaultResolution, nil)
		}
	}

	// Apply non-conflicting operations from both sides.
	oursApply := filterOps(oursOps, conflictPaths, conflicts, ResolutionOurs, opts)
	theirsApply := filterOps(theirsOps, conflictPaths, conflicts, ResolutionTheirs, opts)

	if err := applyDiffOps(merged, oursApply); err != nil {
		return merged, conflicts, err
	}
	if err := applyDiffOps(merged, theirsApply); err != nil {
		return merged, conflicts, err
	}

	return merged, conflicts, nil
}

// Merge3Way merges ours and theirs against this (base) document.
func (d *Document) Merge3Way(ours, theirs *Document, opts MergeOptions) (*Document, []MergeConflict, error) {
	return Merge3Way(d, ours, theirs, opts)
}

func rootTag(d *Document) string {
	if d == nil || d.Root() == nil {
		return ""
	}
	return d.Root().Tag
}

func detectConflicts(ours, theirs []DiffOperation) []MergeConflict {
	var conflicts []MergeConflict
	for _, o := range ours {
		for _, t := range theirs {
			if c, ok := classifyConflict(o, t); ok {
				conflicts = append(conflicts, c)
			}
		}
	}
	return conflicts
}

func classifyConflict(o, t DiffOperation) (MergeConflict, bool) {
	opath, tpath := opPath(o), opPath(t)

	// Same path, same op types → both-modified.
	if opath != "" && opath == tpath && o.Type == t.Type {
		return MergeConflict{
			Path:        opath,
			BaseValue:   o.OldValue,
			OursValue:   o.NewValue,
			TheirsValue: t.NewValue,
			Type:        ConflictBothModified,
		}, true
	}

	// Text/attr modification vs removal.
	if isModify(o) && t.Type == OpRemove && (opath == tpath || strings.HasPrefix(opath, tpath+"/")) {
		return MergeConflict{
			Path:        tpath,
			BaseValue:   firstNonNil(o.OldValue, t.OldValue),
			OursValue:   o.NewValue,
			TheirsValue: t.OldValue,
			Type:        ConflictModifyDelete,
		}, true
	}
	if isModify(t) && o.Type == OpRemove && (tpath == opath || strings.HasPrefix(tpath, opath+"/")) {
		return MergeConflict{
			Path:        opath,
			BaseValue:   firstNonNil(t.OldValue, o.OldValue),
			OursValue:   o.OldValue,
			TheirsValue: t.NewValue,
			Type:        ConflictModifyDelete,
		}, true
	}

	// Structural: one side removes element while other adds/removes children under it.
	if o.Type == OpRemove && isStructural(t) && strings.HasPrefix(tpath, opath) {
		return MergeConflict{
			Path:        opath,
			BaseValue:   o.OldValue,
			OursValue:   o.OldValue,
			TheirsValue: t.NewValue,
			Type:        ConflictStructural,
		}, true
	}
	if t.Type == OpRemove && isStructural(o) && strings.HasPrefix(opath, tpath) {
		return MergeConflict{
			Path:        tpath,
			BaseValue:   t.OldValue,
			OursValue:   o.NewValue,
			TheirsValue: t.OldValue,
			Type:        ConflictStructural,
		}, true
	}

	// Divergent modifications at same path with different op types that both
	// change content (e.g. text vs attr) still count as both-modified when
	// paths match exactly and both are modify ops.
	if opath != "" && opath == tpath && isModify(o) && isModify(t) && o.Type != t.Type {
		return MergeConflict{
			Path:        opath,
			BaseValue:   o.OldValue,
			OursValue:   o.NewValue,
			TheirsValue: t.NewValue,
			Type:        ConflictBothModified,
		}, true
	}

	return MergeConflict{}, false
}

func opPath(op DiffOperation) string {
	if op.Type == OpMove {
		return op.OldPath
	}
	return op.Path
}

func isModify(op DiffOperation) bool {
	return op.Type == OpUpdateText || op.Type == OpUpdateAttr || op.Type == OpReplace
}

func isStructural(op DiffOperation) bool {
	return op.Type == OpAdd || op.Type == OpRemove || op.Type == OpReplace || op.Type == OpMove
}

func firstNonNil(a, b interface{}) interface{} {
	if a != nil {
		return a
	}
	return b
}

func filterOps(ops []DiffOperation, conflictPaths map[string]bool, conflicts []MergeConflict, side Resolution, opts MergeOptions) []DiffOperation {
	var out []DiffOperation
	for _, op := range ops {
		p := opPath(op)
		if !conflictPaths[p] && !underConflict(p, conflictPaths) {
			out = append(out, op)
			continue
		}
		if !opts.AutoResolve {
			continue
		}
		// Apply winning side's conflicting ops.
		for _, c := range conflicts {
			if c.Path == p || strings.HasPrefix(p, c.Path+"/") || strings.HasPrefix(c.Path, p+"/") {
				if side == opts.DefaultResolution {
					out = append(out, op)
				}
				break
			}
		}
	}
	return out
}

func underConflict(path string, conflictPaths map[string]bool) bool {
	for cp := range conflictPaths {
		if path == cp || strings.HasPrefix(path, cp+"/") || strings.HasPrefix(cp, path+"/") {
			return true
		}
	}
	return false
}

func applyDiffOps(doc *Document, ops []DiffOperation) error {
	patch := GeneratePatch(ops)
	return ApplyPatch(doc, patch)
}
