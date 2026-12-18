/*
   Copyright 2020 The Compose Specification Authors.

   Licensed under the Apache License, Version 2.0 (the "License");
   you may not use this file except in compliance with the License.
   You may obtain a copy of the License at

       http://www.apache.org/licenses/LICENSE-2.0

   Unless required by applicable law or agreed to in writing, software
   distributed under the License is distributed on an "AS IS" BASIS,
   WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
   See the License for the specific language governing permissions and
   limitations under the License.
*/

package tests

// The tests in this file lock the `build.policy` attribute:
//   https://github.com/compose-spec/compose-spec/blob/main/build.md#policy
//
// Spec: "`policy` is a list. Each entry is either a string, which is the path
// to a policy file and is equivalent to a mapping which only defines
// `filename`, or a mapping". "`strict` [...] Defaults to `true`."

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/compose-spec/compose-go/v2/loader"
	"github.com/compose-spec/compose-go/v2/types"
	"gotest.tools/v3/assert"
)

// policyOf returns a document declaring a service built with the given YAML
// list as build.policy.
func policyOf(list string) string {
	return `
name: test
services:
  foo:
    build:
      context: .
      policy:` + list + `
`
}

// policyOfServiceAndJob is policyOf with a job built the same way: the build
// definition is shared by services and jobs.
func policyOfServiceAndJob(list string) string {
	return policyOf(list) + `jobs:
  foo:
    triggers:
      manual: true
    build:
      context: .
      policy:` + list + `
`
}

// A string entry is the mapping which only defines `filename`, and `strict`,
// which is a security control, is `true` unless the entry sets it: a consumer
// reading the model never sees an unset `strict` as `false`.
func TestBuildPolicyCanonical(t *testing.T) {
	loadsAs(t, policyOf(`
        - policy/base.rego
        - filename: policy/extra.rego
          strict: false
          log_level: debug
        - reset: true
        - disabled: true
          x-foo: bar
`), policyOf(`
        - filename: policy/base.rego
          strict: true
        - filename: policy/extra.rego
          strict: false
          log_level: debug
        - reset: true
          strict: true
        - disabled: true
          strict: true
          x-foo: bar
`))
}

// The model exposes `filename`, `reset` and `strict`, and an explicit
// `strict: false` is kept through a YAML and JSON round trip rather than reset
// to the default.
func TestBuildPolicyModel(t *testing.T) {
	p := load(t, policyOfServiceAndJob(`
        - policy/base.rego
        - filename: policy/extra.rego
          strict: false
        - reset: true
          filename: policy/local.rego
`))

	expect := func(p *types.Project) {
		want := []types.BuildPolicy{
			{Filename: "policy/base.rego", Strict: true},
			{Filename: "policy/extra.rego", Strict: false},
			{Filename: "policy/local.rego", Reset: true, Strict: true},
		}
		assert.DeepEqual(t, p.Services["foo"].Build.Policy, want)
		assert.DeepEqual(t, p.Jobs["foo"].Build.Policy, want)
	}
	expect(p)

	yamlP, jsonP := roundTrip(t, p)
	expect(yamlP)
	expect(jsonP)
}

// Spec: "`reset`, `disabled` and `strict` are booleans. When a string is used,
// for example as the result of an interpolation, it must be interpreted as a
// boolean: Compose reports an error for any other value instead of reading it
// as `false`."
func TestBuildPolicyBooleans(t *testing.T) {
	for _, attr := range []string{"reset", "disabled", "strict"} {
		t.Run(attr+" interpolated", func(t *testing.T) {
			p := loadWithEnv(t, policyOfServiceAndJob(`
        - filename: policy.rego
          `+attr+`: ${VALUE}
`), map[string]string{"VALUE": "false"})
			want := types.BuildPolicy{Filename: "policy.rego", Strict: attr != "strict"}
			assert.DeepEqual(t, p.Services["foo"].Build.Policy, []types.BuildPolicy{want})
			assert.DeepEqual(t, p.Jobs["foo"].Build.Policy, []types.BuildPolicy{want})
		})

		t.Run(attr+" YAML 1.1 notation", func(t *testing.T) {
			p := load(t, policyOfServiceAndJob(`
        - filename: policy.rego
          `+attr+`: ${VALUE:-yes}
`))
			want := types.BuildPolicy{Filename: "policy.rego", Reset: attr == "reset", Disabled: attr == "disabled", Strict: true}
			assert.DeepEqual(t, p.Services["foo"].Build.Policy, []types.BuildPolicy{want})
			assert.DeepEqual(t, p.Jobs["foo"].Build.Policy, []types.BuildPolicy{want})
		})

		t.Run(attr+" not a boolean", func(t *testing.T) {
			err := loadErr(t, policyOf(`
        - filename: policy.rego
          `+attr+`: ${VALUE:-junk}
`))
			assert.ErrorContains(t, err, "services[foo].build.policy[0]."+attr)
			assert.ErrorContains(t, err, "invalid boolean: junk")
		})
	}
}

