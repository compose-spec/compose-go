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
	"slices"
	"strings"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/compose-spec/compose-go/v2/utils"
)

// CheckCycle analyze project's depends_on relation and report an error on cycle detection
func CheckCycle(project *types.Project) error {
	g, err := newGraph(project)
	if err != nil {
		return err
	}
	return g.checkCycle()
}

func (g *graph[T]) checkCycle() error {
	// iterate on vertices in a name-order to render a predicable error message
	// this is required by tests and enforce command reproducibility by user, which otherwise could be confusing
	names := utils.MapKeys(g.vertices)
	// a service is explored once: cycles reachable from a service which is done have already been ruled out
	state := make(map[string]visitState, len(g.vertices))
	for _, name := range names {
		if state[name] == done {
			continue
		}
		err := searchCycle([]string{name}, g.vertices[name], state)
		if err != nil {
			return err
		}
	}
	return nil
}

// visitState tracks the progress of the cycle search on a service
type visitState int

const (
	unvisited visitState = iota // not reached yet
	onPath                      // being explored: it is the last element of the current path or one of its ancestors
	done                        // fully explored, no cycle is reachable from it
)

// searchCycle explores v, which is the last element of path
func searchCycle[T any](path []string, v *vertex[T], state map[string]visitState) error {
	state[path[len(path)-1]] = onPath
	names := utils.MapKeys(v.children)
	for _, name := range names {
		switch state[name] {
		case onPath:
			i := slices.Index(path, name)
			return fmt.Errorf("dependency cycle detected: %s -> %s", strings.Join(path[i:], " -> "), name)
		case done:
			continue
		case unvisited:
		}
		ch := v.children[name]
		err := searchCycle(append(path, name), ch, state)
		if err != nil {
			return err
		}
	}
	state[path[len(path)-1]] = done
	return nil
}
