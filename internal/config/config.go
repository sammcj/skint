package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Manager handles configuration loading and saving
type Manager struct {
	configDir  string
	configFile string
	config     *Config
	overrides  envOverrides
	upgrade    *UpgradeResult
}

// UpgradeResult describes a config file Load migrated from an older version.
type UpgradeResult struct {
	From   string   // version found on disk
	To     string   // ConfigVersion
	Notes  []string // one per change (see Upgrade)
	Backup string   // copy of the original file; empty if it couldn't be written
	// SaveErr is set when the backup or upgraded file couldn't be written
	// (e.g. a read-only config dir). The upgrade still applies in memory and
	// is retried on the next run.
	SaveErr error
}

// envOverrides records persisted config values that were replaced by SKINT_*
// environment overrides at Load time or by command-line flags (see
// ApplyFlagOverrides). Save reverts to these so transient settings are never
// written to disk. A nil pointer means the field was not overridden.
type envOverrides struct {
	defaultProvider *fieldOverride[string]
	outputFormat    *fieldOverride[string]
	colorEnabled    *fieldOverride[bool]
	noBanner        *fieldOverride[bool]
	forceFileStore  *fieldOverride[bool]
}

// fieldOverride pairs the persisted value with the env value that replaced it.
type fieldOverride[T comparable] struct {
	persisted T
	applied   T
}

// setOverride replaces *field with v for this run, keeping the first persisted
// value so a flag layered over an env override still reverts to the file's value.
func setOverride[T comparable](o **fieldOverride[T], field *T, v T) {
	if *o == nil {
		*o = &fieldOverride[T]{persisted: *field}
	}
	(*o).applied = v
	*field = v
}

// revert returns the value Save should persist: the pre-override value while the
// runtime value still equals the applied override, otherwise the runtime value -
// a deliberate change (e.g. the TUI setting a new default provider) must win.
func (o *fieldOverride[T]) revert(current T) T {
	if o != nil && current == o.applied {
		return o.persisted
	}
	return current
}

// NewManager creates a new configuration manager
func NewManager() (*Manager, error) {
	configDir, err := getConfigDir()
	if err != nil {
		return nil, fmt.Errorf("failed to get config dir: %w", err)
	}

	m := &Manager{
		configDir:  configDir,
		configFile: filepath.Join(configDir, "config.yaml"),
		config:     NewDefaultConfig(),
	}

	return m, nil
}

// NewManagerWithPath creates a manager with custom config path
func NewManagerWithPath(configPath string) (*Manager, error) {
	configDir := filepath.Dir(configPath)

	m := &Manager{
		configDir:  configDir,
		configFile: configPath,
		config:     NewDefaultConfig(),
	}

	return m, nil
}

// Load reads the configuration from disk
func (m *Manager) Load() error {
	m.upgrade = nil

	// Ensure config directory exists
	if err := os.MkdirAll(m.configDir, 0700); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	// Check if file exists
	if _, err := os.Stat(m.configFile); os.IsNotExist(err) {
		// No config file yet, use defaults. Env overrides still apply so
		// SKINT_FORCE_FILE_STORE keeps a config-less sandbox off the keyring.
		m.applyEnvOverrides()
		m.resolveDefaultProviderOverride()
		return nil
	}

	// Check for symlink before reading (security)
	info, err := os.Lstat(m.configFile)
	if err != nil {
		return fmt.Errorf("failed to stat config file: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("config file is a symlink - refusing for security")
	}

	// Read file
	data, err := os.ReadFile(m.configFile)
	if err != nil {
		return fmt.Errorf("failed to read config file: %w", err)
	}

	// A file without a version: key predates the field and must be upgraded,
	// so don't let the default's current version stand in for it.
	m.config.Version = ""

	// Parse YAML
	if err := yaml.Unmarshal(data, m.config); err != nil {
		return fmt.Errorf("failed to parse config file: %w", err)
	}

	// Clear any legacy plaintext API keys (migration artifact)
	for _, p := range m.config.Providers {
		if p.APIKey != "" && p.APIKeyRef != "" {
			p.APIKey = ""
		}
	}

	// Migrate older schemas before validation, which rejects retired fields
	// such as the "small" model mapping.
	if NeedsUpgrade(m.config) {
		from := m.config.Version
		if from == "" {
			from = "1.0"
		}
		m.upgrade = &UpgradeResult{
			From:   from,
			To:     ConfigVersion,
			Notes:  Upgrade(m.config),
			Backup: fmt.Sprintf("%s.v%s.bak", m.configFile, from),
		}
	}

	// Apply environment overrides
	m.applyEnvOverrides()

	// A SKINT_DEFAULT_PROVIDER naming an unknown provider is non-fatal.
	m.resolveDefaultProviderOverride()

	// Validate
	if err := m.config.Validate(); err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}

	if m.upgrade != nil {
		if err := writeBackup(m.upgrade.Backup, data); err != nil {
			m.upgrade.Backup = ""
			m.upgrade.SaveErr = err
		} else if err := m.Save(); err != nil {
			m.upgrade.SaveErr = fmt.Errorf("failed to save upgraded config: %w", err)
		}
	}

	return nil
}

