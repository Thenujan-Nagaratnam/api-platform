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

// Package signperattempt signs every attempt of a request. It never retries;
// declaring runs: onEveryAttempt in its definition is all it takes for each
// attempt another policy asks for to be signed afresh.
package signperattempt

import (
	"context"
	"crypto/hmac"
	"crypto/sha3"
	"encoding/hex"
	"fmt"
	"hash"
	"strconv"
	"time"

	"github.com/wso2/api-platform/sdk/core/attempts"
	policy "github.com/wso2/api-platform/sdk/core/policy/v1alpha2"
)

const (
	defaultHeader = "x-signature"
	minKeyLength  = 32
)

// Policy is one instance.
type Policy struct {
	key    []byte
	header string
	now    func() time.Time
}

// GetPolicy is the factory the gateway builder registers.
func GetPolicy(_ policy.PolicyMetadata, params map[string]interface{}) (policy.Policy, error) {
	key, _ := params["key"].(string)
	if len(key) < minKeyLength {
		return nil, fmt.Errorf("key must be at least %d characters", minKeyLength)
	}
	header := defaultHeader
	if v, ok := params["header"].(string); ok && v != "" {
		header = v
	}
	return &Policy{key: []byte(key), header: header, now: time.Now}, nil
}

// Mode: request headers only.
func (p *Policy) Mode() policy.ProcessingMode {
	return policy.ProcessingMode{
		RequestHeaderMode:  policy.HeaderModeProcess,
		RequestBodyMode:    policy.BodyModeSkip,
		ResponseHeaderMode: policy.HeaderModeSkip,
		ResponseBodyMode:   policy.BodyModeSkip,
	}
}

// OnRequestHeaders signs this attempt. On an operation the gateway did not
// split there is one attempt, numbered 1.
func (p *Policy) OnRequestHeaders(_ context.Context, reqCtx *policy.RequestHeaderContext, _ map[string]interface{}) policy.RequestHeaderAction {
	attempt := 1
	if a := attempts.Current(reqCtx.SharedContext); a != nil {
		attempt = a.Number
	}
	ts := strconv.FormatInt(p.now().UnixNano(), 10)
	n := strconv.Itoa(attempt)
	return policy.UpstreamRequestHeaderModifications{
		HeadersToSet: map[string]string{p.header: "t=" + ts + ",a=" + n + ",v1=" + p.sign(reqCtx.Method, reqCtx.Path, ts, n)},
	}
}

func (p *Policy) sign(method, path, ts, attempt string) string {
	mac := hmac.New(func() hash.Hash { return sha3.New256() }, p.key)
	mac.Write([]byte(method + "\n" + path + "\n" + ts + "\n" + attempt))
	return hex.EncodeToString(mac.Sum(nil))
}
