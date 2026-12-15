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
	"fmt"

	api "github.com/wso2/api-platform/gateway/gateway-controller/pkg/api/management"
	"github.com/wso2/api-platform/gateway/gateway-controller/pkg/attempts"
	"github.com/wso2/api-platform/gateway/gateway-controller/pkg/models"
)

// ValidateRetryPlans plans every operation of spec the way the gateway will
// build it (API-level policies, then the operation's own), so a retry
// declaration that cannot be built (policies that may not share an operation,
// more retries than the gateway allows, a bad retry param) fails the deploy
// instead of the later xDS build.
func (pv *PolicyValidator) ValidateRetryPlans(spec api.APIConfigData) []ValidationError {
	var errors []ValidationError
	for i, op := range spec.Operations {
		var chain []models.Policy
		chain = appendChainPolicies(chain, spec.Policies)
		chain = appendChainPolicies(chain, op.Policies)
		if _, err := attempts.PlanChain(chain, pv.definitionOf, attempts.DefaultLimits, nil); err != nil {
			errors = append(errors, ValidationError{
				Field:   fmt.Sprintf("spec.operations[%d]", i),
				Message: fmt.Sprintf("%s %s: %v", op.EffectiveMethod(), op.EffectivePath(), err),
			})
		}
	}
	return errors
}

func appendChainPolicies(chain []models.Policy, policies *[]api.Policy) []models.Policy {
	if policies == nil {
		return chain
	}
	for _, p := range *policies {
		var params map[string]interface{}
		if p.Params != nil {
			params = *p.Params
		}
		chain = append(chain, models.Policy{Name: p.Name, Version: p.Version, Params: params, ExecutionCondition: p.ExecutionCondition})
	}
	return chain
}

// definitionOf resolves a policy reference the way the transformers do.
func (pv *PolicyValidator) definitionOf(name, version string) (models.PolicyDefinition, bool) {
	full, err := pv.resolvePolicyVersion(name, version)
	if err != nil {
		return models.PolicyDefinition{}, false
	}
	d, ok := pv.policyDefinitions[name+"|"+full]
	return d, ok
}
