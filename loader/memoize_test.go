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
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/compose-spec/compose-go/v2/types"
	"gotest.tools/v3/assert"
)

// writeDiamondInclude writes a doubling include graph of the given depth in dir:
// level<i>.yaml includes level<i+1>.yaml twice, the last level only defines a
// service. Without include memoization the leaf is expanded 2^depth times.
func writeDiamondInclude(t testing.TB, dir string, depth int) {
	t.Helper()
	for i := 0; i < depth; i++ {
		content := fmt.Sprintf(`
include:
  - path: level%[1]d.yaml
  - path: level%[1]d.yaml
services:
  svc%[2]d:
    image: busybox
`, i+1, i)
		assert.NilError(t, os.WriteFile(filepath.Join(dir, fmt.Sprintf("level%d.yaml", i)), []byte(content), 0o600))
	}
	leaf := `
services:
  leaf:
    image: busybox
`
	assert.NilError(t, os.WriteFile(filepath.Join(dir, fmt.Sprintf("level%d.yaml", depth)), []byte(leaf), 0o600))
}

// TestIncludeDiamondDedup guards the include memoization: a depth-24 doubling
// include graph would require 2^24 leaf expansions without it and cannot
// complete within the timeout.
func TestIncludeDiamondDedup(t *testing.T) {
	dir := t.TempDir()
	writeDiamondInclude(t, dir, 24)

	type result struct {
		p   *types.Project
		err error
	}
	// The loader does not observe ctx.Done() today, so the timeout is consumed
	// by the select below, not by LoadWithContext.
	timer := time.NewTimer(20 * time.Second)
	defer timer.Stop()

	done := make(chan result, 1)
	fileEvents := 0
	go func() {
		p, err := LoadWithContext(t.Context(), types.ConfigDetails{
			WorkingDir:  dir,
			ConfigFiles: []types.ConfigFile{{Filename: filepath.Join(dir, "level0.yaml")}},
		}, func(options *Options) {
			options.SetProjectName("diamond", true)
			options.SkipConsistencyCheck = true
			// Compose always registers a listener; make sure memoization stays
			// effective with one registered.
			options.Listeners = []Listener{func(event string, _ map[string]any) {
				if event == EventFile {
					fileEvents++
				}
			}}
		})
		done <- result{p, err}
	}()

	select {
	case r := <-done:
		assert.NilError(t, r.err)
		_, err := r.p.GetService("leaf")
		assert.NilError(t, err)
		_, err = r.p.GetService("svc23")
		assert.NilError(t, err)
		// both include entries of each level are reported, but a cached include
		// does not report its subtree again
		assert.Equal(t, fileEvents, 2*24)
	case <-timer.C:
		t.Fatal("diamond include did not complete within 20s — include memoization likely not working")
	}
}

// TestIncludeListenerTopLevelOnly pins the Listener contract: include/extends
// events are only emitted for declarations in the config files passed to the
// loader, not for ones inside included files.
func TestIncludeListenerTopLevelOnly(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"compose.yaml": `
name: top-level-listener
include:
  - path: child-a.yaml
  - path: child-b.yaml
services:
  app:
    image: app
    extends: base
  base:
    image: busybox
`,
		"child-a.yaml": `
include:
  - path: shared.yaml
services:
  child-a-svc:
    image: busybox
    extends: child-a-base
  child-a-base:
    image: alpine
`,
		"child-b.yaml": `
include:
  - path: shared.yaml
services:
  child-b-svc:
    image: busybox
`,
		"shared.yaml": `
services:
  shared:
    image: shared
`,
	}
	for name, content := range files {
		assert.NilError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	}

	includeCount, extendsCount := 0, 0
	p, err := LoadWithContext(t.Context(), types.ConfigDetails{
		WorkingDir:  dir,
		ConfigFiles: []types.ConfigFile{{Filename: filepath.Join(dir, "compose.yaml")}},
	}, func(options *Options) {
		options.SkipConsistencyCheck = true
		options.Listeners = []Listener{
			func(event string, _ map[string]any) {
				switch event {
				case "include":
					includeCount++
				case "extends":
					extendsCount++
				}
			},
		}
	})
	assert.NilError(t, err)

	for _, name := range []string{"app", "base", "child-a-svc", "child-a-base", "child-b-svc", "shared"} {
		_, err := p.GetService(name)
		assert.NilError(t, err)
	}
	// only the two include declarations of compose.yaml, not the nested ones
	assert.Equal(t, includeCount, 2)
	// only app's extends, not child-a-svc's
	assert.Equal(t, extendsCount, 1)
}

