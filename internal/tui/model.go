package tui

import (
	"context"
	"fmt"
	"io"
	"sort"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/sammcj/skint/internal/config"
	"github.com/sammcj/skint/internal/models"
	"github.com/sammcj/skint/internal/providers"
	"github.com/sammcj/skint/internal/secrets"
)

// Screen represents the current screen in the TUI
type Screen int

const (
	ScreenMain Screen = iota
	ScreenProviderConfig
	ScreenAPIKeyInput
	ScreenCustomProvider
	ScreenModelTiers
	ScreenSuccess
	ScreenError
)

// Form field counts: each form's own fields, the last being the main model,
// followed by one model field per tier.
var (
	customFormFieldCount = 5 + len(config.ModelTiers)
	localFormFieldCount  = 3 + len(config.ModelTiers)
	apiKeyFormFieldCount = 2 + len(config.ModelTiers)
)

// Model is the main TUI model
type Model struct {
	// State
	screen  Screen
	styles  Styles
	width   int
	height  int
	compact bool

	// Data
	cfg        *config.Config
	registry   *providers.Registry
	secretsMgr *secrets.Manager

	// Components
	list         list.Model
	providerList []ProviderItem

	// Form state
	selectedProvider *providers.Definition
	apiKeyInput      string
	modelInput       string
	inputFocus       int
	inputError       string
	hasExistingKey   bool

	// Custom provider form fields
	customProviderName    string
	customProviderDisplay string
	customProviderURL     string
	customProviderModel   string
	// customOriginalName is the name of the provider being edited, or empty
	// when adding one. It lets a rename replace the old entry.
	customOriginalName string

	// Tier inputs, indexed as tierFieldAt describes. The provider forms show
	// the model entries; the tier editor shows models and labels.
	tierInputs []string

	// confirmSave is set when Enter asks to save a form; the next key answers
	confirmSave bool
	// scrollTop is the first body line shown when a form is taller than the
	// terminal; scrollScreen is the screen it belongs to (see fitHeight)
	scrollTop    int
	scrollScreen Screen

	// Local provider form fields
	localProviderURL       string
	localProviderAuthToken string
	localProviderModel     string

	// Model picker state
	fetchedModels   []models.ModelInfo
	modelPickerOpen bool
	modelPickerIdx  int
	// pickerFilter narrows the open picker. It's kept apart from the field so
	// a saved value doesn't hide the rest of the list.
	pickerFilter string
	// pickerPending records Enter on a model field while its list was still
	// being fetched; the picker opens when the list arrives
	pickerPending bool
	modelFetching bool
	modelFetchErr string
	// fetchGeneration tags each async model fetch. Results whose generation no
	// longer matches (a newer fetch started, or the picker was reset) are
	// discarded so a late-arriving fetch cannot hijack a different screen.
	fetchGeneration int
	// fetchCancel aborts the in-flight fetch's HTTP request once its result
	// can no longer be used.
	fetchCancel context.CancelFunc

	// Results
	message       string
	messageType   string // "success", "error", "info"
	done          bool
	resultAction  string
	successOption int // 0 = continue, 1 = launch claude

	// staleKeys are secret names replaced by a rename, deleted after save
	staleKeys []string

	// Callbacks
	onProviderSelect func(string) error
	onConfigDone     func() error
}

// ProviderItem represents an item in the provider list
type ProviderItem struct {
	definition *providers.Definition
	configured bool
	active     bool
	category   string
	isAddNew   bool
}

func (p ProviderItem) FilterValue() string {
	if p.isAddNew {
		return "add new custom provider"
	}
	return p.definition.Name + " " + p.definition.DisplayName
}

func (p ProviderItem) Title() string {
	if p.isAddNew {
		return "+ Add New Provider"
	}
	status := "○"
	if p.configured {
		status = "✓"
	}
	return fmt.Sprintf("%s %s", status, p.definition.DisplayName)
}

func (p ProviderItem) Description() string {
	if p.isAddNew {
		return "Configure a custom Anthropic Messages API endpoint"
	}
	return p.definition.Description
}

