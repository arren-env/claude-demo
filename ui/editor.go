package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"gift16/asm"
)

// Option configures New.
type Option func(*Model)

// WithAssembler replaces the assembler (tests use a fake until P2's lands).
func WithAssembler(f func(string) asm.Program) Option { return func(m *Model) { m.assemble = f } }

// WithBoot shows the fake BIOS boot screen before the machine starts.
func WithBoot() Option { return func(m *Model) { m.booting = true } }

const maxErrLines = 5 // error lines shown under the editor

type editorState struct {
	editing  bool
	ed       textarea.Model
	editErrs []asm.Error
}

func newEditor(t Theme) textarea.Model {
	ed := textarea.New()
	ed.ShowLineNumbers = true
	ed.Prompt = ""
	ed.CharLimit = 0
	ed.MaxHeight = 0
	fg := lipgloss.Color(t.Fg)
	dim := lipgloss.Color(t.Dim)
	for _, st := range []*textarea.Style{&ed.FocusedStyle, &ed.BlurredStyle} {
		st.Base = lipgloss.NewStyle()
		st.Text = lipgloss.NewStyle().Foreground(fg)
		st.LineNumber = lipgloss.NewStyle().Foreground(dim)
		st.CursorLineNumber = lipgloss.NewStyle().Foreground(lipgloss.Color(t.Hi))
		st.CursorLine = lipgloss.NewStyle().Foreground(fg).Background(lipgloss.Color(t.Code))
		st.EndOfBuffer = lipgloss.NewStyle().Foreground(dim)
		st.Placeholder = lipgloss.NewStyle().Foreground(dim)
	}
	ed.Cursor.Style = lipgloss.NewStyle().Foreground(lipgloss.Color(t.Hi))
	return ed
}

// leftW is the width of the source/editor column for the current layout.
func (m Model) leftW() int {
	if m.w >= fullW && m.h >= fullH {
		return m.w - middleW - rightW
	}
	return m.w - middleW
}

// sizeEditor fits the textarea inside the left pane, leaving room for errors.
func (m *Model) sizeEditor() {
	errH := min(len(m.editErrs), maxErrLines)
	if errH > 0 {
		errH++ // blank separator line
	}
	m.ed.SetWidth(max(m.leftW()-4, 10))
	m.ed.SetHeight(max(m.h-2-2-errH, 3))
}

func (m *Model) startEditing() {
	m.editing = true
	m.editErrs = nil
	if m.cur < len(m.progs) {
		m.ed.SetValue(m.progs[m.cur].Src)
	}
	m.ed.Focus()
	m.sizeEditor()
}

func (m *Model) stopEditing() {
	m.editing = false
	m.editErrs = nil
	m.ed.Blur()
}

// updateEditor handles keys while the editor is open. Only ctrl+s / F5
// (assemble) and esc (cancel) are commands; everything else is typing.
func (m Model) updateEditor(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.stopEditing()
		return m, nil
	case "ctrl+s", "f5":
		m.assembleDraft()
		return m, nil
	}
	var cmd tea.Cmd
	m.ed, cmd = m.ed.Update(msg)
	return m, cmd
}

// assembleDraft assembles the editor text. On success the new program
// replaces the old one and runs; on failure the old one keeps running.
func (m *Model) assembleDraft() {
	src := m.ed.Value()
	if strings.TrimSpace(src) == "" {
		m.editErrs = []asm.Error{{Msg: "program is empty"}}
		m.sizeEditor()
		return
	}
	p := m.assemble(src)
	if len(p.Errors) > 0 {
		m.editErrs = p.Errors
		m.sizeEditor()
		return
	}
	if m.cur < len(m.progs) {
		m.progs[m.cur].Src = src
	}
	m.install(src, p)
	m.running = true
	m.stopEditing()
}

func (m Model) paneEditor(w, h int) string {
	name := "EDIT"
	if m.cur < len(m.progs) {
		name = "EDIT " + m.progs[m.cur].Name
	}
	body := strings.Split(m.ed.View(), "\n")
	if len(m.editErrs) > 0 {
		body = append(body, "")
		for i, e := range m.editErrs {
			if i == maxErrLines-1 && len(m.editErrs) > maxErrLines {
				body = append(body, m.st.err.Render(fmt.Sprintf("… %d more errors", len(m.editErrs)-i)))
				break
			}
			where := ""
			if e.Line > 0 {
				where = fmt.Sprintf("line %d: ", e.Line)
			}
			body = append(body, m.st.err.Render("✗ "+where+e.Msg))
		}
	}
	return m.pane(name+" · ctrl+s assemble · esc cancel", body, w, h)
}

// WithStartProgram picks the program shown first, by name (e.g. "snake.asm").
// An unknown name keeps the first program.
func WithStartProgram(name string) Option { return func(m *Model) { m.startName = name } }
