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

package usagebudget

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func bucket(id string, prompt, completion, cost float64) map[string]any {
	return map[string]any{"key": map[string]any{"id": id}, "doc_count": 1,
		"prompt": map[string]any{"value": prompt}, "completion": map[string]any{"value": completion},
		"cost": map[string]any{"value": cost}}
}

func searchResponse(afterKey any, buckets ...map[string]any) []byte {
	agg := map[string]any{"buckets": buckets}
	if afterKey != nil {
		agg["after_key"] = afterKey
	}
	b, _ := json.Marshal(map[string]any{"aggregations": map[string]any{"entities": agg}})
	return b
}

func testQuery() UsageQuery {
	return UsageQuery{
		From:    time.Date(2026, 9, 30, 18, 30, 0, 0, time.UTC),
		To:      time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC),
		Field:   "metadata.applicationId.raw",
		Filters: map[string][]string{"metadata.apiId.raw": {"gpt4o-proxy"}},
	}
}

func TestUsagePagesAndSums(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/search/~/search/events", r.URL.Path)
		assert.Equal(t, "2026-09-30T18:30:00Z", r.URL.Query().Get("from"))
		assert.Equal(t, "2026-10-07T09:00:00Z", r.URL.Query().Get("to"))
		assert.Equal(t, "Bearer test-key", r.Header.Get("Authorization"))
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		bodies = append(bodies, body)
		if len(bodies) == 1 {
			w.Write(searchResponse(map[string]any{"id": "app-2"}, bucket("app-1", 100, 50, 0.5), bucket("app-2", 10, 5, 0.01)))
			return
		}
		w.Write(searchResponse(nil, bucket("app-3", 1, 1, 0)))
	}))
	defer srv.Close()

	c := NewMoesifClient(srv.URL, "test-key", srv.Client(), 10, 1<<20)
	usage, err := c.Usage(context.Background(), testQuery())
	require.NoError(t, err)
	assert.Equal(t, map[string]EntityUsage{
		"app-1": {Tokens: 150, Cost: 0.5}, "app-2": {Tokens: 15, Cost: 0.01}, "app-3": {Tokens: 2},
	}, usage)

	require.Len(t, bodies, 2)
	composite := bodies[0]["aggs"].(map[string]any)["entities"].(map[string]any)["composite"].(map[string]any)
	assert.Nil(t, composite["after"])
	assert.EqualValues(t, 1000, composite["size"])
	second := bodies[1]["aggs"].(map[string]any)["entities"].(map[string]any)["composite"].(map[string]any)
	assert.Equal(t, map[string]any{"id": "app-2"}, second["after"])
	filter := bodies[0]["query"].(map[string]any)["bool"].(map[string]any)["filter"].([]any)
	assert.Equal(t, map[string]any{"terms": map[string]any{"metadata.apiId.raw": []any{"gpt4o-proxy"}}}, filter[0])
}

func TestUsageErrors(t *testing.T) {
	cases := map[string]http.HandlerFunc{
		"status":         func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTooManyRequests) },
		"json":           func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "{not json") },
		"size":           func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, strings.Repeat(" ", 2048)) },
		"no aggregation": func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, `{"hits":{}}`) },
		"too many pages": func(w http.ResponseWriter, _ *http.Request) {
			w.Write(searchResponse(map[string]any{"id": "x"}, bucket("x", 1, 1, 0)))
		},
	}
	for name, h := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(h)
			defer srv.Close()
			c := NewMoesifClient(srv.URL, "secret-key-value", srv.Client(), 3, 1024)
			_, err := c.Usage(context.Background(), testQuery())
			require.Error(t, err)
			assert.NotContains(t, err.Error(), "secret-key-value")
		})
	}
}

func TestUsageSkipsEmptyKeys(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write(searchResponse(nil, bucket("", 999, 0, 0), bucket("app-1", 1, 0, 0)))
	}))
	defer srv.Close()
	usage, err := NewMoesifClient(srv.URL, "k", srv.Client(), 3, 1<<20).Usage(context.Background(), testQuery())
	require.NoError(t, err)
	assert.Equal(t, map[string]EntityUsage{"app-1": {Tokens: 1}}, usage)
}

func TestQueryKeyIsStable(t *testing.T) {
	a := testQuery()
	a.Filters = map[string][]string{"b": {"2", "1"}, "a": {"x"}}
	b := testQuery()
	b.Filters = map[string][]string{"a": {"x"}, "b": {"1", "2"}}
	assert.Equal(t, a.Key(), b.Key())
	c := testQuery()
	c.Field = "user_id.raw"
	assert.NotEqual(t, a.Key(), c.Key())
	assert.NotEqual(t, testQuery().Key(), fmt.Sprint(testQuery().From))
}