// maxHighlightWidth caps the selected item's highlight so it reads as a menu
// row rather than a full-width bar.
const maxHighlightWidth = 64

// itemDelegate is the list item delegate
type itemDelegate struct {
	styles Styles
}

func (d itemDelegate) Height() int                             { return 2 }
func (d itemDelegate) Spacing() int                            { return 0 }
func (d itemDelegate) Update(_ tea.Msg, _ *list.Model) tea.Cmd { return nil }

func (d itemDelegate) Render(w io.Writer, m list.Model, index int, listItem list.Item) {
	item, ok := listItem.(ProviderItem)
	if !ok {
		return
	}

	var title, desc lipgloss.Style
	isSelected := index == m.Index()
	markerStyle := d.styles.Dimmed
	switch {
	case item.isAddNew:
		markerStyle = d.styles.Info
	case item.configured:
		markerStyle = d.styles.Success
	}

	switch {
	case isSelected:
		// One highlighted block across both lines; the bar turns green when
		// the item is also the active provider
		title, desc = d.styles.ListSelected, d.styles.ListSelectedDesc
		if item.active {
			title = title.BorderForeground(d.styles.SuccessColor)
			desc = desc.BorderForeground(d.styles.SuccessColor)
		}
		if w := min(m.Width()-2, maxHighlightWidth); w > 0 {
			title, desc = title.Width(w), desc.Width(w)
		}
		// Dim and blue markers take the highlight's text colour to stay
		// readable on it
		if !item.configured || item.isAddNew {
			markerStyle = lipgloss.NewStyle().Foreground(desc.GetForeground())
		}
		markerStyle = markerStyle.Background(d.styles.HighlightColor)
	case item.active:
		title = d.styles.ListActive
		desc = d.styles.Dimmed.PaddingLeft(4)
	default:
		title = d.styles.ListItem.Foreground(d.styles.Normal.GetForeground())
		desc = d.styles.Dimmed.PaddingLeft(4)
	}

	// The marker and name are styled separately, each carrying the line's
	// colours: the marker's reset would otherwise clear them (and the
	// highlight) for the rest of the line
	marker, name, _ := strings.Cut(item.Title(), " ")
	nameStyle := lipgloss.NewStyle().Foreground(title.GetForeground()).Background(title.GetBackground()).Bold(title.GetBold())
	titleStr := markerStyle.Render(marker) + nameStyle.Render(" "+name)

	fmt.Fprint(w, title.Render(titleStr)+"\n")
	fmt.Fprint(w, desc.Render(item.Description()))
}

// NewModel creates a new TUI model
func NewModel(cfg *config.Config, secretsMgr *secrets.Manager) *Model {
	styles := DefaultStyles()

	l := list.New(nil, itemDelegate{styles: styles}, 0, 0)
	l.Title = ""
	l.SetShowTitle(false)
	l.SetShowStatusBar(false)
	l.SetFilteringEnabled(false)
	l.SetShowHelp(false)
	l.KeyMap = list.KeyMap{
		CursorUp:             key.NewBinding(key.WithKeys("up", "k")),
		CursorDown:           key.NewBinding(key.WithKeys("down", "j")),
		GoToStart:            key.NewBinding(key.WithKeys("home", "g")),
		GoToEnd:              key.NewBinding(key.WithKeys("end", "G")),
		Filter:               key.NewBinding(key.WithKeys("/")),
		ClearFilter:          key.NewBinding(key.WithKeys("esc")),
		CancelWhileFiltering: key.NewBinding(key.WithKeys("esc")),
		AcceptWhileFiltering: key.NewBinding(key.WithKeys("enter", "tab")),
		ShowFullHelp:         key.NewBinding(key.WithKeys("?")),
		CloseFullHelp:        key.NewBinding(key.WithKeys("?")),
		Quit:                 key.NewBinding(key.WithKeys("q", "esc")),
		ForceQuit:            key.NewBinding(key.WithKeys("ctrl+c")),
	}

	m := &Model{
		tierInputs: make([]string, tierFieldCount),
		screen:     ScreenMain,
		styles:     styles,
		cfg:        cfg,
		registry:   providers.NewRegistry(),
		secretsMgr: secretsMgr,
		list:       l,
	}
	m.refreshProviderList()
	return m
}

