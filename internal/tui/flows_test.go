package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/sammcj/skint/internal/config"
	"github.com/sammcj/skint/internal/models"
	"github.com/sammcj/skint/internal/secrets"
)

// newTestSecrets returns a file-only secrets store in a temp dir, so tests
// never touch the real keyring.
func newTestSecrets(t *testing.T) *secrets.Manager {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	sm, err := secrets.NewManager(true)
	if err != nil {
		t.Fatal(err)
	}
	return sm
}

// keyMsg is the key press for a printable character.
func keyMsg(s string) tea.KeyPressMsg {
	r := []rune(s)[0]
	return tea.KeyPressMsg{Code: r, Text: s}
}

// typeText sends s as keystrokes.
func typeText(m *Model, s string) {
	for _, r := range s {
		m.Update(keyMsg(string(r)))
	}
}

// namedKeys are the non-printing keys the tests press, by the name
// tea.KeyPressMsg.String() gives them.
var namedKeys = map[string]tea.KeyPressMsg{
	"enter":     {Code: tea.KeyEnter},
	"esc":       {Code: tea.KeyEscape},
	"tab":       {Code: tea.KeyTab},
	"shift+tab": {Code: tea.KeyTab, Mod: tea.ModShift},
	"up":        {Code: tea.KeyUp},
	"down":      {Code: tea.KeyDown},
	"backspace": {Code: tea.KeyBackspace},
	"ctrl+c":    {Code: 'c', Mod: tea.ModCtrl},
	"ctrl+f":    {Code: 'f', Mod: tea.ModCtrl},
	"ctrl+s":    {Code: 's', Mod: tea.ModCtrl},
}

func press(m *Model, name string) {
	k, ok := namedKeys[name]
	if !ok {
		panic("no test key named " + name)
	}
	m.Update(k)
}

func TestNamedKeysMatchTheirNames(t *testing.T) {
	for name, k := range namedKeys {
		if got := k.String(); got != name {
			t.Errorf("%s.String() = %q", name, got)
		}
	}
}

// save presses Enter and confirms the save prompt.
func save(m *Model) {
	press(m, "enter")
	m.Update(keyMsg("y"))
}

func clearField(m *Model, n int) {
	for range n {
		press(m, "backspace")
	}
}

func itemsNamed(m *Model, name string) int {
	n := 0
	for _, it := range m.list.Items() {
		if pi := it.(ProviderItem); !pi.isAddNew && pi.definition.Name == name {
			n++
		}
	}
	return n
}

func selectItem(t *testing.T, m *Model, name string) ProviderItem {
	t.Helper()
	for i, it := range m.list.Items() {
		if pi := it.(ProviderItem); !pi.isAddNew && pi.definition.Name == name {
			m.list.Select(i)
			return pi
		}
	}
	t.Fatalf("provider %q not in list", name)
	return ProviderItem{}
}

func customProvider(name string) *config.Provider {
	return &config.Provider{
		Name: name, Type: config.ProviderTypeCustom, DisplayName: name,
		BaseURL: "https://gw.example.com", Model: "gw-model", APIType: config.APITypeAnthropic,
	}
}

func cfgWith(ps ...*config.Provider) *config.Config {
	cfg := config.NewDefaultConfig()
	cfg.Providers = ps
	return cfg
}

func TestEditCustomProviderKeepsSavedKeyRef(t *testing.T) {
	p := customProvider("myproxy")
	p.APIKeyRef = "file:myproxy"
	m := NewModel(cfgWith(p), nil)

	m.handleProviderEdit(selectItem(t, m, "myproxy"))
	if m.screen != ScreenCustomProvider {
		t.Fatalf("screen = %v, want custom provider form", m.screen)
	}
	m.submitCustomProvider()

	if m.screen != ScreenSuccess {
		t.Fatalf("submit failed: %s", m.inputError)
	}
	if got := m.cfg.GetProvider("myproxy").APIKeyRef; got != "file:myproxy" {
		t.Errorf("APIKeyRef = %q, want the saved ref kept", got)
	}
}

func TestOpenAICustomProviderShownUnsupportedAndFixedOnSave(t *testing.T) {
	p := customProvider("oldproxy")
	p.APIType = config.APITypeOpenAI
	m := NewModel(cfgWith(p), nil)

	item := selectItem(t, m, "oldproxy")
	if item.Description() != unsupportedDescription {
		t.Errorf("description = %q, want %q", item.Description(), unsupportedDescription)
	}

	// Selecting it must not make it active; it opens the editor instead
	press(m, "enter")
	if m.screen != ScreenCustomProvider || m.cfg.DefaultProvider == "oldproxy" {
		t.Fatalf("screen = %v, default = %q; want editor and unchanged default", m.screen, m.cfg.DefaultProvider)
	}
	save(m) // all required fields filled: submits
	if got := m.cfg.GetProvider("oldproxy").APIType; got != config.APITypeAnthropic {
		t.Errorf("APIType = %q, want anthropic after saving", got)
	}
}

