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
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/compose-spec/compose-go/v2/types"
	"gotest.tools/v3/assert"
	is "gotest.tools/v3/assert/cmp"
)

func TestLoadIncludeExtendsCombined(t *testing.T) {
	_, err := LoadWithContext(t.Context(), types.ConfigDetails{
		WorkingDir: "testdata/combined",
		ConfigFiles: []types.ConfigFile{
			{
				Filename: "testdata/combined/compose.yaml",
			},
		},
	}, withProjectName("test-load-combined", true))
	assert.NilError(t, err)
}

func TestLoadWithMultipleInclude(t *testing.T) {
	// include same service twice should not trigger an error
	details := buildConfigDetails(`
name: 'test-multi-include'

include:
  - path: ./testdata/subdir/compose-test-extends-imported.yaml
    env_file: ./testdata/subdir/extra.env
  - path: ./testdata/compose-include.yaml

services:
  foo:
    image: busybox
    depends_on:
      - imported
`, map[string]string{"SOURCE": "override"})

	p, err := LoadWithContext(t.Context(), details, func(options *Options) {
		options.SkipNormalization = true
		options.ResolvePaths = true
	})
	assert.NilError(t, err)
	imported, err := p.GetService("imported")
	assert.NilError(t, err)
	assert.Equal(t, imported.ContainerName, "override")
}

func TestLoadWithDiamondInclude(t *testing.T) {
	// the same file reached through multiple include paths must merge
	// idempotently — re-merging identical definitions duplicated entries in
	// list-valued extension fields
	details := buildConfigDetails(`
name: 'test-diamond-include'

include:
  - path: ./testdata/include-diamond-left.yaml
  - path: ./testdata/include-diamond-right.yaml
`, nil)

	p, err := LoadWithContext(t.Context(), details, func(options *Options) {
		options.SkipNormalization = true
		options.ResolvePaths = true
	})
	assert.NilError(t, err)
	diamond, err := p.GetService("diamond")
	assert.NilError(t, err)
	xbake, ok := diamond.Build.Extensions["x-bake"].(map[string]any)
	assert.Assert(t, ok)
	cacheFrom, ok := xbake["cache-from"].([]any)
	assert.Assert(t, ok)
	assert.Equal(t, len(cacheFrom), 1)
}

func TestLoadWithMultipleIncludeConflict(t *testing.T) {
	// include 2 different services with same name should trigger an error
	details := buildConfigDetails(`
name: 'test-multi-include'

include:
  - path: ./testdata/subdir/compose-test-extends-imported.yaml
    env_file: ./testdata/subdir/extra.env
  - path: ./testdata/compose-include.yaml
    env_file: ./testdata/subdir/extra.env


services:
  bar:
    image: busybox
    environment: !override
      - ZOT=QIX
`, map[string]string{"SOURCE": "override"})
	p, err := LoadWithContext(t.Context(), details, func(options *Options) {
		options.SkipNormalization = true
		options.ResolvePaths = true
	})
	assert.NilError(t, err)
	assert.DeepEqual(t, p.Services["bar"], types.ServiceConfig{
		Name: "bar",
		ContainerSpec: types.ContainerSpec{
			Image: "busybox",
			Environment: types.MappingWithEquals{
				"ZOT": strPtr("QIX"),
			},
		},
	})
}

// A resource defined differently by two sibling includes is a conflict, not an
// override: it must be rejected regardless of include order rather than
// silently resolved in favor of the first include.
// https://github.com/compose-spec/compose-spec/blob/main/14-include.md
// https://github.com/docker/compose/issues/14644
func TestIncludeSiblingConflictIsRejectedRegardlessOfOrder(t *testing.T) {
	files := map[string]string{
		"a.yaml": "services:\n  a:\n    image: busybox\nsecrets:\n  token:\n    environment: TOKEN_A\n",
		"b.yaml": "services:\n  b:\n    image: busybox\nsecrets:\n  token:\n    environment: TOKEN_B\n",
	}
	for name, compose := range map[string]string{
		"a then b": "include:\n  - a.yaml\n  - b.yaml\n",
		"b then a": "include:\n  - b.yaml\n  - a.yaml\n",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := includeProject(t, compose, files)
			assert.ErrorContains(t, err, "secrets.token conflicts with imported resource")
		})
	}
}

