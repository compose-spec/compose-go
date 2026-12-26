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

package schema

import (
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v4"
	"gotest.tools/v3/assert"
)

func TestValidate(t *testing.T) {
	config := map[string]any{
		"services": map[string]any{
			"foo": map[string]any{
				"image": "busybox",
			},
		},
	}

	assert.NilError(t, Validate(config))
}

func TestValidateUndefinedTopLevelOption(t *testing.T) {
	config := map[string]any{
		"helicopters": map[string]any{
			"foo": map[string]any{
				"image": "busybox",
			},
		},
	}

	err := Validate(config)
	assert.ErrorContains(t, err, "additional properties 'helicopters' not allowed")
}

func TestValidateAllowsXTopLevelFields(t *testing.T) {
	config := map[string]any{
		"x-extra-stuff": map[string]any{},
	}

	assert.NilError(t, Validate(config))
	assert.NilError(t, Validate(config))
}

func TestValidateAllowsXFields(t *testing.T) {
	config := map[string]any{
		"services": map[string]any{
			"bar": map[string]any{
				"image":         "busybox",
				"x-extra-stuff": map[string]any{},
			},
			"foo": map[string]any{
				"image": "busybox",
				"depends_on": map[string]any{
					"x-dependency": map[string]any{
						"condition": "service_started",
					},
				},
			},
		},
		"volumes": map[string]any{
			"bar": map[string]any{
				"x-extra-stuff": map[string]any{},
			},
		},
		"networks": map[string]any{
			"bar": map[string]any{
				"x-extra-stuff": map[string]any{},
			},
		},
		"configs": map[string]any{
			"bar": map[string]any{
				"x-extra-stuff": map[string]any{},
			},
		},
		"secrets": map[string]any{
			"bar": map[string]any{
				"file":          "./secret.txt",
				"x-extra-stuff": map[string]any{},
			},
		},
	}
	assert.NilError(t, Validate(config))
	assert.NilError(t, Validate(config))
}

func TestValidateSecretConfigNames(t *testing.T) {
	config := map[string]any{
		"configs": map[string]any{
			"bar": map[string]any{
				"name": "foobar",
			},
		},
		"secrets": map[string]any{
			"baz": map[string]any{
				"name":     "foobaz",
				"external": true,
			},
		},
	}

	assert.NilError(t, Validate(config))
	assert.NilError(t, Validate(config))
}

func TestValidatePlacement(t *testing.T) {
	config := map[string]any{
		"services": map[string]any{
			"foo": map[string]any{
				"image": "busybox",
				"deploy": map[string]any{
					"placement": map[string]any{
						"preferences": []any{
							map[string]any{
								"spread": "node.labels.az",
							},
						},
					},
				},
			},
		},
	}

	assert.NilError(t, Validate(config))
	assert.NilError(t, Validate(config))
}

func TestValidateIsolation(t *testing.T) {
	config := map[string]any{
		"services": map[string]any{
			"foo": map[string]any{
				"image":     "busybox",
				"isolation": "some-isolation-value",
			},
		},
	}
	assert.NilError(t, Validate(config))
	assert.NilError(t, Validate(config))
}

func TestValidateRollbackConfig(t *testing.T) {
	config := map[string]any{
		"services": map[string]any{
			"foo": map[string]any{
				"image": "busybox",
				"deploy": map[string]any{
					"rollback_config": map[string]any{
						"parallelism": 1,
					},
				},
			},
		},
	}

	assert.NilError(t, Validate(config))
	assert.NilError(t, Validate(config))
}

func TestValidateRollbackConfigWithOrder(t *testing.T) {
	config := map[string]any{
		"services": map[string]any{
			"foo": map[string]any{
				"image": "busybox",
				"deploy": map[string]any{
					"rollback_config": map[string]any{
						"parallelism": 1,
						"order":       "start-first",
					},
				},
			},
		},
	}

	assert.NilError(t, Validate(config))
	assert.NilError(t, Validate(config))
}

func TestValidateRollbackConfigWithUpdateConfig(t *testing.T) {
	config := map[string]any{
		"services": map[string]any{
			"foo": map[string]any{
				"image": "busybox",
				"deploy": map[string]any{
					"update_config": map[string]any{
						"parallelism": 1,
						"order":       "start-first",
					},
					"rollback_config": map[string]any{
						"parallelism": 1,
						"order":       "start-first",
					},
				},
			},
		},
	}

	assert.NilError(t, Validate(config))
	assert.NilError(t, Validate(config))
}

func TestValidateRollbackConfigWithUpdateConfigFull(t *testing.T) {
	config := map[string]any{
		"services": map[string]any{
			"foo": map[string]any{
				"image": "busybox",
				"deploy": map[string]any{
					"update_config": map[string]any{
						"parallelism":    1,
						"order":          "start-first",
						"delay":          "10s",
						"failure_action": "pause",
						"monitor":        "10s",
					},
					"rollback_config": map[string]any{
						"parallelism":    1,
						"order":          "start-first",
						"delay":          "10s",
						"failure_action": "pause",
						"monitor":        "10s",
					},
				},
			},
		},
	}

	assert.NilError(t, Validate(config))
	assert.NilError(t, Validate(config))
}

func TestValidateVariables(t *testing.T) {
	bytes, err := os.ReadFile("using-variables.yaml")
	assert.NilError(t, err)
	var config map[string]any
	err = yaml.Unmarshal(bytes, &config)
	assert.NilError(t, err)
	assert.NilError(t, Validate(config))
}

