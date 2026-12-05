package docs

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// Keep literals and operators intact so whitespace cannot hide a changed label
// or turn an invalid, split operator into a valid one.
var releaseRunnerToken = regexp.MustCompile(`'(?:[^']|'')*'|\$\{\{|\}\}|==|&&|\|\||[A-Za-z0-9_-]+|[^ \t\r\n]`)

func releaseRunnerContract(body string) error {
	var document struct {
		Permissions map[string]string    `yaml:"permissions"`
		Jobs        map[string]yaml.Node `yaml:"jobs"`
	}
	if err := yaml.Unmarshal([]byte(body), &document); err != nil {
		return err
	}
	base := "${{ (needs.setup.outputs.runs-on == 'ubuntu-latest' && 'ubuntu-latest') || 'blacksmith-4vcpu-ubuntu-2404' }}"
	want := map[string]string{"binaries": base, "images": base, "runner-manifests": base,
		"runner-images": "${{ matrix.arch == 'arm64' && 'ubuntu-24.04-arm' || (needs.setup.outputs.runs-on == 'ubuntu-latest' && 'ubuntu-latest') || 'blacksmith-4vcpu-ubuntu-2404' }}"}
	for name, expected := range want {
		node, ok := document.Jobs[name]
		if !ok {
			return fmt.Errorf("release job %s is missing", name)
		}
		var job struct {
			RunsOn string `yaml:"runs-on"`
		}
		if err := node.Decode(&job); err != nil {
			return fmt.Errorf("job %s runner must be a scalar: %w", name, err)
		}
		if !slices.Equal(releaseRunnerToken.FindAllString(job.RunsOn, -1), releaseRunnerToken.FindAllString(expected, -1)) {
			return fmt.Errorf("job %s runner differs: %s", name, job.RunsOn)
		}
	}
	if len(document.Permissions) != 1 || document.Permissions["contents"] != "read" {
		return fmt.Errorf("release default permissions must remain contents: read")
	}
	return nil
}

func TestReleaseRunnerOutputsAreClosed(t *testing.T) {
	if err := releaseRunnerContract(workflowFiles(t)["release.yml"]); err != nil {
		t.Fatal(err)
	}
}

func TestReleaseRunnerContractAllowsExpressionWhitespace(t *testing.T) {
	body := workflowFiles(t)["release.yml"]
	updated := strings.ReplaceAll(body, "==", " ==  ")
	if updated == body {
		t.Fatal("release workflow has no equality operator to reformat")
	}
	if err := releaseRunnerContract(updated); err != nil {
		t.Fatalf("expression whitespace changed runner contract: %v", err)
	}
}

func TestReleaseRunnerContractAllowsUnrelatedRunnerLists(t *testing.T) {
	body := workflowFiles(t)["release.yml"]
	before, after, found := strings.Cut(body, "\njobs:\n")
	if !found {
		t.Fatal("release workflow has no jobs block for the unrelated job")
	}
	updated := before + "\njobs:\n  unrelated-runner-list:\n    runs-on: [ubuntu-latest]\n" + after
	if err := releaseRunnerContract(updated); err != nil {
		t.Fatalf("unrelated runner list changed runner contract: %v", err)
	}
}

func TestReleaseRunnerContractAllowsActionPinMaintenance(t *testing.T) {
	body := workflowFiles(t)["release.yml"]
	for _, match := range usesLine.FindAllStringSubmatch(body, -1) {
		ref := match[1]
		name, sha, found := strings.Cut(ref, "@")
		if !found || len(sha) != 40 {
			continue
		}
		replacement := strings.Repeat("a", 40)
		if sha == replacement {
			replacement = strings.Repeat("f", 40)
		}
		updated := strings.Replace(body, ref, name+"@"+replacement, 1)
		if err := releaseRunnerContract(updated); err != nil {
			t.Fatalf("action-pin-only maintenance changed runner contract: %v", err)
		}
		return
	}
	t.Fatal("release workflow has no pinned action for maintenance control")
}