// Identical definitions of a resource in sibling includes remain supported:
// reaching the same definition through several include paths is not a
// conflict.
// https://github.com/compose-spec/compose-spec/blob/main/14-include.md
// https://github.com/docker/compose/issues/14644
func TestIncludeSiblingIdenticalDefinitions(t *testing.T) {
	files := map[string]string{
		"a.yaml": "services:\n  a:\n    image: busybox\nsecrets:\n  token:\n    environment: TOKEN\n",
		"b.yaml": "services:\n  b:\n    image: busybox\nsecrets:\n  token:\n    environment: TOKEN\n",
	}
	p, err := includeProject(t, "include:\n  - a.yaml\n  - b.yaml\n", files)
	assert.NilError(t, err)
	assert.Equal(t, p.Secrets["token"].Environment, "TOKEN")
}

// Sibling includes defining different, non-conflicting attributes of the same
// resource still merge additively.
// https://github.com/compose-spec/compose-spec/blob/main/14-include.md
func TestIncludeSiblingCompatibleDefinitionsMerge(t *testing.T) {
	files := map[string]string{
		"a.yaml": "services:\n  app:\n    image: busybox\n",
		"b.yaml": "services:\n  app:\n    restart: always\n",
	}
	p, err := includeProject(t, "include:\n  - a.yaml\n  - b.yaml\n", files)
	assert.NilError(t, err)
	app, err := p.GetService("app")
	assert.NilError(t, err)
	assert.Equal(t, app.Image, "busybox")
	assert.Equal(t, app.Restart, "always")
}

// The parent Compose file still overrides a resource also defined by an
// included file, including a secret.
// https://github.com/compose-spec/compose-spec/blob/main/14-include.md
// https://github.com/docker/compose/issues/14644
func TestIncludeParentOverridesIncludedSecret(t *testing.T) {
	files := map[string]string{
		"a.yaml": "secrets:\n  token:\n    environment: TOKEN_INCLUDED\n",
	}
	p, err := includeProject(t, "include:\n  - a.yaml\nsecrets:\n  token:\n    environment: TOKEN_PARENT\n", files)
	assert.NilError(t, err)
	assert.Equal(t, p.Secrets["token"].Environment, "TOKEN_PARENT")
}

func TestIncludeRelative(t *testing.T) {
	wd, err := filepath.Abs(filepath.Join("testdata", "include"))
	assert.NilError(t, err)
	p, err := LoadWithContext(t.Context(), types.ConfigDetails{
		ConfigFiles: []types.ConfigFile{
			{
				Filename: filepath.Join("testdata", "include", "compose.yaml"),
			},
		},
		WorkingDir: wd,
	}, func(options *Options) {
		options.projectName = "test-include-relative"
		options.ResolvePaths = false
	})
	assert.NilError(t, err)
	included := p.Services["included"]
	assert.Equal(t, included.Build.Context, ".")
	assert.Equal(t, included.Volumes[0].Source, ".")
}

func TestLoadWithIncludeEnv(t *testing.T) {
	fileName := "compose.yml"
	tmpdir := t.TempDir()
	// file in root
	yaml := `
include:
  - path:
    - ./module/compose.yml
    env_file:
      - ./custom.env
services:
  a:
    image: alpine
    environment:
      - VAR_NAME`
	createFile(t, tmpdir, `VAR_NAME=value`, "custom.env")
	path := createFile(t, tmpdir, yaml, fileName)
	// file in /module
	yaml = `
services:
  b:
    image: alpine
    environment:
      - VAR_NAME
  c:
    image: alpine
    environment:
      - VAR_NAME`
	createFileSubDir(t, tmpdir, "module", yaml, fileName)

	p, err := LoadWithContext(t.Context(), types.ConfigDetails{
		WorkingDir: tmpdir,
		ConfigFiles: []types.ConfigFile{{
			Filename: path,
		}},
		Environment: nil,
	}, func(options *Options) {
		options.SkipNormalization = true
		options.ResolvePaths = true
		options.SetProjectName("project", true)
	})
	assert.NilError(t, err)
	a := p.Services["a"]
	// make sure VAR_NAME is only accessible in include context
	assert.Check(t, a.Environment["VAR_NAME"] == nil, "VAR_NAME should not be defined in environment")
	b := p.Services["b"]
	assert.Check(t, b.Environment["VAR_NAME"] != nil, "VAR_NAME is not defined in environment")
	assert.Equal(t, *b.Environment["VAR_NAME"], "value")
	c := p.Services["c"]
	assert.Check(t, c.Environment["VAR_NAME"] != nil, "VAR_NAME is not defined in environment")
	assert.Equal(t, *c.Environment["VAR_NAME"], "value")
}

