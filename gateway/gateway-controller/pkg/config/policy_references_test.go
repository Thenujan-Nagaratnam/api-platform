/*
 * Copyright (c) 2026, WSO2 LLC. (https://www.wso2.com).
 *
 * WSO2 LLC. licenses this file to you under the Apache License,
 * Version 2.0 (the "License"); you may not use this file except
 * in compliance with the License.
 * You may obtain a copy of the License at
 *
 * http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing,
 * software distributed under the License is distributed on an
 * "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
 * KIND, either express or implied.  See the License for the
 * specific language governing permissions and limitations
 * under the License.
 */

package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	api "github.com/wso2/api-platform/gateway/gateway-controller/pkg/api/management"
	"github.com/wso2/api-platform/gateway/gateway-controller/pkg/models"
)

// referringDefs: a policy whose chains[].fallbacks[].provider names an
// attached provider, declared only through the schema annotation.
func referringDefs() map[string]models.PolicyDefinition {
	schema := map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"chains": map[string]interface{}{
				"type": "array",
				"items": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"fallbacks": map[string]interface{}{
							"type": "array",
							"items": map[string]interface{}{
								"type": "object",
								"properties": map[string]interface{}{
									"provider": map[string]interface{}{"type": "string", schemaRefersTo: refersToAttachedProvider},
									"model":    map[string]interface{}{"type": "string"},
								},
							},
						},
					},
				},
			},
		},
	}
	return map[string]models.PolicyDefinition{
		"refers|v1.0.0": {Name: "refers", Version: "v1.0.0", Parameters: &schema},
	}
}

func referringParams(providers ...string) map[string]interface{} {
	var fallbacks []interface{}
	for _, p := range providers {
		fallbacks = append(fallbacks, map[string]interface{}{"provider": p, "model": "m"})
	}
	return map[string]interface{}{"chains": []interface{}{map[string]interface{}{"fallbacks": fallbacks}}}
}

func TestProviderReferencesOnAProxyMustNameAnAttachedProvider(t *testing.T) {
	pv := NewPolicyValidator(referringDefs())
	as := "backup"
	params := referringParams("primary", "backup", "stranger")
	cfg := &api.LLMProxyConfiguration{Spec: api.LLMProxyConfigData{
		Provider:            &api.LLMProxyProvider{Id: "primary"},
		AdditionalProviders: &[]api.LLMProxyAdditionalProvider{{Id: "second", As: &as}},
		GlobalPolicies:      &[]api.Policy{{Name: "refers", Version: "v1", Params: &params}},
	}}
	errs := pv.ValidateLLMProxyPolicies(cfg)
	require.Len(t, errs, 1)
	assert.Equal(t, "spec.globalPolicies[0].params.chains[0].fallbacks[2].provider", errs[0].Field)
	assert.Contains(t, errs[0].Message, `"stranger"`)
}

func TestProviderReferencesOnAProviderMayOnlyNameItself(t *testing.T) {
	pv := NewPolicyValidator(referringDefs())
	cfg := &api.LLMProviderConfiguration{
		Metadata: api.Metadata{Name: "openai"},
		Spec: api.LLMProviderConfigData{OperationPolicies: &[]api.OperationPolicy{{
			Name: "refers", Version: "v1",
			Paths: []api.OperationPolicyPath{{Params: referringParams("openai", "anthropic")}},
		}}},
	}
	errs := pv.ValidateLLMProviderPolicies(cfg)
	require.Len(t, errs, 1)
	assert.Equal(t, "spec.operationPolicies[0].paths[0].params.chains[0].fallbacks[1].provider", errs[0].Field)
}

func TestProviderReferencesAreUncheckedWhenTheProviderListIsMalformed(t *testing.T) {
	pv := NewPolicyValidator(referringDefs())
	params := referringParams("anything")
	cfg := &api.LLMProxyConfiguration{Spec: api.LLMProxyConfigData{
		GlobalPolicies: &[]api.Policy{{Name: "refers", Version: "v1", Params: &params}},
	}}
	assert.Empty(t, pv.ValidateLLMProxyPolicies(cfg), "the LLM validator reports the missing provider; references aren't all reported as unknown")
}

func TestRetryPlansThatCannotBeBuiltFailValidation(t *testing.T) {
	two := 2
	defs := map[string]models.PolicyDefinition{
		"retrier|v1.0.0": {Name: "retrier", Version: "v1.0.0", RetryBehavior: &models.RetryBehavior{
			Runs:          models.RunsOnEveryAttempt,
			CanRetry:      &models.CanRetry{MaxAttempts: &two},
			SameOperation: []models.SameOperationRule{{Policy: "router", Allowed: models.AllowedNever}},
		}},
		"router|v1.0.0": {Name: "router", Version: "v1.0.0"},
	}
	pv := NewPolicyValidator(defs)
	post := api.OperationMethod("POST")
	spec := api.APIConfigData{
		Policies: &[]api.Policy{{Name: "router", Version: "v1"}},
		Operations: []api.Operation{
			{Method: &post, Path: api.Ptr("/ok")},
			{Method: &post, Path: api.Ptr("/chat"), Policies: &[]api.Policy{{Name: "retrier", Version: "v1"}}},
		},
	}
	errs := pv.ValidateRetryPlans(spec)
	require.Len(t, errs, 1, "the API-level policy joins every operation's chain")
	assert.Equal(t, "spec.operations[1]", errs[0].Field)
	assert.Contains(t, errs[0].Message, "POST /chat: router cannot share an operation with retrier")

	spec.Policies = nil
	assert.Empty(t, pv.ValidateRetryPlans(spec))
}