func TestCustomProviderWithoutKeyIsConfigured(t *testing.T) {
	m := NewModel(cfgWith(customProvider("nokey")), nil)
	if item := selectItem(t, m, "nokey"); !item.configured {
		t.Error("custom provider without a key should show as configured")
	}
}

func TestProviderListHasNoDuplicates(t *testing.T) {
	zai := customProvider("zai")
	nvidia := customProvider("nvidia")
	m := NewModel(cfgWith(zai, nvidia), nil)

	if n := itemsNamed(m, "zai"); n != 1 {
		t.Errorf("zai listed %d times, want 1", n)
	}
	if n := itemsNamed(m, "nvidia"); n != 1 {
		t.Errorf("nvidia (no longer in the registry) listed %d times, want 1", n)
	}
	before := len(m.list.Items())
	m.refreshProviderList()
	if after := len(m.list.Items()); after != before {
		t.Errorf("refresh changed item count %d -> %d", before, after)
	}
}

func TestModelRequirement(t *testing.T) {
	m := NewModel(config.NewDefaultConfig(), nil)
	for name, want := range map[string]bool{
		"anthropic": false, "zai": false, "openrouter": true, "ollama": true, "llamacpp": true,
	} {
		def, _ := m.registry.Get(name)
		if got := modelRequired(def); got != want {
			t.Errorf("modelRequired(%s) = %v, want %v", name, got, want)
		}
	}
	custom := definitionFromConfig(customProvider("c"))
	if !modelRequired(custom) {
		t.Error("custom providers must require a model")
	}
}

func TestAnthropicSavesWithoutModel(t *testing.T) {
	m := NewModel(cfgWith(&config.Provider{
		Name: "anthropic", Type: config.ProviderTypeBuiltin, APIKeyRef: "file:anthropic", KeyEnvVar: "ANTHROPIC_API_KEY",
	}), nil)
	m.handleProviderEdit(selectItem(t, m, "anthropic"))
	m.submitAPIKey()
	if m.screen != ScreenSuccess {
		t.Fatalf("anthropic without a model should save, got error %q", m.inputError)
	}
	if got := m.cfg.GetProvider("anthropic").Model; got != "" {
		t.Errorf("Model = %q, want empty (Claude Code default)", got)
	}
}

func TestReenteringKeyKeepsHandEditedFields(t *testing.T) {
	sm := newTestSecrets(t)
	zai := &config.Provider{
		Name: "zai", Type: config.ProviderTypeBuiltin, DisplayName: "Z.AI",
		BaseURL: "https://proxy.example.com/zai", DefaultModel: "glm-5.4[1m]", APIKeyRef: "file:zai",
		ModelMappings: map[string]string{config.TierOpus: "glm-big"},
		ModelNames:    map[string]string{config.TierOpus: "GLM Big"},
		Env:           map[string]string{"CLAUDE_CODE_EFFORT_LEVEL": "high"},
	}
	m := NewModel(cfgWith(zai), sm)
	m.handleProviderEdit(selectItem(t, m, "zai"))
	typeText(m, "sk-new-key-123")
	save(m)

	if m.screen != ScreenSuccess {
		t.Fatalf("submit failed: %s", m.inputError)
	}
	got := m.cfg.GetProvider("zai")
	if got.BaseURL != zai.BaseURL || got.ModelMappings[config.TierOpus] != "glm-big" ||
		got.ModelNames[config.TierOpus] != "GLM Big" || got.Env["CLAUDE_CODE_EFFORT_LEVEL"] != "high" {
		t.Errorf("hand-edited fields lost: %+v", got)
	}
	if got.GetAPIKey() != "sk-new-key-123" || got.APIKeyRef == "" {
		t.Errorf("new key not stored: ref %q", got.APIKeyRef)
	}
}

func TestNewBuiltinBuiltFromRegistry(t *testing.T) {
	m := NewModel(config.NewDefaultConfig(), newTestSecrets(t))
	m.selectedProvider = selectItem(t, m, "deepseek").definition
	press(m, "enter")
	typeText(m, "sk-deepseek-123")
	save(m)

	got := m.cfg.GetProvider("deepseek")
	if got == nil || got.BaseURL == "" || got.DefaultModel == "" || got.ModelMappings[config.TierHaiku] == "" {
		t.Fatalf("new provider not built from the registry: %+v", got)
	}
}

