package tui

import (
	tea "charm.land/bubbletea/v2"
)

// askSave asks to confirm saving the current form; the next key answers.
func (m *Model) askSave() {
	m.inputError = ""
	m.confirmSave = true
}

// answerSave handles the key after askSave: y or Y saves, Ctrl+C quits and
// any other key returns to editing.
func (m *Model) answerSave(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	m.confirmSave = false
	switch {
	case msg.String() == "ctrl+c":
		m.done = true
		return m, tea.Quit
	case msg.Text == "y" || msg.Text == "Y":
		return m.submitForm()
	}
	return m, nil
}

// submitForm saves the form on the current screen.
func (m *Model) submitForm() (tea.Model, tea.Cmd) {
	switch m.screen {
	case ScreenAPIKeyInput:
		return m.submitAPIKey()
	case ScreenProviderConfig:
		return m.submitLocalProvider()
	case ScreenCustomProvider:
		return m.submitCustomProvider()
	case ScreenModelTiers:
		return m.submitModelTiers()
	}
	return m, nil
}

// formHelp renders a form's footer: any input error, then the key help or the
// save prompt while it's pending. It starts with footerStart, so it stays on
// screen when the form scrolls. escAction names what Esc does on this screen.
func (m *Model) formHelp(escAction string) string {
	footer := footerStart
	if m.inputError != "" {
		footer += m.styles.Error.Render("✗ "+m.inputError) + "\n"
	}
	if m.confirmSave {
		return footer + m.styles.Footer.Render(m.styles.Warning.Render("Save changes? y: save  any other key: keep editing"))
	}
	// Enter picks a model on a model field with a list, so only ctrl+s saves there
	save := "enter/ctrl+s save"
	if m.isOnModelField() && (len(m.fetchedModels) > 0 || m.modelFetching) {
		save = "ctrl+s save"
	}
	lines := []string{"↑/↓/tab navigate  " + save + "  esc " + escAction, m.modelPickerHelpHint()}
	var help string
	for _, l := range lines {
		if l == "" {
			continue
		}
		if help != "" {
			help += "\n"
		}
		help += m.styles.Help.Render(l)
	}
	return footer + m.styles.Footer.Render(help)
}
