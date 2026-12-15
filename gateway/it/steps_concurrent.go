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

package it

import (
	"fmt"
	"io"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/cucumber/godog"
)

// concurrentResults holds the status codes of the last concurrent burst.
type concurrentResults struct {
	mu       sync.Mutex
	statuses []int
}

// RegisterConcurrentSteps registers steps that send requests at the same time,
// for behaviour that only shows under concurrency (shared token refresh).
func RegisterConcurrentSteps(ctx *godog.ScenarioContext) {
	results := &concurrentResults{}

	ctx.Step(`^I send (\d+) concurrent GET requests to "([^"]*)"$`, func(n int, url string) error {
		client := &http.Client{Timeout: 30 * time.Second}
		results.mu.Lock()
		results.statuses = nil
		results.mu.Unlock()

		start := make(chan struct{})
		var wg sync.WaitGroup
		errs := make(chan error, n)
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				resp, err := client.Get(url)
				if err != nil {
					errs <- err
					return
				}
				_, _ = io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
				results.mu.Lock()
				results.statuses = append(results.statuses, resp.StatusCode)
				results.mu.Unlock()
			}()
		}
		close(start)
		wg.Wait()
		close(errs)
		for err := range errs {
			return fmt.Errorf("concurrent request failed: %w", err)
		}
		return nil
	})

	ctx.Step(`^all concurrent responses should have status code (\d+)$`, func(want int) error {
		results.mu.Lock()
		defer results.mu.Unlock()
		counts := map[int]int{}
		for _, s := range results.statuses {
			counts[s]++
		}
		if len(results.statuses) > 0 && counts[want] == len(results.statuses) {
			return nil
		}
		codes := make([]int, 0, len(counts))
		for c := range counts {
			codes = append(codes, c)
		}
		sort.Ints(codes)
		summary := ""
		for _, c := range codes {
			summary += fmt.Sprintf(" %d×%d", counts[c], c)
		}
		return fmt.Errorf("expected all %d responses to be %d, got:%s", len(results.statuses), want, summary)
	})
}