// TestListenerReportsFilesAtAnyDepth checks that a file event is emitted for
// every file referenced through include or extends.file and for the env files
// of an include, at any depth, while include/extends events stay limited to
// the config files passed to the loader.
func TestListenerReportsFilesAtAnyDepth(t *testing.T) {
	dir := t.TempDir()
	remoteRoot := t.TempDir()
	files := map[string]string{
		"compose.yaml": `
name: file-events
include:
  - path: child/compose.yaml
  - path: [override/a.yaml, override/b.yaml]
    env_file: override.env
services:
  app:
    extends:
      file: ext/base.yaml
      service: base
`,
		"ext/base.yaml": `
services:
  base:
    extends:
      file: common.yaml
      service: common
`,
		"ext/common.yaml": `
services:
  common:
    image: busybox
`,
		"override/a.yaml": `
services:
  override:
    image: a
`,
		"override/b.yaml": `
services:
  override:
    image: b
`,
		"child/compose.yaml": `
include:
  - path: grand/compose.yaml
  - path: remote:module
services:
  child:
    extends: child-base
  child-base:
    extends:
      file: base.yaml
      service: base
`,
		"child/base.yaml": `
services:
  base:
    image: alpine
`,
		"child/grand/compose.yaml": `
services:
  grand:
    image: busybox
`,
		"override.env":     "OVERRIDE=1\n",
		"child/.env":       "CHILD=1\n",
		"child/grand/.env": "GRAND=1\n",
	}
	for name, content := range files {
		assert.NilError(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o700))
		assert.NilError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	}
	remoteFiles := map[string]string{
		"module/compose.yaml": `
include:
  - path: nested.yaml
services:
  remote:
    image: busybox
`,
		"module/nested.yaml": `
services:
  remote-nested:
    image: busybox
`,
	}
	for name, content := range remoteFiles {
		assert.NilError(t, os.MkdirAll(filepath.Dir(filepath.Join(remoteRoot, name)), 0o700))
		assert.NilError(t, os.WriteFile(filepath.Join(remoteRoot, name), []byte(content), 0o600))
	}

	var reported []string
	includeCount, extendsCount := 0, 0
	p, err := LoadWithContext(t.Context(), types.ConfigDetails{
		WorkingDir:  dir,
		ConfigFiles: []types.ConfigFile{{Filename: filepath.Join(dir, "compose.yaml")}},
	}, func(options *Options) {
		options.SkipConsistencyCheck = true
		options.ResourceLoaders = []ResourceLoader{remoteLoader{remoteRoot}}
		options.Listeners = []Listener{
			func(event string, metadata map[string]any) {
				switch event {
				case "include":
					includeCount++
				case "extends":
					extendsCount++
				case EventFile:
					reported = append(reported, fmt.Sprintf("%s %s", metadata["source"], metadata["path"]))
				}
			},
		}
	})
	assert.NilError(t, err)

	for _, name := range []string{"app", "override", "child", "grand", "remote", "remote-nested"} {
		_, err := p.GetService(name)
		assert.NilError(t, err)
	}
	// the files of the remote include are reported with the path of their
	// local copy, the same-file extends of child is not reported, and
	// child/base.yaml is reported once although child extends child-base.
	// The env files of the include entries are reported, declared or implicit.
	expected := []string{
		"env_file " + filepath.Join(dir, "override.env"),
		"env_file " + filepath.Join(dir, "child", ".env"),
		"env_file " + filepath.Join(dir, "child", "grand", ".env"),
		"include " + filepath.Join(dir, "child", "compose.yaml"),
		"include " + filepath.Join(dir, "override", "a.yaml"),
		"include " + filepath.Join(dir, "override", "b.yaml"),
		"include " + filepath.Join(dir, "child", "grand", "compose.yaml"),
		"include " + filepath.Join(remoteRoot, "module", "compose.yaml"),
		"include " + filepath.Join(remoteRoot, "module", "nested.yaml"),
		"extends " + filepath.Join(dir, "ext", "base.yaml"),
		"extends " + filepath.Join(dir, "ext", "common.yaml"),
		"extends " + filepath.Join(dir, "child", "base.yaml"),
	}
	slices.Sort(expected)
	slices.Sort(reported)
	assert.DeepEqual(t, reported, expected)
	// only the declarations of compose.yaml
	assert.Equal(t, includeCount, 2)
	assert.Equal(t, extendsCount, 1)
}