func TestIncludeWithProjectDirectory(t *testing.T) {
	var envs map[string]string
	if runtime.GOOS == "windows" {
		envs = map[string]string{"COMPOSE_CONVERT_WINDOWS_PATHS": "1"}
	}
	p, err := LoadWithContext(t.Context(), types.ConfigDetails{
		WorkingDir:  "testdata/include",
		Environment: envs,
		ConfigFiles: []types.ConfigFile{
			{
				Filename: "testdata/include/project-directory.yaml",
			},
		},
	}, withProjectName("test-load-project-directory", true))
	assert.NilError(t, err)
	assert.Equal(t, filepath.ToSlash(p.Services["service"].Build.Context), "testdata/subdir")
	assert.Equal(t, filepath.ToSlash(p.Services["service"].Volumes[0].Source), "testdata/subdir/compose-test-extends-imported.yaml")
	assert.Equal(t, filepath.ToSlash(p.Services["service"].EnvFiles[0].Path), "testdata/subdir/extra.env")
}

func TestNestedIncludeAndExtends(t *testing.T) {
	fileName := "compose.yml"
	yaml := `
include:
  - project_directory: .
    path: dir/included.yaml
`
	tmpdir := t.TempDir()
	path := createFile(t, tmpdir, yaml, fileName)

	yaml = `
services:
  included:
    extends:
      file: dir/extended.yaml
      service: extended
`
	createFileSubDir(t, tmpdir, "dir", yaml, "included.yaml")

	yaml = `
services:
  extended:
    image: alpine
`
	createFile(t, filepath.Join(tmpdir, "dir"), yaml, "extended.yaml")
	p, err := LoadWithContext(t.Context(), types.ConfigDetails{
		WorkingDir: tmpdir,
		ConfigFiles: []types.ConfigFile{{
			Filename: path,
		}},
		Environment: nil,
	}, func(options *Options) {
		options.SkipNormalization = true
		options.ResolvePaths = true
		options.SetProjectName("project", true)
	})
	assert.NilError(t, err)
	assert.Equal(t, p.Services["included"].Image, "alpine")
}

func createFile(t *testing.T, rootDir, content, fileName string) string {
	path := filepath.Join(rootDir, fileName)
	assert.NilError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func createFileSubDir(t *testing.T, rootDir, subDir, content, fileName string) {
	subDirPath := filepath.Join(rootDir, subDir)
	assert.NilError(t, os.Mkdir(subDirPath, 0o700))
	path := filepath.Join(subDirPath, fileName)
	assert.NilError(t, os.WriteFile(path, []byte(content), 0o600))
}

// includeProject loads the compose file `content` written in a fresh
// directory, next to the extra files given by name, and returns the error
// instead of failing so callers can assert on it.
func includeProject(t *testing.T, content string, files map[string]string, opts ...func(*Options)) (*types.Project, error) {
	t.Helper()
	dir := t.TempDir()
	for name, c := range files {
		assert.NilError(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o700))
		createFile(t, dir, c, name)
	}
	path := createFile(t, dir, content, "compose.yaml")
	return LoadWithContext(t.Context(), types.ConfigDetails{
		WorkingDir:  dir,
		ConfigFiles: []types.ConfigFile{{Filename: path}},
	}, append([]func(*Options){func(options *Options) {
		options.SkipNormalization = true
		options.ResolvePaths = true
		options.SetProjectName("project", true)
	}}, opts...)...)
}

