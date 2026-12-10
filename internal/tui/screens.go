package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
)

// renderModelPicker renders the model picker, or its fetch status, under the
// focused model field, marked as part of the focused area so it scrolls into
// view with the field.
func (m *Model) renderModelPicker() string {
	s := m.modelPickerContent()
	if s == "" {
		return ""
	}
	return strings.TrimSuffix(s, "\n") + focusEnd + "\n"
}

// modelPickerContent renders the model picker as a bordered overlay.
func (m *Model) modelPickerContent() string {
	if m.modelFetching {
		return m.styles.Dimmed.Render("  Fetching models...") + "\n"
	}
	if m.modelFetchErr != "" {
		return m.styles.Dimmed.Render("  Could not fetch models: "+m.modelFetchErr+"\n  Type the model ID instead; ctrl+f retries.") + "\n"
	}
	if m.fetchedModels != nil && len(m.fetchedModels) == 0 && m.isOnModelField() {
		return m.styles.Dimmed.Render("  No models listed by this provider; type the model ID.") + "\n"
	}
	if !m.modelPickerOpen || len(m.fetchedModels) == 0 {
		return ""
	}

	pickerWidth := max(m.width-16, 30)
	filtered := m.filteredModels()

	// The filter gets its own input line so it's clear the list is narrowed
	// by what was typed, and by nothing else
	titleLine := m.styles.PickerBoxTitle.Render("Available Models") +
		m.styles.Dimmed.Render(fmt.Sprintf(" (%d)  type to filter", len(m.fetchedModels)))
	if m.pickerFilter != "" {
		titleLine = m.styles.InputPrompt.Render("Filter: ") + m.styles.Value.Render(m.pickerFilter) +
			m.styles.InputPrompt.Render("_") +
			m.styles.Dimmed.Render(fmt.Sprintf("  %d of %d models match", len(filtered), len(m.fetchedModels)))
	}
	if len(filtered) == 0 {
		content := m.styles.Dimmed.Render(fmt.Sprintf("No models match. Enter uses %q as the model ID.", m.pickerFilter))
		return m.styles.PickerBox.Width(pickerWidth).Render(titleLine+"\n"+content) + "\n"
	}

	var inner strings.Builder

	// Calculate visible window
	start := 0
	end := len(filtered)
	if end > maxPickerVisible {
		if m.modelPickerIdx >= maxPickerVisible {
			start = m.modelPickerIdx - maxPickerVisible + 1
		}
		end = start + maxPickerVisible
		if end > len(filtered) {
			end = len(filtered)
			start = end - maxPickerVisible
			start = max(start, 0)
		}
	}

	current := m.pickerCurrent()
	for i := start; i < end; i++ {
		mi := filtered[i]
		label := mi.Label()
		switch {
		case strings.EqualFold(mi.ID, current):
			label += "  (current)"
		case m.isSuggested(mi.ID):
			label += "  (suggested)"
		}
		if i == m.modelPickerIdx {
			inner.WriteString(m.styles.ListSelected.Render("> " + label))
		} else {
			inner.WriteString(m.styles.Dimmed.Render("  " + label))
		}
		if i < end-1 {
			inner.WriteString("\n")
		}
	}

	if len(filtered) > maxPickerVisible {
		inner.WriteString("\n")
		inner.WriteString(m.styles.Dimmed.Render(fmt.Sprintf("(%d of %d shown, scroll with ↑/↓)", maxPickerVisible, len(filtered))))
	}

	return m.styles.PickerBox.Width(pickerWidth).Render(titleLine+"\n"+inner.String()) + "\n"
}

// renderMainModelPicker renders the picker under a form's main model field
// while that field has focus; a tier field renders its own.
func (m *Model) renderMainModelPicker() string {
	if m.inputFocus != m.modelFieldIndex() {
		return ""
	}
	return m.renderModelPicker()
}

