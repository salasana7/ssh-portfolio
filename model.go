package main

import (
	_ "embed"
	"math"
	"math/rand"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/ssh"
	"github.com/charmbracelet/wish/bubbletea"
)

//go:embed portrait.ans
var asciiPortrait string

const nameText = "Camila Velasquez Guzman"

var bioParas = []string{
	"I'm a builder drawn to engineering problems that cut across traditional domains.",
	"I enjoy working on complex systems, developer tooling, and infrastructure. Recently I've been exploring how AI is reshaping developer workflows and how we can automate the way we work.",
	"Outside of engineering, I'm deeply interested in languages, history, politics, and puzzles. Fluent in Russian, Spanish, English, French, Finnish, JavaScript and Python.",
}

var links = []string{
	"github.com/salasana7",
}

var brightnessRamp = []byte(" .-=+*x#X$&@")

// Glitch characters — random noise during reveal
var glitchChars = []byte("/:;|!<>~^`")

const (
	introTicks    = 30  // ~1.8s at 60ms — portrait reveal
	typeStartTick = 12  // text starts typing at this tick
	charsPerTick  = 1   // characters revealed per tick
	introTickMs   = 60
	shimmerTickMs = 200
)

type tickMsg time.Time

type point struct{ y, col int }

type model struct {
	width      int
	height     int
	tick       int
	rng        *rand.Rand
	revealOrder []int // shuffled indices into allCells
	allCells    []point
}

func teaHandler(sess ssh.Session) (tea.Model, []tea.ProgramOption) {
	pty, _, _ := sess.Pty()
	m := model{
		width:  pty.Window.Width,
		height: pty.Window.Height,
		rng:    rand.New(rand.NewSource(time.Now().UnixNano())),
	}
	m.allCells = collectCells(asciiPortrait)
	m.revealOrder = make([]int, len(m.allCells))
	for i := range m.revealOrder {
		m.revealOrder[i] = i
	}
	m.rng.Shuffle(len(m.revealOrder), func(i, j int) {
		m.revealOrder[i], m.revealOrder[j] = m.revealOrder[j], m.revealOrder[i]
	})
	return m, []tea.ProgramOption{tea.WithAltScreen()}
}

func collectCells(portrait string) []point {
	lines := strings.Split(trimTrailingEmpty(portrait), "\n")
	var cells []point
	for y, line := range lines {
		col := 0
		inEsc := false
		for _, r := range line {
			if r == '\033' {
				inEsc = true
				continue
			}
			if inEsc {
				if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
					inEsc = false
				}
				continue
			}
			if r != ' ' {
				cells = append(cells, point{y, col})
			}
			col++
		}
	}
	return cells
}

func doTick(intro bool) tea.Cmd {
	ms := shimmerTickMs
	if intro {
		ms = introTickMs
	}
	return tea.Tick(time.Duration(ms)*time.Millisecond, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func (m model) Init() tea.Cmd {
	return doTick(true)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c", "esc":
			return m, tea.Quit
		}
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	case tickMsg:
		m.tick++
		return m, doTick(m.tick < introTicks)
	}
	return m, nil
}

func (m model) View() string {
	s := styles(m.width)

	portrait := trimTrailingEmpty(asciiPortrait)

	if m.tick < introTicks {
		portrait = glitchReveal(portrait, m.revealOrder, m.allCells, m.tick, m.rng)
	} else {
		portrait = shimmer(portrait, m.tick, m.rng)
	}

	portraitLines := strings.Split(portrait, "\n")
	portraitHeight := len(portraitLines)

	textWidth := 44
	if m.width > 0 {
		artWidth := estimateANSIWidth(strings.Split(trimTrailingEmpty(asciiPortrait), "\n"))
		available := m.width - artWidth - 6
		if available > 20 && available < textWidth {
			textWidth = available
		}
	}

	name := "\033[1m" + highlightI(nameText)

	var bioBlocks []string
	for _, p := range bioParas {
		wrapped := wordWrap(p, textWidth)
		bioBlocks = append(bioBlocks, highlightI(wrapped))
	}
	bioBlock := strings.Join(bioBlocks, "\n\n")

	var linkParts []string
	for _, l := range links {
		linkParts = append(linkParts, s.link.Render(l))
	}
	linkBlock := strings.Join(linkParts, "\n")

	hint := s.hint.Render("press q to exit")

	// Always build the full right side to reserve space
	fullRight := lipgloss.JoinVertical(lipgloss.Left,
		name, "", bioBlock, "", linkBlock, "", hint,
	)

	// Typewriter: reveal characters one by one
	typedChars := 0
	if m.tick > typeStartTick {
		typedChars = (m.tick - typeStartTick) * charsPerTick
	}
	totalVisible := visibleLen(fullRight) - strings.Count(fullRight, "\n")
	typing := typedChars > 0 && typedChars < totalVisible
	cursorOn := typing && (m.tick%6 < 3) // blink every ~3 ticks
	rightSide := typewrite(fullRight, typedChars, cursorOn)

	rightLines := strings.Split(rightSide, "\n")
	rightHeight := len(rightLines)
	if portraitHeight > rightHeight {
		pad := (portraitHeight - rightHeight) / 2
		rightSide = strings.Repeat("\n", pad) + rightSide
	}

	gap := "      "
	content := lipgloss.JoinHorizontal(lipgloss.Top, portrait, gap, rightSide)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
}