// Upgrade returns what Load migrated, or nil if the config was already current.
func (m *Manager) Upgrade() *UpgradeResult {
	return m.upgrade
}

// writeBackup keeps the pre-upgrade config so a user can roll back.
func writeBackup(path string, data []byte) error {
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("config backup %s is a symlink - refusing to write for security", path)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		return fmt.Errorf("failed to back up config before upgrade: %w", err)
	}
	return os.Chmod(path, 0600)
}

// Save writes the configuration to disk
func (m *Manager) Save() error {
	// Validate before saving
	if err := m.config.Validate(); err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}

	// Ensure config directory exists
	if err := os.MkdirAll(m.configDir, 0700); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	// Check for symlink before writing (security)
	if info, err := os.Lstat(m.configFile); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("config file is a symlink - refusing to write for security")
		}
	}

	// Revert env overrides so transient settings are not persisted.
	toSave := m.configForSave()
	if err := toSave.Validate(); err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}

	// Marshal to YAML
	data, err := yaml.Marshal(&toSave)
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	return m.writeAtomic(data)
}

// Get returns the current configuration
func (m *Manager) Get() *Config {
	return m.config
}

// Set updates the configuration
func (m *Manager) Set(cfg *Config) {
	m.config = cfg
}

// ConfigFile returns the path to the config file
func (m *Manager) ConfigFile() string {
	return m.configFile
}

// ConfigDir returns the configuration directory
func (m *Manager) ConfigDir() string {
	return m.configDir
}

// Exists returns true if the config file exists
func (m *Manager) Exists() bool {
	_, err := os.Stat(m.configFile)
	return err == nil
}

// applyEnvOverrides applies SKINT_* environment variable overrides, recording
// the pre-override values so Save can revert them (see envOverrides).
func (m *Manager) applyEnvOverrides() {
	m.overrides = envOverrides{}

	o := &m.overrides
	if v := os.Getenv("SKINT_DEFAULT_PROVIDER"); v != "" {
		setOverride(&o.defaultProvider, &m.config.DefaultProvider, v)
	}
	if v := os.Getenv("SKINT_OUTPUT_FORMAT"); v != "" {
		if IsOutputFormat(v) {
			setOverride(&o.outputFormat, &m.config.OutputFormat, v)
		} else {
			fmt.Fprintf(os.Stderr, "warning: ignoring invalid SKINT_OUTPUT_FORMAT=%q (valid: %s, %s, %s)\n",
				v, FormatHuman, FormatJSON, FormatPlain)
		}
	}
	if b, ok := EnvBool("SKINT_NO_COLOR"); ok && b {
		setOverride(&o.colorEnabled, &m.config.ColorEnabled, false)
	}
	// NO_COLOR (no-color.org) disables colour whatever its value.
	if os.Getenv("NO_COLOR") != "" {
		setOverride(&o.colorEnabled, &m.config.ColorEnabled, false)
	}
	if b, ok := EnvBool("SKINT_NO_BANNER"); ok {
		setOverride(&o.noBanner, &m.config.NoBanner, b)
	}
	if b, ok := EnvBool("SKINT_FORCE_FILE_STORE"); ok {
		setOverride(&o.forceFileStore, &m.config.ForceFileStore, b)
	}
}

// FlagOverrides are command-line settings that apply to the current run only.
// Zero values leave the config untouched.
type FlagOverrides struct {
	NoColor      bool
	NoBanner     bool
	OutputFormat string
}

// ApplyFlagOverrides applies command-line flags over the loaded config. Like
// SKINT_* env overrides they are reverted by Save, so a one-off --output json
// never rewrites config.yaml. Call after Load, which resets overrides.
func (m *Manager) ApplyFlagOverrides(f FlagOverrides) error {
	if f.OutputFormat != "" && !IsOutputFormat(f.OutputFormat) {
		return fmt.Errorf("invalid output format %q: must be %s, %s or %s", f.OutputFormat, FormatHuman, FormatJSON, FormatPlain)
	}
	o := &m.overrides
	if f.NoColor {
		setOverride(&o.colorEnabled, &m.config.ColorEnabled, false)
	}
	if f.NoBanner {
		setOverride(&o.noBanner, &m.config.NoBanner, true)
	}
	if f.OutputFormat != "" {
		setOverride(&o.outputFormat, &m.config.OutputFormat, f.OutputFormat)
	}
	return nil
}

