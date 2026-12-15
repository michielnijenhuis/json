package json

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type lineKind int

const (
	lineObjectOpen lineKind = iota
	lineObjectClose
	lineArrayOpen
	lineArrayClose
	lineScalar
)

type inputMode int

const (
	modeNormal inputMode = iota
	modeSearch
	modeCommand
	modeHelp
)

type displayLine struct {
	depth        int
	logicalLine  int
	key          string
	hasKey       bool
	valueNode    *Node
	container    *Node
	kind         lineKind
	trailing     string
	isRootArray  bool
	arrayLength  int
	isStringVal  bool
	stringTrunc  bool
	stringScroll int
	wrappedPart  string
	isWrappedSeg bool
	extraRows    []displayLine
}

type searchHit struct {
	lineIdx int
}

type Model struct {
	root                *Node
	indent              int
	truncateWidth       int
	scrollOff           int
	styles              Styles
	lines               []displayLine
	cursor              int
	offset              int
	width               int
	height              int
	countBuf            string
	nestedCollapsed     bool
	lineNumbers         bool
	relativeLineNumbers bool
	mode                inputMode
	inputBuf            string
	lastQuery           string
	matches             []searchHit
	matchPos            int
	statusMsg           string
	helpScroll          int
	nextLineNum         int
	allStringsExpanded  bool
}

func NewModel(root *Node, opts Options) Model {
	var styles Styles
	if opts.Ansi {
		styles = DefaultStyles()
	} else {
		styles = NoAnsiStyles()
	}

	m := Model{
		root:                root,
		indent:              opts.normalizedIndent(),
		truncateWidth:       opts.normalizedTruncateWidth(),
		scrollOff:           max(0, opts.ScrollOff),
		styles:              styles,
		lineNumbers:         opts.LineNumbers,
		relativeLineNumbers: opts.RelativeLineNumbers,
		width:               80,
		height:              24,
	}
	m.rebuildLines()
	return m
}

func (m *Model) pendingCount() int {
	if m.countBuf == "" {
		return 1
	}
	n, err := strconv.Atoi(m.countBuf)
	if err != nil || n < 1 {
		return 1
	}
	return n
}

func (m *Model) clearCount() {
	m.countBuf = ""
}

func (m *Model) rebuildLines() {
	prevCursor := m.cursor
	m.lines = m.lines[:0]
	m.nextLineNum = 1
	m.flattenNode(m.root, 0, "", false, "", true)
	if len(m.lines) == 0 {
		m.cursor = 0
		m.offset = 0
		return
	}
	if prevCursor >= len(m.lines) {
		m.cursor = len(m.lines) - 1
	} else if prevCursor < 0 {
		m.cursor = 0
	}
	m.ensureCursorVisible()
}

