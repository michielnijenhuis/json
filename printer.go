package json

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const DefaultIndent = 4
const DefaultTruncateWidth = 80

// Todo: Add `Raw` option that outputs raw pretty-printed JSON without interactive TUI
type Options struct {
	Indent              int       // Spaces per indentation level (default: 4)
	Interactive         bool      // Enable interactive TUI when root JSON is object or array
	TruncateWidth       int       // Max display width before truncating strings in interactive mode (default: 60)
	ScrollOff           int       // Minimum lines to keep visible above and below cursor
	LineNumbers         bool      // Show line numbers by default in interactive mode
	RelativeLineNumbers bool      // Show relative line numbers by default in interactive mode
	Output              io.Writer // Destination for non-interactive output
	Input               io.Reader // Optional input stream for caller configuration
	Query               string    // Query path using dot notation with '*' wildcards and '[<regex>]' segments
	Ansi                bool      // Enable ANSI escape codes for colored output
}

func (o Options) normalizedIndent() int {
	if o.Indent <= 0 {
		return DefaultIndent
	}
	return o.Indent
}

func (o Options) normalizedTruncateWidth() int {
	if o.TruncateWidth <= 0 {
		return DefaultTruncateWidth
	}
	return o.TruncateWidth
}

type Styles struct {
	Key        lipgloss.Style
	String     lipgloss.Style
	Number     lipgloss.Style
	BoolOrNull lipgloss.Style
	Punct      lipgloss.Style
	Meta       lipgloss.Style
	LineNum    lipgloss.Style
	Cursor     lipgloss.Style
}

func DefaultStyles() Styles {
	keyColor := lipgloss.RGBColor{R: 156, G: 220, B: 254}
	strColor := lipgloss.RGBColor{R: 206, G: 145, B: 120}
	numColor := lipgloss.RGBColor{R: 181, G: 206, B: 168}
	boolNullColor := lipgloss.RGBColor{R: 86, G: 156, B: 214}
	metaColor := lipgloss.RGBColor{R: 128, G: 128, B: 128}
	cursorBg := lipgloss.RGBColor{R: 40, G: 44, B: 52}

	return Styles{
		Key:        lipgloss.NewStyle().Foreground(keyColor),
		String:     lipgloss.NewStyle().Foreground(strColor),
		Number:     lipgloss.NewStyle().Foreground(numColor),
		BoolOrNull: lipgloss.NewStyle().Foreground(boolNullColor),
		Punct:      lipgloss.NewStyle().Foreground(metaColor),
		Meta:       lipgloss.NewStyle().Foreground(metaColor),
		LineNum:    lipgloss.NewStyle().Foreground(metaColor),
		Cursor:     lipgloss.NewStyle().Background(cursorBg),
	}
}

func NoAnsiStyles() Styles {
	return Styles{
		Key:        lipgloss.NewStyle(),
		String:     lipgloss.NewStyle(),
		Number:     lipgloss.NewStyle(),
		BoolOrNull: lipgloss.NewStyle(),
		Punct:      lipgloss.NewStyle(),
		Meta:       lipgloss.NewStyle(),
		LineNum:    lipgloss.NewStyle(),
		Cursor:     lipgloss.NewStyle(),
	}
}

type Kind int

const (
	KindObject Kind = iota
	KindArray
	KindString
	KindNumber
	KindBool
	KindNull
)

type Entry struct {
	Key   string
	Value *Node
}

type Node struct {
	Kind      Kind
	StrVal    string
	RawNum    string
	BoolVal   bool
	Entries   []Entry // For KindObject (preserves order)
	Items     []*Node // For KindArray
	Collapsed bool
	Truncated bool // Used in interactive mode for string values
	HScroll   int  // Horizontal scroll offset when string is truncated
}

func (n *Node) IsContainer() bool {
	return n.Kind == KindObject || n.Kind == KindArray
}

func (n *Node) SetAllCollapsed(collapsed bool) {
	if n.IsContainer() {
		n.Collapsed = collapsed
	}
	for _, e := range n.Entries {
		e.Value.SetAllCollapsed(collapsed)
	}
	for _, item := range n.Items {
		item.SetAllCollapsed(collapsed)
	}
}

// SetNestedCollapsed collapses or expands all nested values while keeping
// top-level keys (for objects) or top-level elements (for arrays) visible.
func (n *Node) SetNestedCollapsed(collapsed bool) {
	switch n.Kind {
	case KindObject:
		n.Collapsed = false
		for _, entry := range n.Entries {
			entry.Value.SetAllCollapsed(collapsed)
		}
	case KindArray:
		n.Collapsed = false
		for _, item := range n.Items {
			item.SetAllCollapsed(collapsed)
		}
	}
}

func (n *Node) SetAllStringsTruncated(truncated bool) {
	if n == nil {
		return
	}
	if n.Kind == KindString {
		n.Truncated = truncated
		if !truncated {
			n.HScroll = 0
		}
	}
	for _, e := range n.Entries {
		e.Value.SetAllStringsTruncated(truncated)
	}
	for _, item := range n.Items {
		item.SetAllStringsTruncated(truncated)
	}
}

// ParseJSON decodes raw JSON bytes into a tree while preserving object key order.
func ParseJSON(data []byte, defaultTruncate bool, query string) (*Node, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, errors.New("empty JSON input")
	}

	if query != "" {
		var val any
		err := json.Unmarshal(trimmed, &val)
		if err != nil {
			return nil, err
		}

		if val != nil {
			val, err = Query(val, query)
			if err != nil {
				return nil, err
			}

			trimmed, err = json.Marshal(val)
			if err != nil {
				return nil, err
			}
		}
	}

	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()

	root, err := parseValue(dec, defaultTruncate)
	if err != nil {
		return nil, err
	}

	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, errors.New("unexpected trailing tokens in JSON")
	}

	return root, nil
}

