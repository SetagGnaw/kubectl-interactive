package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerate(t *testing.T) {
	dir := t.TempDir()
	if err := generate("main", dir); err == nil {
		t.Fatal("accepted a branch")
	}
	if err := generate("v1.0.0", dir); err == nil {
		t.Fatal("ignored missing archives")
	}
	for _, plugin := range []string{"pick", "wizard"} {
		for _, platform := range []string{"darwin_arm64", "darwin_amd64", "linux_arm64", "linux_amd64"} {
			file := "kubectl-" + plugin + "_" + platform + ".tar.gz"
			if err := os.WriteFile(filepath.Join(dir, file), []byte(file), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := generate("v1.0.0", dir); err != nil {
		t.Fatal(err)
	}
	for _, plugin := range []string{"pick", "wizard"} {
		b, err := os.ReadFile(filepath.Join(dir, plugin+".yaml"))
		if err != nil {
			t.Fatal(err)
		}
		body := string(b)
		if strings.Count(body, "bin: kubectl-"+plugin) != 4 || !strings.Contains(body, "version: v1.0.0") {
			t.Fatalf("incomplete manifest for %s", plugin)
		}
		for _, platform := range []string{"darwin_arm64", "darwin_amd64", "linux_arm64", "linux_amd64"} {
			file := "kubectl-" + plugin + "_" + platform + ".tar.gz"
			want := fmt.Sprintf("%s/releases/download/v1.0.0/%s\n      sha256: %x", home, file, sha256.Sum256([]byte(file)))
			if !strings.Contains(body, want) {
				t.Fatalf("missing URL or digest for %s", file)
			}
		}
	}
}
