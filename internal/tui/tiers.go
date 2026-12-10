package tui

import (
	"cmp"
	"fmt"
	"slices"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/sammcj/skint/internal/config"
	"github.com/sammcj/skint/internal/providers"
)

// labelTiers are the tiers that take a /model picker label (all but subagent).
var labelTiers = slices.DeleteFunc(slices.Clone(config.ModelTiers), func(t string) bool {
	return t == config.TierSubagent
})

// tierNotSet in a tier model field leaves the tier unset, so Claude Code uses
// its own default for it. It's saved as an empty model_mappings value; the
// subagent tier is unset by default, so it's simply left out.
const tierNotSet = "-"

// tierFieldCount is one model field per tier followed by one label field per
// label tier.
var tierFieldCount = len(config.ModelTiers) + len(labelTiers)

// tierFieldAt maps a tier editor field index to its tier and whether it is
// a label (model_names) rather than a model (model_mappings) field.
func tierFieldAt(i int) (tier string, isName bool) {
	if i < len(config.ModelTiers) {
		return config.ModelTiers[i], false
	}
	return labelTiers[i-len(config.ModelTiers)], true
}

// tierSuggestions are model IDs surfaced to the top of the picker for a tier,
// matched exactly but case-insensitively. Gateways commonly alias Claude
// models under these names.
func tierSuggestions(tier string) []string {
	if tier == config.TierSubagent {
		return nil
	}
	return []string{tier, "claude-" + tier, "claude-" + tier + "-latest", "global-claude-" + tier + "-latest"}
}

// mainModelSuggestions are surfaced for a provider's main model.
var mainModelSuggestions = slices.Concat(tierSuggestions(config.TierOpus), tierSuggestions(config.TierFable))

// loadTierInputs fills the tier inputs from p's mappings and labels. p may be
// nil (a provider being added).
func (m *Model) loadTierInputs(p *config.Provider) {
	m.tierInputs = make([]string, tierFieldCount)
	if p == nil {
		return
	}
	for i := range m.tierInputs {
		tier, isName := tierFieldAt(i)
		if isName {
			m.tierInputs[i] = p.ModelNames[tier]
			continue
		}
		v, ok := p.ModelMappings[tier]
		if ok && v == "" && tier != config.TierSubagent {
			v = tierNotSet
		}
		m.tierInputs[i] = v
	}
}

// tierMappings returns the tier model inputs as model_mappings, nil when
// none are set so the key drops out of config.yaml.
func (m *Model) tierMappings() map[string]string {
	var mappings map[string]string
	for i, tier := range config.ModelTiers {
		v := strings.TrimSpace(m.tierInputs[i])
		switch {
		case v == "", v == tierNotSet && tier == config.TierSubagent:
			continue
		case v == tierNotSet:
			v = ""
		}
		if mappings == nil {
			mappings = map[string]string{}
		}
		mappings[tier] = v
	}
	return mappings
}

// notSetMeaning says what an unset tier uses.
func notSetMeaning(tier string) string {
	if tier == config.TierSubagent {
		return "each subagent's own model"
	}
	return "Claude Code default"
}

// tierHint is the placeholder for an empty tier model field; mainHint is what
// an unmapped tier other than subagent resolves to.
func tierHint(tier, mainHint string) string {
	if tier == config.TierSubagent {
		return "not set: " + notSetMeaning(tier)
	}
	return mainHint
}

// usesClaudeModels reports whether def talks to Anthropic itself (no endpoint
// of its own), so Claude Code's own tier models apply and skint offers no
// tier settings for it.
func (m *Model) usesClaudeModels(def *providers.Definition) bool {
	baseURL := def.BaseURL
	if p := m.cfg.GetProvider(def.Name); p != nil {
		baseURL = cmp.Or(p.BaseURL, baseURL)
	}
	return baseURL == "" && def.Type != config.ProviderTypeOpenRouter
}

// tierFieldBase is the field index of the first tier model field on the
// current screen: the tier editor starts with them, and the provider forms
// put them after the main model field. -1 on other screens, and on the form
// of a provider that uses Claude Code's own tiers.
func (m *Model) tierFieldBase() int {
	switch m.screen {
	case ScreenModelTiers:
		return 0
	case ScreenAPIKeyInput:
		if m.selectedProvider == nil || m.usesClaudeModels(m.selectedProvider) {
			return -1
		}
		return m.modelFieldIndex() + 1
	case ScreenProviderConfig, ScreenCustomProvider:
		return m.modelFieldIndex() + 1
	}
	return -1
}