func parseValue(dec *json.Decoder, defaultTruncate bool) (*Node, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}

	switch v := tok.(type) {
	case json.Delim:
		switch v {
		case '{':
			node := &Node{Kind: KindObject}
			for dec.More() {
				keyTok, err := dec.Token()
				if err != nil {
					return nil, err
				}
				key, ok := keyTok.(string)
				if !ok {
					return nil, fmt.Errorf("expected object key string, got %T", keyTok)
				}
				valNode, err := parseValue(dec, defaultTruncate)
				if err != nil {
					return nil, err
				}
				node.Entries = append(node.Entries, Entry{Key: key, Value: valNode})
			}
			endTok, err := dec.Token()
			if err != nil || endTok != json.Delim('}') {
				return nil, errors.New("expected closing '}'")
			}
			return node, nil

		case '[':
			node := &Node{Kind: KindArray}
			for dec.More() {
				itemNode, err := parseValue(dec, defaultTruncate)
				if err != nil {
					return nil, err
				}
				node.Items = append(node.Items, itemNode)
			}
			endTok, err := dec.Token()
			if err != nil || endTok != json.Delim(']') {
				return nil, errors.New("expected closing ']'")
			}
			return node, nil

		default:
			return nil, fmt.Errorf("unexpected delimiter %q", v)
		}

	case string:
		return &Node{
			Kind:      KindString,
			StrVal:    v,
			Truncated: defaultTruncate,
		}, nil

	case json.Number:
		return &Node{
			Kind:   KindNumber,
			RawNum: v.String(),
		}, nil

	case bool:
		return &Node{
			Kind:    KindBool,
			BoolVal: v,
		}, nil

	case nil:
		return &Node{Kind: KindNull}, nil

	default:
		return nil, fmt.Errorf("unsupported JSON token %T", tok)
	}
}

// Run executes static pretty-printing or launches the Bubble Tea v2 interactive TUI.
func Run(ctx context.Context, data []byte, opts Options) error {
	root, err := ParseJSON(data, opts.Interactive, opts.Query)
	if err != nil {
		return err
	}

	if opts.Interactive && root.IsContainer() {
		m := NewModel(root, opts)
		p := tea.NewProgram(m)
		_, err := p.Run()
		return err
	}

	out := opts.Output
	if out == nil {
		return errors.New("output writer is required when not running interactively")
	}

	var styles Styles
	if opts.Ansi {
		styles = DefaultStyles()
	} else {
		styles = NoAnsiStyles()
	}

	rendered := RenderStatic(root, opts.normalizedIndent(), styles, !opts.Interactive)
	_, err = io.WriteString(out, rendered)
	return err
}

// RenderStatic renders the full colorized JSON tree with indentation.
// Root arrays include their item count.
func RenderStatic(root *Node, indent int, styles Styles, raw bool) string {
	var b strings.Builder
	renderNodeStatic(&b, root, 0, indent, styles, true, raw)
	b.WriteByte('\n')
	return b.String()
}

func renderNodeStatic(b *strings.Builder, n *Node, depth, indent int, styles Styles, isRoot bool, raw bool) {
	pad := strings.Repeat(" ", depth*indent)
	childPad := strings.Repeat(" ", (depth+1)*indent)

	switch n.Kind {
	case KindObject:
		if len(n.Entries) == 0 {
			b.WriteString(styles.Punct.Render("{}"))
			return
		}
		b.WriteString(styles.Punct.Render("{"))
		b.WriteByte('\n')
		for i, entry := range n.Entries {
			b.WriteString(childPad)
			b.WriteString(styles.Key.Render(strconv.Quote(entry.Key)))
			b.WriteString(styles.Punct.Render(": "))
			renderNodeStatic(b, entry.Value, depth+1, indent, styles, false, raw)
			if i < len(n.Entries)-1 {
				b.WriteString(styles.Punct.Render(","))
			}
			b.WriteByte('\n')
		}
		b.WriteString(pad)
		b.WriteString(styles.Punct.Render("}"))

	case KindArray:
		if len(n.Items) == 0 {
			b.WriteString(styles.Punct.Render("[]"))
			if isRoot && !raw {
				b.WriteString(" ")
				b.WriteString(styles.Meta.Render("(length: 0)"))
			}
			return
		}
		b.WriteString(styles.Punct.Render("["))
		if isRoot && !raw {
			b.WriteString(" ")
			b.WriteString(styles.Meta.Render(fmt.Sprintf("(length: %d)", len(n.Items))))
		}
		b.WriteByte('\n')
		for i, item := range n.Items {
			b.WriteString(childPad)
			renderNodeStatic(b, item, depth+1, indent, styles, false, raw)
			if i < len(n.Items)-1 {
				b.WriteString(styles.Punct.Render(","))
			}
			b.WriteByte('\n')
		}
		b.WriteString(pad)
		b.WriteString(styles.Punct.Render("]"))

	case KindString:
		b.WriteString(styles.String.Render(strconv.Quote(n.StrVal)))

	case KindNumber:
		b.WriteString(styles.Number.Render(n.RawNum))

	case KindBool:
		b.WriteString(styles.BoolOrNull.Render(strconv.FormatBool(n.BoolVal)))

	case KindNull:
		b.WriteString(styles.BoolOrNull.Render("null"))
	}
}