// renderFormField renders a single form field with consistent container styling.
// When focused: primary-coloured border. When unfocused: dim border container.
// For masked fields (isMasked=true), if value equals hint the field is treated as empty.
func (m *Model) renderFormField(label, value, hint string, focusIdx int, required, isMasked bool, inputWidth int) string {
	var b strings.Builder

	labelStyle := m.styles.Label
	if m.inputFocus == focusIdx {
		labelStyle = m.styles.InputPrompt
	}

	reqIndicator := ""
	if required {
		reqIndicator = m.styles.Error.Render("*")
	}

	if m.inputFocus == focusIdx {
		b.WriteString(focusStart)
	}
	b.WriteString(labelStyle.Render(label) + reqIndicator)
	b.WriteString("\n")

	displayValue := value
	isEmpty := value == "" || (isMasked && value == hint)
	if isEmpty {
		displayValue = hint
	}

	if m.inputFocus == focusIdx {
		// Focused: primary border
		b.WriteString(m.styles.Input.Width(inputWidth).Render(displayValue))
	} else {
		// Unfocused: dim border container
		if isEmpty {
			b.WriteString(m.styles.InputInactive.Width(inputWidth).Render(
				m.styles.Dimmed.Render(displayValue),
			))
		} else {
			b.WriteString(m.styles.InputInactive.Width(inputWidth).Render(
				m.styles.Value.Render(displayValue),
			))
		}
	}
	if m.inputFocus == focusIdx {
		b.WriteString(focusEnd)
	}
	b.WriteString("\n")

	return b.String()
}

// modelPickerHelpHint returns help text for the model picker based on current state.
func (m *Model) modelPickerHelpHint() string {
	if m.modelPickerOpen {
		if m.pickerFilter != "" {
			return "↑/↓: select • enter: use model • backspace: edit filter • esc: close • tab: next field"
		}
		return "↑/↓: select • enter: use model • type: filter • esc: close and type freely • tab: next field"
	}
	if !m.isOnModelField() {
		return ""
	}
	var hint string
	switch n := len(m.fetchedModels); {
	case n > 0:
		hint = fmt.Sprintf("enter: choose from %d models • type: enter an ID • ctrl+f: re-fetch", n)
	case m.modelFetching:
		hint = "enter: choose once the models load • type: enter an ID"
	default:
		hint = "type: enter an ID • ctrl+f: fetch models"
	}
	// "-" only means unset on its own, so offer it on an empty field
	if _, ok := m.focusedTier(); ok && m.getModelValue() == "" {
		hint += " • -: not set"
	}
	return hint
}

func (m *Model) viewMainScreen() string {
	var b strings.Builder

	// Compact single-line header
	configuredCount := 0
	for _, pi := range m.providerList {
		if pi.configured {
			configuredCount++
		}
	}

	activeDisplayName := "Claude Subscription"
	if m.cfg.DefaultProvider != "" {
		activeDisplayName = m.cfg.DefaultProvider
		for _, pi := range m.providerList {
			if pi.definition != nil && pi.definition.Name == m.cfg.DefaultProvider {
				activeDisplayName = pi.definition.DisplayName
				break
			}
		}
	}

	sep := m.styles.HeaderSep.Render(" · ")
	header := m.styles.HeaderLine.Render("Skint") +
		sep + m.styles.Dimmed.Render("active: ") +
		lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFFFF")).Bold(true).Render(activeDisplayName) +
		sep + m.styles.Dimmed.Render(fmt.Sprintf("%d configured", configuredCount)) +
		sep + m.styles.Success.Render("✓") + m.styles.Dimmed.Render(" configured  ") +
		lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFFFF")).Bold(true).Render("█") + m.styles.Dimmed.Render(" active")
	b.WriteString(header)
	b.WriteString("\n\n")

	// List
	b.WriteString(m.styles.List.Render(m.list.View()))
	b.WriteString("\n")

	// Two-line help bar
	navHelp := m.styles.Help.Render("↑/k ↓/j navigate  enter select  esc back")
	actHelp := m.styles.Help.Render("e edit  m model tiers  a/c add custom  u launch  t test  q quit")
	b.WriteString(m.styles.Footer.Render(navHelp + "\n" + actHelp))

	return b.String()
}