// `include` must be a list: anything else is rejected before any file is read.
// https://github.com/compose-spec/compose-spec/blob/main/14-include.md
func TestIncludeMustBeAList(t *testing.T) {
	_, err := includeProject(t, "include: other.yaml\n", nil)
	assert.ErrorContains(t, err, "`include` must be a list, got other.yaml")
}

// A section left empty in the including file (`services:` or `volumes:` with
// nothing below) declares nothing: the resources of the included file are added
// to it. Writing the section before filling it in is common, and it must not
// crash the loader.
// https://github.com/compose-spec/compose-spec/blob/main/14-include.md
func TestIncludeIntoEmptySection(t *testing.T) {
	included := map[string]string{"other.yaml": `
services:
  base:
    image: busybox
volumes:
  shared: {}
`}
	for _, section := range []string{"services", "volumes"} {
		for name, empty := range map[string]string{"no value": section + ":\n", "null": section + ": null\n"} {
			t.Run(section+" with "+name, func(t *testing.T) {
				p, err := includeProject(t, "include:\n  - other.yaml\n"+empty, included)
				assert.NilError(t, err)
				assert.Assert(t, is.Contains(p.Services, "base"))
				assert.Assert(t, is.Contains(p.Volumes, "shared"))
			})
		}
	}
}

// An included project is interpolated with the `.env` file found in its
// project directory, unless the include declares its own `env_file`. These
// variables stay private to the included project.
// https://github.com/compose-spec/compose-spec/blob/main/14-include.md#env_file
func TestIncludeDefaultEnvFile(t *testing.T) {
	p, err := includeProject(t, `
include:
  - path: ./module/compose.yaml
services:
  a:
    image: "${IMAGE:-outer}"
`, map[string]string{
		"module/compose.yaml": "services:\n  b:\n    image: \"${IMAGE:-inner}\"\n",
		"module/.env":         "IMAGE=from-dotenv\n",
	})
	assert.NilError(t, err)
	assert.Equal(t, p.Services["a"].Image, "outer")
	assert.Equal(t, p.Services["b"].Image, "from-dotenv")
}

// Declaring `env_file` on an include replaces the project directory's `.env`
// default, and `/dev/null` explicitly opts out of any env file.
// https://github.com/compose-spec/compose-spec/blob/main/14-include.md#env_file
func TestIncludeEnvFileDevNull(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("/dev/null is not an absolute path on windows")
	}
	p, err := includeProject(t, `
include:
  - path: ./module/compose.yaml
    env_file: /dev/null
`, map[string]string{
		"module/compose.yaml": "services:\n  b:\n    image: \"${IMAGE:-inner}\"\n",
		"module/.env":         "IMAGE=from-dotenv\n",
	})
	assert.NilError(t, err)
	assert.Equal(t, p.Services["b"].Image, "inner")
}

type failingLoader struct{}

func (failingLoader) Accept(p string) bool { return strings.HasPrefix(p, "fail:") }
func (failingLoader) Load(context.Context, string) (string, error) {
	return "", errors.New("cannot fetch resource")
}
func (failingLoader) Dir(string) string { return "" }

