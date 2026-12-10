package commands

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/sammcj/skint/internal/config"
)

func TestWriteUpgradeNotice(t *testing.T) {
	u := &config.UpgradeResult{From: "1.0", To: config.ConfigVersion, Backup: "/c/config.yaml.v1.0.bak",
		Notes: []string{"kimi: default_model changed"}}

	var full bytes.Buffer
	writeUpgradeNotice(&full, u, "/c/config.yaml", false)
	for _, want := range []string{"from 1.0 to " + config.ConfigVersion, "/c/config.yaml.v1.0.bak", "kimi: default_model changed", "model_mappings", "model_names", "env:", "skint generate-scripts"} {
		if !strings.Contains(full.String(), want) {
			t.Errorf("notice missing %q:\n%s", want, full.String())
		}
	}

	var quiet bytes.Buffer
	writeUpgradeNotice(&quiet, u, "/c/config.yaml", true)
	if lines := strings.Count(quiet.String(), "\n"); lines != 1 || !strings.Contains(quiet.String(), "backup") {
		t.Errorf("quiet notice should be one line with the backup path, got:\n%s", quiet.String())
	}

	var unsaved bytes.Buffer
	failed := *u
	failed.Backup, failed.SaveErr = "", errors.New("permission denied")
	writeUpgradeNotice(&unsaved, &failed, "/c/config.yaml", false)
	if lines := strings.Count(unsaved.String(), "\n"); lines != 1 || !strings.Contains(unsaved.String(), "permission denied") {
		t.Errorf("unsaved upgrade should be a one-line warning with the error, got:\n%s", unsaved.String())
	}
}