// IsOutputFormat reports whether v is a supported output format.
func IsOutputFormat(v string) bool {
	return v == FormatHuman || v == FormatJSON || v == FormatPlain
}

// EnvBool reads a boolean environment variable. It accepts the values
// strconv.ParseBool does plus yes/no and on/off. ok is false when the variable
// is unset or empty, or invalid (which prints a warning).
func EnvBool(name string) (value, ok bool) {
	v := os.Getenv(name)
	if v == "" {
		return false, false
	}
	switch strings.ToLower(v) {
	case "yes", "on":
		return true, true
	case "no", "off":
		return false, true
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: ignoring invalid %s=%q (use 1/0, true/false or yes/no)\n", name, v)
		return false, false
	}
	return b, true
}

// resolveDefaultProviderOverride handles a SKINT_DEFAULT_PROVIDER that names an
// unknown provider: rather than failing validation, warn and fall back to the
// persisted default.
func (m *Manager) resolveDefaultProviderOverride() {
	if m.overrides.defaultProvider == nil {
		return
	}
	name := m.config.DefaultProvider
	if name == "native" || m.config.GetProvider(name) != nil {
		return
	}
	fmt.Fprintf(os.Stderr, "warning: SKINT_DEFAULT_PROVIDER=%q not found in config; using %q\n",
		name, m.overrides.defaultProvider.persisted)
	m.config.DefaultProvider = m.overrides.defaultProvider.persisted
	m.overrides.defaultProvider = nil
}

// configForSave returns a copy of the config with env overrides reverted to
// their persisted values, so transient env settings are not written to disk.
// Fields deliberately changed at runtime since the override was applied are
// kept (see fieldOverride.revert).
func (m *Manager) configForSave() Config {
	c := *m.config
	c.DefaultProvider = m.overrides.defaultProvider.revert(c.DefaultProvider)
	// The persisted default may have been removed or renamed while an env
	// override was active; writing it back would leave a config that can't load.
	if c.DefaultProvider != "" && c.DefaultProvider != "native" && c.GetProvider(c.DefaultProvider) == nil {
		c.DefaultProvider = ""
	}
	c.OutputFormat = m.overrides.outputFormat.revert(c.OutputFormat)
	c.ColorEnabled = m.overrides.colorEnabled.revert(c.ColorEnabled)
	c.NoBanner = m.overrides.noBanner.revert(c.NoBanner)
	c.ForceFileStore = m.overrides.forceFileStore.revert(c.ForceFileStore)
	return c
}

// writeAtomic writes data to the config file atomically: it writes to a temp
// file in the same directory, syncs, then renames over the target. A crash
// mid-write leaves the existing config intact.
func (m *Manager) writeAtomic(data []byte) error {
	tmp, err := os.CreateTemp(m.configDir, ".config-*.yaml.tmp")
	if err != nil {
		return fmt.Errorf("failed to create temp config file: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }() // no-op after a successful rename

	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to set temp config permissions: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to write config file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to sync config file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("failed to close config file: %w", err)
	}
	if err := os.Rename(tmpPath, m.configFile); err != nil {
		return fmt.Errorf("failed to replace config file: %w", err)
	}
	return nil
}

// getConfigDir returns the XDG-compliant config directory
func getConfigDir() (string, error) {
	// Check XDG_CONFIG_HOME
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "skint"), nil
	}

	// Fall back to ~/.config
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to get home directory: %w", err)
	}

	return filepath.Join(home, ".config", "skint"), nil
}

// GetDataDir returns the XDG-compliant data directory
func GetDataDir() (string, error) {
	// Check XDG_DATA_HOME
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "skint"), nil
	}

	// Fall back to ~/.local/share
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to get home directory: %w", err)
	}

	return filepath.Join(home, ".local", "share", "skint"), nil
}

// GetCacheDir returns the XDG-compliant cache directory
func GetCacheDir() (string, error) {
	// Check XDG_CACHE_HOME
	if xdg := os.Getenv("XDG_CACHE_HOME"); xdg != "" {
		return filepath.Join(xdg, "skint"), nil
	}

	// Fall back to ~/.cache
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to get home directory: %w", err)
	}

	return filepath.Join(home, ".cache", "skint"), nil
}

// GetBinDir returns the directory skint installs into and writes scripts to:
// SKINT_BIN if set, otherwise ~/.local/bin (matching make install).
func GetBinDir() (string, error) {
	// Check SKINT_BIN
	if bin := os.Getenv("SKINT_BIN"); bin != "" {
		return bin, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to get home directory: %w", err)
	}

	return filepath.Join(home, ".local", "bin"), nil
}
