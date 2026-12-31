// Command krew writes plugin manifests for the exact archives produced by
// GoReleaser. Release maintainers copy these into plugins/ after publication.
package main

import (
	"bytes"
	"crypto/sha256"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"text/template"
)

const home = "https://github.com/SetagGnaw/kubectl-interactive"

var plugins = []struct{ name, short, description, caveats string }{
	{"wizard", "Create resources with guided prompts",
		"Build and review kubectl create, run and expose commands. Use --dry-run to print YAML.",
		"Requires an interactive terminal. Docker is optional for local image suggestions."},
	{"pick", "Select resources and run kubectl actions",
		"Filter resources by name, namespace or label. Inspect logs, open shells and export multiple manifests.",
		"Requires an interactive terminal. Install kubectl-neat for the optional export --neat flag."},
}

type platform struct {
	OS, Arch, File, SHA string
}

var manifest = template.Must(template.New("plugin").Parse(`apiVersion: krew.googlecontainertools.github.com/v1alpha2
kind: Plugin
metadata:
  name: {{.Name}}
spec:
  version: {{.Tag}}
  homepage: {{.Home}}
  shortDescription: {{.Short}}
  description: |
    {{.Description}}
  caveats: |
    {{.Caveats}}
  platforms:{{range .Platforms}}
    - selector:
        matchLabels:
          os: {{.OS}}
          arch: {{.Arch}}
      uri: {{$.Home}}/releases/download/{{$.Tag}}/{{.File}}
      sha256: {{.SHA}}
      bin: kubectl-{{$.Name}}{{end}}
`))

func generate(tag, dir string) error {
	if !regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(tag) {
		return fmt.Errorf("expected a release tag such as v0.1.0, got %q", tag)
	}
	for _, p := range plugins {
		var platforms []platform
		for _, system := range []string{"darwin", "linux"} {
			for _, arch := range []string{"amd64", "arm64"} {
				file := fmt.Sprintf("kubectl-%s_%s_%s.tar.gz", p.name, system, arch)
				data, err := os.ReadFile(filepath.Join(dir, file))
				if err != nil {
					return err
				}
				if len(data) == 0 {
					return fmt.Errorf("empty archive %s", file)
				}
				platforms = append(platforms, platform{system, arch, file, fmt.Sprintf("%x", sha256.Sum256(data))})
			}
		}
		var out bytes.Buffer
		err := manifest.Execute(&out, struct {
			Name, Tag, Home, Short, Description, Caveats string
			Platforms                                    []platform
		}{p.name, tag, home, p.short, p.description, p.caveats, platforms})
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, p.name+".yaml"), out.Bytes(), 0644); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	tag := flag.String("tag", "", "Release tag, e.g. v0.1.0")
	dist := flag.String("dist", "dist", "Directory with release archives")
	flag.Parse()
	if err := generate(*tag, *dist); err != nil {
		log.Fatal(err)
	}
}
