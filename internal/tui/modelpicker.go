package tui

import (
	"cmp"
	"context"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/sammcj/skint/internal/config"
	"github.com/sammcj/skint/internal/models"
)

// modelFieldIndex returns the form field index for the model field on the current screen.
func (m *Model) modelFieldIndex() int {
	switch m.screen {
	case ScreenAPIKeyInput:
		return 1
	case ScreenProviderConfig:
		return 2
	case ScreenCustomProvider:
		return 4
	default:
		return -1
	}
}

// isOnModelField returns true if the input focus is on a model field. The
// tier editor has one per tier; its label fields aren't model fields.
func (m *Model) isOnModelField() bool {
	if _, ok := m.focusedTier(); ok {
		return true
	}
	return m.inputFocus == m.modelFieldIndex()
}

// getModelValue returns the current model input value for the active screen.
func (m *Model) getModelValue() string {
	if i, ok := m.focusedTier(); ok {
		return m.tierInputs[i]
	}
	switch m.screen {
	case ScreenAPIKeyInput:
		return m.modelInput
	case ScreenProviderConfig:
		return m.localProviderModel
	case ScreenCustomProvider:
		return m.customProviderModel
	default:
		return ""
	}
}

// setModelValue sets the model input for the current screen.
func (m *Model) setModelValue(value string) {
	if i, ok := m.focusedTier(); ok {
		m.tierInputs[i] = value
		return
	}
	switch m.screen {
	case ScreenAPIKeyInput:
		m.modelInput = value
	case ScreenProviderConfig:
		m.localProviderModel = value
	case ScreenCustomProvider:
		m.customProviderModel = value
	}
}

// updateModelPicker handles key events when the model picker is open.
// Returns true if the event was consumed by the picker.
func (m *Model) updateModelPicker(msg tea.KeyPressMsg) bool {
	if !m.modelPickerOpen {
		return false
	}

	filtered := m.filteredModels()

	switch msg.String() {
	case "ctrl+c":
		// Don't consume Ctrl+C -- let the parent handler quit the app
		return false
	case "tab", "shift+tab", "ctrl+s":
		// Close and let the form move focus or save, so neither gets stuck here
		m.closePicker()
		return false
	case "esc":
		m.closePicker()
	case "enter":
		// With no match, the filter text is taken as a model ID the listing
		// doesn't include
		if len(filtered) > 0 && m.modelPickerIdx < len(filtered) {
			m.setModelValue(filtered[m.modelPickerIdx].ID)
		} else if f := strings.TrimSpace(m.pickerFilter); f != "" {
			m.setModelValue(f)
		}
		m.closePicker()
	case "up":
		if m.modelPickerIdx > 0 {
			m.modelPickerIdx--
		}
	case "down":
		if m.modelPickerIdx < len(filtered)-1 {
			m.modelPickerIdx++
		}
	case "backspace":
		m.pickerFilter = trimLast(m.pickerFilter)
		m.modelPickerIdx = 0
	default:
		m.filterPicker(msg.Text)
	}
	return true
}

// filterPicker adds typed or pasted text to the picker's filter.
func (m *Model) filterPicker(text string) {
	if text == "" {
		return
	}
	m.pickerFilter = appendInput(m.pickerFilter, text, false)
	m.modelPickerIdx = 0
}

// closePicker hides the picker and drops its filter.
func (m *Model) closePicker() {
	m.modelPickerOpen = false
	m.pickerFilter = ""
}

// openPicker shows the whole list, unfiltered, with the cursor on the field's
// current model when the listing has it. An empty tier field other than
// subagent starts past the "not set" entry, on the first model.
func (m *Model) openPicker() {
	m.modelPickerOpen = true
	m.pickerFilter = ""
	m.modelPickerIdx = 0
	cur := m.pickerCurrent()
	if cur == "" {
		if _, ok := m.focusedTier(); ok {
			m.modelPickerIdx = 1
		}
		return
	}
	for i, mi := range m.filteredModels() {
		if strings.EqualFold(mi.ID, cur) {
			m.modelPickerIdx = i
			return
		}
	}
}