// apiKeyFieldCount is the API key form's field count: key and main model,
// plus the tier fields when the provider takes them.
func (m *Model) apiKeyFieldCount() int {
	if m.tierFieldBase() < 0 {
		return apiKeyFormFieldCount - len(config.ModelTiers)
	}
	return apiKeyFormFieldCount
}

// focusedTier returns the config.ModelTiers index of the focused tier model
// field, if one has focus.
func (m *Model) focusedTier() (int, bool) {
	base := m.tierFieldBase()
	i := m.inputFocus - base
	if base < 0 || i < 0 || i >= len(config.ModelTiers) || i >= len(m.tierInputs) {
		return 0, false
	}
	return i, true
}

// formTierHint is the placeholder for an empty tier field on a provider
// form: what the tier resolves to, as tierFallback works it out.
func (m *Model) formTierHint() string {
	main := ""
	switch m.screen {
	case ScreenCustomProvider:
		main = m.customProviderModel
	case ScreenProviderConfig:
		main = m.localProviderModel
	case ScreenAPIKeyInput:
		defaultModel := m.selectedProvider.DefaultModel
		if p := m.cfg.GetProvider(m.selectedProvider.Name); p != nil {
			defaultModel = p.DefaultModel
		}
		main = cmp.Or(m.modelInput, defaultModel)
	}
	if main == "" {
		return "uses the main model"
	}
	return "uses " + main
}

// renderFormTiers renders the tier model fields under a form's main model.
func (m *Model) renderFormTiers() string {
	if m.tierFieldBase() < 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n" + m.styles.Label.Render("Tier models") +
		m.styles.Dimmed.Render(" (optional; picker labels: press m on the provider list)") + "\n")
	hint := m.formTierHint()
	base := m.tierFieldBase()
	for i, tier := range config.ModelTiers {
		b.WriteString(m.renderInlineField(tier, m.tierInputs[i], tierHint(tier, hint), base+i, 10, true))
		if m.inputFocus == base+i {
			b.WriteString(m.renderModelPicker())
		}
	}
	return b.String()
}

// tierFallback is the model an unmapped tier resolves to, mirroring the
// provider's env var derivation: the provider's model for any provider with an
// endpoint. The Anthropic API, and a provider with no model, leave tiers to
// Claude Code's defaults. Empty means Claude Code's default.
func tierFallback(p *config.Provider) string {
	if p.BaseURL == "" && p.Type != config.ProviderTypeOpenRouter {
		return ""
	}
	return p.EffectiveModel()
}

// openModelTiers opens the tier editor for a configured provider.
func (m *Model) openModelTiers(item ProviderItem) (tea.Model, tea.Cmd) {
	def := item.definition
	p := m.cfg.GetProvider(def.Name)
	if p == nil || m.usesClaudeModels(def) {
		m.message = fmt.Sprintf("Configure %s before editing its model tiers", def.DisplayName)
		if m.usesClaudeModels(def) {
			m.message = def.DisplayName + " uses Claude Code's own models"
		}
		m.messageType = "error"
		m.screen = ScreenError
		return m, nil
	}

	m.selectedProvider = def
	m.loadTierInputs(p)
	m.resetModelPicker()
	m.inputFocus = 0
	m.inputError = ""
	m.screen = ScreenModelTiers
	// Fetch the provider's models once; every tier's picker shares the list
	return m, m.fetchOnModelFocus()
}

func (m *Model) updateModelTiers(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.updateModelPicker(msg) {
		return m, nil
	}
	switch msg.String() {
	case "esc":
		m.screen = ScreenMain
		m.inputError = ""
		m.resetModelPicker()
		return m, nil
	case "enter":
		if ok, cmd := m.enterModelField(); ok {
			return m, cmd
		}
		m.askSave()
		return m, nil
	}
	cmd := m.updateFormNav(msg, tierFieldCount)
	return m, cmd
}