func (m *Model) flattenNode(n *Node, depth int, key string, hasKey bool, trailing string, isRoot bool) {
	switch n.Kind {
	case KindObject:
		if len(n.Entries) == 0 {
			m.lines = append(m.lines, displayLine{
				depth:       depth,
				key:         key,
				hasKey:      hasKey,
				valueNode:   n,
				container:   n,
				kind:        lineScalar,
				trailing:    trailing,
				logicalLine: m.allocLineNum(),
			})
			return
		}
		if n.Collapsed {
			m.lines = append(m.lines, displayLine{
				depth:       depth,
				key:         key,
				hasKey:      hasKey,
				valueNode:   n,
				container:   n,
				kind:        lineObjectOpen,
				trailing:    trailing,
				logicalLine: m.allocLineNum(),
			})
			return
		}
		m.lines = append(m.lines, displayLine{
			depth:       depth,
			key:         key,
			hasKey:      hasKey,
			valueNode:   n,
			container:   n,
			kind:        lineObjectOpen,
			logicalLine: m.allocLineNum(),
		})
		for i, entry := range n.Entries {
			entryTrailing := ""
			if i < len(n.Entries)-1 {
				entryTrailing = ","
			}
			m.flattenNode(entry.Value, depth+1, entry.Key, true, entryTrailing, false)
		}
		m.lines = append(m.lines, displayLine{
			depth:       depth,
			valueNode:   n,
			container:   n,
			kind:        lineObjectClose,
			trailing:    trailing,
			logicalLine: m.allocLineNum(),
		})

	case KindArray:
		if len(n.Items) == 0 {
			m.lines = append(m.lines, displayLine{
				depth:       depth,
				key:         key,
				hasKey:      hasKey,
				valueNode:   n,
				container:   n,
				kind:        lineScalar,
				trailing:    trailing,
				isRootArray: isRoot,
				arrayLength: len(n.Items),
				logicalLine: m.allocLineNum(),
			})
			return
		}
		if n.Collapsed {
			m.lines = append(m.lines, displayLine{
				depth:       depth,
				key:         key,
				hasKey:      hasKey,
				valueNode:   n,
				container:   n,
				kind:        lineArrayOpen,
				trailing:    trailing,
				isRootArray: isRoot,
				arrayLength: len(n.Items),
				logicalLine: m.allocLineNum(),
			})
			return
		}
		m.lines = append(m.lines, displayLine{
			depth:       depth,
			key:         key,
			hasKey:      hasKey,
			valueNode:   n,
			container:   n,
			kind:        lineArrayOpen,
			isRootArray: isRoot,
			arrayLength: len(n.Items),
			logicalLine: m.allocLineNum(),
		})
		for i, item := range n.Items {
			itemTrailing := ""
			if i < len(n.Items)-1 {
				itemTrailing = ","
			}
			m.flattenNode(item, depth+1, "", false, itemTrailing, false)
		}
		m.lines = append(m.lines, displayLine{
			depth:       depth,
			valueNode:   n,
			container:   n,
			kind:        lineArrayClose,
			trailing:    trailing,
			isRootArray: isRoot,
			arrayLength: len(n.Items),
			logicalLine: m.allocLineNum(),
		})

	case KindString:
		lineNum := m.allocLineNum()
		if !n.Truncated {
			keyOverhead := 0
			if hasKey {
				keyOverhead = len([]rune(strconv.Quote(key))) + 2
			}
			trailingOverhead := len([]rune(trailing))
			avail := m.availableContentWidth(depth)
			segs := wrapExpandedString(n.StrVal, keyOverhead+trailingOverhead, avail)
			if len(segs) > 1 {
				extras := make([]displayLine, 0, len(segs)-1)
				for idx := 1; idx < len(segs); idx++ {
					segTrailing := ""
					if idx == len(segs)-1 {
						segTrailing = trailing
					}
					extras = append(extras, displayLine{
						depth:        depth,
						logicalLine:  lineNum,
						key:          key,
						hasKey:       false,
						valueNode:    n,
						kind:         lineScalar,
						trailing:     segTrailing,
						isStringVal:  true,
						stringTrunc:  false,
						wrappedPart:  segs[idx],
						isWrappedSeg: true,
					})
				}
				m.lines = append(m.lines, displayLine{
					depth:        depth,
					logicalLine:  lineNum,
					key:          key,
					hasKey:       hasKey,
					valueNode:    n,
					kind:         lineScalar,
					trailing:     "",
					isStringVal:  true,
					stringTrunc:  false,
					wrappedPart:  segs[0],
					isWrappedSeg: true,
					extraRows:    extras,
				})
				return
			}
		}

		m.lines = append(m.lines, displayLine{
			depth:        depth,
			logicalLine:  lineNum,
			key:          key,
			hasKey:       hasKey,
			valueNode:    n,
			kind:         lineScalar,
			trailing:     trailing,
			isStringVal:  true,
			stringTrunc:  n.Truncated,
			stringScroll: n.HScroll,
		})

	default:
		m.lines = append(m.lines, displayLine{
			depth:       depth,
			key:         key,
			hasKey:      hasKey,
			valueNode:   n,
			kind:        lineScalar,
			trailing:    trailing,
			logicalLine: m.allocLineNum(),
		})
	}
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = max(msg.Width, 20)
		m.height = max(msg.Height, 5)
		m.rebuildLines()

	case tea.KeyPressMsg:
		key := msg.Key()
		keyStr := msg.String()
		if m.mode == modeSearch {
			return m.handleSearchKey(keyStr)
		}
		if m.mode == modeCommand {
			return m.handleCommandKey(keyStr)
		}
		if m.mode == modeHelp {
			return m.handleHelpKey(keyStr)
		}
		stroke := key.Keystroke()
		isShiftSubtree := keyStr == "shift+enter" || keyStr == "shift+space" ||
			stroke == "shift+enter" || stroke == "shift+space" ||
			((key.Code == tea.KeyEnter || key.Code == tea.KeySpace) && key.Mod.Contains(tea.ModShift))
		return m.handleNormalKey(keyStr, msg.Key().Text, isShiftSubtree)
	}

	return m, nil
}

func (m Model) handleSearchKey(keyStr string) (tea.Model, tea.Cmd) {
	switch keyStr {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.mode = modeNormal
		m.inputBuf = ""
		m.statusMsg = "Search cancelled"
	case "enter":
		query := m.inputBuf
		m.mode = modeNormal
		m.inputBuf = ""
		m.runSearch(query, true)
	case "backspace":
		if len(m.inputBuf) > 0 {
			runes := []rune(m.inputBuf)
			m.inputBuf = string(runes[:len(runes)-1])
		}
	default:
		if len([]rune(keyStr)) == 1 {
			m.inputBuf += keyStr
		}
	}
	return m, nil
}

func (m Model) handleCommandKey(keyStr string) (tea.Model, tea.Cmd) {
	switch keyStr {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.mode = modeNormal
		m.inputBuf = ""
	case "enter":
		cmd := strings.TrimSpace(m.inputBuf)
		m.mode = modeNormal
		m.inputBuf = ""
		return m.executeCommand(cmd)
	case "backspace":
		if len(m.inputBuf) > 0 {
			runes := []rune(m.inputBuf)
			m.inputBuf = string(runes[:len(runes)-1])
		}
	case "space":
		m.inputBuf += " "
	default:
		if len([]rune(keyStr)) == 1 {
			m.inputBuf += keyStr
		}
	}
	return m, nil
}

