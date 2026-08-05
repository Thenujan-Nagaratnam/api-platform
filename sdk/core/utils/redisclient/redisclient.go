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

// Package redisclient provides a single, policy-engine-level, process-wide
// registry of shared *redis.Client connections, keyed by connection
// configuration. Any policy that needs Redis calls GetOrCreateClient instead
// of dialing its own - two policy instances (whether from the same policy
// attached to different routes, or two different policies) that declare
// identical connection settings share one underlying connection pool,
// rather than each maintaining a separate one.
//
// This generalizes a connection-pool-dedup pattern (redisConnKey /
// getOrCreateRedisClient) that existed independently, and essentially
// byte-for-byte identically, in three different policies
// (advanced-ratelimit, azure-managed-identity, oauth2-generator) before this
// package existed. See https://github.com/wso2/api-platform/issues/3056.
//
// Deliberately scoped to a single-node *redis.Client only - no TLS, no
// Sentinel, no Cluster support. Every policy that has needed Redis so far
// has converged on this same simple model; centralizing it here is what
// makes it possible to add such support once, for every policy at once, if
// and when a real need for it shows up - see the package-level TODO below.
package redisclient

import (
	"crypto/sha256"
	"encoding/hex"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// connKey identifies a distinct Redis connection configuration. Only the
// fields that actually affect pooling/connection behavior participate -
// notably not KeyPrefix or anything policy-specific, since those live in the
// keys a policy writes, not in the connection itself.
type connKey struct {
	addr         string
	username     string
	passwordHash string // sha256 hex; keeps the secret out of the in-process map key
	db           int
	dialTimeout  time.Duration
	readTimeout  time.Duration
	writeTimeout time.Duration
	poolSize     int
}

// registry is the process-wide table of shared clients. Without it, every
// GetOrCreateClient caller would create a new *redis.Client (a whole
// connection pool) per policy instance and per config reload, leaking pools
// and exploding Redis connections at scale - exactly what this package
// exists to prevent, now across every Redis-using policy at once rather
// than only within one.
var registry = struct {
	mu sync.Mutex
	m  map[connKey]*redis.Client
}{m: make(map[connKey]*redis.Client)}

// hashPassword returns a SHA-256 hex digest of a Redis password, for use in
// the in-process dedup key, so the raw secret never appears there (e.g. in
// a heap dump or a debug pprof trace). Empty stays empty rather than
// hashing the empty string, so an absent password doesn't collide with some
// future config that has an empty-but-present one.
func hashPassword(s string) string {
	if s == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// GetOrCreateClient returns the process-wide shared *redis.Client for these
// connection settings, creating it on first use. Construction always
// succeeds regardless of whether Redis is actually reachable: Redis is
// typically a caching or state-sharing optimization layered over a policy's
// own primary logic, so a transient blip at gateway startup or config
// reload should not by itself prevent the policy from initializing.
// go-redis connects lazily on the first actual command; any error there is
// the caller's to handle (e.g. via that policy's own configurable failure
// mode, the way advanced-ratelimit and oauth2-generator already do).
//
// opts is read only for the fields in connKey - callers remain responsible
// for setting any other *redis.Options field (e.g. MaxRetries) as part of
// building opts before calling this; those fields apply to the client as
// constructed on first use, and are not re-applied on a cache hit.
func GetOrCreateClient(opts *redis.Options) *redis.Client {
	key := connKey{
		addr:         opts.Addr,
		username:     opts.Username,
		passwordHash: hashPassword(opts.Password),
		db:           opts.DB,
		dialTimeout:  opts.DialTimeout,
		readTimeout:  opts.ReadTimeout,
		writeTimeout: opts.WriteTimeout,
		poolSize:     opts.PoolSize,
	}

	registry.mu.Lock()
	defer registry.mu.Unlock()

	if c, ok := registry.m[key]; ok {
		return c
	}

	c := redis.NewClient(opts)
	registry.m[key] = c
	return c
}

// TODO(#3056): if a policy needs TLS, Sentinel, or Cluster support, add it
// here once (mirroring the redis.UniversalClient approach oauth2-generator
// briefly carried and then reverted, specifically so it could be built here
// centrally instead) rather than back in an individual policy.