// submitModelTiers writes the editor's fields back to the provider. An empty
// field removes that entry.
func (m *Model) submitModelTiers() (tea.Model, tea.Cmd) {
	p := m.cfg.GetProvider(m.selectedProvider.Name)
	if p == nil {
		m.inputError = "Provider no longer exists"
		return m, nil
	}

	names := map[string]string{}
	for i, v := range m.tierInputs {
		if tier, isName := tierFieldAt(i); isName {
			if v = strings.TrimSpace(v); v != "" {
				names[tier] = v
			}
		}
	}
	// nil rather than empty so the keys drop out of config.yaml
	p.ModelMappings, p.ModelNames = m.tierMappings(), nil
	if len(names) > 0 {
		p.ModelNames = names
	}

	m.resetModelPicker()
	m.message = fmt.Sprintf("✓ %s model tiers saved", m.selectedProvider.DisplayName)
	m.messageType = "success"
	m.screen = ScreenSuccess
	m.successOption = 0
	return m, nil
}

// renderInlineField renders a one-line form field, keeping the nine tier
// fields on screen at once. isModel marks tier model fields (label is then
// the tier), which show tierNotSet as unset.
func (m *Model) renderInlineField(label, value, hint string, focusIdx, labelWidth int, isModel bool) string {
	focused := m.inputFocus == focusIdx
	marker, labelStyle, end := "  ", m.styles.Label, ""
	if focused {
		marker, labelStyle, end = focusStart+m.styles.InputPrompt.Render("> "), m.styles.InputPrompt, focusEnd
	}
	text := m.styles.Value.Render(value)
	switch {
	case value == "":
		text = m.styles.Dimmed.Render(hint)
	case isModel && value == tierNotSet:
		text += m.styles.Dimmed.Render(" not set: " + notSetMeaning(label))
	}
	if focused {
		text += m.styles.InputPrompt.Render("_")
	}
	return marker + labelStyle.Width(labelWidth).Render(label) + text + end + "\n"
}

func (m *Model) viewModelTiers() string {
	var b strings.Builder
	p := m.cfg.GetProvider(m.selectedProvider.Name)
	if p == nil {
		return m.viewMainScreen()
	}

	breadcrumbText := m.styles.Subtitle.UnsetMarginBottom().Render(
		fmt.Sprintf("Model Tiers: %s", m.selectedProvider.DisplayName))
	b.WriteString(m.styles.HeaderLine.Render("Skint") + m.styles.HeaderSep.Render(" › ") + breadcrumbText)
	b.WriteString("\n")

	fallback := tierFallback(p)
	modelHint := "Claude Code default"
	explain := "Unmapped tiers use Claude Code's defaults."
	if fallback != "" {
		modelHint = "uses " + fallback
		explain = fmt.Sprintf("Unmapped tiers use the provider's model (%s), except subagent.", fallback)
	}
	info := m.styles.Box.Width(m.width - 8).Render(
		m.styles.Dimmed.Render(explain + "\nSet a model to - to leave its tier unset (Claude Code default).\n" +
			"Labels set the name shown in Claude Code's /model picker.\nClear a field to remove it."),
	)
	b.WriteString(info)
	b.WriteString("\n")

	const labelWidth = 10
	b.WriteString(m.styles.BoxTitle.Render("Models") + "\n")
	for i := range m.tierInputs {
		tier, isName := tierFieldAt(i)
		if isName && tier == labelTiers[0] {
			b.WriteString("\n" + m.styles.BoxTitle.Render("Labels") + "\n")
		}
		hint := tierHint(tier, modelHint)
		if isName {
			hint = "default"
		}
		b.WriteString(m.renderInlineField(tier, m.tierInputs[i], hint, i, labelWidth, !isName))
		if i == m.inputFocus && !isName {
			b.WriteString(m.renderModelPicker())
		}
	}

	if len(p.Env) > 0 {
		keys := make([]string, 0, len(p.Env))
		for k := range p.Env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteString("\n" + m.styles.Label.Render("Extra env") + m.styles.Dimmed.Render(" (edit in config.yaml): ") +
			m.styles.Value.Render(strings.Join(keys, ", ")) + "\n")
	}

	b.WriteString(m.formHelp("cancel"))
	return b.String()
}