func (m Model) executeCommand(cmd string) (tea.Model, tea.Cmd) {
	switch cmd {
	case "quit", "q", "q!":
		return m, tea.Quit
	case "set number", "set nu":
		m.lineNumbers = true
		m.statusMsg = "Line numbers enabled"
	case "set nonumber", "set nonu":
		m.lineNumbers = false
		m.statusMsg = "Line numbers disabled"
	case "set relativenumber", "set rnu":
		m.relativeLineNumbers = true
		m.statusMsg = "Relative line numbers enabled"
	case "set norelativenumber", "set nornu":
		m.relativeLineNumbers = false
		m.statusMsg = "Relative line numbers disabled"
	case "set noscrolloff", "set noso":
		m.scrollOff = 0
		m.ensureCursorVisible()
		m.statusMsg = "Scroll offset disabled"
	case "help", "h":
		m.mode = modeHelp
		m.helpScroll = 0
		m.statusMsg = ""
	default:
		switch true {
		case strings.HasPrefix(cmd, "set scrolloff="), strings.HasPrefix(cmd, "set so="):
			parts := strings.SplitN(cmd, "=", 2)
			val, err := strconv.Atoi(strings.TrimSpace(parts[1]))
			if err != nil || val < 0 {
				m.statusMsg = "Invalid scrolloff value"
			} else {
				m.scrollOff = val
				m.ensureCursorVisible()
				m.statusMsg = fmt.Sprintf("Scroll offset set to %d", m.scrollOff)
			}
		default:
			m.statusMsg = fmt.Sprintf("Unknown command: %s", cmd)
		}
	}
	return m, nil
}

func (m Model) handleNormalKey(keyStr, text string, isShiftSubtree bool) (tea.Model, tea.Cmd) {
	m.statusMsg = ""

	// Accumulate numeric count prefix (e.g. 10j, 10k, 5l).
	if len(keyStr) == 1 && keyStr >= "0" && keyStr <= "9" {
		if keyStr == "0" && m.countBuf == "" {
			m.setStringScrollAbsolute(0)
			return m, nil
		}
		m.countBuf += keyStr
		return m, nil
	}

	count := m.pendingCount()
	m.clearCount()

	switch keyStr {
	case "ctrl+c", "q":
		return m, tea.Quit

	case "/":
		m.mode = modeSearch
		m.inputBuf = ""

	case ":":
		m.mode = modeCommand
		m.inputBuf = ""

	case "n":
		m.jumpMatch(1)

	case "N":
		m.jumpMatch(-1)

	case "j", "down":
		m.cursor = min(len(m.lines)-1, m.cursor+count)
		m.ensureCursorVisible()

	case "k", "up":
		m.cursor = max(0, m.cursor-count)
		m.ensureCursorVisible()

	case "g", "home":
		m.cursor = 0
		m.offset = 0

	case "G", "end":
		if len(m.lines) > 0 {
			m.cursor = len(m.lines) - 1
			m.ensureCursorVisible()
		}

	case "$":
		m.setStringScrollToEnd()

	case "enter", "space":
		if isShiftSubtree {
			m.toggleSubtreeAtCursor()
		} else {
			m.toggleContainerAtCursor()
		}

	case "h", "left", "[":
		if !m.scrollTruncatedString(-4 * count) {
			m.setContainerCollapsedAtCursor(true)
		}

	case "l", "right", "]":
		if !m.scrollTruncatedString(4 * count) {
			m.setContainerCollapsedAtCursor(false)
		}

	case "M":
		m.root.SetAllCollapsed(true)
		m.nestedCollapsed = true
		m.rebuildLines()
		m.statusMsg = "Collapsed all objects and arrays"

	case "E":
		m.root.SetAllCollapsed(false)
		m.nestedCollapsed = false
		m.rebuildLines()
		m.statusMsg = "Expanded all objects and arrays"

	case "z":
		m.nestedCollapsed = !m.nestedCollapsed
		m.root.SetNestedCollapsed(m.nestedCollapsed)
		m.rebuildLines()
		if m.nestedCollapsed {
			m.statusMsg = "Collapsed nested values (top-level keys visible)"
		} else {
			m.statusMsg = "Expanded nested values"
		}

	case "Z":
		m.toggleSubtreeAtCursor()

	case "t":
		m.toggleStringTruncationOnKey()

	case "T":
		m.allStringsExpanded = !m.allStringsExpanded
		m.root.SetAllStringsTruncated(!m.allStringsExpanded)
		m.rebuildLines()
		if m.allStringsExpanded {
			m.statusMsg = "Expanded all strings"
		} else {
			m.statusMsg = "Collapsed (truncated) all strings"
		}

	case "u":
		m.lineNumbers = !m.lineNumbers
		m.statusMsg = fmt.Sprintf("Line numbers: %v", m.lineNumbers)

	case "r":
		m.relativeLineNumbers = !m.relativeLineNumbers
		m.statusMsg = fmt.Sprintf("Relative line numbers: %v", m.relativeLineNumbers)

	case "f1":
		m.mode = modeHelp
		m.helpScroll = 0

	default:
		_ = text
	}

	return m, nil
}

func (m Model) handleHelpKey(keyStr string) (tea.Model, tea.Cmd) {
	lines := HelpLines()
	viewH := max(1, m.height-2)
	maxScroll := max(0, len(lines)-viewH)

	switch keyStr {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "q", "f1", "enter":
		m.mode = modeNormal
		m.helpScroll = 0
	case "j", "down":
		m.helpScroll = min(maxScroll, m.helpScroll+1)
	case "k", "up":
		m.helpScroll = max(0, m.helpScroll-1)
	case "d":
		m.helpScroll = min(maxScroll, m.helpScroll+max(1, viewH/2))
	case "u":
		m.helpScroll = max(0, m.helpScroll-max(1, viewH/2))
	case "g", "home":
		m.helpScroll = 0
	case "G", "end":
		m.helpScroll = maxScroll
	}
	return m, nil
}