func (m *Model) viewProviderConfig() string {
	var b strings.Builder

	// Check if editing or adding
	existingProvider := m.cfg.GetProvider(m.selectedProvider.Name)
	isEditing := existingProvider != nil

	// Compact header with breadcrumb
	action := "Configure"
	if isEditing {
		action = "Edit"
	}
	breadcrumbText := m.styles.Subtitle.UnsetMarginBottom().Render(
		fmt.Sprintf("%s %s", action, m.selectedProvider.DisplayName))
	header := m.styles.HeaderLine.Render("Skint") +
		m.styles.HeaderSep.Render(" › ") + breadcrumbText
	b.WriteString(header)
	b.WriteString("\n")

	// Show provider info
	info := m.styles.Box.Width(m.width - 8).Render(
		m.styles.BoxTitle.Render("Setup Instructions") + "\n" +
			m.getLocalProviderInstructions(),
	)
	b.WriteString(info)
	b.WriteString("\n\n")

	// Form fields with consistent containers
	inputWidth := m.width - 20
	inputWidth = max(inputWidth, 30)

	fields := []struct {
		label string
		value string
		focus int
		hint  string
		req   bool
	}{
		{"Base URL", m.localProviderURL, 0, m.selectedProvider.BaseURL, true},
		{"Auth Token", m.localProviderAuthToken, 1, "optional", false},
		{"Main model", m.localProviderModel, 2, "e.g., qwen3-coder", true},
	}

	for _, f := range fields {
		b.WriteString(m.renderFormField(f.label, f.value, f.hint, f.focus, f.req, false, inputWidth))

		// Render model picker and tier fields after the main model field
		if f.focus == 2 {
			b.WriteString(m.renderMainModelPicker())
			b.WriteString(m.renderFormTiers())
		}
		b.WriteString("\n")
	}

	// Error message
	// Two-line help
	b.WriteString(m.formHelp("back"))

	return b.String()
}

func (m *Model) getLocalProviderInstructions() string {
	switch m.selectedProvider.Name {
	case "ollama":
		return `Ollama serves local models with an Anthropic-compatible API.

Setup:
  1. Install Ollama: https://ollama.com
  2. Pull a model: ollama pull qwen3-coder
  3. Start serving: ollama serve

Recommended models:
  • qwen3-coder
  • glm-5
  • gpt-oss:20b`
	case "lmstudio":
		return `LM Studio runs local models with an Anthropic-compatible API.

Setup:
  1. Install LM Studio: https://lmstudio.ai/download
  2. Load a model in the app
  3. Start the server (port 1234)

Usage:
  skint use lmstudio --model <model-name>`
	case "llamacpp":
		return `llama.cpp's llama-server with Anthropic-compatible API.

Setup:
  1. Build llama.cpp: https://github.com/ggml-org/llama.cpp
  2. Start server:
     ./llama-server --model <model.gguf> --port 9931 --jinja

Usage:
  skint use llamacpp --model <model-name>`
	default:
		return m.selectedProvider.Description
	}
}