// compactHeightThreshold is the terminal height below which compact styles apply.
const compactHeightThreshold = 24

// SetCompact switches between compact and default styles. The list delegate
// holds its own copy of the styles, so it is replaced too.
func (m *Model) SetCompact(compact bool) {
	m.compact = compact
	if compact {
		m.styles = CompactStyles()
	} else {
		m.styles = DefaultStyles()
	}
	m.list.SetDelegate(itemDelegate{styles: m.styles})
}

// SetOnProviderSelect sets the callback for provider selection
func (m *Model) SetOnProviderSelect(fn func(string) error) {
	m.onProviderSelect = fn
}

// SetOnConfigDone sets the callback for when config is done
func (m *Model) SetOnConfigDone(fn func() error) {
	m.onConfigDone = fn
}

// categoryPriority orders provider categories in the list.
var categoryPriority = map[string]int{
	"Custom": 0, "Native": 1, "International": 2, "Local": 3,
}

// unsupportedDescription marks a config entry that can't launch.
const unsupportedDescription = "OpenAI-compatible - unsupported, edit to fix"

// refreshProviderList rebuilds the list items from current config state.
// Registry providers come first; config entries whose name matches a registry
// provider are represented by that registry item, so none appears twice.
func (m *Model) refreshProviderList() {
	var providerItems []ProviderItem
	grouped := m.registry.GroupedList()

	for _, category := range []string{"Native", "International", "Local"} {
		for _, def := range grouped[category] {
			configured := def.Name == "native"
			if p := m.cfg.GetProvider(def.Name); p != nil {
				configured = p.IsConfigured()
			}
			providerItems = append(providerItems, ProviderItem{
				definition: def,
				configured: configured,
				active:     m.cfg.DefaultProvider == def.Name || (m.cfg.DefaultProvider == "" && def.Name == "native"),
				category:   category,
			})
		}
	}

	// Config entries with no registry definition: custom providers, plus any
	// provider a past release shipped and has since dropped.
	for _, p := range m.cfg.Providers {
		if _, ok := m.registry.Get(p.Name); ok {
			continue
		}
		providerItems = append(providerItems, ProviderItem{
			definition: definitionFromConfig(p),
			configured: p.IsConfigured(),
			active:     m.cfg.DefaultProvider == p.Name,
			category:   "Custom",
		})
	}

	// Sort: native always first, then active, then configured, then by category, then by name
	sort.SliceStable(providerItems, func(i, j int) bool {
		a, b := providerItems[i], providerItems[j]
		if aNative, bNative := a.definition.Name == "native", b.definition.Name == "native"; aNative != bNative {
			return aNative
		}
		if a.active != b.active {
			return a.active
		}
		if a.configured != b.configured {
			return a.configured
		}
		if pa, pb := categoryPriority[a.category], categoryPriority[b.category]; pa != pb {
			return pa < pb
		}
		return a.definition.Name < b.definition.Name
	})

	providerItems = append(providerItems, ProviderItem{isAddNew: true})

	items := make([]list.Item, len(providerItems))
	for i, item := range providerItems {
		items[i] = item
	}
	m.list.SetItems(items)
	m.providerList = providerItems
}

// definitionFromConfig builds a list definition for a config entry that has
// no registry definition.
func definitionFromConfig(p *config.Provider) *providers.Definition {
	description := p.Description
	switch {
	case p.Type == config.ProviderTypeCustom && p.APIType == config.APITypeOpenAI:
		description = unsupportedDescription
	case description == "" && p.Type == config.ProviderTypeCustom:
		description = customProviderDescription
	}
	displayName := p.DisplayName
	if displayName == "" {
		displayName = p.Name
	}
	return &providers.Definition{
		Name:          p.Name,
		DisplayName:   displayName,
		Description:   description,
		Type:          p.Type,
		BaseURL:       p.BaseURL,
		DefaultModel:  p.DefaultModel,
		ModelMappings: p.ModelMappings,
		AuthToken:     p.AuthToken,
		KeyEnvVar:     p.KeyEnvVar,
	}
}