// TestIncludeSameFileDistinctEnv guards the include cache key: the same file
// included twice with different env_file values must not share a memoized
// model. Distinct label keys are derived from the environment so both
// expansions stay observable after the conflict merge.
func TestIncludeSameFileDistinctEnv(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"compose.yaml": `
name: include-env-isolation
include:
  - path: shared.yaml
    env_file: a.env
  - path: shared.yaml
    env_file: b.env
`,
		"shared.yaml": `
services:
  shared:
    image: busybox
    labels:
      - tag-${TAG:-def}=1
`,
		"a.env": "TAG=a\n",
		"b.env": "TAG=b\n",
	}
	for name, content := range files {
		assert.NilError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	}

	p, err := LoadWithContext(t.Context(), types.ConfigDetails{
		WorkingDir:  dir,
		ConfigFiles: []types.ConfigFile{{Filename: filepath.Join(dir, "compose.yaml")}},
	}, func(options *Options) {
		options.SkipConsistencyCheck = true
	})
	assert.NilError(t, err)

	shared, err := p.GetService("shared")
	assert.NilError(t, err)
	assert.Equal(t, shared.Labels["tag-a"], "1")
	assert.Equal(t, shared.Labels["tag-b"], "1")
}

// TestExtendsFileNameCollision guards the extends.file cache against sharing a
// mutable services map: resolving service web (same name as its base in
// base.yaml) writes the merged result back into the base services map, which
// must not leak into the other services extending the same base.
func TestExtendsFileNameCollision(t *testing.T) {
	dir := t.TempDir()
	base := `
services:
  web:
    image: base
`
	assert.NilError(t, os.WriteFile(filepath.Join(dir, "base.yaml"), []byte(base), 0o600))

	root := `
name: extends-collision
services:
  web:
    extends:
      file: base.yaml
      service: web
    environment:
      - POLLUTED=1
`
	var extraServices strings.Builder
	for i := 2; i <= 5; i++ {
		fmt.Fprintf(&extraServices, `
  web%d:
    extends:
      file: base.yaml
      service: web
`, i)
	}
	root += extraServices.String()
	assert.NilError(t, os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte(root), 0o600))

	p, err := LoadWithContext(t.Context(), types.ConfigDetails{
		WorkingDir:  dir,
		ConfigFiles: []types.ConfigFile{{Filename: filepath.Join(dir, "compose.yaml")}},
	}, func(options *Options) {
		options.SkipConsistencyCheck = true
	})
	assert.NilError(t, err)

	web, err := p.GetService("web")
	assert.NilError(t, err)
	assert.Check(t, web.Environment["POLLUTED"] != nil)
	for i := 2; i <= 5; i++ {
		svc, err := p.GetService(fmt.Sprintf("web%d", i))
		assert.NilError(t, err)
		assert.Equal(t, svc.Image, "base")
		_, polluted := svc.Environment["POLLUTED"]
		assert.Check(t, !polluted, "web%d inherited environment from the extending service web", i)
	}
}

