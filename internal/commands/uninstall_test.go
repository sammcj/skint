package commands

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sammcj/skint/internal/config"
)

// uninstallFixture builds a context whose config file sits in a shared
// directory alongside an unrelated file, with skint data, cache and scripts.
type uninstallFixture struct {
	cc                            *CmdContext
	sharedDir, cfgFile, bystander string
	dataDir, cacheDir, binDir     string
	script, otherBin              string
}

func newUninstallFixture(t *testing.T) uninstallFixture {
	t.Helper()
	cfg := config.NewDefaultConfig()
	cfg.OutputFormat = config.FormatJSON
	cfg.Providers = []*config.Provider{{
		Name: "zai", Type: config.ProviderTypeBuiltin, BaseURL: "https://api.z.ai/api/anthropic", APIKeyRef: "file:zai",
	}}
	cc := newTestContext(t, cfg)

	f := uninstallFixture{cc: cc, sharedDir: t.TempDir(), binDir: t.TempDir()}
	f.cfgFile = filepath.Join(f.sharedDir, "skint.yaml")
	f.bystander = filepath.Join(f.sharedDir, "important.txt")
	mgr, err := config.NewManagerWithPath(f.cfgFile)
	if err != nil {
		t.Fatal(err)
	}
	mgr.Set(cfg)
	if err := mgr.Save(); err != nil {
		t.Fatal(err)
	}
	cc.ConfigMgr = mgr
	cc.cfgFile = f.cfgFile
	cc.BinDir = f.binDir

	f.dataDir, _ = config.GetDataDir()
	f.cacheDir, _ = config.GetCacheDir()
	f.script = filepath.Join(f.binDir, "skint-zai")
	f.otherBin = filepath.Join(f.binDir, "other-tool")
	for _, p := range []string{f.bystander, f.script, f.otherBin, filepath.Join(f.cacheDir, "models.json")} {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := cc.SecretsMgr.StoreWithReference("zai", "sk-zai-secret"); err != nil {
		t.Fatal(err)
	}
	return f
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestUninstallCustomConfigRemovesOnlyThatFile(t *testing.T) {
	f := newUninstallFixture(t)
	f.cc.YesMode = true

	var err error
	captureStdout(t, func() { err = runSub(t, f.cc, NewUninstallCmd()) })
	if err != nil {
		t.Fatalf("uninstall: %v", err)
	}

	if exists(f.cfgFile) {
		t.Error("custom config file should be removed")
	}
	if !exists(f.sharedDir) || !exists(f.bystander) {
		t.Error("directory holding a custom --config file must survive with its other files")
	}
	if exists(f.dataDir) || exists(f.cacheDir) {
		t.Error("data and cache dirs should be removed")
	}
	if exists(f.script) {
		t.Error("skint-* script in --bin-dir should be removed")
	}
	if !exists(f.otherBin) {
		t.Error("unrelated file in bin dir must survive")
	}
	if _, err := f.cc.SecretsMgr.Retrieve("zai"); err == nil {
		t.Error("stored API key should be deleted")
	}
}

func TestUninstallJSONWithoutConfirmationErrors(t *testing.T) {
	f := newUninstallFixture(t)

	err := runSub(t, f.cc, NewUninstallCmd())
	if err == nil || !strings.Contains(err.Error(), "--dry-run") {
		t.Fatalf("want an error pointing at -y/--dry-run, got %v", err)
	}
	if !exists(f.cfgFile) || !exists(f.script) {
		t.Error("nothing should be removed without confirmation")
	}
}

func TestUninstallDryRunRemovesNothing(t *testing.T) {
	f := newUninstallFixture(t)
	f.cc.YesMode = true

	var err error
	out := captureStdout(t, func() { err = runSub(t, f.cc, NewUninstallCmd(), "--dry-run") })
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		DryRun  bool     `json:"dry_run"`
		Paths   []string `json:"paths"`
		APIKeys []string `json:"api_keys"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("bad JSON %q: %v", out, err)
	}
	if !got.DryRun || len(got.APIKeys) != 1 || got.APIKeys[0] != "zai" {
		t.Errorf("unexpected dry-run report: %+v", got)
	}
	for _, want := range []string{f.cfgFile, f.dataDir, f.cacheDir, f.script} {
		found := false
		for _, p := range got.Paths {
			found = found || p == want
		}
		if !found {
			t.Errorf("dry-run paths missing %s: %v", want, got.Paths)
		}
	}
	if !exists(f.cfgFile) || !exists(f.script) || !exists(f.cacheDir) {
		t.Error("--dry-run must not delete anything")
	}
	if _, err := f.cc.SecretsMgr.Retrieve("zai"); err != nil {
		t.Error("--dry-run must not delete keys")
	}
}

func TestUninstallRefusesNonSkintDirectory(t *testing.T) {
	f := newUninstallFixture(t)
	shared := t.TempDir()
	errs := executeUninstall(f.cc, uninstallPlan{Dirs: []string{shared}})
	if len(errs) != 1 || !exists(shared) {
		t.Errorf("want one refusal and %s kept, got %v", shared, errs)
	}
}