func (m *Model) viewAPIKeyInput() string {
	var b strings.Builder

	// Compact header with breadcrumb
	breadcrumbText := m.styles.Subtitle.UnsetMarginBottom().Render(
		fmt.Sprintf("Configure %s", m.selectedProvider.DisplayName))
	header := m.styles.HeaderLine.Render("Skint") +
		m.styles.HeaderSep.Render(" › ") + breadcrumbText
	b.WriteString(header)
	b.WriteString("\n")

	// Provider info
	endpoint := m.selectedProvider.BaseURL
	if endpoint == "" {
		endpoint = "(default)"
	}
	info := m.styles.Box.Width(m.width - 8).Render(
		m.styles.Label.Render("Provider: ") + m.selectedProvider.DisplayName + "\n" +
			m.styles.Label.Render("Endpoint: ") + m.styles.Info.Render(endpoint),
	)
	b.WriteString(info)
	b.WriteString("\n\n")

	inputWidth := m.width - 20
	inputWidth = max(inputWidth, 30)

	// API Key field
	apiKeyRequired := !m.hasExistingKey
	emptyPlaceholder := "Type your API key..."
	if m.hasExistingKey {
		emptyPlaceholder = "Key saved - leave blank to keep, or type to replace"
	}
	masked := strings.Repeat("•", len(m.apiKeyInput))
	if masked == "" {
		masked = emptyPlaceholder
	}
	b.WriteString(m.renderFormField("API Key", masked, emptyPlaceholder, 0, apiKeyRequired, true, inputWidth))

	// Model field: holds only an override; the placeholder shows what an
	// empty field falls back to
	defaultModel := m.selectedProvider.DefaultModel
	if p := m.cfg.GetProvider(m.selectedProvider.Name); p != nil {
		defaultModel = p.DefaultModel
	}
	modelHint := "e.g., anthropic/claude-sonnet-4"
	switch {
	case defaultModel != "":
		modelHint = "default: " + defaultModel
	case !modelRequired(m.selectedProvider):
		modelHint = "Claude Code default"
	}
	b.WriteString(m.renderFormField("Main model", m.modelInput, modelHint, 1, modelRequired(m.selectedProvider), false, inputWidth))
	b.WriteString(m.renderMainModelPicker())
	b.WriteString(m.renderFormTiers())
	b.WriteString("\n")

	// Error message
	// Two-line help
	b.WriteString(m.formHelp("cancel"))

	return b.String()
}

func (m *Model) viewSuccess() string {
	var b strings.Builder

	// Compact header
	header := m.styles.HeaderLine.Render("Skint") +
		m.styles.HeaderSep.Render(" › ") +
		m.styles.Success.Render("Success")
	b.WriteString(header)
	b.WriteString("\n\n")

	b.WriteString(m.styles.Success.Render(m.message))
	b.WriteString("\n\n")

	// Next steps
	providerName := m.successProviderName()
	if providerName != "" {
		next := m.styles.Box.Width(m.width - 8).Render(
			m.styles.BoxTitle.Render("Next Steps") + "\n" +
				m.styles.Info.Render("→") + " Use it: " + m.styles.Success.Render("skint use "+providerName) + "\n" +
				m.styles.Info.Render("→") + " Test it: " + m.styles.Success.Render("skint test "+providerName),
		)
		b.WriteString(next)
		b.WriteString("\n\n")

		// Styled action buttons
		var continueBtn, launchBtn string
		if m.successOption == 0 {
			continueBtn = m.styles.ButtonActive.Render("Continue")
			launchBtn = m.styles.ButtonInactive.Render(fmt.Sprintf("Launch Claude with %s", providerName))
		} else {
			continueBtn = m.styles.ButtonInactive.Render("Continue")
			launchBtn = m.styles.ButtonActive.Render(fmt.Sprintf("Launch Claude with %s", providerName))
		}
		b.WriteString(continueBtn + "  " + launchBtn)
		b.WriteString("\n\n")
	}

	// Help
	if providerName != "" {
		help := m.styles.Help.Render("←/→ select  enter confirm  esc back")
		b.WriteString(m.styles.Footer.Render(help))
	} else {
		helpText := "press any key to continue..."
		if m.done {
			helpText = "press any key to exit..."
		}
		b.WriteString(m.styles.Footer.Render(m.styles.Help.Render(helpText)))
	}

	return b.String()
}