// TestExtendsCacheServesIsolatedCopies deterministically checks that a cache
// hit returns a services map that is not aliased to the stored entry.
func TestExtendsCacheServesIsolatedCopies(t *testing.T) {
	dir := t.TempDir()
	base := `
services:
  base:
    image: busybox
`
	assert.NilError(t, os.WriteFile(filepath.Join(dir, "base.yaml"), []byte(base), 0o600))

	ctx := withExtendsCache(t.Context())
	opts := &Options{
		SkipInterpolation: true,
		ResourceLoaders:   []ResourceLoader{newLocalResourceLoader(dir)},
	}
	first, _, err := getExtendsBaseFromFile(ctx, "services", "svc", "base", "compose.yaml", "base.yaml", opts, &cycleTracker{})
	assert.NilError(t, err)
	second, _, err := getExtendsBaseFromFile(ctx, "services", "svc", "base", "compose.yaml", "base.yaml", opts, &cycleTracker{})
	assert.NilError(t, err)
	assert.DeepEqual(t, first, second)

	// simulate the write-back done by applyServiceExtends on the first copy
	first["base"].(map[string]any)["image"] = "mutated"
	assert.Equal(t, second["base"].(map[string]any)["image"], "busybox")

	third, _, err := getExtendsBaseFromFile(ctx, "services", "svc", "base", "compose.yaml", "base.yaml", opts, &cycleTracker{})
	assert.NilError(t, err)
	assert.Equal(t, third["base"].(map[string]any)["image"], "busybox")
}

func BenchmarkIncludeDiamond(b *testing.B) {
	dir := b.TempDir()
	writeDiamondInclude(b, dir, 16)
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		_, err := LoadWithContext(b.Context(), types.ConfigDetails{
			WorkingDir:  dir,
			ConfigFiles: []types.ConfigFile{{Filename: filepath.Join(dir, "level0.yaml")}},
		}, func(options *Options) {
			options.SetProjectName("diamond", true)
			options.SkipConsistencyCheck = true
		})
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkExtendsFile loads n services, each extending its own service of a
// file declaring n services: the time per service must not grow with n.
func BenchmarkExtendsFile(b *testing.B) {
	for _, n := range []int{50, 100, 200} {
		b.Run(fmt.Sprintf("n=%d", n), func(b *testing.B) {
			dir := b.TempDir()
			var base strings.Builder
			base.WriteString("services:")
			for i := 0; i < n; i++ {
				fmt.Fprintf(&base, `
  base%[1]d:
    image: busybox
    command: ["run", "--port", "8080"]
    environment:
      - FOO=bar
      - INDEX=%[1]d
    labels:
      com.example.index: "%[1]d"
    ports:
      - "%[2]d:8080"
    volumes:
      - ./data%[1]d:/data
    healthcheck:
      test: ["CMD", "true"]
      interval: 30s
`, i, 10000+i)
			}
			if err := os.WriteFile(filepath.Join(dir, "base.yaml"), []byte(base.String()), 0o600); err != nil {
				b.Fatal(err)
			}
			root := "name: extends-bench\nservices:"
			var extraServices strings.Builder
			for i := 0; i < n; i++ {
				fmt.Fprintf(&extraServices, `
  svc%[1]d:
    extends:
      file: base.yaml
      service: base%[1]d
    environment:
      - EXTRA=%[1]d
`, i)
			}
			root += extraServices.String()
			if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte(root), 0o600); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for k := 0; k < b.N; k++ {
				_, err := LoadWithContext(b.Context(), types.ConfigDetails{
					WorkingDir:  dir,
					ConfigFiles: []types.ConfigFile{{Filename: filepath.Join(dir, "compose.yaml")}},
				}, func(options *Options) {
					options.SkipConsistencyCheck = true
				})
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