// Spec: "An entry must define at least one of `filename`, `reset` or
// `disabled`." Unknown keys, empty values and a `strict` neither boolean nor
// string are rejected.
func TestBuildPolicyInvalid(t *testing.T) {
	tests := []struct {
		name, list, message string
	}{
		{"unknown key", "\n        - filename: p.rego\n          strcit: false", "additional properties 'strcit' not allowed"},
		{"path instead of filename", "\n        - path: p.rego", "additional properties 'path' not allowed"},
		{"log-level instead of log_level", "\n        - filename: p.rego\n          log-level: debug", "additional properties 'log-level' not allowed"},
		{"empty mapping", "\n        - {}", "build.policy.0"},
		{"empty string", "\n        - ''", "build.policy.0"},
		{"only an extension", "\n        - x-foo: bar", "build.policy.0"},
		{"strict alone", "\n        - strict: false", "build.policy.0"},
		{"log_level alone", "\n        - log_level: debug", "build.policy.0"},
		{"strict as a list", "\n        - filename: p.rego\n          strict: [true]", "build.policy.0"},
		{"strict as a number", "\n        - filename: p.rego\n          strict: 1", "build.policy.0"},
		{"not a list", " policy.rego", "build.policy"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := loadErr(t, policyOf(tc.list))
			assert.ErrorContains(t, err, "services.foo.build.policy")
			assert.ErrorContains(t, err, tc.message)
		})
	}
}

// Spec: "`policy` is merged as a sequence: the entries of the overriding file
// are appended to the previous ones. Duplicates are kept". The override
// declares base.rego again after the reset of the base file, so that it
// applies: dropping it as a duplicate would leave no policy at all. It is
// written in its canonical form, strictly identical to the entry of the base
// file once loaded. Spec: "`!reset` and `!override` can be used to remove or
// replace the inherited entries."
func TestBuildPolicyMerge(t *testing.T) {
	t.Run("a policy declared again after a reset", func(t *testing.T) {
		loadFilesAs(t, []string{policyOf(`
        - policy/base.rego
        - reset: true
`), policyOf(`
        - filename: policy/base.rego
          strict: true
`)}, policyOf(`
        - filename: policy/base.rego
          strict: true
        - reset: true
          strict: true
        - filename: policy/base.rego
          strict: true
`))
	})

	t.Run("!reset", func(t *testing.T) {
		loadFilesAs(t, []string{policyOf(`
        - policy/base.rego
`), policyOf(` !reset []`)}, `
name: test
services:
  foo:
    build:
      context: .
`)
	})

	t.Run("!override", func(t *testing.T) {
		loadFilesAs(t, []string{policyOf(`
        - policy/base.rego
`), policyOf(` !override
        - policy/local.rego
`)}, policyOf(`
        - filename: policy/local.rego
          strict: true
`))
	})
}

// Spec: "`filename` is relative to the build context [...] and not to the
// Compose file declaring it, so services coming from an included or an
// extended Compose file need no path adjustment". Loading resolves the build
// context against the declaring file, and leaves the policy filename as
// written. Duplicates are kept on extends too, the base entries first (see
// TestBuildPolicyMerge).
func TestBuildPolicyFromOtherFiles(t *testing.T) {
	root := t.TempDir()
	write := func(name, content string) {
		path := filepath.Join(root, name)
		assert.NilError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		assert.NilError(t, os.WriteFile(path, []byte(content), 0o600))
	}
	write("compose.yaml", `
name: test
include:
  - inc/compose.yaml
services:
  app:
    extends:
      file: base/compose.yaml
      service: base
    build:
      policy:
        - filename: policy/base.rego
          strict: true
`)
	write("inc/compose.yaml", `
services:
  included:
    build:
      context: ctx
      policy:
        - policy/inc.rego
`)
	write("base/compose.yaml", `
services:
  base:
    build:
      context: ctx
      policy:
        - policy/base.rego
        - reset: true
`)

	p, err := loader.LoadWithContext(t.Context(), types.ConfigDetails{
		WorkingDir:  root,
		ConfigFiles: []types.ConfigFile{{Filename: filepath.Join(root, "compose.yaml")}},
		Environment: map[string]string{},
	}, func(options *loader.Options) {
		options.SkipConsistencyCheck = true
	})
	assert.NilError(t, err)

	included := p.Services["included"].Build
	assert.Equal(t, included.Context, filepath.Join(root, "inc", "ctx"))
	assert.DeepEqual(t, included.Policy, []types.BuildPolicy{{Filename: "policy/inc.rego", Strict: true}})

	app := p.Services["app"].Build
	assert.Equal(t, app.Context, filepath.Join(root, "base", "ctx"))
	assert.DeepEqual(t, app.Policy, []types.BuildPolicy{
		{Filename: "policy/base.rego", Strict: true},
		{Reset: true, Strict: true},
		{Filename: "policy/base.rego", Strict: true},
	})
}
