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

// BenchmarkPathMatches measures the comparison of a path with a pattern, which
// the loader runs for every node of a model against every pattern of a table:
// a match, a pattern of another length and a pattern of the same length that
// differs by its last part.
func BenchmarkPathMatches(b *testing.B) {
	p := Path("services.web.deploy.resources.limits.cpus")
	for _, tc := range []struct {
		name    string
		pattern Path
	}{
		{"match", "services.*.deploy.resources.limits.cpus"},
		{"length-differs", "services.*.ports"},
		{"same-length-mismatch", "services.*.deploy.resources.limits.pids"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				p.Matches(tc.pattern)
			}
		})
	}
}
