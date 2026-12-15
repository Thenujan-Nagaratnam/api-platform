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

// Package failover holds what gateway-controller's retry-hop split, xDS
// translator and internal listener must agree on: the internal header and
// resource names, the route roles, and the per-boot hop secret.
//
// An operation on which a policy can retry (see package attempts) becomes two
// routes. The front route stays on the client-facing listener and gets an
// Envoy retry policy; every attempt goes to a per-attempt route on an internal
// listener, where the policies declared to run on every attempt run again.
// Nothing here knows any policy by name.
package failover

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

// Envoy resource names.
const (
	InternalListenerName    = "attempt_dispatch"
	DispatchClusterName     = "attempt_dispatch"
	DispatchRouteConfigName = "attempt_dispatch_routes"
)

// Internal headers. None of them reach a client or a backend.
const (
	HeaderPrefix          = "x-wso2-attempt-"
	HeaderChain           = "x-wso2-attempt-chain"
	HeaderHop             = "x-wso2-attempt-hop"
	HeaderRetry           = "x-wso2-attempt-retry"
	HeaderUpstreamFailure = "x-wso2-upstream-failure"
)

// Role is the part a route plays in a split operation.
type Role string

const (
	RoleFront    Role = "front"
	RoleDispatch Role = "dispatch"
)

// Retry settings shared by every front route.
const (
	RetryBackOffBase       = time.Millisecond
	RetryBackOffMax        = 10 * time.Millisecond
	DispatchMaxRetries     = 1024
	UpstreamFailureFlags   = "UF,URX,UH,UO,UT,UC,DC,LR"
	RouteMetadataKey       = "failover"
	RouteMetadataNamespace = "wso2.route"
	// HopMetadataNamespace/HopMetadataKey hold the hop secret once the
	// client-facing listener's hop filter has taken it off the request.
	HopMetadataNamespace = "wso2.attempt"
	HopMetadataKey       = "hop"
	HopFilterName        = "wso2.attempt.hop"
)

var (
	hopSecretOnce sync.Once
	hopSecret     string
)

// HopSecret returns a random value generated once per controller process. The
// per-attempt hop sends it on its request, and the backend hop's local-reply
// mapper only annotates transport failures on requests that carry it, so a
// client calling a route directly never sees the flags.
func HopSecret() string {
	hopSecretOnce.Do(func() {
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			panic(fmt.Sprintf("failover: cannot generate hop secret: %v", err))
		}
		hopSecret = hex.EncodeToString(b)
	})
	return hopSecret
}