// pickerCurrent is the focused field's value as a picker entry: an empty
// subagent field is the "not set" entry, as that's what it means.
func (m *Model) pickerCurrent() string {
	cur := m.getModelValue()
	if i, ok := m.focusedTier(); ok && cur == "" && config.ModelTiers[i] == config.TierSubagent {
		return tierNotSet
	}
	return cur
}

// pickerSuggestions are the model IDs surfaced first for the focused field.
func (m *Model) pickerSuggestions() []string {
	if i, ok := m.focusedTier(); ok {
		return tierSuggestions(config.ModelTiers[i])
	}
	return mainModelSuggestions
}

// isSuggested reports whether id is one of the focused field's suggestions.
func (m *Model) isSuggested(id string) bool {
	return slices.ContainsFunc(m.pickerSuggestions(), func(s string) bool { return strings.EqualFold(s, id) })
}

// fetchOnModelFocus triggers a model fetch if the focus just landed on a model
// field and models haven't been fetched yet. Returns nil if no fetch is needed.
// A failed fetch isn't retried on focus (ctrl+f retries), so moving between
// the tier editor's fields doesn't refetch each time.
func (m *Model) fetchOnModelFocus() tea.Cmd {
	if !m.isOnModelField() {
		return nil
	}
	if m.fetchedModels != nil || m.modelFetching || m.modelFetchErr != "" {
		return nil
	}
	return m.triggerModelFetch()
}

// enterModelField handles Enter on a model field: it opens the picker, or
// asks for it once a fetch in flight lands. The picker never opens on focus
// alone, so the arrow keys always move between fields. handled is false when
// there's no list to pick from, so Enter falls through to saving.
func (m *Model) enterModelField() (handled bool, cmd tea.Cmd) {
	if !m.isOnModelField() {
		return false, nil
	}
	switch {
	case len(m.fetchedModels) > 0:
		m.openPicker()
		return true, nil
	case m.modelFetching:
		m.pickerPending = true
		return true, nil
	case m.fetchedModels == nil && m.modelFetchErr == "":
		if cmd = m.triggerModelFetch(); cmd != nil {
			m.pickerPending = true
			return true, cmd
		}
	}
	return false, nil
}

// triggerModelFetch starts an async model fetch, cancelling any fetch still
// in flight.
func (m *Model) triggerModelFetch() tea.Cmd {
	target, keyRef, ok := m.resolveFetchTarget()
	if !ok {
		return nil
	}
	m.cancelFetch()
	ctx, cancel := context.WithCancel(context.Background())
	m.fetchCancel = cancel
	m.modelFetching = true
	m.modelFetchErr = ""
	m.fetchedModels = nil
	m.modelPickerOpen = false
	m.modelPickerIdx = 0
	m.fetchGeneration++
	return m.fetchModelsCmd(ctx, target, keyRef, m.fetchGeneration)
}

// cancelFetch aborts the in-flight fetch, if any.
func (m *Model) cancelFetch() {
	if m.fetchCancel != nil {
		m.fetchCancel()
		m.fetchCancel = nil
	}
}

// modelsFetchedMsg is sent when an async model fetch completes.
type modelsFetchedMsg struct {
	models     []models.ModelInfo
	err        error
	generation int
}

// fetchModelsCmd returns a Bubble Tea command that fetches models
// asynchronously. A saved key is resolved here, off the UI goroutine, as the
// keyring lookup can block.
func (m *Model) fetchModelsCmd(ctx context.Context, target models.Target, keyRef string, generation int) tea.Cmd {
	secretsMgr := m.secretsMgr
	return func() tea.Msg {
		if target.APIKey == "" && keyRef != "" && secretsMgr != nil {
			if key, err := secretsMgr.RetrieveByReference(keyRef); err == nil {
				target.APIKey = key
			}
		}
		result := models.FetchModels(ctx, target)
		return modelsFetchedMsg{models: result.Models, err: result.Err, generation: generation}
	}
}

// maxPickerVisible is the maximum number of models to show in the picker at once.
const maxPickerVisible = 10