// Init initialises the model
func (m *Model) Init() tea.Cmd {
	return nil
}

// Update handles messages
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

		// Adjust list size
		listWidth := msg.Width - 4
		listHeight := msg.Height - 8
		if listWidth < 20 {
			listWidth = 20
		}
		if listHeight < 10 {
			listHeight = 10
		}
		m.list.SetSize(listWidth, listHeight)

		if compact := msg.Height < compactHeightThreshold; compact != m.compact {
			m.SetCompact(compact)
		}

	case modelsFetchedMsg:
		// Discard stale results: a newer fetch started or the picker was reset
		// (e.g. the user navigated away) since this fetch was issued.
		if msg.generation != m.fetchGeneration {
			return m, nil
		}
		m.modelFetching = false
		m.cancelFetch()
		pending := m.pickerPending
		m.pickerPending = false
		if msg.err != nil {
			m.modelFetchErr = msg.err.Error()
		} else {
			// Non-nil even when empty, so focus changes don't refetch
			m.fetchedModels = msg.models
			if m.fetchedModels == nil {
				m.fetchedModels = []models.ModelInfo{}
			}
			// Only open the picker when asked for and focus is still on a
			// model field, so a completed fetch never grabs keystrokes.
			if len(msg.models) > 0 && pending && m.isOnModelField() {
				m.openPicker()
			}
		}
		return m, nil

	case tea.PasteMsg:
		if m.screen != ScreenMain {
			m.paste(msg.Content)
			return m, nil
		}

	case tea.KeyPressMsg:
		if m.confirmSave {
			return m.answerSave(msg)
		}
		switch m.screen {
		case ScreenMain:
			return m.updateMainScreen(msg)
		case ScreenProviderConfig:
			return m.updateProviderConfig(msg)
		case ScreenAPIKeyInput:
			return m.updateAPIKeyInput(msg)
		case ScreenCustomProvider:
			return m.updateCustomProvider(msg)
		case ScreenModelTiers:
			return m.updateModelTiers(msg)
		case ScreenSuccess:
			return m.updateSuccessScreen(msg)
		case ScreenError:
			// Any key returns to main screen
			m.refreshProviderList()
			m.screen = ScreenMain
			return m, nil
		}
	}

	// Update list
	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

// View renders the UI full screen. The mouse is left uncaptured so the
// terminal's own text selection keeps working.
func (m *Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	return v
}

// paste types pasted text (Bubble Tea delivers it apart from key presses) into
// the picker's filter when it's open, otherwise into the focused form field.
func (m *Model) paste(text string) {
	if m.confirmSave {
		return
	}
	switch m.screen {
	case ScreenProviderConfig, ScreenAPIKeyInput, ScreenCustomProvider, ScreenModelTiers:
		if m.modelPickerOpen {
			m.filterPicker(text)
			return
		}
		m.insertText(text)
	}
}

// render returns the current screen.
func (m *Model) render() string {
	if m.width == 0 {
		return "Initializing..."
	}

	var content string

	switch m.screen {
	case ScreenMain:
		content = m.viewMainScreen()
	case ScreenProviderConfig:
		content = m.viewProviderConfig()
	case ScreenAPIKeyInput:
		content = m.viewAPIKeyInput()
	case ScreenCustomProvider:
		content = m.viewCustomProvider()
	case ScreenModelTiers:
		content = m.viewModelTiers()
	case ScreenSuccess:
		content = m.viewSuccess()
	case ScreenError:
		content = m.viewError()
	default:
		content = m.viewMainScreen()
	}

	return m.styles.App.Render(m.fitHeight(content, m.height-m.styles.App.GetVerticalFrameSize()))
}

// IsDone returns true if the TUI is done
func (m *Model) IsDone() bool {
	return m.done
}

// GetResultAction returns the result action
func (m *Model) GetResultAction() string {
	return m.resultAction
}

// GetSelectedProvider returns the selected provider name
func (m *Model) GetSelectedProvider() string {
	if m.selectedProvider != nil {
		return m.selectedProvider.Name
	}
	return ""
}
