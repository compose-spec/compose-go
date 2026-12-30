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

package tree

import "testing"

// matchesBySplit is the reference definition of Path.Matches: both paths are
// split into segments, and must have the same depth with every pattern segment
// either PathMatchAll or equal to the path one.
func matchesBySplit(p, pattern Path) bool {
	patternParts := pattern.Parts()
	parts := p.Parts()
	if len(patternParts) != len(parts) {
		return false
	}
	for index, part := range parts {
		switch patternParts[index] {
		case PathMatchAll, part:
			continue
		default:
			return false
		}
	}
	return true
}

var pathMatchesSeeds = []struct{ path, pattern Path }{
	{"", ""},
	{"", "*"},
	{"a", ""},
	{"", "a"},
	{"a", "a"},
	{"a", "*"},
	{"a", "b"},
	{"a.", "a."},
	{"a.", "a"},
	{"a", "a."},
	{"a.", "*."},
	{".a", "*.a"},
	{"a..b", "a.*.b"},
	{"a..b", "a.b"},
	{"a.b", "a..b"},
	{"services.web.ports.[]", "services.*.ports.[]"},
	{"services.web.ports.[]", "services.*.ports.*"},
	{"services.web.ports.[]", "services.*.ports"},
	{"services.web", "services.*.ports.[]"},
	{"services.web.environment.DEBUG", "services.*.environment.*"},
	{"services.web.environment.DEBUG", "*"},
	{"x.*", "x.y"},
	{"x.*", "x.*"},
	// Next escapes the dot: "a.b" stays a single segment
	{NewPath("services", "web").Next("a.b"), "services.web.*"},
	{NewPath("services", "web").Next("a.b"), "services.web.a.b"},
}

// Path.Matches is the segment-wise comparison of the split paths, for any
// input: the allocation-free walk must never diverge from the definition.
func FuzzPathMatches(f *testing.F) {
	for _, seed := range pathMatchesSeeds {
		f.Add(string(seed.path), string(seed.pattern))
	}
	f.Fuzz(func(t *testing.T, path, pattern string) {
		if got, want := Path(path).Matches(Path(pattern)), matchesBySplit(Path(path), Path(pattern)); got != want {
			t.Errorf("Path(%q).Matches(%q) = %v, want %v", path, pattern, got, want)
		}
	})
}