// Every way an include can be unusable is reported to the caller, unchanged:
// an env_file that is missing or is a directory, a failing resource loader, an
// included file that cannot be parsed, and two includes that define the same
// resource with incompatible content.
// https://github.com/compose-spec/compose-spec/blob/main/14-include.md
func TestIncludeErrors(t *testing.T) {
	tests := []struct {
		name    string
		compose string
		files   map[string]string
		opts    []func(*Options)
		err     string
	}{
		{
			name:    "relative env_file does not exist",
			compose: "include:\n  - path: ./module/compose.yaml\n    env_file: missing.env\n",
			files:   map[string]string{"module/compose.yaml": "services: {b: {image: x}}\n"},
			err:     "missing.env",
		},
		{
			name:    "absolute env_file does not exist",
			compose: "include:\n  - path: ./module/compose.yaml\n    env_file: '" + filepath.Join(t.TempDir(), "absent.env") + "'\n",
			files:   map[string]string{"module/compose.yaml": "services: {b: {image: x}}\n"},
			err:     "couldn't find env file",
		},
		{
			name:    "relative env_file is a directory",
			compose: "include:\n  - path: ./module/compose.yaml\n    env_file: module\n",
			files:   map[string]string{"module/compose.yaml": "services: {b: {image: x}}\n"},
			err:     "is not a file",
		},
		{
			name:    "resource loader failure",
			compose: "include:\n  - path: fail:module\n",
			opts:    []func(*Options){func(o *Options) { o.ResourceLoaders = []ResourceLoader{failingLoader{}} }},
			err:     "cannot fetch resource",
		},
		{
			name:    "included file cannot be parsed",
			compose: "include:\n  - path: ./module/compose.yaml\n",
			files:   map[string]string{"module/compose.yaml": "services: [\n"},
			err:     "failed to parse",
		},
		{
			name:    "included file is invalid",
			compose: "include:\n  - path: ./module/compose.yaml\n",
			files:   map[string]string{"module/compose.yaml": "services:\n  b:\n    unknown_attribute: true\n"},
			err:     "unknown_attribute",
		},
		{
			name:    "conflicting resources",
			compose: "include:\n  - ./one.yaml\n  - ./two.yaml\n",
			files: map[string]string{
				"one.yaml": "services:\n  b:\n    image: x\n    logging:\n      driver: json-file\n",
				"two.yaml": "services:\n  b:\n    image: x\n    logging: not-a-mapping\n",
			},
			opts: []func(*Options){func(o *Options) { o.SkipValidation = true }},
			err:  "services.b.logging: cannot merge logging",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := includeProject(t, tt.compose, tt.files, tt.opts...)
			assert.ErrorContains(t, err, tt.err)
		})
	}
}

// A resource loader that does not accept an include path leaves it to the
// next loaders: local paths are still resolved by the default local loader.
// https://github.com/compose-spec/compose-spec/blob/main/14-include.md#path
func TestIncludeSkipsLoadersNotAcceptingPath(t *testing.T) {
	p, err := includeProject(t, "include:\n  - ./module/compose.yaml\n",
		map[string]string{"module/compose.yaml": "services:\n  b:\n    image: x\n"},
		func(o *Options) { o.ResourceLoaders = []ResourceLoader{failingLoader{}} })
	assert.NilError(t, err)
	assert.Equal(t, p.Services["b"].Image, "x")
}

// remoteLoader stands for the remote resource loaders (git, OCI) of Docker
// Compose: it serves a local copy of a reference, and, like the git loader
// for a reference to a subdirectory, its Dir returns the root of its checkout
// rather than the directory of that copy.
type remoteLoader struct{ root string }

func (remoteLoader) Accept(p string) bool { return strings.HasPrefix(p, "remote:") }
func (l remoteLoader) Load(_ context.Context, p string) (string, error) {
	return filepath.Join(l.root, strings.TrimPrefix(p, "remote:"), "compose.yaml"), nil
}
func (l remoteLoader) Dir(string) string { return l.root }

// The relative paths of a file served by a remote resource loader, and of the
// files it includes, are resolved against the directory of its local copy,
// whatever the remote loader's Dir returns.
// https://github.com/compose-spec/compose-spec/blob/main/14-include.md#path
func TestIncludeRelativePathsOfARemoteFile(t *testing.T) {
	root := t.TempDir()
	assert.NilError(t, os.MkdirAll(filepath.Join(root, "module"), 0o700))
	createFile(t, root, "include:\n  - ./nested.yaml\nservices:\n  b:\n    image: x\n    build: ./app\n", "module/compose.yaml")
	createFile(t, root, "services:\n  c:\n    image: y\n    build: ./other\n", "module/nested.yaml")

	p, err := includeProject(t, "include:\n  - remote:module\n", nil,
		func(o *Options) { o.ResourceLoaders = []ResourceLoader{remoteLoader{root}} })
	assert.NilError(t, err)
	assert.Equal(t, p.Services["b"].Image, "x")
	assert.Equal(t, p.Services["c"].Image, "y")
	assert.Equal(t, p.Services["b"].Build.Context, filepath.Join(root, "module", "app"))
	assert.Equal(t, p.Services["c"].Build.Context, filepath.Join(root, "module", "other"))
}

