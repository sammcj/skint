package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/sammcj/skint/internal/config"
	"github.com/sammcj/skint/internal/providers"
)

// customProviderDescription describes every custom provider: Claude Code only
// speaks the Anthropic Messages API, so that is the only kind skint launches.
const customProviderDescription = "Custom Anthropic-compatible endpoint"

func (m *Model) updateMainScreen(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if !m.list.SettingFilter() {
		switch msg.String() {
		case "q", "esc":
			m.done = true
			return m, tea.Quit
		case "t":
			m.resultAction = "test"
			m.done = true
			return m, tea.Quit
		case "u":
			m.resultAction = "launch"
			m.done = true
			return m, tea.Quit
		case "o":
			if item, ok := m.findProviderItem("openrouter"); ok {
				m.selectedProvider = item.definition
				return m.handleProviderSelect(item)
			}
		case "c", "a":
			m.openCustomProviderForm()
			return m, nil
		case "e":
			if item, ok := m.list.SelectedItem().(ProviderItem); ok && !item.isAddNew {
				return m.handleProviderEdit(item)
			}
		case "m":
			if item, ok := m.list.SelectedItem().(ProviderItem); ok && !item.isAddNew {
				return m.openModelTiers(item)
			}
		}
	}
	switch msg.String() {
	case "ctrl+c":
		m.done = true
		return m, tea.Quit
	case "enter":
		if item, ok := m.list.SelectedItem().(ProviderItem); ok {
			if item.isAddNew {
				m.openCustomProviderForm()
				return m, nil
			}
			m.selectedProvider = item.definition
			return m.handleProviderSelect(item)
		}
	}

	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

// findProviderItem returns the list item for a provider name.
func (m *Model) findProviderItem(name string) (ProviderItem, bool) {
	for _, item := range m.providerList {
		if !item.isAddNew && item.definition.Name == name {
			return item, true
		}
	}
	return ProviderItem{}, false
}

// openProvider opens the configuration screen for a provider by name, or the
// add-custom-provider form for "custom".
func (m *Model) openProvider(name string) error {
	if name == "custom" {
		m.openCustomProviderForm()
		return nil
	}
	item, ok := m.findProviderItem(name)
	if !ok {
		return fmt.Errorf("unknown provider: %s", name)
	}
	m.handleProviderEdit(item)
	return nil
}

func (m *Model) openCustomProviderForm() {
	m.resetCustomProviderForm()
	m.resetModelPicker()
	m.loadTierInputs(nil)
	m.screen = ScreenCustomProvider
}

// isUnsupported reports whether a config entry can't launch until edited.
func isUnsupported(p *config.Provider) bool {
	return p != nil && p.Type == config.ProviderTypeCustom && p.APIType == config.APITypeOpenAI
}

func (m *Model) handleProviderSelect(item ProviderItem) (tea.Model, tea.Cmd) {
	def := item.definition
	p := m.cfg.GetProvider(def.Name)

	// Activating a provider that can't launch would only fail later
	if isUnsupported(p) {
		return m.handleProviderEdit(item)
	}

	// Already configured (native always is): set as active and confirm
	if item.configured || (p != nil && p.IsConfigured()) {
		m.selectedProvider = def
		m.cfg.DefaultProvider = def.Name
		m.message = fmt.Sprintf("✓ %s is now the active provider", def.DisplayName)
		m.messageType = "success"
		m.screen = ScreenSuccess
		m.successOption = 0
		return m, nil
	}

	m.selectedProvider = def
	m.resetModelPicker()
	// A new entry starts from the registry's tier mappings
	if p != nil {
		m.loadTierInputs(p)
	} else {
		m.loadTierInputs(def.ToConfig())
	}

	// Local providers need a config form
	if def.Type == config.ProviderTypeLocal {
		m.initLocalProviderForm(def)
		m.screen = ScreenProviderConfig
		return m, nil
	}

	// Built-in/OpenRouter providers need API key (and optionally model)
	m.screen = ScreenAPIKeyInput
	m.apiKeyInput = ""
	m.hasExistingKey = false
	m.modelInput = ""
	if p != nil {
		m.modelInput = p.Model
	}
	m.inputError = ""
	m.inputFocus = 0
	return m, nil
}

func (m *Model) handleProviderEdit(item ProviderItem) (tea.Model, tea.Cmd) {
	def := item.definition
	p := m.cfg.GetProvider(def.Name)

	// Native has no config to edit, and an unconfigured provider needs the
	// first-time flow
	if def.Name == "native" || p == nil || !p.IsConfigured() {
		m.selectedProvider = def
		return m.handleProviderSelect(item)
	}

	m.selectedProvider = def
	m.resetModelPicker()
	m.loadTierInputs(p)
	m.inputFocus = 0
	m.inputError = ""

	// Route by the stored type: a config entry may reuse a registry name
	switch p.Type {
	case config.ProviderTypeLocal:
		m.initLocalProviderForm(def)
		m.screen = ScreenProviderConfig
	case config.ProviderTypeCustom:
		m.resetCustomProviderForm()
		m.customOriginalName = p.Name
		m.customProviderName = p.Name
		m.customProviderDisplay = p.DisplayName
		m.customProviderURL = p.BaseURL
		m.customProviderModel = p.Model
		m.screen = ScreenCustomProvider
	default:
		m.screen = ScreenAPIKeyInput
		m.apiKeyInput = ""
		m.hasExistingKey = true
		m.modelInput = p.Model
	}

	return m, nil
}

func (m *Model) initLocalProviderForm(def *providers.Definition) {
	// Pre-populate from existing config if available, otherwise use definition defaults
	if p := m.cfg.GetProvider(def.Name); p != nil {
		m.localProviderURL = p.BaseURL
		m.localProviderAuthToken = p.AuthToken
		m.localProviderModel = p.EffectiveModel()
	} else {
		m.localProviderURL = def.BaseURL
		m.localProviderAuthToken = def.AuthToken
		m.localProviderModel = def.DefaultModel
	}
	m.inputFocus = 0
	m.inputError = ""
}

// modelRequired reports whether a provider needs a model chosen: those with
// no usable default. The anthropic provider has none but must not force one,
// as that would override Claude Code's own default and tiers.
func modelRequired(def *providers.Definition) bool {
	switch def.Type {
	case config.ProviderTypeOpenRouter, config.ProviderTypeLocal, config.ProviderTypeCustom:
		return true
	}
	return def.DefaultModel == "" && def.Name != "anthropic"
}

// textField is an editable text input on the current screen.
type textField struct {
	value      *string
	allowSpace bool
	// endpoint marks fields that change where models are fetched from or how
	// the request authenticates, so cached results go stale when they change.
	endpoint bool
}

// focusedField returns the text field that has focus, if any.
func (m *Model) focusedField() (textField, bool) {
	if i, ok := m.focusedTier(); ok && m.screen != ScreenModelTiers {
		return textField{value: &m.tierInputs[i]}, true
	}
	switch m.screen {
	case ScreenProviderConfig:
		switch m.inputFocus {
		case 0:
			return textField{value: &m.localProviderURL, endpoint: true}, true
		case 1:
			return textField{value: &m.localProviderAuthToken, endpoint: true}, true
		case 2:
			return textField{value: &m.localProviderModel}, true
		}
	case ScreenAPIKeyInput:
		switch m.inputFocus {
		case 0:
			return textField{value: &m.apiKeyInput, endpoint: true}, true
		case 1:
			return textField{value: &m.modelInput}, true
		}
	case ScreenCustomProvider:
		switch m.inputFocus {
		case 0:
			return textField{value: &m.customProviderName}, true
		case 1:
			return textField{value: &m.customProviderDisplay, allowSpace: true}, true
		case 2:
			return textField{value: &m.customProviderURL, endpoint: true}, true
		case 3:
			return textField{value: &m.apiKeyInput, endpoint: true}, true
		case 4:
			return textField{value: &m.customProviderModel}, true
		}
	case ScreenModelTiers:
		if m.inputFocus >= 0 && m.inputFocus < len(m.tierInputs) {
			_, isName := tierFieldAt(m.inputFocus)
			return textField{value: &m.tierInputs[m.inputFocus], allowSpace: isName}, true
		}
	}
	return textField{}, false
}

// editFocusedField applies a backspace or typed text to the focused field.
func (m *Model) editFocusedField(msg tea.KeyPressMsg) {
	if msg.String() == "backspace" {
		m.setFocusedField(func(f textField) string { return trimLast(*f.value) })
		return
	}
	// Ctrl and alt chords carry no text, so they never type into a field
	if msg.Text != "" {
		m.insertText(msg.Text)
	}
}

// insertText types or pastes text into the focused field.
func (m *Model) insertText(text string) {
	m.setFocusedField(func(f textField) string { return appendInput(*f.value, text, f.allowSpace) })
}

// setFocusedField replaces the focused field's value with edit's result.
func (m *Model) setFocusedField(edit func(textField) string) {
	f, ok := m.focusedField()
	if !ok {
		return
	}
	next := edit(f)
	m.inputError = ""
	if next != *f.value {
		*f.value = next
		if f.endpoint {
			m.resetModelPicker()
		}
	}
}

// appendInput appends the printable ASCII in text (typed or pasted) to s.
// Spaces are kept only where allowSpace is set, such as display names.
func appendInput(s, text string, allowSpace bool) string {
	var b strings.Builder
	b.WriteString(s)
	for _, r := range text {
		if (r > ' ' && r < 127) || (r == ' ' && allowSpace) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// trimLast removes the last character. Inputs are ASCII-only (see appendInput).
func trimLast(s string) string {
	if s == "" {
		return s
	}
	return s[:len(s)-1]
}

// moveFocus moves form focus by delta, wrapping within count fields.
func (m *Model) moveFocus(delta, count int) tea.Cmd {
	m.inputFocus = ((m.inputFocus+delta)%count + count) % count
	m.pickerPending = false
	return m.fetchOnModelFocus()
}

// updateFormNav handles the keys shared by every form screen: quit, model
// fetch, focus movement and text editing.
func (m *Model) updateFormNav(msg tea.KeyPressMsg, fieldCount int) tea.Cmd {
	switch msg.String() {
	case "ctrl+c":
		m.done = true
		return tea.Quit
	case "ctrl+f":
		if m.isOnModelField() {
			cmd := m.triggerModelFetch()
			m.pickerPending = cmd != nil
			return cmd
		}
	case "ctrl+s":
		m.askSave()
	case "tab", "down":
		return m.moveFocus(1, fieldCount)
	case "shift+tab", "up":
		return m.moveFocus(-1, fieldCount)
	default:
		m.editFocusedField(msg)
	}
	return nil
}

// validURL reports whether s is an http(s) URL.
func validURL(s string) bool {
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

func (m *Model) updateProviderConfig(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// Model picker intercepts input when open
	if m.updateModelPicker(msg) {
		return m, nil
	}

	switch msg.String() {
	case "esc":
		m.screen = ScreenMain
		m.resetModelPicker()
		return m, nil
	case "enter":
		if ok, cmd := m.enterModelField(); ok {
			return m, cmd
		}
		m.askSave()
		return m, nil
	}
	cmd := m.updateFormNav(msg, localFormFieldCount)
	return m, cmd
}

func (m *Model) submitLocalProvider() (tea.Model, tea.Cmd) {
	def := m.selectedProvider
	if def == nil {
		return m, nil
	}
	if m.localProviderURL == "" {
		m.inputError = "Base URL is required"
		m.inputFocus = 0
		return m, nil
	}
	if !validURL(m.localProviderURL) {
		m.inputError = "URL must start with http:// or https://"
		m.inputFocus = 0
		return m, nil
	}
	if m.localProviderModel == "" {
		m.inputError = "Model name is required for this provider"
		m.inputFocus = 2
		return m, nil
	}

	// Update an existing entry in place so hand-edited fields (model
	// mappings, env, ...) survive
	p := m.cfg.GetProvider(def.Name)
	isNew := p == nil
	if isNew {
		p = def.ToConfig()
	}
	p.BaseURL = m.localProviderURL
	p.AuthToken = m.localProviderAuthToken
	p.Model = m.localProviderModel
	p.ModelMappings = m.tierMappings()

	if isNew {
		if err := m.cfg.AddProvider(p); err != nil {
			m.inputError = err.Error()
			return m, nil
		}
	}

	m.resetModelPicker()
	m.message = fmt.Sprintf("✓ %s configured", def.DisplayName)
	m.messageType = "success"
	m.screen = ScreenSuccess
	m.successOption = 0
	return m, nil
}

func (m *Model) updateAPIKeyInput(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// Model picker intercepts input when open
	if m.updateModelPicker(msg) {
		return m, nil
	}

	switch msg.String() {
	case "esc":
		m.screen = ScreenMain
		m.apiKeyInput = ""
		m.modelInput = ""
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
	cmd := m.updateFormNav(msg, m.apiKeyFieldCount())
	return m, cmd
}

func (m *Model) submitAPIKey() (tea.Model, tea.Cmd) {
	def := m.selectedProvider
	if m.apiKeyInput == "" && !m.hasExistingKey {
		m.inputError = "API key is required"
		m.inputFocus = 0
		return m, nil
	}
	if m.apiKeyInput != "" && len(m.apiKeyInput) < 8 {
		m.inputError = "API key too short (minimum 8 characters)"
		m.inputFocus = 0
		return m, nil
	}
	if modelRequired(def) && m.modelInput == "" {
		m.inputError = "Model name is required for this provider"
		m.inputFocus = 1
		return m, nil
	}

	// Update an existing entry in place so hand-edited fields (base_url,
	// model mappings, env, ...) survive a key change
	p := m.cfg.GetProvider(def.Name)
	isNew := p == nil
	if isNew {
		p = def.ToConfig()
	}

	if m.apiKeyInput != "" {
		ref, err := m.secretsMgr.StoreWithReference(def.Name, m.apiKeyInput)
		if err != nil {
			m.inputError = fmt.Sprintf("Failed to store API key: %v", err)
			return m, nil
		}
		p.APIKeyRef = ref
		p.SetResolvedAPIKey(m.apiKeyInput)
	}
	// An empty model clears the override, falling back to the provider default
	p.Model = m.modelInput
	p.ModelMappings = m.tierMappings()

	if isNew {
		if err := m.cfg.AddProvider(p); err != nil {
			m.inputError = err.Error()
			return m, nil
		}
	}

	verb := "configured"
	if m.hasExistingKey {
		verb = "updated"
	}
	m.resetModelPicker()
	m.message = fmt.Sprintf("✓ %s %s successfully", def.DisplayName, verb)
	m.messageType = "success"
	m.screen = ScreenSuccess
	m.successOption = 0
	m.apiKeyInput = ""
	m.modelInput = ""
	return m, nil
}

// updateCustomProvider handles input for the custom provider form
func (m *Model) updateCustomProvider(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// Model picker intercepts input when open
	if m.updateModelPicker(msg) {
		return m, nil
	}

	switch msg.String() {
	case "esc":
		m.screen = ScreenMain
		m.resetCustomProviderForm()
		m.resetModelPicker()
		return m, nil
	case "enter":
		if ok, cmd := m.enterModelField(); ok {
			return m, cmd
		}
		// Submit once the required fields are filled, otherwise advance
		if m.customProviderName != "" && m.customProviderURL != "" && m.customProviderModel != "" {
			m.askSave()
			return m, nil
		}
		return m, m.moveFocus(1, customFormFieldCount)
	}
	cmd := m.updateFormNav(msg, customFormFieldCount)
	return m, cmd
}

func (m *Model) submitCustomProvider() (tea.Model, tea.Cmd) {
	name := m.customProviderName
	if name == "" {
		m.inputError = "Provider name is required"
		m.inputFocus = 0
		return m, nil
	}

	// Validate name format (lowercase, alphanumeric, hyphens only)
	for _, r := range name {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' && r != '_' {
			m.inputError = "Name must be lowercase alphanumeric with hyphens/underscores only"
			m.inputFocus = 0
			return m, nil
		}
	}

	if name != m.customOriginalName {
		_, builtin := m.registry.Get(name)
		if builtin || name == "custom" {
			m.inputError = fmt.Sprintf("%q is a built-in provider name", name)
			m.inputFocus = 0
			return m, nil
		}
		if m.cfg.GetProvider(name) != nil {
			m.inputError = fmt.Sprintf("A provider named %q already exists", name)
			m.inputFocus = 0
			return m, nil
		}
	}

	if m.customProviderURL == "" {
		m.inputError = "Base URL is required"
		m.inputFocus = 2
		return m, nil
	}
	if !validURL(m.customProviderURL) {
		m.inputError = "URL must start with http:// or https://"
		m.inputFocus = 2
		return m, nil
	}

	if m.customProviderModel == "" {
		m.inputError = "Model name is required"
		m.inputFocus = 4
		return m, nil
	}

	displayName := strings.TrimSpace(m.customProviderDisplay)
	if displayName == "" {
		displayName = name
	}

	// Start from the entry being edited so fields the form doesn't show
	// (model mappings, env, the saved key) survive
	existing := m.cfg.GetProvider(m.customOriginalName)
	provider := &config.Provider{}
	if existing != nil {
		clone := *existing
		provider = &clone
	}
	oldKeyRef := provider.APIKeyRef
	provider.Name = name
	provider.Type = config.ProviderTypeCustom
	provider.DisplayName = displayName
	provider.Description = customProviderDescription
	provider.BaseURL = m.customProviderURL
	provider.Model = m.customProviderModel
	provider.APIType = config.APITypeAnthropic
	provider.ModelMappings = m.tierMappings()
	if err := provider.Validate(); err != nil {
		m.inputError = err.Error()
		return m, nil
	}

	renamed := existing != nil && existing.Name != name
	key := m.apiKeyInput
	if key == "" && renamed && oldKeyRef != "" && m.secretsMgr != nil {
		// Move the saved key to the new name. Left under the old name, a later
		// provider reusing that name would overwrite or delete it.
		saved, err := m.secretsMgr.RetrieveByReference(oldKeyRef)
		if err != nil {
			m.inputError = fmt.Sprintf("Failed to read the saved API key: %v", err)
			return m, nil
		}
		key = saved
	}
	if key != "" {
		ref, err := m.secretsMgr.StoreWithReference(name, key)
		if err != nil {
			m.inputError = fmt.Sprintf("Failed to store API key: %v", err)
			return m, nil
		}
		provider.APIKeyRef = ref
		provider.SetResolvedAPIKey(key)
	}

	if existing != nil {
		m.cfg.RemoveProvider(existing.Name)
	}
	if err := m.cfg.AddProvider(provider); err != nil {
		m.inputError = err.Error()
		return m, nil
	}

	if renamed {
		if m.cfg.DefaultProvider == existing.Name {
			m.cfg.DefaultProvider = name
		}
		m.markKeyStale(oldKeyRef, provider.APIKeyRef)
	}

	action := "added"
	if existing != nil {
		action = "updated"
	}
	m.resetModelPicker()
	m.message = fmt.Sprintf("✓ Custom provider '%s' %s", displayName, action)
	m.messageType = "success"
	m.screen = ScreenSuccess
	m.successOption = 0
	return m, nil
}

// markKeyStale queues the secret behind oldRef for deletion once a rename
// stored the key under a new name. The caller deletes it only after the config
// is saved, so a failed save never leaves the config pointing at a deleted key.
// A ref pointing at the same key name is the same secret and is kept.
func (m *Model) markKeyStale(oldRef, newRef string) {
	if oldRef == "" || oldRef == newRef {
		return
	}
	_, oldName, _ := strings.Cut(oldRef, ":")
	_, newName, _ := strings.Cut(newRef, ":")
	if oldName != "" && oldName != newName {
		m.staleKeys = append(m.staleKeys, oldName)
	}
}

func (m *Model) updateSuccessScreen(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// Determine if we have a provider to launch with
	providerName := m.successProviderName()
	hasLaunchOption := providerName != ""

	// Helper: return to main screen, cleaning up any leftover form state
	returnToMain := func() (tea.Model, tea.Cmd) {
		m.refreshProviderList()
		m.resetCustomProviderForm()
		m.screen = ScreenMain
		m.successOption = 0
		return m, nil
	}

	switch msg.String() {
	case "ctrl+c":
		m.done = true
		return m, tea.Quit
	case "up", "down", "left", "right", "tab":
		if hasLaunchOption {
			m.successOption = 1 - m.successOption // toggle between 0 and 1
		}
		return m, nil
	case "enter":
		if hasLaunchOption && m.successOption == 1 {
			// Launch Claude with the configured provider
			m.cfg.DefaultProvider = providerName
			m.resultAction = "launch"
			m.done = true
			return m, tea.Quit
		}
		if m.done {
			return m, tea.Quit
		}
		return returnToMain()
	case "esc":
		return returnToMain()
	default:
		if !hasLaunchOption {
			if m.done {
				return m, tea.Quit
			}
			return returnToMain()
		}
	}

	return m, nil
}

// successProviderName is the provider the success screen offers to launch.
func (m *Model) successProviderName() string {
	if m.selectedProvider != nil {
		return m.selectedProvider.Name
	}
	return m.customProviderName
}

func (m *Model) resetCustomProviderForm() {
	m.customProviderName = ""
	m.customProviderDisplay = ""
	m.customProviderURL = ""
	m.customProviderModel = ""
	m.customOriginalName = ""
	m.apiKeyInput = ""
	m.inputFocus = 0
	m.inputError = ""
	// Clear any provider selected from an earlier flow so the success screen
	// resolves the custom provider just configured, not a stale selection.
	m.selectedProvider = nil
}
