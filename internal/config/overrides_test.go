package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApplyFlagOverridesAreNotPersisted(t *testing.T) {
	for _, k := range []string{"NO_COLOR", "SKINT_NO_COLOR", "SKINT_NO_BANNER", "SKINT_OUTPUT_FORMAT", "SKINT_DEFAULT_PROVIDER", "SKINT_FORCE_FILE_STORE"} {
		t.Setenv(k, "")
	}
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("version: \"1.1\"\noutput_format: plain\ncolor_enabled: true\nno_banner: false\nproviders: []\n"), 0600); err != nil {
		t.Fatal(err)
	}
	m, err := NewManagerWithPath(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Load(); err != nil {
		t.Fatal(err)
	}
	if got := m.Get().OutputFormat; got != FormatPlain {
		t.Fatalf("config output_format should apply when no flag is given, got %q", got)
	}
	if err := m.ApplyFlagOverrides(FlagOverrides{NoColor: true, NoBanner: true, OutputFormat: FormatJSON}); err != nil {
		t.Fatal(err)
	}
	cfg := m.Get()
	if cfg.ColorEnabled || !cfg.NoBanner || cfg.OutputFormat != FormatJSON {
		t.Fatalf("flags not applied at runtime: %+v", cfg)
	}
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"output_format: plain", "color_enabled: true", "no_banner: false"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("saved config missing %q (flag leaked to disk):\n%s", want, data)
		}
	}
}

func TestApplyFlagOverridesOverEnvRevertsToFileValue(t *testing.T) {
	t.Setenv("SKINT_OUTPUT_FORMAT", FormatPlain)
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("version: \"1.1\"\noutput_format: human\nproviders: []\n"), 0600); err != nil {
		t.Fatal(err)
	}
	m, _ := NewManagerWithPath(path)
	if err := m.Load(); err != nil {
		t.Fatal(err)
	}
	if err := m.ApplyFlagOverrides(FlagOverrides{OutputFormat: FormatJSON}); err != nil {
		t.Fatal(err)
	}
	if got := m.configForSave().OutputFormat; got != FormatHuman {
		t.Errorf("configForSave OutputFormat = %q, want the file's %q", got, FormatHuman)
	}
}

func TestApplyFlagOverridesRejectsInvalidOutput(t *testing.T) {
	m, _ := NewManagerWithPath(filepath.Join(t.TempDir(), "config.yaml"))
	err := m.ApplyFlagOverrides(FlagOverrides{OutputFormat: "xml"})
	if err == nil || !strings.Contains(err.Error(), "xml") {
		t.Fatalf("want error naming the invalid format, got %v", err)
	}
	if m.Get().OutputFormat != FormatHuman {
		t.Errorf("invalid flag must not change OutputFormat, got %q", m.Get().OutputFormat)
	}
}

func TestEnvBool(t *testing.T) {
	tests := []struct {
		val       string
		want, set bool
	}{
		{"", false, false},
		{"1", true, true},
		{"true", true, true},
		{"YES", true, true},
		{"on", true, true},
		{"0", false, true},
		{"false", false, true},
		{"no", false, true},
		{"maybe", false, false},
	}
	for _, tc := range tests {
		t.Run(tc.val, func(t *testing.T) {
			t.Setenv("SKINT_TEST_BOOL", tc.val)
			got, set := EnvBool("SKINT_TEST_BOOL")
			if got != tc.want || set != tc.set {
				t.Errorf("EnvBool(%q) = (%v, %v), want (%v, %v)", tc.val, got, set, tc.want, tc.set)
			}
		})
	}
}

func TestSkintNoBannerFalseIsHonoured(t *testing.T) {
	t.Setenv("SKINT_NO_BANNER", "0")
	m, _ := NewManagerWithPath(filepath.Join(t.TempDir(), "config.yaml"))
	m.Get().NoBanner = true
	m.applyEnvOverrides()
	if m.Get().NoBanner {
		t.Error("SKINT_NO_BANNER=0 should turn the banner back on")
	}
}