// Nested includes must resolve contexts relative to each included file, even
// when the caller uses a relative working directory (docker/buildx#3099).
// https://github.com/compose-spec/compose-spec/blob/main/14-include.md
func TestNestedIncludeRelativeWorkingDirectory(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	createFileSubDir(t, dir, "b", "include:\n  - ../c/c.yml\n  - d/d.yml\nservices:\n  b:\n    build: .\n", "b.yml")
	createFileSubDir(t, dir, "c", "services:\n  c:\n    build: .\n", "c.yml")
	createFileSubDir(t, dir, filepath.Join("b", "d"), "services:\n  d:\n    build: .\n", "d.yml")
	for name, wd := range map[string]string{"empty": "", "dot": ".", "absolute": dir} {
		t.Run(name, func(t *testing.T) {
			p, err := LoadWithContext(t.Context(), types.ConfigDetails{
				WorkingDir: wd,
				ConfigFiles: []types.ConfigFile{{
					Filename: "a.yml",
					Content:  []byte("include:\n  - b/b.yml\nservices:\n  a:\n    build: .\n"),
				}},
			}, func(o *Options) { o.SetProjectName("test", true) })
			assert.NilError(t, err)
			assert.Equal(t, p.Services["c"].Build.Context, filepath.Join(wd, "c"))
			assert.Equal(t, p.Services["b"].Build.Context, filepath.Join(wd, "b"))
			assert.Equal(t, p.Services["d"].Build.Context, filepath.Join(wd, "b", "d"))
		})
	}
}

// The default build context of an included service is its own project
// directory, even when the caller skips default values: defaults must be set
// in the included file before its relative paths are resolved, or the context
// would end up resolved against the including project.
// https://github.com/compose-spec/compose-spec/blob/main/14-include.md#path
func TestIncludeDefaultBuildContextWithSkipDefaultValues(t *testing.T) {
	p, err := includeProject(t, "include:\n  - sub/compose.yaml\n", map[string]string{
		"sub/compose.yaml": "services:\n  app:\n    build:\n      dockerfile: Dockerfile\n",
	}, func(o *Options) { o.SkipDefaultValues = true })
	assert.NilError(t, err)
	assert.Equal(t, p.Services["app"].Build.Context, filepath.Join(p.WorkingDir, "sub"))
}

// The working directory a project is loaded with is transparent: relative or
// absolute, empty or not, the model refers to the same files. The paths of a
// relative working directory stay relative to it, and make the very same files
// as the absolute ones once joined with the directory of the process. Includes,
// nested ones, project_directory, extends across files and env files all take
// part, as each of them rebases the paths of a file on its own directory.
func TestWorkingDirectoryIsTransparent(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	writeTransparencyFixture(t, root)

	want := absolutePaths(map[string][]string{
		"a":  {"a.env", "e/b3", "e/ve", "e/ve3", "va"},
		"ap": {"abs"},
		"b":  {"b", "b/b.env", "b/vb"},
		"c":  {"c", "c/vc", "e/ve2"},
		"d":  {"b/d/d.env", "b/d/dd"},
		"p":  {"other", "other/p.env"},
		"x":  {"x"},
		"y":  {"x"},
	}, filepath.Join(root, "proj"))
	for name, wd := range map[string]string{"absolute": filepath.Join(root, "proj"), "relative": "proj", "dot slash": "./proj"} {
		t.Run(name, func(t *testing.T) {
			assert.DeepEqual(t, absolutePaths(modelPaths(t, root, wd), root), want)
		})
	}
	t.Run("empty, from the project directory", func(t *testing.T) {
		t.Chdir(filepath.Join(root, "proj"))
		assert.DeepEqual(t, absolutePaths(modelPaths(t, root, ""), filepath.Join(root, "proj")), want)
	})
}