// typewrite reveals the first n visible characters of s, blanking the rest.
// typewrite reveals the first n non-space printable characters of s.
// Spaces/newlines between content are revealed automatically when adjacent text is shown.
// If cursorOn is true, shows a blinking block cursor after the last typed character.
func typewrite(s string, n int, cursorOn bool) string {
	// Pass 1: map each non-space visible char to its index in the string,
	// and track which line/position the nth char falls on (cursor).
	type charInfo struct {
		runeIdx int
		line    int
		col     int
	}
	var chars []charInfo
	lineNum := 0
	col := 0
	inEsc := false
	for i, r := range s {
		if r == '\033' {
			inEsc = true
			continue
		}
		if inEsc {
			if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
				inEsc = false
			}
			continue
		}
		if r == '\n' {
			lineNum++
			col = 0
			continue
		}
		if r != ' ' {
			chars = append(chars, charInfo{i, lineNum, col})
		}
		col++
	}

	// Which chars are revealed
	revealUpTo := n
	if revealUpTo > len(chars) {
		revealUpTo = len(chars)
	}

	// Build set of revealed rune indices
	revealedIdx := make(map[int]bool, revealUpTo)
	for i := 0; i < revealUpTo; i++ {
		revealedIdx[chars[i].runeIdx] = true
	}

	// Find cursor position: right after last revealed char
	cursorLine := -1
	cursorCol := -1
	if cursorOn && revealUpTo > 0 && revealUpTo < len(chars) {
		last := chars[revealUpTo-1]
		cursorLine = last.line
		cursorCol = last.col + 1
	}

	// Also reveal spaces on lines that have any revealed content,
	// but only up to the last revealed char on that line.
	lastColOnLine := make(map[int]int)
	for i := 0; i < revealUpTo; i++ {
		c := chars[i]
		if c.col > lastColOnLine[c.line] {
			lastColOnLine[c.line] = c.col
		}
	}

	// Pass 2: build output
	var b strings.Builder
	lineNum = 0
	col = 0
	inEsc = false
	pendingEsc := ""

	for i, r := range s {
		if r == '\033' {
			inEsc = true
			pendingEsc = string(r)
			continue
		}
		if inEsc {
			pendingEsc += string(r)
			if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
				inEsc = false
				if revealedIdx[i] || (r == 'm' && pendingEsc == "\033[0m") {
					// emit escape for revealed chars, or reset sequences
				}
				// Always check: is the next non-space char on this line revealed?
				if lineLastCol, ok := lastColOnLine[lineNum]; ok && col <= lineLastCol {
					b.WriteString(pendingEsc)
				}
				pendingEsc = ""
			}
			continue
		}

		if r == '\n' {
			b.WriteRune(r)
			lineNum++
			col = 0
			continue
		}

		lineLastCol, lineHasContent := lastColOnLine[lineNum]
		if revealedIdx[i] {
			b.WriteRune(r)
		} else if r == ' ' && lineHasContent && col <= lineLastCol {
			// Reveal spaces on lines with content, up to last revealed char
			b.WriteByte(' ')
		} else if cursorOn && lineNum == cursorLine && col == cursorCol {
			b.WriteString("\033[7m \033[0m")
		} else {
			b.WriteByte(' ')
		}
		col++
	}
	return b.String()
}