// filteredModels returns the fetched models matching the picker filter, with
// the focused field's suggestions first, in suggestion order. A tier field's
// unfiltered list starts with a "not set" entry.
func (m *Model) filteredModels() []models.ModelInfo {
	filter := strings.ToLower(m.pickerFilter)
	var suggested, rest []models.ModelInfo
	if i, ok := m.focusedTier(); ok && filter == "" {
		suggested = append(suggested, models.ModelInfo{ID: tierNotSet, DisplayName: "Not set (" + notSetMeaning(config.ModelTiers[i]) + ")"})
	}
	for _, mi := range m.fetchedModels {
		if filter != "" && !strings.Contains(strings.ToLower(mi.ID), filter) &&
			!strings.Contains(strings.ToLower(mi.DisplayName), filter) {
			continue
		}
		if m.isSuggested(mi.ID) {
			suggested = append(suggested, mi)
		} else {
			rest = append(rest, mi)
		}
	}
	sugg := m.pickerSuggestions()
	rank := func(id string) int {
		return slices.IndexFunc(sugg, func(s string) bool { return strings.EqualFold(s, id) })
	}
	// The not-set entry ranks -1, so it stays first
	slices.SortStableFunc(suggested, func(a, b models.ModelInfo) int { return rank(a.ID) - rank(b.ID) })
	return append(suggested, rest...)
}

// resetModelPicker clears all model picker state. Bumping the fetch generation
// invalidates any in-flight fetch so its result is discarded on arrival, and
// its request is cancelled.
func (m *Model) resetModelPicker() {
	m.cancelFetch()
	m.fetchedModels = nil
	m.modelPickerOpen = false
	m.modelPickerIdx = 0
	m.pickerFilter = ""
	m.pickerPending = false
	m.modelFetching = false
	m.modelFetchErr = ""
	m.fetchGeneration++
}

// resolveFetchTarget determines the endpoint to list models from for the
// current screen. keyRef names a saved key to resolve when no key is at hand.
// ok is false when there is nothing to fetch from.
func (m *Model) resolveFetchTarget() (target models.Target, keyRef string, ok bool) {
	switch m.screen {
	case ScreenProviderConfig:
		if m.selectedProvider == nil {
			return target, "", false
		}
		target = models.Target{
			Type:    config.ProviderTypeLocal,
			Name:    m.selectedProvider.Name,
			BaseURL: m.localProviderURL,
			APIKey:  m.localProviderAuthToken,
		}
	case ScreenAPIKeyInput:
		if m.selectedProvider == nil {
			return target, "", false
		}
		target = models.Target{
			Type:    m.selectedProvider.Type,
			Name:    m.selectedProvider.Name,
			BaseURL: m.selectedProvider.BaseURL,
			APIKey:  m.apiKeyInput,
		}
		if p := m.cfg.GetProvider(m.selectedProvider.Name); p != nil {
			if p.BaseURL != "" {
				target.BaseURL = p.BaseURL
			}
			if target.APIKey == "" {
				target.APIKey = p.GetAPIKey()
				keyRef = p.APIKeyRef
			}
		}
	case ScreenModelTiers:
		if m.selectedProvider == nil {
			return target, "", false
		}
		p := m.cfg.GetProvider(m.selectedProvider.Name)
		if p == nil {
			return target, "", false
		}
		target = models.Target{
			Type:    p.Type,
			Name:    p.Name,
			BaseURL: cmp.Or(p.BaseURL, m.selectedProvider.BaseURL),
			APIKey:  cmp.Or(p.GetAPIKey(), p.AuthToken),
		}
		if p.GetAPIKey() == "" {
			keyRef = p.APIKeyRef
		}
	case ScreenCustomProvider:
		if m.customProviderURL == "" {
			return target, "", false
		}
		target = models.Target{
			Type:    config.ProviderTypeCustom,
			Name:    m.customProviderName,
			BaseURL: m.customProviderURL,
			APIKey:  m.apiKeyInput,
		}
		if p := m.cfg.GetProvider(m.customOriginalName); p != nil && target.APIKey == "" {
			target.APIKey = p.GetAPIKey()
			keyRef = p.APIKeyRef
		}
	default:
		return target, "", false
	}
	return target, keyRef, true
}