func (m *Model) setStringScrollAbsolute(pos int) {
	if len(m.lines) == 0 {
		return
	}
	line := m.lines[m.cursor]
	if !line.isStringVal || !line.stringTrunc || line.valueNode == nil {
		return
	}
	runes := []rune(line.valueNode.StrVal)
	if len(runes) <= m.truncateWidth {
		line.valueNode.HScroll = 0
		m.rebuildLines()
		return
	}
	maxScroll := max(0, len(runes)-m.truncateWidth)
	line.valueNode.HScroll = max(0, min(pos, maxScroll))
	m.rebuildLines()
}

func (m *Model) setStringScrollToEnd() {
	if len(m.lines) == 0 {
		return
	}
	line := m.lines[m.cursor]
	if !line.isStringVal || !line.stringTrunc || line.valueNode == nil {
		return
	}
	runes := []rune(line.valueNode.StrVal)
	maxScroll := max(0, len(runes)-m.truncateWidth)
	line.valueNode.HScroll = maxScroll
	m.rebuildLines()
}

func (m *Model) toggleContainerAtCursor() {
	if len(m.lines) == 0 {
		return
	}
	line := m.lines[m.cursor]
	if line.container != nil && line.container.IsContainer() {
		line.container.Collapsed = !line.container.Collapsed
		m.rebuildLines()
	}
}

func (m *Model) setContainerCollapsedAtCursor(collapsed bool) {
	if len(m.lines) == 0 {
		return
	}
	line := m.lines[m.cursor]
	if line.container != nil && line.container.IsContainer() {
		line.container.Collapsed = collapsed
		m.rebuildLines()
	}
}

func (m *Model) toggleStringTruncationOnKey() {
	if len(m.lines) == 0 {
		return
	}
	line := m.lines[m.cursor]
	if !line.hasKey || line.valueNode == nil || line.valueNode.Kind != KindString {
		m.statusMsg = "Move cursor to a string key to toggle truncation"
		return
	}
	line.valueNode.Truncated = !line.valueNode.Truncated
	line.valueNode.HScroll = 0
	m.rebuildLines()
	if line.valueNode.Truncated {
		m.statusMsg = fmt.Sprintf("Truncated string for %q", line.key)
	} else {
		m.statusMsg = fmt.Sprintf("Expanded string for %q", line.key)
	}
}

func (m *Model) scrollTruncatedString(delta int) bool {
	if len(m.lines) == 0 {
		return false
	}
	line := m.lines[m.cursor]
	if !line.isStringVal || !line.stringTrunc || line.valueNode == nil {
		return false
	}
	runes := []rune(line.valueNode.StrVal)
	if len(runes) <= m.truncateWidth {
		return false
	}
	maxScroll := max(0, len(runes)-m.truncateWidth)
	next := max(0, min(line.valueNode.HScroll+delta, maxScroll))
	line.valueNode.HScroll = next
	m.rebuildLines()
	return true
}

func (m *Model) runSearch(query string, jumpFirst bool) {
	q := strings.ToLower(strings.TrimSpace(query))
	m.lastQuery = query
	m.matches = nil
	m.matchPos = 0

	if q == "" {
		m.statusMsg = "Cleared search"
		return
	}

	// Expand all containers temporarily so every matching node can be found.
	savedStates := make(map[*Node]bool)
	collectCollapseStates(m.root, savedStates)
	m.root.SetAllCollapsed(false)
	m.rebuildLines()

	for i, l := range m.lines {
		if lineMatchesQuery(l, q) {
			m.matches = append(m.matches, searchHit{lineIdx: i})
		}
	}

	restoreCollapseStates(m.root, savedStates)
	m.rebuildLines()

	if len(m.matches) == 0 {
		m.statusMsg = fmt.Sprintf("No matches for %q", query)
		return
	}

	if jumpFirst {
		m.jumpToMatchIndex(0, q)
	} else {
		m.statusMsg = fmt.Sprintf("Match %d/%d for %q", m.matchPos+1, len(m.matches), query)
	}
}

func (m *Model) jumpMatch(dir int) {
	if m.lastQuery == "" {
		m.statusMsg = "No active search query (press / to search)"
		return
	}
	q := strings.ToLower(strings.TrimSpace(m.lastQuery))
	if q == "" {
		return
	}

	// Refresh matches if needed without clobbering m.matchPos.
	if len(m.matches) == 0 {
		savedStates := make(map[*Node]bool)
		collectCollapseStates(m.root, savedStates)
		m.root.SetAllCollapsed(false)
		m.rebuildLines()
		for i, l := range m.lines {
			if lineMatchesQuery(l, q) {
				m.matches = append(m.matches, searchHit{lineIdx: i})
			}
		}
		restoreCollapseStates(m.root, savedStates)
		m.rebuildLines()
		if len(m.matches) == 0 {
			m.statusMsg = fmt.Sprintf("No matches for %q", m.lastQuery)
			return
		}
		m.matchPos = 0
	} else {
		m.matchPos = (m.matchPos + dir + len(m.matches)) % len(m.matches)
	}

	m.jumpToMatchIndex(m.matchPos, q)
}