func (m *Model) viewError() string {
	var b strings.Builder

	// Compact header
	header := m.styles.HeaderLine.Render("Skint") +
		m.styles.HeaderSep.Render(" › ") +
		m.styles.Error.Render("Error")
	b.WriteString(header)
	b.WriteString("\n\n")

	b.WriteString(m.styles.Error.Render("✗ " + m.message))
	b.WriteString("\n\n")

	b.WriteString(m.styles.Footer.Render(m.styles.Help.Render("press any key to continue...")))

	return b.String()
}

func (m *Model) viewCustomProvider() string {
	var b strings.Builder

	// Check if editing or adding
	existingProvider := m.cfg.GetProvider(m.customOriginalName)
	isEditing := existingProvider != nil

	// Compact header with breadcrumb
	action := "Add Custom Provider"
	if isEditing {
		action = "Edit Custom Provider"
	}
	breadcrumbText := m.styles.Subtitle.UnsetMarginBottom().Render(action)
	header := m.styles.HeaderLine.Render("Skint") +
		m.styles.HeaderSep.Render(" › ") + breadcrumbText
	b.WriteString(header)
	b.WriteString("\n")

	// Instructions box
	instructions := m.styles.Box.Width(m.width - 8).Render(
		m.styles.BoxTitle.Render("Configuration Guide") + "\n" +
			m.styles.Dimmed.Render("Claude Code only speaks the Anthropic Messages API (/v1/messages).") + "\n" +
			m.styles.Dimmed.Render("For an OpenAI-only endpoint, put a translating proxy such as LiteLLM in front of it.") + "\n\n" +
			m.styles.Label.Render("Examples:") + "\n" +
			"  • LiteLLM proxy: " + m.styles.Info.Render("http://localhost:4000") + "\n" +
			"  • Hosted gateway: " + m.styles.Info.Render("https://gateway.example.com/anthropic"),
	)
	b.WriteString(instructions)
	b.WriteString("\n\n")

	if isUnsupported(existingProvider) {
		b.WriteString(m.styles.Warning.Render("! This provider is set to the OpenAI API type, which Claude Code can't use.") + "\n")
		b.WriteString(m.styles.Dimmed.Render("  Saving switches it to Anthropic: check the base URL serves /v1/messages.") + "\n\n")
	}

	// Form fields with consistent containers
	inputWidth := m.width - 20
	inputWidth = max(inputWidth, 30)

	// Check if provider has saved API key for hint text
	hasSavedKey := existingProvider != nil && existingProvider.APIKeyRef != ""

	apiKeyHint := "optional"
	if hasSavedKey {
		apiKeyHint = "(saved - type to change)"
	}

	// Mask API key value for display
	maskedAPIKey := m.apiKeyInput
	if maskedAPIKey != "" {
		maskedAPIKey = strings.Repeat("•", len(maskedAPIKey))
	}

	fields := []struct {
		label    string
		value    string
		focus    int
		hint     string
		isMasked bool
		req      bool
	}{
		{"Name", m.customProviderName, 0, "lowercase-id", false, true},
		{"Display Name", m.customProviderDisplay, 1, "optional", false, false},
		{"Base URL", m.customProviderURL, 2, "https://api.example.com", false, true},
		{"API Key", maskedAPIKey, 3, apiKeyHint, true, false},
		{"Main model", m.customProviderModel, 4, "model ID the endpoint serves", false, true},
	}

	for _, f := range fields {
		b.WriteString(m.renderFormField(f.label, f.value, f.hint, f.focus, f.req, f.isMasked, inputWidth))

		// Render model picker and tier fields after the main model field
		if f.focus == 4 {
			b.WriteString(m.renderMainModelPicker())
			b.WriteString(m.renderFormTiers())
		}
	}

	// Error message
	b.WriteString("\n")

	// Two-line help
	b.WriteString(m.formHelp("cancel"))

	return b.String()
}
