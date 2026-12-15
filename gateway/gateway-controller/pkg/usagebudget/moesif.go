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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"
)

const (
	compositePageSize     = 1000
	promptTokensField     = "metadata.aiTokenUsage.promptTokens"
	completionTokensField = "metadata.aiTokenUsage.completionTokens"
	costField             = "metadata.aiMetadata.llmCost"
	searchPath            = "/search/~/search/events"
)

// UsageQuery asks for the per-entity usage of one group-by field over one
// absolute window, restricted by optional term filters.
type UsageQuery struct {
	From, To time.Time
	Field    string
	Filters  map[string][]string
}

// Key identifies the query within one evaluation cycle, independent of map
// and slice ordering, so budgets sharing a window and filters share a query.
func (q UsageQuery) Key() string {
	fields := make([]string, 0, len(q.Filters))
	for f := range q.Filters {
		fields = append(fields, f)
	}
	sort.Strings(fields)
	var sb strings.Builder
	fmt.Fprintf(&sb, "%s|%d|%d", q.Field, q.From.Unix(), q.To.Unix())
	for _, f := range fields {
		values := slices.Clone(q.Filters[f])
		sort.Strings(values)
		fmt.Fprintf(&sb, "|%s=%s", f, strings.Join(values, ","))
	}
	return sb.String()
}

// EntityUsage is the summed usage of one entity. Tokens is prompt plus
// completion tokens; Cost is the LLM cost in USD.
type EntityUsage struct {
	Tokens float64
	Cost   float64
}

// UsageSource returns per-entity usage for a query.
type UsageSource interface {
	Usage(ctx context.Context, q UsageQuery) (map[string]EntityUsage, error)
}

// MoesifClient reads usage from Moesif's management search API.
type MoesifClient struct {
	baseURL  string
	apiKey   string
	http     *http.Client
	maxPages int
	maxBytes int64
}

// NewMoesifClient builds a client. hc must already carry the per-request
// timeout and SSRF guard; maxBytes caps each response page.
func NewMoesifClient(baseURL, apiKey string, hc *http.Client, maxPages int, maxBytes int64) *MoesifClient {
	return &MoesifClient{baseURL: strings.TrimRight(baseURL, "/"), apiKey: apiKey, http: hc, maxPages: maxPages, maxBytes: maxBytes}
}

type searchResult struct {
	Aggregations *struct {
		Entities *struct {
			AfterKey map[string]any `json:"after_key"`
			Buckets  []struct {
				Key struct {
					ID string `json:"id"`
				} `json:"key"`
				Prompt     struct{ Value float64 } `json:"prompt"`
				Completion struct{ Value float64 } `json:"completion"`
				Cost       struct{ Value float64 } `json:"cost"`
			} `json:"buckets"`
		} `json:"entities"`
	} `json:"aggregations"`
}

// Usage pages through a composite aggregation until Moesif returns no
// after_key. Any failed page fails the whole query, so a partially read
// layer never looks like low usage.
func (c *MoesifClient) Usage(ctx context.Context, q UsageQuery) (map[string]EntityUsage, error) {
	out := make(map[string]EntityUsage)
	var after map[string]any
	for page := 0; page < c.maxPages; page++ {
		res, err := c.searchPage(ctx, q, after)
		if err != nil {
			return nil, err
		}
		if res.Aggregations == nil || res.Aggregations.Entities == nil {
			return nil, errors.New("moesif search response has no entities aggregation")
		}
		agg := res.Aggregations.Entities
		for _, b := range agg.Buckets {
			if b.Key.ID == "" {
				continue
			}
			u := out[b.Key.ID]
			u.Tokens += b.Prompt.Value + b.Completion.Value
			u.Cost += b.Cost.Value
			out[b.Key.ID] = u
		}
		if len(agg.AfterKey) == 0 || len(agg.Buckets) == 0 {
			return out, nil
		}
		after = agg.AfterKey
	}
	return nil, fmt.Errorf("moesif search exceeded %d pages for %s", c.maxPages, q.Field)
}

func (c *MoesifClient) searchPage(ctx context.Context, q UsageQuery, after map[string]any) (*searchResult, error) {
	body, err := json.Marshal(searchBody(q, after))
	if err != nil {
		return nil, fmt.Errorf("encode moesif search: %w", err)
	}
	params := url.Values{}
	params.Set("from", q.From.UTC().Format(time.RFC3339))
	params.Set("to", q.To.UTC().Format(time.RFC3339))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+searchPath+"?"+params.Encode(), bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("build moesif search request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("moesif search request failed: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, c.maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read moesif search response: %w", err)
	}
	if int64(len(data)) > c.maxBytes {
		return nil, fmt.Errorf("moesif search response exceeds %d bytes", c.maxBytes)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("moesif search returned status %d", resp.StatusCode)
	}
	var res searchResult
	if err := json.Unmarshal(data, &res); err != nil {
		return nil, fmt.Errorf("decode moesif search response: %w", err)
	}
	return &res, nil
}

func searchBody(q UsageQuery, after map[string]any) map[string]any {
	fields := make([]string, 0, len(q.Filters))
	for f := range q.Filters {
		fields = append(fields, f)
	}
	sort.Strings(fields)
	filters := make([]any, 0, len(fields))
	for _, f := range fields {
		filters = append(filters, map[string]any{"terms": map[string]any{f: q.Filters[f]}})
	}
	composite := map[string]any{
		"size":    compositePageSize,
		"sources": []any{map[string]any{"id": map[string]any{"terms": map[string]any{"field": q.Field}}}},
	}
	if after != nil {
		composite["after"] = after
	}
	sum := func(field string) map[string]any { return map[string]any{"sum": map[string]any{"field": field}} }
	return map[string]any{
		"size":  0,
		"query": map[string]any{"bool": map[string]any{"filter": filters}},
		"aggs": map[string]any{"entities": map[string]any{
			"composite": composite,
			"aggs": map[string]any{
				"prompt":     sum(promptTokensField),
				"completion": sum(completionTokensField),
				"cost":       sum(costField),
			},
		}},
	}
}