func (m *Model) jumpToMatchIndex(pos int, q string) {
	if pos < 0 || pos >= len(m.matches) {
		return
	}

	// Locate the pos-th match in the full expanded tree so we can reveal its ancestors.
	savedStates := make(map[*Node]bool)
	collectCollapseStates(m.root, savedStates)
	m.root.SetAllCollapsed(false)
	m.rebuildLines()

	var targetNode *Node
	seen := 0
	for _, l := range m.lines {
		if lineMatchesQuery(l, q) {
			if seen == pos {
				targetNode = l.valueNode
				break
			}
			seen++
		}
	}

	restoreCollapseStates(m.root, savedStates)
	if targetNode != nil {
		expandAncestors(m.root, targetNode)
	}
	m.rebuildLines()

	// Re-find the pos-th match after expanding ancestors so line indices are exact.
	seen = 0
	for i, l := range m.lines {
		if lineMatchesQuery(l, q) {
			if seen == pos {
				m.cursor = i
				m.ensureCursorVisible()
				break
			}
			seen++
		}
	}

	m.statusMsg = fmt.Sprintf("Match %d/%d for %q", pos+1, len(m.matches), m.lastQuery)
}

func lineMatchesQuery(l displayLine, q string) bool {
	if l.hasKey && strings.Contains(strings.ToLower(l.key), q) {
		return true
	}
	if l.valueNode == nil {
		return false
	}
	switch l.valueNode.Kind {
	case KindString:
		return strings.Contains(strings.ToLower(l.valueNode.StrVal), q)
	case KindNumber:
		return strings.Contains(strings.ToLower(l.valueNode.RawNum), q)
	case KindBool:
		return strings.Contains(strings.ToLower(strconv.FormatBool(l.valueNode.BoolVal)), q)
	case KindNull:
		return strings.Contains("null", q)
	default:
		return false
	}
}

func collectCollapseStates(n *Node, states map[*Node]bool) {
	if n == nil {
		return
	}
	if n.IsContainer() {
		states[n] = n.Collapsed
	}
	for _, e := range n.Entries {
		collectCollapseStates(e.Value, states)
	}
	for _, item := range n.Items {
		collectCollapseStates(item, states)
	}
}

func restoreCollapseStates(n *Node, states map[*Node]bool) {
	if n == nil {
		return
	}
	if n.IsContainer() {
		if prev, ok := states[n]; ok {
			n.Collapsed = prev
		}
	}
	for _, e := range n.Entries {
		restoreCollapseStates(e.Value, states)
	}
	for _, item := range n.Items {
		restoreCollapseStates(item, states)
	}
}

func expandAncestors(curr, target *Node) bool {
	if curr == nil {
		return false
	}
	if curr == target {
		return true
	}
	for _, e := range curr.Entries {
		if expandAncestors(e.Value, target) {
			curr.Collapsed = false
			return true
		}
	}
	for _, item := range curr.Items {
		if expandAncestors(item, target) {
			curr.Collapsed = false
			return true
		}
	}
	return false
}

func (m *Model) viewportHeight() int {
	return max(1, m.height-4)
}

func (m *Model) ensureCursorVisible() {
	vh := m.viewportHeight()
	if len(m.lines) == 0 || vh <= 0 {
		m.offset = 0
		return
	}

	// Clamp effective margin so it never exceeds half the viewport.
	margin := min(m.scrollOff, max(0, (vh-1)/2))

	if m.cursor < m.offset+margin {
		m.offset = m.cursor - margin
	} else if m.cursor >= m.offset+vh-margin {
		m.offset = m.cursor - (vh - 1 - margin)
	}

	maxOffset := max(0, len(m.lines)-vh)
	m.offset = max(0, min(m.offset, maxOffset))
}

type visualRow struct {
	entryIdx   int
	line       displayLine
	showNumber bool
}

func (m Model) buildVisualRows() []visualRow {
	rows := make([]visualRow, 0, len(m.lines))
	for idx, l := range m.lines {
		rows = append(rows, visualRow{
			entryIdx:   idx,
			line:       l,
			showNumber: true,
		})
		for _, extra := range l.extraRows {
			rows = append(rows, visualRow{
				entryIdx:   idx,
				line:       extra,
				showNumber: false,
			})
		}
	}
	return rows
}

func (m Model) View() tea.View {
	if m.mode == modeHelp {
		v := tea.NewView(m.renderHelpView())
		v.AltScreen = true
		return v
	}

	var b strings.Builder
	allRows := m.buildVisualRows()
	vh := m.viewportHeight()

	// Find visual row index corresponding to m.cursor so scrolling stays anchored to the selected entry.
	cursorRow := 0
	for rIdx, vr := range allRows {
		if vr.entryIdx == m.cursor {
			cursorRow = rIdx
			break
		}
	}

	if cursorRow < m.offset {
		m.offset = cursorRow
	} else if cursorRow >= m.offset+vh {
		m.offset = cursorRow - vh + 1
	}
	maxOffset := max(0, len(allRows)-vh)
	m.offset = max(0, min(m.offset, maxOffset))

	end := min(len(allRows), m.offset+vh)
	gutterWidth := len(strconv.Itoa(m.maxLogicalLine()))
	curLogical := 1
	if len(m.lines) > 0 && m.cursor >= 0 && m.cursor < len(m.lines) {
		curLogical = m.lines[m.cursor].logicalLine
	}

	for i := m.offset; i < end; i++ {
		vr := allRows[i]
		gutter := m.renderGutter(vr.line.logicalLine, curLogical, gutterWidth, vr.showNumber)
		isSelectedEntry := vr.entryIdx == m.cursor
		rendered := m.renderDisplayLine(vr.line, isSelectedEntry, isSelectedEntry && vr.showNumber)
		b.WriteString(gutter + rendered)
		if i < end-1 {
			b.WriteByte('\n')
		}
	}

	b.WriteByte('\n')

	var promptLine string
	switch m.mode {
	case modeSearch:
		promptLine = "/" + m.inputBuf
	case modeCommand:
		promptLine = ":" + m.inputBuf
	default:
		countPart := ""
		if m.countBuf != "" {
			countPart = " | count: " + m.countBuf
		}
		status := fmt.Sprintf("Line %d/%d%s", min(m.cursor+1, max(1, len(m.lines))), max(1, len(m.lines)), countPart)
		if m.statusMsg != "" {
			status += " | " + m.statusMsg
		}
		promptLine = m.styles.Meta.Render(status)
	}

	b.WriteString(promptLine)
	b.WriteByte('\n')
	help := "j/k: move • 0/$: start/end • z/Z: nested/subtree • M/E: all • t/T: string/all strings • /: search • n/N: next/prev • u/r: nums • F1/:help • q: quit"
	b.WriteString(m.styles.Meta.Render(help))
	b.WriteByte('\n')
	b.WriteString(m.renderModeBadge())

	v := tea.NewView(b.String())
	v.AltScreen = true
	return v
}