// TestValidateConcurrent ensures Validate can safely be called from several
// goroutines at once. Run with -race to catch the regression reported in
// https://github.com/docker/compose/issues/13866 ("concurrent map iteration
// and map write" while compiling the schema).
func TestValidateConcurrent(t *testing.T) {
	config := map[string]any{
		"services": map[string]any{
			"foo": map[string]any{
				"image": "busybox",
			},
		},
	}

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			assert.NilError(t, Validate(config))
		}()
	}
	wg.Wait()
}

func TestValidatePullPolicy(t *testing.T) {
	newConfig := func(pullPolicy string) map[string]any {
		return map[string]any{
			"services": map[string]any{
				"foo": map[string]any{
					"image":       "busybox",
					"pull_policy": pullPolicy,
				},
			},
		}
	}

	for _, valid := range []string{"always", "never", "build", "if_not_present", "missing", "refresh", "daily", "weekly", "every_2d"} {
		assert.NilError(t, Validate(newConfig(valid)), valid)
	}

	for _, invalid := range []string{"neverxxx", "xxdailyxx", "garbage-always-garbage", "hourly"} {
		err := Validate(newConfig(invalid))
		assert.ErrorContains(t, err, "pull_policy", invalid)
	}
}

func TestSchema(t *testing.T) {
	compiler := jsonschema.NewCompiler()
	json, err := jsonschema.UnmarshalJSON(strings.NewReader(Schema))
	assert.NilError(t, err)
	err = compiler.AddResource("compose-spec.json", json)
	assert.NilError(t, err)
	compiler.DefaultDraft(jsonschema.Draft2020)
	_, err = compiler.Compile("compose-spec.json")
	assert.NilError(t, err)
}

// A job can extend another job, with the same syntax as a service: a name, or
// a name and a file. The loader resolves extends before validating the model,
// but the schema must accept the attribute for any tool validating a raw file.
func TestValidateJobExtends(t *testing.T) {
	job := func(extends any) map[string]any {
		return map[string]any{
			"jobs": map[string]any{
				"nightly": map[string]any{
					"extends":  extends,
					"triggers": map[string]any{"manual": true},
				},
			},
		}
	}
	for name, tc := range map[string]struct {
		extends any
		err     string
	}{
		"a name":              {extends: "base"},
		"a name and a file":   {extends: map[string]any{"service": "base", "file": "base.yaml"}},
		"a file without name": {extends: map[string]any{"file": "base.yaml"}, err: "jobs.nightly.extends"},
		"a number":            {extends: 1, err: "jobs.nightly.extends"},
	} {
		t.Run(name, func(t *testing.T) {
			err := Validate(job(tc.extends))
			if tc.err == "" {
				assert.NilError(t, err)
				return
			}
			assert.ErrorContains(t, err, tc.err)
		})
	}
}

// profiles and extends are attributes of the workload specification: a service
// and a job have them, a pre_start init container, which only has the container
// specification, does not.
func TestProfilesAndExtendsAreWorkloadAttributes(t *testing.T) {
	for _, attribute := range []struct {
		name  string
		value any
	}{
		{name: "profiles", value: []any{"debug"}},
		{name: "extends", value: "base"},
	} {
		t.Run(attribute.name, func(t *testing.T) {
			for name, project := range map[string]map[string]any{
				"service": {"services": map[string]any{"a": map[string]any{
					"image":        "busybox",
					attribute.name: attribute.value,
				}}},
				"job": {"jobs": map[string]any{"a": map[string]any{
					"image":        "busybox",
					"triggers":     map[string]any{"manual": true},
					attribute.name: attribute.value,
				}}},
			} {
				t.Run(name, func(t *testing.T) {
					assert.NilError(t, Validate(project))
				})
			}

			t.Run("pre_start", func(t *testing.T) {
				err := Validate(map[string]any{"services": map[string]any{"a": map[string]any{
					"image": "busybox",
					"pre_start": []any{map[string]any{
						"image":        "busybox",
						attribute.name: attribute.value,
					}},
				}}})
				assert.ErrorContains(t, err, attribute.name)
			})
		})
	}
}

func TestValidateServiceRequiresSource(t *testing.T) {
	for name, tc := range map[string]struct {
		service map[string]any
		wantErr bool
	}{
		"empty service": {
			service: map[string]any{},
			wantErr: true,
		},
		"without image, build, provider, or extends": {
			service: map[string]any{
				"ports": []any{"80:80"},
			},
			wantErr: true,
		},
		"only image": {
			service: map[string]any{
				"image": "busybox",
			},
		},
		"only build": {
			service: map[string]any{
				"build": ".",
			},
		},
		"only provider": {
			service: map[string]any{
				"provider": map[string]any{
					"type": "custom",
				},
			},
		},
		"only extends": {
			service: map[string]any{
				"extends": "base",
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := Validate(map[string]any{
				"services": map[string]any{
					"app": tc.service,
				},
			})
			if tc.wantErr {
				assert.Assert(t, err != nil)
				return
			}
			assert.NilError(t, err)
		})
	}
}

func TestValidateSecretRequiresSource(t *testing.T) {
	for name, tc := range map[string]struct {
		secret  map[string]any
		wantErr bool
	}{
		"empty secret": {
			secret:  map[string]any{},
			wantErr: true,
		},
		"file": {
			secret: map[string]any{
				"file": "./secret.txt",
			},
		},
		"environment": {
			secret: map[string]any{
				"environment": "MY_SECRET",
			},
		},
		"external true": {
			secret: map[string]any{
				"external": true,
			},
		},
		"external false": {
			secret: map[string]any{
				"external": false,
			},
			wantErr: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := Validate(map[string]any{
				"secrets": map[string]any{
					"my_secret": tc.secret,
				},
			})
			if tc.wantErr {
				assert.Assert(t, err != nil)
				return
			}
			assert.NilError(t, err)
		})
	}
}
