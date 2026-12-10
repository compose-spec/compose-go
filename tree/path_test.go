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

import (
	"testing"

	"gotest.tools/v3/assert"
	is "gotest.tools/v3/assert/cmp"
)

func TestPathMatches(t *testing.T) {
	testcases := []struct {
		doc      string
		path     Path
		pattern  Path
		expected bool
	}{
		{
			doc:     "pattern too short",
			path:    NewPath("one", "two", "three"),
			pattern: NewPath("one", "two"),
		},
		{
			doc:     "pattern too long",
			path:    NewPath("one", "two"),
			pattern: NewPath("one", "two", "three"),
		},
		{
			doc:     "pattern mismatch",
			path:    NewPath("one", "three", "two"),
			pattern: NewPath("one", "two", "three"),
		},
		{
			doc:     "pattern mismatch with match-all part",
			path:    NewPath("one", "three", "two"),
			pattern: NewPath(PathMatchAll, "two", "three"),
		},
		{
			doc:      "pattern match with match-all part",
			path:     NewPath("one", "two", "three"),
			pattern:  NewPath("one", "*", "three"),
			expected: true,
		},
		{
			doc:      "pattern match",
			path:     NewPath("one", "two", "three"),
			pattern:  NewPath("one", "two", "three"),
			expected: true,
		},
		{
			doc:      "empty path matches empty pattern",
			expected: true,
		},
		{
			doc:      "empty path matches match-all part",
			pattern:  PathMatchAll,
			expected: true,
		},
		{
			doc:     "empty path does not match a part",
			pattern: "one",
		},
		{
			doc:      "empty part matches match-all part",
			path:     "one.",
			pattern:  "one.*",
			expected: true,
		},
		{
			doc:     "trailing separator is a part of its own",
			path:    "one.",
			pattern: "one",
		},
		{
			doc:     "match-all part matches a single part",
			path:    NewPath("one", "two"),
			pattern: PathMatchAll,
		},
		{
			doc:     "match-all in the path is a plain key",
			path:    NewPath("one", PathMatchAll),
			pattern: NewPath("one", "two"),
		},
		{
			doc:      "escaped separator of a key does not split the part",
			path:     NewPath("one").Next("a.b"),
			pattern:  NewPath("one", PathMatchAll),
			expected: true,
		},
	}
	for _, testcase := range testcases {
		t.Run(testcase.doc, func(t *testing.T) {
			assert.Check(t, is.Equal(testcase.expected, testcase.path.Matches(testcase.pattern)))
		})
	}
}

// Matches must tell what comparing the parts of the path and of the pattern
// one by one tells, whatever the shape of either: a path matches a pattern
// when both have the same number of parts and each part of the pattern is
// either the match-all token or equal to the part of the path.
func TestPathMatchesPartByPart(t *testing.T) {
	parts := []string{"", "a", "b", PathMatchAll}
	var all []Path
	all = append(all, "")
	for _, first := range parts {
		all = append(all, Path(first))
		for _, second := range parts {
			all = append(all, Path(first+"."+second))
			for _, third := range parts {
				all = append(all, Path(first+"."+second+"."+third))
			}
		}
	}

	byParts := func(p, pattern Path) bool {
		patternParts, pathParts := pattern.Parts(), p.Parts()
		if len(patternParts) != len(pathParts) {
			return false
		}
		for i, part := range pathParts {
			if patternParts[i] != PathMatchAll && patternParts[i] != part {
				return false
			}
		}
		return true
	}

	for _, p := range all {
		for _, pattern := range all {
			assert.Check(t, is.Equal(byParts(p, pattern), p.Matches(pattern)), "path %q, pattern %q", p, pattern)
		}
	}
}