func writeTransparencyFixture(t *testing.T, root string) {
	t.Helper()
	writeTree(t, root, fileTree{
		"proj/a.yml": "include:\n  - b/b.yml\n  - path: [x/x.yml, x/y.yml]\n  - path: pd/p.yml\n    project_directory: other\n" +
			"  - path: ap/ap.yml\n    project_directory: " + filepath.Join(root, "proj", "abs") + "\n" +
			"services:\n  a:\n    env_file: [a.env]\n    volumes: [./va:/va]\n    extends:\n      file: e/e.yml\n      service: e\n",
		"proj/a.env":       "A=1\n",
		"proj/b/b.yml":     "include:\n  - ../c/c.yml\n  - d/d.yml\nservices:\n  b:\n    build: .\n    env_file: [b.env]\n    volumes: [./vb:/vb]\n",
		"proj/b/b.env":     "B=1\n",
		"proj/c/c.yml":     "services:\n  c:\n    build: .\n    volumes: [./vc:/vc]\n    extends:\n      file: ../e/e2.yml\n      service: e2\n",
		"proj/b/d/d.yml":   "services:\n  d:\n    build: ./dd\n    env_file: [d.env]\n",
		"proj/b/d/d.env":   "D=1\n",
		"proj/e/e.yml":     "services:\n  e:\n    image: x\n    volumes: [./ve:/ve]\n    extends:\n      file: e3.yml\n      service: e3\n",
		"proj/e/e3.yml":    "services:\n  e3:\n    volumes: [./ve3:/ve3]\n    build: ./b3\n",
		"proj/e/e2.yml":    "services:\n  e2:\n    image: y\n    volumes: [./ve2:/ve2]\n",
		"proj/x/x.yml":     "services:\n  x:\n    build: .\n",
		"proj/x/y.yml":     "services:\n  y:\n    build: .\n",
		"proj/pd/p.yml":    "services:\n  p:\n    build: .\n    env_file: [p.env]\n",
		"proj/other/p.env": "P=1\n",
		"proj/ap/ap.yml":   "services:\n  ap:\n    build: .\n",
	})
}

// modelPaths loads proj/a.yml with the working directory wd, and returns the
// paths its services refer to, by service
func modelPaths(t *testing.T, root, wd string) map[string][]string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(root, "proj", "a.yml"))
	assert.NilError(t, err)
	p, err := LoadWithContext(t.Context(), types.ConfigDetails{
		WorkingDir:  wd,
		ConfigFiles: []types.ConfigFile{{Filename: "a.yml", Content: content}},
	}, func(o *Options) { o.SetProjectName("test", true) })
	assert.NilError(t, err, "working directory %q", wd)
	got := map[string][]string{}
	for name, s := range p.Services {
		if s.Build != nil {
			got[name] = append(got[name], s.Build.Context)
		}
		for _, v := range s.Volumes {
			got[name] = append(got[name], v.Source)
		}
		for _, e := range s.EnvFiles {
			got[name] = append(got[name], e.Path)
		}
		slices.Sort(got[name])
	}
	return got
}

// absolutePaths joins the relative paths with dir, the directory of the
// process the relative paths are relative to
func absolutePaths(m map[string][]string, dir string) map[string][]string {
	for _, ps := range m {
		for i, p := range ps {
			if !filepath.IsAbs(p) {
				ps[i] = filepath.Join(dir, p)
			}
		}
	}
	return m
}

// dirRecorder is a remoteLoader keeping the arguments Dir is called with
type dirRecorder struct {
	remoteLoader
	dirs *[]string
}

func (l dirRecorder) Dir(p string) string {
	*l.dirs = append(*l.dirs, p)
	return l.remoteLoader.Dir(p)
}

// Dir is given the reference the loader was given to load, as ResourceLoader
// documents, not the local file it returned
func TestIncludeAsksDirForTheReference(t *testing.T) {
	root := t.TempDir()
	assert.NilError(t, os.MkdirAll(filepath.Join(root, "module"), 0o700))
	createFile(t, root, "services:\n  b:\n    image: x\n", "module/compose.yaml")

	var dirs []string
	_, err := includeProject(t, "include:\n  - remote:module\n", nil,
		func(o *Options) { o.ResourceLoaders = []ResourceLoader{dirRecorder{remoteLoader{root}, &dirs}} })
	assert.NilError(t, err)
	assert.DeepEqual(t, dirs, []string{"remote:module"})
}
