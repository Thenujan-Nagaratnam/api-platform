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

package signperattempt

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/wso2/api-platform/sdk/core/attempts"
	policy "github.com/wso2/api-platform/sdk/core/policy/v1alpha2"
)

const testKey = "0123456789abcdef0123456789abcdef"

func signed(t *testing.T, p *Policy, shared *policy.SharedContext) string {
	t.Helper()
	req := &policy.RequestHeaderContext{SharedContext: shared, Headers: policy.NewHeaders(nil), Method: "POST", Path: "/orders"}
	m, ok := p.OnRequestHeaders(context.Background(), req, nil).(policy.UpstreamRequestHeaderModifications)
	if !ok {
		t.Fatal("no header modifications")
	}
	return m.HeadersToSet[defaultHeader]
}

func TestEveryAttemptIsSignedAfresh(t *testing.T) {
	pol, err := GetPolicy(policy.PolicyMetadata{}, map[string]interface{}{"key": testKey})
	if err != nil {
		t.Fatal(err)
	}
	p := pol.(*Policy)
	clock := time.Unix(1_800_000_000, 0)
	p.now = func() time.Time { clock = clock.Add(time.Millisecond); return clock }

	reg := attempts.NewRegistry(nil, 0)
	id, _ := reg.Begin("op", nil, time.Minute)
	var sigs []string
	for n := 1; n <= 2; n++ {
		a, _ := reg.Arrive(id, "op")
		shared := &policy.SharedContext{Metadata: map[string]interface{}{}}
		attempts.Bind(shared, a)
		sigs = append(sigs, signed(t, p, shared))
	}
	if !strings.Contains(sigs[0], ",a=1,") || !strings.Contains(sigs[1], ",a=2,") {
		t.Fatalf("each signature names its attempt: %v", sigs)
	}
	if sigs[0] == sigs[1] {
		t.Fatal("two attempts must carry different signatures")
	}
	ts := strings.TrimPrefix(strings.Split(sigs[1], ",")[0], "t=")
	if want := "v1=" + p.sign("POST", "/orders", ts, "2"); !strings.HasSuffix(sigs[1], want) {
		t.Fatalf("signature does not verify: %s", sigs[1])
	}
}

func TestUnsplitOperationsSignAsAttemptOne(t *testing.T) {
	pol, _ := GetPolicy(policy.PolicyMetadata{}, map[string]interface{}{"key": testKey, "header": "x-sig"})
	req := &policy.RequestHeaderContext{SharedContext: &policy.SharedContext{}, Headers: policy.NewHeaders(nil), Method: "GET", Path: "/"}
	m := pol.(*Policy).OnRequestHeaders(context.Background(), req, nil).(policy.UpstreamRequestHeaderModifications)
	if !strings.Contains(m.HeadersToSet["x-sig"], ",a=1,") {
		t.Fatalf("got %v", m.HeadersToSet)
	}
}

func TestShortKeysAreRejected(t *testing.T) {
	if _, err := GetPolicy(policy.PolicyMetadata{}, map[string]interface{}{"key": "short"}); err == nil {
		t.Fatal("a short key must be rejected")
	}
}