func TestCustomProviderNameCollisions(t *testing.T) {
	tests := []struct{ name, wantErr string }{
		{"zai", "built-in"},
		{"other", "already exists"},
	}
	for _, tt := range tests {
		m := NewModel(cfgWith(customProvider("other")), nil)
		m.openCustomProviderForm()
		m.customProviderName = tt.name
		m.customProviderURL = "https://x.example.com"
		m.customProviderModel = "m"
		m.submitCustomProvider()
		if !strings.Contains(m.inputError, tt.wantErr) {
			t.Errorf("name %q: error %q, want it to mention %q", tt.name, m.inputError, tt.wantErr)
		}
	}
}

func TestRenameCustomProvider(t *testing.T) {
	cfg := cfgWith(customProvider("old"))
	cfg.DefaultProvider = "old"
	m := NewModel(cfg, nil)
	m.handleProviderEdit(selectItem(t, m, "old"))
	clearField(m, len("old"))
	typeText(m, "new")
	m.submitCustomProvider()

	if m.screen != ScreenSuccess {
		t.Fatalf("rename failed: %s", m.inputError)
	}
	if m.cfg.GetProvider("old") != nil || m.cfg.GetProvider("new") == nil {
		t.Errorf("rename should replace the entry: %+v", m.cfg.Providers)
	}
	if m.cfg.DefaultProvider != "new" {
		t.Errorf("default_provider = %q, want %q", m.cfg.DefaultProvider, "new")
	}
	if m.successProviderName() != "new" {
		t.Errorf("success screen offers %q, want the new name", m.successProviderName())
	}
}

func TestRenameCustomProviderMovesKey(t *testing.T) {
	sm := newTestSecrets(t)
	oldRef, err := sm.StoreWithReference("old", "sk-old")
	if err != nil {
		t.Fatal(err)
	}
	p := customProvider("old")
	p.APIKeyRef = oldRef
	m := NewModel(cfgWith(p), sm)
	m.handleProviderEdit(selectItem(t, m, "old"))
	clearField(m, len("old"))
	typeText(m, "new")
	m.submitCustomProvider()

	if m.screen != ScreenSuccess {
		t.Fatalf("rename failed: %s", m.inputError)
	}
	ref := m.cfg.GetProvider("new").APIKeyRef
	if _, name, _ := strings.Cut(ref, ":"); name != "new" {
		t.Errorf("api_key_ref = %q, want the key stored under the new name", ref)
	}
	if key, err := sm.RetrieveByReference(ref); err != nil || key != "sk-old" {
		t.Errorf("moved key = %q, %v; want sk-old", key, err)
	}
	// The old secret stays until the caller has saved the config
	if key, err := sm.RetrieveByReference(oldRef); err != nil || key != "sk-old" {
		t.Errorf("old key deleted before save: %q, %v", key, err)
	}
	if len(m.staleKeys) != 1 || m.staleKeys[0] != "old" {
		t.Errorf("staleKeys = %v, want [old]", m.staleKeys)
	}
}

func TestTabClosesModelPicker(t *testing.T) {
	m := newAPIKeyScreenModel()
	m.fetchedModels = []models.ModelInfo{{ID: "glm-5"}}
	m.modelPickerOpen = true

	press(m, "tab") // on to the opus tier field
	if m.inputFocus != 2 {
		t.Errorf("tab: focus %d; want 2 (opus tier)", m.inputFocus)
	}
	press(m, "shift+tab") // back onto the main model field: picker reopens
	press(m, "shift+tab")
	if m.modelPickerOpen || m.inputFocus != 0 {
		t.Errorf("shift+tab: picker open %v, focus %d; want closed and focus 0", m.modelPickerOpen, m.inputFocus)
	}
}

func TestClearModelOverride(t *testing.T) {
	zai := &config.Provider{Name: "zai", Type: config.ProviderTypeBuiltin, BaseURL: "https://api.z.ai/api/anthropic",
		DefaultModel: "glm-5.4[1m]", Model: "glm-old", APIKeyRef: "file:zai"}
	m := NewModel(cfgWith(zai), nil)
	m.handleProviderEdit(selectItem(t, m, "zai"))
	press(m, "down")
	m.modelPickerOpen = false
	clearField(m, len("glm-old"))
	m.submitAPIKey()

	if got := m.cfg.GetProvider("zai"); got.Model != "" || got.EffectiveModel() != "glm-5.4[1m]" {
		t.Errorf("Model = %q, want override cleared back to the default", got.Model)
	}
}

func zaiConfigured() *config.Provider {
	return &config.Provider{Name: "zai", Type: config.ProviderTypeBuiltin, DisplayName: "Z.AI",
		BaseURL: "https://api.z.ai/api/anthropic", DefaultModel: "glm-5.4[1m]", APIKeyRef: "file:zai"}
}

// deliverModels feeds the result of the fetch in flight, as Bubble Tea would.
func deliverModels(m *Model, ids []string, err error) {
	var ms []models.ModelInfo
	for _, id := range ids {
		ms = append(ms, models.ModelInfo{ID: id})
	}
	m.Update(modelsFetchedMsg{models: ms, err: err, generation: m.fetchGeneration})
}

