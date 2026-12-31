package cli

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var kindPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.-]*$`)

// Ask kubectl for explicit fields. Namespaced and cluster resources have
// different default table columns, and a Secret's data must stay out of the UI.
const resourceList = `jsonpath={range .items[*]}{.metadata.namespace}{"\t"}{.metadata.name}{"\t"}{.status.phase}{"\t"}{.metadata.labels}{"\n"}{end}`

func (a *App) Pick(kind string, multi bool) ([]Resource, error) {
	if kind == "" {
		out, err := a.Kube.Output(nil, "api-resources", "--verbs=list,get", "-o", "name")
		if err != nil {
			return nil, err
		}
		kind, err = a.UI.Choose("Resource type", strings.Fields(string(out)))
		if err != nil {
			return nil, err
		}
	}
	if !kindPattern.MatchString(kind) || strings.EqualFold(kind, "all") {
		return nil, fmt.Errorf("expected one resource type, got %q", kind)
	}

	args := append([]string{"get", kind}, a.Scope()...)
	output, err := a.Kube.Output(nil, append(args, "-o", resourceList)...)
	if err != nil {
		return nil, err
	}

	options := []string{}
	index := make(map[string]Resource)
	for line := range strings.Lines(string(output)) {
		fields := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		if len(fields) != 4 || fields[1] == "" || strings.HasPrefix(fields[1], "-") {
			return nil, fmt.Errorf("unexpected kubectl get output for %s", kind)
		}
		r := Resource{Kind: kind, Namespace: fields[0], Name: fields[1]}
		display := r.Name
		if r.Namespace != "" {
			display = r.Namespace + "/" + r.Name
		}
		for _, field := range fields[2:] {
			if field != "" && field != "{}" {
				display += "  " + field
			}
		}
		if _, exists := index[display]; exists {
			return nil, fmt.Errorf("ambiguous %s listing, specify one resource type", kind)
		}
		options = append(options, display)
		index[display] = r
	}
	if len(options) == 0 {
		return nil, fmt.Errorf("no %s found in this scope", kind)
	}
	title := "Select " + kind
	if a.Context != "" {
		title += "  ·  " + a.Context
	}
	var choices []string
	if multi {
		choices, err = a.UI.Multi(title, options)
	} else {
		var choice string
		choice, err = a.UI.Choose(title, options)
		choices = []string{choice}
	}
	if err != nil {
		return nil, err
	}
	if len(choices) == 0 {
		return nil, ErrCanceled
	}
	var selected []Resource
	for _, choice := range choices {
		r, ok := index[choice]
		if !ok {
			return nil, errors.New("invalid resource selection")
		}
		selected = append(selected, r)
		delete(index, choice)
	}
	return selected, nil
}
