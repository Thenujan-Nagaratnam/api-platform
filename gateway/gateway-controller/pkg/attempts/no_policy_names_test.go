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

package attempts

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// retryingPolicies are policies whose only link to the gateway is the retry
// hop. The gateway must learn everything about that from their definitions,
// so no controller source file may name one. (Tests may, as fixtures.)
var retryingPolicies = []string{"model-failover", "retry-on-status"}

func TestNoControllerSourceNamesARetryingPolicy(t *testing.T) {
	root := filepath.Join("..", "..")
	for _, dir := range []string{"pkg", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, name := range retryingPolicies {
				if strings.Contains(string(b), name) {
					t.Errorf("%s names %q; describe its retry needs in its policy definition instead", path, name)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
