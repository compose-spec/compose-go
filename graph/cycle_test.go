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

package graph

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/compose-spec/compose-go/v2/utils"
	"gotest.tools/v3/assert"
)

// layeredProject builds `layers` layers of `width` services, each service
// depending on every service of the next layer: the dependency DAG has
// width^layers distinct paths while holding only width*layers services.
func layeredProject(layers, width int) *types.Project {
	services := types.Services{}
	name := func(l, s int) string { return fmt.Sprintf("l%02ds%d", l, s) }
	for l := range layers {
		for s := range width {
			depends := types.DependsOnConfig{}
			if l+1 < layers {
				for d := range width {
					depends[name(l+1, d)] = types.ServiceDependency{Required: true}
				}
			}
			services[name(l, s)] = types.ServiceConfig{
				Name:         name(l, s),
				WorkloadSpec: types.WorkloadSpec{DependsOn: depends},
			}
		}
	}
	return &types.Project{Services: services}
}

// Dependency cycle detection must visit every service once, not every path of
// the dependency graph: a dense layered DAG of 56 services (4^14 paths) must be
// checked instantly, and a back-edge in it must still be reported with the
// first cycle in service-name order.
func TestCheckCycleLayeredGraph(t *testing.T) {
	const layers, width = 14, 4

	run := func(t *testing.T, project *types.Project) error {
		t.Helper()
		result := make(chan error, 1)
		go func() { result <- CheckCycle(project) }()
		select {
		case err := <-result:
			return err
		case <-time.After(10 * time.Second):
			t.Fatal("cycle detection did not complete: its cost grows with the number of paths, not services")
			return nil
		}
	}

	t.Run("acyclic", func(t *testing.T) {
		assert.NilError(t, run(t, layeredProject(layers, width)))
	})

	t.Run("back edge", func(t *testing.T) {
		project := layeredProject(layers, width)
		last := project.Services["l13s3"]
		last.DependsOn = types.DependsOnConfig{"l00s0": {Required: true}}
		project.Services["l13s3"] = last

		path := make([]string, 0, layers+1)
		for l := range layers - 1 {
			path = append(path, fmt.Sprintf("l%02ds0", l))
		}
		path = append(path, "l13s3", "l00s0")
		// the cycle goes through the last layer, from its first service in name order
		// to the service that has the back edge
		err := run(t, project)
		assert.Error(t, err, "dependency cycle detected: "+strings.Join(path, " -> "))
	})
}

// checkCycleReference is the cycle detection as it was before each service was
// explored only once. It is exponential on dense graphs, and kept here as the
// reference the current implementation must agree with on small ones.
func checkCycleReference[T any](g *graph[T]) error {
	names := utils.MapKeys(g.vertices)
	for _, name := range names {
		err := searchCycleReference([]string{name}, g.vertices[name])
		if err != nil {
			return err
		}
	}
	return nil
}

func searchCycleReference[T any](path []string, v *vertex[T]) error {
	names := utils.MapKeys(v.children)
	for _, name := range names {
		if i := slices.Index(path, name); i >= 0 {
			return fmt.Errorf("dependency cycle detected: %s -> %s", strings.Join(path[i:], " -> "), name)
		}
		ch := v.children[name]
		err := searchCycleReference(append(path, name), ch)
		if err != nil {
			return err
		}
	}
	return nil
}

// randomGraph builds a graph of 1 to 10 services from the seed. The service
// names are shuffled, so that name order is not creation order.
func randomGraph(seed uint64, acyclic bool, probability float64) *graph[types.ServiceConfig] {
	rnd := rand.New(rand.NewPCG(seed, 0))
	n := 1 + rnd.IntN(10)
	order := rnd.Perm(n)
	name := func(i int) string { return fmt.Sprintf("s%02d", order[i]) }

	g := &graph[types.ServiceConfig]{vertices: map[string]*vertex[types.ServiceConfig]{}}
	for i := range n {
		g.addVertex(name(i), types.ServiceConfig{})
	}
	for src := range n {
		for dest := range n {
			if acyclic && order[src] >= order[dest] {
				continue
			}
			if rnd.Float64() < probability {
				g.addEdge(name(src), name(dest))
			}
		}
	}
	return g
}

// Exploring each service once must not change the outcome: on random graphs
// (fixed seeds, with and without cycles, self-references included) the error
// is exactly the one of the exhaustive search, i.e. the same cycle, rotated the
// same way.
func TestCheckCycleMatchesReference(t *testing.T) {
	tests := []struct {
		name        string
		acyclic     bool
		probability float64
	}{
		{name: "acyclic", acyclic: true, probability: 0.3},
		{name: "sparse cycles", probability: 0.12},
		{name: "dense cycles", probability: 0.3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cycles := 0
			for seed := range uint64(500) {
				g := randomGraph(seed, tt.acyclic, tt.probability)
				want := checkCycleReference(g)
				got := g.checkCycle()
				if want == nil {
					assert.NilError(t, got, "seed %d", seed)
					continue
				}
				cycles++
				assert.Error(t, got, want.Error(), "seed %d", seed)
			}
			if tt.acyclic {
				assert.Equal(t, cycles, 0)
			} else {
				assert.Assert(t, cycles > 100, "only %d of the graphs have a cycle, the test proves too little", cycles)
			}
		})
	}
}

func BenchmarkCheckCycle(b *testing.B) {
	for _, layers := range []int{8, 10, 12, 14} {
		b.Run(fmt.Sprintf("layers=%d", layers), func(b *testing.B) {
			g, err := newGraph(layeredProject(layers, 4))
			assert.NilError(b, err)
			for b.Loop() {
				_ = g.checkCycle()
			}
		})
	}
}
