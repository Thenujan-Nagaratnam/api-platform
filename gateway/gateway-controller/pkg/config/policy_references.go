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
	"sort"

	"github.com/wso2/api-platform/gateway/gateway-controller/pkg/models"
)

// A policy definition marks a string param as naming a provider attached to
// the LLM artifact the policy is on with this schema annotation. The gateway
// checks it at deploy time, so no policy needs its own validator here.
const (
	schemaRefersTo           = "x-wso2-refers-to"
	refersToAttachedProvider = "attached-provider"
)

// attachedProviders is the set of provider names a policy on an LLM artifact
// may refer to. Nil means the set is unknown and references go unchecked.
type attachedProviders map[string]bool

func (pv *PolicyValidator) validateProviderReferences(name, version string, params map[string]interface{}, fieldPath string, attached attachedProviders) []ValidationError {
	resolved, err := pv.resolvePolicyVersion(name, version)
	if err != nil {
		return nil
	}
	def, ok := pv.policyDefinitions[name+"|"+resolved]
	if !ok {
		return nil
	}
	return providerReferenceErrors(&def, params, fieldPath, attached)
}

func providerReferenceErrors(def *models.PolicyDefinition, params map[string]interface{}, fieldPath string, attached attachedProviders) []ValidationError {
	if def == nil || def.Parameters == nil || attached == nil || params == nil {
		return nil
	}
	var errs []ValidationError
	walkProviderReferences(*def.Parameters, params, fieldPath, func(path, provider string) {
		if !attached[provider] {
			errs = append(errs, ValidationError{
				Field:   path,
				Message: fmt.Sprintf("provider %q is not attached to this API", provider),
			})
		}
	})
	return errs
}

// walkProviderReferences visits every string in value that schema marks as
// naming an attached provider, following properties and array items.
func walkProviderReferences(schema map[string]interface{}, value interface{}, path string, visit func(path, provider string)) {
	if schema[schemaRefersTo] == refersToAttachedProvider {
		if s, ok := value.(string); ok && s != "" {
			visit(path, s)
		}
		return
	}
	if props, ok := schema["properties"].(map[string]interface{}); ok {
		if obj, ok := value.(map[string]interface{}); ok {
			keys := make([]string, 0, len(props))
			for key := range props {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for _, key := range keys {
				subSchema, ok := props[key].(map[string]interface{})
				if !ok {
					continue
				}
				if v, present := obj[key]; present {
					walkProviderReferences(subSchema, v, path+"."+key, visit)
				}
			}
		}
	}
	if items, ok := schema["items"].(map[string]interface{}); ok {
		if list, ok := value.([]interface{}); ok {
			for i, v := range list {
				walkProviderReferences(items, v, fmt.Sprintf("%s[%d]", path, i), visit)
			}
		}
	}
}
