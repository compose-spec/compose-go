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

package loader

import (
	"errors"
	"testing"

	"github.com/compose-spec/compose-go/v2/types"
	"go.yaml.in/yaml/v4"
	"gotest.tools/v3/assert"
)

func Test_LoadWithReset(t *testing.T) {
	p, err := LoadWithContext(t.Context(), types.ConfigDetails{
		ConfigFiles: []types.ConfigFile{
			{
				Filename: "base.yml",
				Content: []byte(`
 name: test
 services:
   foo:
     build:
       context: .
       dockerfile: foo.Dockerfile
     environment:
       FOO: BAR`),
			},
			{
				Filename: "override.yml",
				Content: []byte(`
 services:
   foo:
     image: foo
     build: !reset  
     environment:
       FOO: !reset
`),
			},
		},
	}, func(options *Options) {
		options.SkipNormalization = true
	})
	assert.NilError(t, err)
	assert.DeepEqual(t, p.Services["foo"], types.ServiceConfig{
		Name: "foo",
		ContainerSpec: types.ContainerSpec{
			Image:       "foo",
			Environment: types.MappingWithEquals{},
		},
	})
}

// Test_LoadWithResetOnKeysNormalizedToSequence is the regression test for
// docker/compose#11816: when two files contribute the same mapping field
// (environment, labels, …), merging normalizes it into a "KEY=VALUE" sequence,
// and a later `!reset` on one of its keys used to be silently ignored.
func Test_LoadWithResetOnKeysNormalizedToSequence(t *testing.T) {
	p, err := LoadWithContext(t.Context(), types.ConfigDetails{
		ConfigFiles: []types.ConfigFile{
			{
				Filename: "base.yml",
				Content: []byte(`
 name: test
 services:
   foo:
     image: foo
     environment:
       FOO: BAR
       KEEP: ME
     labels:
       com.example.foo: bar
`),
			},
			{
				Filename: "extra.yml",
				Content: []byte(`
 services:
   foo:
     environment:
       - ANOTHER=BAR
       - PASSTHROUGH
     labels:
       com.example.extra: bar
`),
			},
			{
				Filename: "override.yml",
				Content: []byte(`
 services:
   foo:
     environment:
       FOO: !reset
       ANOTHER: !reset
       PASSTHROUGH: !reset
     labels:
       com.example.foo: !reset
`),
			},
		},
	}, func(options *Options) {
		options.SkipNormalization = true
	})
	assert.NilError(t, err)
	me := "ME"
	assert.DeepEqual(t, p.Services["foo"].Environment, types.MappingWithEquals{"KEEP": &me})
	assert.DeepEqual(t, p.Services["foo"].Labels, types.Labels{"com.example.extra": "bar"})
}

// Test_DuplicateReset verifies that duplicate mapping keys are reported with a
// single line prefix pointing at the duplicate key rather than a double line
// prefix from the document root.
func Test_DuplicateReset(t *testing.T) {
	_, err := LoadWithContext(t.Context(), types.ConfigDetails{
		ConfigFiles: []types.ConfigFile{
			{
				Filename: "duplicate.yml",
				Content: []byte(`
 name: test
 services:
   foo:
     command: hello
     command: !reset hello world
`),
			},
		},
	}, func(options *Options) {
		options.SkipNormalization = true
	})
	assert.Error(t, err, `failed to parse duplicate.yml: yaml: construct errors: line 6: mapping key "command" already defined at line 5`)
	var loadErr *yaml.LoadError
	assert.Assert(t, errors.As(err, &loadErr))
	assert.Equal(t, loadErr.Stage, yaml.ConstructorStage)
	assert.Equal(t, loadErr.Mark.Line, 6)
	assert.Equal(t, loadErr.Mark.Column, 6)
}