func TestModelTiersPickFromFetchedModels(t *testing.T) {
	m := NewModel(cfgWith(zaiConfigured()), nil)
	_, cmd := m.openModelTiers(selectItem(t, m, "zai"))
	if cmd == nil || !m.modelFetching {
		t.Fatal("opening the tier editor should fetch the provider's models")
	}
	target, keyRef, ok := m.resolveFetchTarget()
	if !ok || target.BaseURL != "https://api.z.ai/api/anthropic" || target.Name != "zai" || keyRef != "file:zai" {
		t.Errorf("fetch target = %+v, keyRef %q", target, keyRef)
	}

	deliverModels(m, []string{"glm-a", "glm-b"}, nil)
	if m.modelPickerOpen {
		t.Fatal("picker opened without Enter; arrows must keep moving between fields")
	}
	// Arrows move past model fields without touching them
	press(m, "down")
	press(m, "up")
	if m.inputFocus != 0 || m.modelPickerOpen || m.tierInputs[0] != "" || m.tierInputs[1] != "" {
		t.Fatalf("arrows: focus %d, picker %v, inputs %q", m.inputFocus, m.modelPickerOpen, m.tierInputs[:2])
	}

	press(m, "enter") // opens the picker
	press(m, "down")
	press(m, "enter") // picks
	if m.tierInputs[0] != "glm-b" || m.modelPickerOpen || m.confirmSave {
		t.Errorf("opus = %q, picker %v, confirm %v; want glm-b picked", m.tierInputs[0], m.modelPickerOpen, m.confirmSave)
	}

	// Next tier: picker comes from the cached list without refetching
	gen := m.fetchGeneration
	press(m, "down")
	press(m, "enter")
	if !m.modelPickerOpen || m.fetchGeneration != gen || m.inputFocus != 1 {
		t.Fatalf("sonnet: picker open %v, refetched %v, focus %d", m.modelPickerOpen, m.fetchGeneration != gen, m.inputFocus)
	}
	press(m, "enter")

	// Label fields aren't model fields, so no picker there
	m.inputFocus = len(config.ModelTiers)
	m.modelPickerOpen = false
	if m.isOnModelField() {
		t.Error("label field treated as a model field")
	}

	save(m) // picker closed: saves
	got := m.cfg.GetProvider("zai").ModelMappings
	if got["opus"] != "glm-b" || got["sonnet"] != "glm-a" {
		t.Errorf("saved mappings = %v", got)
	}
}

func TestPasteGoesToFieldOrPickerFilter(t *testing.T) {
	m := NewModel(cfgWith(zaiConfigured()), nil)
	m.handleProviderEdit(selectItem(t, m, "zai"))
	m.Update(tea.PasteMsg{Content: "sk-abc 123"})
	if m.apiKeyInput != "sk-abc123" {
		t.Errorf("pasted key = %q, want spaces dropped", m.apiKeyInput)
	}

	m.inputFocus = 1
	m.fetchedModels = []models.ModelInfo{{ID: "glm-a"}, {ID: "glm-b"}}
	m.openPicker()
	m.Update(tea.PasteMsg{Content: "b"})
	if m.pickerFilter != "b" || m.modelInput != "" {
		t.Errorf("paste with the picker open: filter %q, field %q", m.pickerFilter, m.modelInput)
	}
}

func TestPickerRendersOnceUnderTheFocusedField(t *testing.T) {
	m := NewModel(cfgWith(customProvider("gw")), nil)
	m.handleProviderEdit(selectItem(t, m, "gw"))
	m.fetchedModels = []models.ModelInfo{{ID: "a"}}
	for _, focus := range []int{4, 5} { // main model, opus tier
		m.inputFocus = focus
		m.openPicker()
		if n := strings.Count(m.viewCustomProvider(), "Available Models"); n != 1 {
			t.Errorf("focus %d: picker rendered %d times, want 1", focus, n)
		}
	}
}

func TestSelectedItemHighlightCoversTheName(t *testing.T) {
	m := NewModel(cfgWith(customProvider("gw")), nil)
	m.list.SetSize(80, 30)
	var b strings.Builder
	d := itemDelegate{styles: m.styles}
	d.Render(&b, m.list, m.list.Index(), m.list.SelectedItem())
	title, _, _ := strings.Cut(b.String(), "\n")
	name := m.list.SelectedItem().(ProviderItem).definition.DisplayName
	// A reset between the marker and the name would drop the highlight
	if reset, at := strings.Index(title, "\x1b[0m"), strings.Index(title, name); reset >= 0 && reset < at {
		t.Errorf("highlight reset before the name: %q", title)
	}
}