func (m Model) renderGutter(lineNum, curLineNum, width int, showNumber bool) string {
	if !m.lineNumbers && !m.relativeLineNumbers {
		return ""
	}
	if !showNumber {
		return strings.Repeat(" ", width+1)
	}
	var num int
	if m.relativeLineNumbers {
		if lineNum == curLineNum && m.lineNumbers {
			num = lineNum
		} else {
			num = absInt(lineNum - curLineNum)
		}
	} else {
		num = lineNum
	}
	return m.styles.LineNum.Render(fmt.Sprintf("%*d ", width, num))
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func (m Model) renderDisplayLine(l displayLine, selected bool, highlightRow bool) string {
	var line strings.Builder
	pad := strings.Repeat(" ", l.depth*m.indent)
	line.WriteString(pad)

	if l.hasKey {
		keyStr := m.styles.Key.Render(strconv.Quote(l.key))
		if selected {
			keyStr = m.styles.Cursor.Render(keyStr)
		}
		line.WriteString(keyStr)
		line.WriteString(m.styles.Punct.Render(": "))
	}

	switch l.kind {
	case lineObjectOpen:
		line.WriteString(m.styles.Punct.Render("{"))
		if l.container != nil && l.container.Collapsed {
			line.WriteString(m.renderCollapsedPreview(l.container))
			line.WriteString(m.styles.Punct.Render("}"))
			if l.trailing != "" {
				line.WriteString(m.styles.Punct.Render(l.trailing))
			}
		}

	case lineObjectClose:
		line.WriteString(m.styles.Punct.Render("}"))
		if l.trailing != "" {
			line.WriteString(m.styles.Punct.Render(l.trailing))
		}

	case lineArrayOpen:
		line.WriteString(m.styles.Punct.Render("["))
		if l.container != nil && l.container.Collapsed {
			line.WriteString(m.renderCollapsedArrayContent(l))
			line.WriteString(m.styles.Punct.Render("]"))
			if l.trailing != "" {
				line.WriteString(m.styles.Punct.Render(l.trailing))
			}
		} else if l.isRootArray {
			line.WriteString(" ")
			line.WriteString(m.styles.Meta.Render(fmt.Sprintf("(length: %d)", l.arrayLength)))
		}

	case lineArrayClose:
		line.WriteString(m.styles.Punct.Render("]"))
		if l.trailing != "" {
			line.WriteString(m.styles.Punct.Render(l.trailing))
		}

	case lineScalar:
		line.WriteString(m.renderScalar(l))
		if l.trailing != "" {
			line.WriteString(m.styles.Punct.Render(l.trailing))
		}
	}

	out := line.String()
	if highlightRow {
		return m.styles.Cursor.Render(out)
	}
	return out
}

func (m Model) renderScalar(l displayLine) string {
	n := l.valueNode
	if n == nil {
		return ""
	}

	switch n.Kind {
	case KindObject:
		return m.styles.Punct.Render("{}")

	case KindArray:
		s := m.styles.Punct.Render("[]")
		if l.isRootArray {
			s += " " + m.styles.Meta.Render("(length: 0)")
		}
		return s

	case KindString:
		if l.isWrappedSeg {
			return m.styles.String.Render(l.wrappedPart)
		}
		if !n.Truncated {
			return m.styles.String.Render(strconv.Quote(n.StrVal))
		}
		runes := []rune(n.StrVal)
		if len(runes) <= m.truncateWidth {
			return m.styles.String.Render(strconv.Quote(n.StrVal))
		}
		start := min(n.HScroll, len(runes)-m.truncateWidth)
		end := min(len(runes), start+m.truncateWidth)
		sliceStr := string(runes[start:end])
		prefix := ""
		suffix := ""
		if start > 0 {
			prefix = "…"
		}
		if end < len(runes) {
			suffix = "…"
		}
		return m.styles.String.Render(`"` + prefix + sliceStr + suffix + `"`)

	case KindNumber:
		return m.styles.Number.Render(n.RawNum)

	case KindBool:
		return m.styles.BoolOrNull.Render(strconv.FormatBool(n.BoolVal))

	case KindNull:
		return m.styles.BoolOrNull.Render("null")

	default:
		return ""
	}
}

func HelpLines() []string {
	return []string{
		"JSON VIEWER - KEYBOARD CONTROLS & NAVIGATION",
		strings.Repeat("=", 44),
		"",
		"MOVEMENT",
		"  j / Down          Move down 1 row (prefix with number: 5j)",
		"  k / Up            Move up 1 row (prefix with number: 12k)",
		"  g / Home          Jump to first line",
		"  G / End           Jump to last line",
		"  ScrollOff         Keeps N lines visible above/below cursor",
		"",
		"CONTAINERS (OBJECTS & ARRAYS)",
		"  Enter / Space     Toggle expand/collapse container at cursor",
		"  h                 Collapse container at cursor",
		"  l                 Expand container at cursor",
		"  z                 Toggle collapse/expand nested values (top level stays visible)",
		"  Z                 Toggle collapse/expand subtree at cursor",
		"  M                 Collapse all objects and arrays",
		"  E                 Expand all objects and arrays",
		"",
		"STRINGS & HORIZONTAL SCROLL",
		"  t                 Toggle string truncation (when cursor is on a string key)",
		"  T                 Toggle all string truncation",
		"  h / Left / [      Scroll truncated string left (supports count prefix)",
		"  l / Right / ]     Scroll truncated string right (supports count prefix)",
		"  0                 Jump to start of truncated string (when no count prefix)",
		"  $                 Jump to end of truncated string",
		"",
		"SEARCH",
		"  /                 Enter search query (matches keys and values)",
		"  n                 Jump to next match (expands collapsed parents)",
		"  N                 Jump to previous match",
		"",
		"NUMBERS & COMMANDS",
		"  u                 Toggle line numbers",
		"  r                 Toggle relative line numbers",
		"  :set nu / nonu    Enable / disable line numbers",
		"  :set rnu / nornu  Enable / disable relative line numbers",
		"  :set so=<N>       Set scroll offset to N lines (:set noso to disable)",
		"  :help / F1        Open this help page",
		"  q / :q / Ctrl+C   Quit",
	}
}

func (m Model) renderHelpView() string {
	lines := HelpLines()
	viewH := max(1, m.height-2)
	maxScroll := max(0, len(lines)-viewH)
	start := min(m.helpScroll, maxScroll)
	end := min(len(lines), start+viewH)

	var b strings.Builder
	for i := start; i < end; i++ {
		line := lines[i]
		if strings.HasPrefix(line, "JSON VIEWER") {
			b.WriteString(m.styles.Key.Render(line))
		} else if len(line) > 0 && line[0] != ' ' && line[0] != '=' {
			b.WriteString(m.styles.Number.Render(line))
		} else {
			b.WriteString(line)
		}
		if i < end-1 {
			b.WriteByte('\n')
		}
	}

	b.WriteByte('\n')
	footer := fmt.Sprintf("Help lines %d-%d/%d • j/k or d/u: scroll • g/G: top/bottom • Esc/q/F1/Enter: close",
		min(len(lines), start+1), end, len(lines))
	b.WriteString(m.renderModeBadge() + " " + m.styles.Meta.Render(footer))
	return b.String()
}

func (m *Model) toggleSubtreeAtCursor() {
	if len(m.lines) == 0 {
		return
	}
	line := m.lines[m.cursor]

	// Prefer line.valueNode so pressing Shift+Enter on a key like "foo": { ... }
	// targets "foo"'s container; fall back to line.container (e.g., on a closing brace).
	target := line.valueNode
	if target == nil || !target.IsContainer() {
		target = line.container
	}
	if target == nil || !target.IsContainer() {
		return
	}

	// If the container is collapsed or any nested container inside it is collapsed,
	// expand the entire subtree; otherwise collapse it.
	shouldExpand := target.Collapsed || hasAnyCollapsedDescendant(target)
	setSubtreeCollapsed(target, !shouldExpand)
	m.rebuildLines()

	if line.hasKey {
		if shouldExpand {
			m.statusMsg = fmt.Sprintf("Expanded all nested values under %q", line.key)
		} else {
			m.statusMsg = fmt.Sprintf("Collapsed all nested values under %q", line.key)
		}
	}
}

func hasAnyCollapsedDescendant(n *Node) bool {
	if n == nil {
		return false
	}
	for _, e := range n.Entries {
		if e.Value != nil && e.Value.IsContainer() {
			if e.Value.Collapsed || hasAnyCollapsedDescendant(e.Value) {
				return true
			}
		}
	}
	for _, item := range n.Items {
		if item != nil && item.IsContainer() {
			if item.Collapsed || hasAnyCollapsedDescendant(item) {
				return true
			}
		}
	}
	return false
}

func setSubtreeCollapsed(n *Node, collapsed bool) {
	if n == nil {
		return
	}
	if n.IsContainer() {
		n.Collapsed = collapsed
	}
	for _, e := range n.Entries {
		setSubtreeCollapsed(e.Value, collapsed)
	}
	for _, item := range n.Items {
		setSubtreeCollapsed(item, collapsed)
	}
}

func (m *Model) maxLogicalLine() int {
	return max(1, m.nextLineNum-1)
}

func (m *Model) availableContentWidth(depth int) int {
	gutterWidth := 0
	if m.lineNumbers || m.relativeLineNumbers {
		gutterWidth = len(strconv.Itoa(m.maxLogicalLine())) + 1
	}
	indentWidth := depth * m.indent
	return max(10, m.width-gutterWidth-indentWidth-1)
}

func wrapExpandedString(s string, firstLineOverhead, maxWidth int) []string {
	quoted := strconv.Quote(s)
	runes := []rune(quoted)
	firstAvail := max(8, maxWidth-firstLineOverhead)
	if len(runes) <= firstAvail {
		return []string{quoted}
	}

	var parts []string
	parts = append(parts, string(runes[:firstAvail]))
	idx := firstAvail

	nextAvail := max(8, maxWidth)
	for idx < len(runes) {
		end := min(len(runes), idx+nextAvail)
		parts = append(parts, string(runes[idx:end]))
		idx = end
	}
	return parts
}

func (m *Model) allocLineNum() int {
	n := m.nextLineNum
	m.nextLineNum++
	return n
}

func (m Model) renderModeBadge() string {
	var label string
	var bg lipgloss.RGBColor

	switch m.mode {
	case modeCommand:
		label = "COMMAND"
		bg = lipgloss.RGBColor{R: 206, G: 145, B: 120} // Warm amber/orange
	case modeSearch:
		label = "SEARCH"
		bg = lipgloss.RGBColor{R: 181, G: 206, B: 168} // Soft green
	case modeHelp:
		label = "HELP"
		bg = lipgloss.RGBColor{R: 156, G: 220, B: 254} // Sky blue
	default:
		label = "NORMAL"
		bg = lipgloss.RGBColor{R: 86, G: 156, B: 214} // Accent blue
	}

	return lipgloss.NewStyle().
		Foreground(lipgloss.RGBColor{R: 20, G: 22, B: 26}).
		Background(bg).
		Bold(true).
		Padding(0, 1).
		Render(label)
}

const collapsedPreviewMaxRunes = 48

func (m Model) renderCollapsedPreview(n *Node) string {
	if n == nil {
		return ""
	}

	var raw strings.Builder
	switch n.Kind {
	case KindObject:
		raw.WriteString(" ")
		for i, entry := range n.Entries {
			if i > 0 {
				raw.WriteString(", ")
			}
			raw.WriteString(strconv.Quote(entry.Key))
			raw.WriteString(": ")
			raw.WriteString(compactNodeSnippet(entry.Value))
		}
		raw.WriteString(" ")

	case KindArray:
		raw.WriteString(" ")
		for i, item := range n.Items {
			if i > 0 {
				raw.WriteString(", ")
			}
			raw.WriteString(compactNodeSnippet(item))
		}
		raw.WriteString(" ")

	default:
		return ""
	}

	preview := raw.String()
	runes := []rune(preview)
	if len(runes) > collapsedPreviewMaxRunes {
		preview = string(runes[:collapsedPreviewMaxRunes-1]) + "… "
	}

	return m.styles.Meta.Render(preview)
}

func (m Model) collapsedArrayBudget(l displayLine) int {
	gutterWidth := 0
	if m.lineNumbers || m.relativeLineNumbers {
		gutterWidth = len(strconv.Itoa(m.maxLogicalLine())) + 1
	}
	indentWidth := l.depth * m.indent
	// Account for `[ (length: N)  ]` and a small safety margin.
	overhead := gutterWidth + indentWidth + len(fmt.Sprintf("[ (length: %d)  ]", l.arrayLength)) + 2
	if l.hasKey {
		overhead += len([]rune(strconv.Quote(l.key))) + 2
	}
	availTermWidth := max(8, m.width-overhead)
	return min(m.truncateWidth, availTermWidth)
}

func formatArrayItemText(n *Node) string {
	if n == nil {
		return "null"
	}
	switch n.Kind {
	case KindObject:
		return "{}"
	case KindArray:
		return "[]"
	case KindString:
		return strconv.Quote(n.StrVal)
	case KindNumber:
		return n.RawNum
	case KindBool:
		return strconv.FormatBool(n.BoolVal)
	case KindNull:
		return "null"
	default:
		return ""
	}
}

func (m Model) renderCollapsedArrayContent(l displayLine) string {
	n := l.container
	if n == nil || n.Kind != KindArray {
		return ""
	}

	var parts []string
	for _, item := range n.Items {
		parts = append(parts, formatArrayItemText(item))
	}
	joined := strings.Join(parts, ", ")

	budget := m.collapsedArrayBudget(l)
	runes := []rune(joined)
	if len(runes) > budget {
		if budget <= 1 {
			joined = "…"
		} else {
			joined = string(runes[:budget-1]) + "…"
		}
	}

	var out strings.Builder
	out.WriteString(" ")
	out.WriteString(m.styles.Meta.Render(fmt.Sprintf("(length: %d)", len(n.Items))))
	if joined != "" {
		out.WriteString(" ")
		out.WriteString(m.styles.Meta.Render(joined))
	}
	out.WriteString(" ")
	return out.String()
}

func compactNodeSnippet(n *Node) string {
	if n == nil {
		return "null"
	}
	switch n.Kind {
	case KindObject:
		if len(n.Entries) == 0 {
			return "{}"
		}
		return "{…}"
	case KindArray:
		if len(n.Items) == 0 {
			return "[]"
		}
		return "[…]"
	case KindString:
		q := strconv.Quote(n.StrVal)
		runes := []rune(q)
		if len(runes) > 18 {
			return string(runes[:17]) + `…"`
		}
		return q
	case KindNumber:
		return n.RawNum
	case KindBool:
		return strconv.FormatBool(n.BoolVal)
	case KindNull:
		return "null"
	default:
		return ""
	}
}