// glitchReveal randomly reveals characters with glitch noise in unrevealed spots.
func glitchReveal(portrait string, order []int, cells []point, tick int, rng *rand.Rand) string {
	total := len(cells)
	progress := float64(tick) / float64(introTicks)
	eased := 1.0 - math.Pow(1.0-progress, 2.0)
	revealCount := int(eased * float64(total))

	revealed := make(map[[2]int]bool, revealCount)
	for i := 0; i < revealCount && i < len(order); i++ {
		p := cells[order[i]]
		revealed[[2]int{p.y, p.col}] = true
	}

	lines := strings.Split(portrait, "\n")
	var result strings.Builder

	for y, line := range lines {
		if y > 0 {
			result.WriteByte('\n')
		}
		inEsc := false
		escBuf := ""
		col := 0
		for _, r := range line {
			if r == '\033' {
				inEsc = true
				escBuf = string(r)
				continue
			}
			if inEsc {
				escBuf += string(r)
				if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
					inEsc = false
					if revealed[[2]int{y, col}] {
						result.WriteString(escBuf)
					}
					escBuf = ""
				}
				continue
			}

			if revealed[[2]int{y, col}] {
				result.WriteRune(r)
			} else if r != ' ' && rng.Float64() < 0.08 {
				// Random glitch noise in empty spots
				result.WriteByte(glitchChars[rng.Intn(len(glitchChars))])
			} else {
				result.WriteByte(' ')
			}
			col++
		}
	}
	return result.String()
}

func shimmer(portrait string, tick int, rng *rand.Rand) string {
	lines := strings.Split(portrait, "\n")
	var result strings.Builder

	for y, line := range lines {
		if y > 0 {
			result.WriteByte('\n')
		}
		inEsc := false
		col := 0
		for _, r := range []rune(line) {
			if r == '\033' {
				inEsc = true
				result.WriteRune(r)
				continue
			}
			if inEsc {
				result.WriteRune(r)
				if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
					inEsc = false
				}
				continue
			}

			idx := brightnessIndex(byte(r))
			if idx >= 0 {
				wave := math.Sin(float64(tick)*0.3 + float64(col)*0.15 + float64(y)*0.1)
				shift := int(math.Round(wave * 0.6))
				if rng.Float64() < 0.003 {
					shift += rng.Intn(2) + 1
				}
				newIdx := idx + shift
				if newIdx < 0 {
					newIdx = 0
				}
				if newIdx >= len(brightnessRamp) {
					newIdx = len(brightnessRamp) - 1
				}
				result.WriteByte(brightnessRamp[newIdx])
			} else {
				result.WriteRune(r)
			}
			col++
		}
	}
	return result.String()
}

func brightnessIndex(b byte) int {
	for i, c := range brightnessRamp {
		if c == b {
			return i
		}
	}
	return -1
}

func trimTrailingEmpty(s string) string {
	lines := strings.Split(s, "\n")
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

func estimateANSIWidth(lines []string) int {
	max := 0
	for _, line := range lines {
		w := visibleLen(line)
		if w > max {
			max = w
		}
	}
	return max
}

func visibleLen(s string) int {
	n := 0
	inEsc := false
	for _, r := range s {
		if r == '\033' {
			inEsc = true
			continue
		}
		if inEsc {
			if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
				inEsc = false
			}
			continue
		}
		n++
	}
	return n
}

func highlightI(text string) string {
	white := "\033[38;2;255;255;255m"
	red := "\033[38;2;224;80;80m"
	reset := "\033[0m"

	var b strings.Builder
	buf := ""
	for _, r := range text {
		if r == 'i' || r == 'I' {
			if buf != "" {
				b.WriteString(white + buf + reset)
				buf = ""
			}
			b.WriteString(red + string(r) + reset)
		} else {
			buf += string(r)
		}
	}
	if buf != "" {
		b.WriteString(white + buf + reset)
	}
	return b.String()
}

func wordWrap(text string, width int) string {
	words := strings.Fields(text)
	if len(words) == 0 {
		return ""
	}
	var lines []string
	line := words[0]
	for _, w := range words[1:] {
		if len(line)+1+len(w) > width {
			lines = append(lines, line)
			line = w
		} else {
			line += " " + w
		}
	}
	lines = append(lines, line)
	return strings.Join(lines, "\n")
}

var _ bubbletea.Handler = teaHandler