func TestTallFormScrollsToTheFocusedField(t *testing.T) {
	m := NewModel(cfgWith(customProvider("gw")), nil)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.handleProviderEdit(selectItem(t, m, "gw"))
	view := func() string {
		v := m.View().Content
		if n := strings.Count(v, "\n") + 1; n > 30 {
			t.Fatalf("view is %d lines, taller than the 30-line terminal", n)
		}
		if strings.ContainsAny(v, focusStart+focusEnd+footerStart) {
			t.Fatal("scroll markers leaked into the view")
		}
		return v
	}

	if v := view(); !strings.Contains(v, "Name") || !strings.Contains(v, "↓") || !strings.Contains(v, "esc cancel") {
		t.Errorf("top of the form: want the name field, a more-below line and the footer:\n%s", v)
	}
	for range customFormFieldCount - 1 {
		press(m, "down")
	}
	if v := view(); !strings.Contains(v, "subagent") || !strings.Contains(v, "↑") || !strings.Contains(v, "esc cancel") {
		t.Errorf("last field: want it scrolled into view with the footer:\n%s", v)
	}

	// An open picker under a tier field scrolls into view with it
	m.resetModelPicker()
	m.fetchedModels = []models.ModelInfo{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	m.inputFocus = m.tierFieldBase() + 3 // fable
	m.openPicker()
	if v := view(); !strings.Contains(v, "Available Models") || !strings.Contains(v, "fable") {
		t.Errorf("picker under fable should be visible:\n%s", v)
	}
}

func TestAnthropicHasNoTierSettings(t *testing.T) {
	m := NewModel(cfgWith(&config.Provider{Name: "anthropic", Type: config.ProviderTypeBuiltin,
		APIKeyRef: "file:anthropic", KeyEnvVar: "ANTHROPIC_API_KEY"}), nil)
	item := selectItem(t, m, "anthropic")
	m.handleProviderEdit(item)
	if v := m.viewAPIKeyInput(); strings.Contains(v, "Tier models") || !strings.Contains(v, "Main model") {
		t.Errorf("Anthropic API form should show the main model and no tier fields:\n%s", v)
	}
	m.inputFocus = 1 // main model
	press(m, "down")
	if m.inputFocus != 0 {
		t.Errorf("down from the main model: focus %d, want 0 (no tier fields)", m.inputFocus)
	}

	m.screen = ScreenMain
	m.openModelTiers(item)
	if m.screen != ScreenError || !strings.Contains(m.message, "Claude Code's own models") {
		t.Errorf("tier editor: screen %v, message %q", m.screen, m.message)
	}
}

func TestModelTiersNotSet(t *testing.T) {
	p := zaiConfigured()
	p.ModelMappings = map[string]string{"haiku": "", "subagent": "glm-a"}
	m := NewModel(cfgWith(p), nil)
	m.openModelTiers(selectItem(t, m, "zai"))
	deliverModels(m, []string{"glm-a", "glm-b"}, nil)

	haiku, subagent := slices.Index(config.ModelTiers, "haiku"), slices.Index(config.ModelTiers, "subagent")
	if m.tierInputs[haiku] != tierNotSet {
		t.Fatalf("haiku mapped to \"\" loads as %q, want %q", m.tierInputs[haiku], tierNotSet)
	}
	if v := m.viewModelTiers(); !strings.Contains(v, "not set: Claude Code default") || !strings.Contains(v, "-: not set") {
		t.Errorf("view doesn't show the unset tier or the - hint:\n%s", v)
	}

	// The picker's first entry leaves the tier unset; the cursor starts on the
	// current choice
	m.inputFocus = subagent
	press(m, "enter")
	if got := m.filteredModels(); len(got) != 3 || got[0].ID != tierNotSet || m.modelPickerIdx != 1 {
		t.Fatalf("subagent picker = %v, cursor %d; want not-set entry first, cursor on glm-a", got, m.modelPickerIdx)
	}
	press(m, "up")
	press(m, "enter")
	if m.tierInputs[subagent] != tierNotSet {
		t.Fatalf("subagent = %q, want %q", m.tierInputs[subagent], tierNotSet)
	}
	// Filtering hides the entry
	press(m, "enter")
	typeText(m, "glm")
	if got := m.filteredModels(); len(got) != 2 {
		t.Errorf("filtered = %v, want only the models", got)
	}
	press(m, "esc")

	if v := m.viewModelTiers(); !strings.Contains(v, " not set: each subagent's own model") {
		t.Errorf("subagent set to - should say what unset means for subagents:\n%s", v)
	}
	press(m, "enter") // picker open: ctrl+s still saves
	press(m, "ctrl+s")
	if m.modelPickerOpen || !m.confirmSave {
		t.Fatalf("ctrl+s with the picker open: picker %v, confirm %v", m.modelPickerOpen, m.confirmSave)
	}
	m.Update(keyMsg("y"))
	got := m.cfg.GetProvider("zai").ModelMappings
	if v, ok := got["haiku"]; !ok || v != "" {
		t.Errorf("haiku = %q (present %v), want saved as \"\"", v, ok)
	}
	if _, ok := got["subagent"]; ok {
		t.Errorf("subagent saved as %q; it's unset by default, so it should be left out", got["subagent"])
	}
}

func TestModelTiersFallBackToTypingWhenFetchFails(t *testing.T) {
	m := NewModel(cfgWith(zaiConfigured()), nil)
	m.openModelTiers(selectItem(t, m, "zai"))
	deliverModels(m, nil, errors.New("connection refused"))

	if m.modelPickerOpen {
		t.Fatal("picker open after a failed fetch")
	}
	if view := m.viewModelTiers(); !strings.Contains(view, "Type the model ID instead") {
		t.Errorf("view doesn't offer typing after a failed fetch:\n%s", view)
	}
	typeText(m, "my-model")
	press(m, "tab")
	if m.modelFetching {
		t.Error("moving to the next tier retried the failed fetch")
	}
	typeText(m, "other-model")
	save(m)

	got := m.cfg.GetProvider("zai").ModelMappings
	if got["opus"] != "my-model" || got["sonnet"] != "other-model" {
		t.Errorf("saved mappings = %v", got)
	}
}

func TestModelTiersEmptyListAllowsTyping(t *testing.T) {
	m := NewModel(cfgWith(zaiConfigured()), nil)
	m.openModelTiers(selectItem(t, m, "zai"))
	deliverModels(m, nil, nil)
	if m.modelPickerOpen || !strings.Contains(m.viewModelTiers(), "type the model ID") {
		t.Error("an empty listing should leave the field free to type with a hint")
	}
	press(m, "tab")
	if m.modelFetching {
		t.Error("an empty listing was refetched on focus")
	}
}

func TestSaveNeedsConfirmation(t *testing.T) {
	m := NewModel(cfgWith(zaiConfigured()), nil)
	m.openModelTiers(selectItem(t, m, "zai"))
	deliverModels(m, nil, errors.New("offline"))
	typeText(m, "big")

	press(m, "enter")
	if !m.confirmSave || !strings.Contains(m.viewModelTiers(), "Save changes?") {
		t.Fatal("enter should ask to confirm the save")
	}
	m.Update(keyMsg("n")) // any other key: keep editing, and the key isn't typed
	if m.screen != ScreenModelTiers || m.confirmSave || m.tierInputs[0] != "big" {
		t.Fatalf("declining: screen %v, confirm %v, opus %q", m.screen, m.confirmSave, m.tierInputs[0])
	}
	if m.cfg.GetProvider("zai").ModelMappings != nil {
		t.Error("declined save was applied")
	}

	press(m, "enter")
	m.Update(keyMsg("Y"))
	if m.screen != ScreenSuccess || m.cfg.GetProvider("zai").ModelMappings["opus"] != "big" {
		t.Errorf("Y should save: screen %v, mappings %v", m.screen, m.cfg.GetProvider("zai").ModelMappings)
	}
}

func TestCtrlSSavesFromAModelField(t *testing.T) {
	m := NewModel(cfgWith(zaiConfigured()), nil)
	m.openModelTiers(selectItem(t, m, "zai"))
	deliverModels(m, []string{"glm-a"}, nil)
	typeText(m, "typed")
	press(m, "ctrl+s")
	if !m.confirmSave || m.modelPickerOpen {
		t.Fatalf("ctrl+s: confirm %v, picker %v; want the save prompt", m.confirmSave, m.modelPickerOpen)
	}
	m.Update(keyMsg("y"))
	if got := m.cfg.GetProvider("zai").ModelMappings["opus"]; got != "typed" {
		t.Errorf("opus = %q, want typed", got)
	}
}

func TestPickerFilterAndSuggestions(t *testing.T) {
	p := customProvider("gw")
	p.Model = "global-claude-opus-latest"
	m := NewModel(cfgWith(p), nil)
	m.handleProviderEdit(selectItem(t, m, "gw"))
	m.inputFocus = 4 // main model
	m.fetchedModels = []models.ModelInfo{{ID: "aaa"}, {ID: "Claude-Fable"}, {ID: "global-claude-opus-latest"}, {ID: "opus"}, {ID: "claude-opus-4"}}
	m.openPicker()

	// The saved value doesn't filter: everything shows, cursor on it
	ids := func() []string {
		var out []string
		for _, mi := range m.filteredModels() {
			out = append(out, mi.ID)
		}
		return out
	}
	want := []string{"opus", "global-claude-opus-latest", "Claude-Fable", "aaa", "claude-opus-4"}
	if got := ids(); !slices.Equal(got, want) {
		t.Errorf("main model order = %v, want suggestions first %v", got, want)
	}
	if got := m.filteredModels()[m.modelPickerIdx].ID; got != "global-claude-opus-latest" {
		t.Errorf("cursor on %q, want the current model", got)
	}

	// Typing narrows by the filter, not the field
	typeText(m, "opus")
	if m.customProviderModel != "global-claude-opus-latest" || len(ids()) != 3 {
		t.Errorf("filter: field %q, matches %v", m.customProviderModel, ids())
	}
	if view := m.viewCustomProvider(); !strings.Contains(view, "Filter: ") || !strings.Contains(view, "3 of 5") {
		t.Errorf("filter not shown in the picker:\n%s", view)
	}

	// No match: enter takes the typed text as the model ID
	typeText(m, "-unlisted")
	press(m, "enter")
	if m.customProviderModel != "opus-unlisted" {
		t.Errorf("model = %q, want the typed ID", m.customProviderModel)
	}

	// A tier field suggests its own tier's names
	m.inputFocus = m.tierFieldBase() + slices.Index(config.ModelTiers, config.TierFable)
	if got := ids(); got[0] != tierNotSet || got[1] != "Claude-Fable" {
		t.Errorf("fable tier order = %v, want the not-set entry then Claude-Fable", got)
	}
}

func TestProviderFormSetsTierModels(t *testing.T) {
	p := customProvider("gw")
	p.ModelMappings = map[string]string{config.TierHaiku: "small-model"}
	p.ModelNames = map[string]string{config.TierOpus: "Big"}
	m := NewModel(cfgWith(p), nil)
	m.handleProviderEdit(selectItem(t, m, "gw"))
	if !strings.Contains(m.viewCustomProvider(), "Main model") {
		t.Error("model field should be labelled Main model")
	}

	m.inputFocus = 4
	press(m, "tab") // opus tier field
	if i, ok := m.focusedTier(); !ok || config.ModelTiers[i] != config.TierOpus {
		t.Fatalf("focus %d isn't the opus tier field", m.inputFocus)
	}
	typeText(m, "claude-opus")
	press(m, "ctrl+s") // enter on a model field opens the picker
	m.Update(keyMsg("y"))

	got := m.cfg.GetProvider("gw")
	if got.ModelMappings[config.TierOpus] != "claude-opus" || got.ModelMappings[config.TierHaiku] != "small-model" {
		t.Errorf("mappings = %v, want opus added and haiku kept", got.ModelMappings)
	}
	if got.ModelNames[config.TierOpus] != "Big" {
		t.Errorf("labels lost: %v", got.ModelNames)
	}
}

func TestEndpointChangeInvalidatesFetchedModels(t *testing.T) {
	m := NewModel(cfgWith(customProvider("gw")), nil)
	m.handleProviderEdit(selectItem(t, m, "gw"))
	m.fetchedModels = []models.ModelInfo{{ID: "stale"}}
	gen := m.fetchGeneration

	m.inputFocus = 2 // base URL
	typeText(m, "x")
	if m.fetchedModels != nil || m.fetchGeneration == gen {
		t.Error("changing the base URL must drop cached models and in-flight fetches")
	}

	m.fetchedModels = []models.ModelInfo{{ID: "stale"}}
	m.inputFocus = 1 // display name does not affect the fetch
	typeText(m, "x")
	if m.fetchedModels == nil {
		t.Error("changing the display name should keep cached models")
	}
}

func TestFetchTargetAuth(t *testing.T) {
	m := NewModel(config.NewDefaultConfig(), nil)
	m.handleProviderSelect(selectItem(t, m, "lmstudio"))
	m.localProviderAuthToken = "local-token"
	if target, _, _ := m.resolveFetchTarget(); target.APIKey != "local-token" {
		t.Errorf("local fetch key = %q, want the auth token", target.APIKey)
	}

	p := customProvider("ollama-gw")
	p.APIKeyRef = "file:ollama-gw"
	m = NewModel(cfgWith(p), nil)
	m.handleProviderEdit(selectItem(t, m, "ollama-gw"))
	target, keyRef, ok := m.resolveFetchTarget()
	if !ok || keyRef != "file:ollama-gw" || target.Type != config.ProviderTypeCustom {
		t.Errorf("custom fetch: target %+v, keyRef %q; want custom type and the saved ref", target, keyRef)
	}
}

func TestNewFetchCancelsPrevious(t *testing.T) {
	m := newAPIKeyScreenModel()
	_ = m.triggerModelFetch()
	cancelled := false
	m.fetchCancel = func() { cancelled = true }
	_ = m.triggerModelFetch()
	if !cancelled {
		t.Error("a new fetch must cancel the one in flight")
	}

	cancelled = false
	m.fetchCancel = func() { cancelled = true }
	m.resetModelPicker()
	if !cancelled {
		t.Error("resetting the picker must cancel the fetch in flight")
	}
}

func TestCompactModeToggles(t *testing.T) {
	m := NewModel(config.NewDefaultConfig(), nil)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	if !m.compact || m.styles.App.GetPaddingTop() != 0 {
		t.Error("short terminal should use compact styles")
	}
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	if m.compact || m.styles.App.GetPaddingTop() == 0 {
		t.Error("tall terminal should restore default styles")
	}
}

func TestSpacesOnlyWhereValid(t *testing.T) {
	m := NewModel(config.NewDefaultConfig(), nil)
	m.openCustomProviderForm()
	typeText(m, "my proxy") // name
	m.inputFocus = 1
	typeText(m, "My Proxy")
	m.inputFocus = 2
	typeText(m, "http://a b")

	if m.customProviderName != "myproxy" {
		t.Errorf("name = %q, spaces should be dropped", m.customProviderName)
	}
	if m.customProviderDisplay != "My Proxy" {
		t.Errorf("display name = %q, want %q", m.customProviderDisplay, "My Proxy")
	}
	if m.customProviderURL != "http://ab" {
		t.Errorf("URL = %q, spaces should be dropped", m.customProviderURL)
	}
}

func TestModelTierEditor(t *testing.T) {
	zai := &config.Provider{Name: "zai", Type: config.ProviderTypeBuiltin, BaseURL: "https://api.z.ai/api/anthropic",
		DefaultModel: "glm-5.4[1m]", APIKeyRef: "file:zai",
		ModelMappings: map[string]string{config.TierHaiku: "glm-flash"},
		Env:           map[string]string{"SECRET_THING": "value-not-shown"},
	}
	m := NewModel(cfgWith(zai), nil)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	selectItem(t, m, "zai")
	m.Update(keyMsg("m"))
	if m.screen != ScreenModelTiers {
		t.Fatalf("'m' should open the tier editor, screen = %v", m.screen)
	}

	view := m.View().Content
	if !strings.Contains(view, "uses glm-5.4[1m]") || !strings.Contains(view, "SECRET_THING") || strings.Contains(view, "value-not-shown") {
		t.Errorf("view should show the fallback model and env keys only:\n%s", view)
	}

	typeText(m, "glm-big") // opus
	press(m, "down")
	press(m, "down") // haiku: clear it
	clearField(m, len("glm-flash"))
	for range len(config.ModelTiers) - 2 {
		press(m, "down")
	}
	typeText(m, "GLM Big") // opus label
	save(m)

	got := m.cfg.GetProvider("zai")
	if m.screen != ScreenSuccess {
		t.Fatalf("save failed: %s", m.inputError)
	}
	if len(got.ModelMappings) != 1 || got.ModelMappings[config.TierOpus] != "glm-big" {
		t.Errorf("ModelMappings = %v, want only opus", got.ModelMappings)
	}
	if got.ModelNames[config.TierOpus] != "GLM Big" {
		t.Errorf("ModelNames = %v, want opus label with its space", got.ModelNames)
	}
}

func TestTierFallback(t *testing.T) {
	builtin := &config.Provider{Type: config.ProviderTypeBuiltin, BaseURL: "https://x", DefaultModel: "d"}
	if got := tierFallback(builtin); got != "d" {
		t.Errorf("builtin fallback = %q, want provider model", got)
	}
	if got := tierFallback(customProvider("c")); got != "gw-model" {
		t.Errorf("custom fallback = %q, want its main model", got)
	}
	anthropic := &config.Provider{Name: "anthropic", Type: config.ProviderTypeBuiltin, Model: "m"}
	if got := tierFallback(anthropic); got != "" {
		t.Errorf("anthropic fallback = %q, want Claude Code default", got)
	}
}

func TestTierEditorNeedsConfiguredProvider(t *testing.T) {
	m := NewModel(config.NewDefaultConfig(), nil)
	m.openModelTiers(selectItem(t, m, "zai"))
	if m.screen != ScreenError {
		t.Errorf("screen = %v, want an error for an unconfigured provider", m.screen)
	}
}

func TestOpenProvider(t *testing.T) {
	m := NewModel(config.NewDefaultConfig(), nil)
	if err := m.openProvider("zai"); err != nil || m.screen != ScreenAPIKeyInput {
		t.Errorf("zai: err %v, screen %v; want API key screen", err, m.screen)
	}
	m = NewModel(config.NewDefaultConfig(), nil)
	if err := m.openProvider("custom"); err != nil || m.screen != ScreenCustomProvider {
		t.Errorf("custom: err %v, screen %v; want custom form", err, m.screen)
	}
	if err := NewModel(config.NewDefaultConfig(), nil).openProvider("bogus"); err == nil {
		t.Error("unknown provider should return an error")
	}
}
