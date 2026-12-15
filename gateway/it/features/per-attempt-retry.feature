# --------------------------------------------------------------------
# Copyright (c) 2026, WSO2 LLC. (https://www.wso2.com).
#
# WSO2 LLC. licenses this file to you under the Apache License,
# Version 2.0 (the "License"); you may not use this file except
# in compliance with the License.
# You may obtain a copy of the License at
#
# http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing,
# software distributed under the License is distributed on an
# "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
# KIND, either express or implied.  See the License for the
# specific language governing permissions and limitations
# under the License.
# --------------------------------------------------------------------

# The per-attempt retry hop (specs/004-per-attempt-retry-hop). The retrying
# policy here, retry-on-status, is known to the gateway only through its
# policy definition's retryBehavior block.

@per-attempt-retry
Feature: A policy retries through the gateway's per-attempt hop without gateway changes

  Background:
    Given the gateway services are running
    And I authenticate using basic auth as "admin"

  Scenario: A retrying policy gets a second attempt and the client sees its answer
    When I deploy an API with the following configuration:
      """
      apiVersion: gateway.api-platform.wso2.com/v1
      kind: RestApi
      metadata:
        name: par-retry
      spec:
        displayName: par-retry
        version: v1.0
        context: /par-retry/$version
        upstream:
          main:
            url: http://mock-llm-openai-a:8080
        operations:
          - method: POST
            path: /chat/completions
            policies:
              - name: retry-on-status
                version: v1
                params:
                  enabled: true
                  status: 418
                  attempts: 2
          - method: GET
            path: /health
      """
    Then the response should be successful
    And I wait for the endpoint "http://localhost:8080/par-retry/v1.0/chat/completions" to be ready with method "POST" and body '{"model":"m","messages":[]}'
    And I reset the mock LLMs
    And the mock LLM "openai-a" is set to "seq:status:418,ok"
    When I send a POST request to "http://localhost:8080/par-retry/v1.0/chat/completions" with body:
      """
      {"model": "m", "messages": []}
      """
    Then the response status code should be 200
    And the response header "x-retry-attempt" should be "2"
    And the response header "x-wso2-attempt-retry" should not exist
    And the mock LLM "openai-a" should have received 2 requests
    And the mock LLM "openai-a" last request header "x-retry-attempt" should be "2"
    And the mock LLM "openai-a" last request should not have header "x-wso2-attempt-scope"
    And the mock LLM "openai-a" last request should not have header "x-wso2-attempt-hop"
    And the mock LLM "openai-a" last request should not have header "x-wso2-attempt-chain"
    Given I authenticate using basic auth as "admin"
    When I delete the API "par-retry"
    Then the response should be successful

  Scenario: A retrying policy with retrying switched off leaves the operation unsplit
    When I deploy an API with the following configuration:
      """
      apiVersion: gateway.api-platform.wso2.com/v1
      kind: RestApi
      metadata:
        name: par-off
      spec:
        displayName: par-off
        version: v1.0
        context: /par-off/$version
        upstream:
          main:
            url: http://mock-llm-openai-a:8080
        operations:
          - method: POST
            path: /chat/completions
            policies:
              - name: retry-on-status
                version: v1
                params:
                  enabled: false
                  status: 418
                  attempts: 2
      """
    Then the response should be successful
    And I wait for the endpoint "http://localhost:8080/par-off/v1.0/chat/completions" to be ready with method "POST" and body '{"model":"m","messages":[]}'
    And I reset the mock LLMs
    And the mock LLM "openai-a" is set to "status:418"
    When I send a POST request to "http://localhost:8080/par-off/v1.0/chat/completions" with body:
      """
      {"model": "m", "messages": []}
      """
    Then the response status code should be 418
    And the mock LLM "openai-a" should have received 1 request
    Given I authenticate using basic auth as "admin"
    When I delete the API "par-off"
    Then the response should be successful

  Scenario: A policy never gets more attempts than it declared
    When I deploy an API with the following configuration:
      """
      apiVersion: gateway.api-platform.wso2.com/v1
      kind: RestApi
      metadata:
        name: par-cap
      spec:
        displayName: par-cap
        version: v1.0
        context: /par-cap/$version
        upstream:
          main:
            url: http://mock-llm-openai-a:8080
        operations:
          - method: POST
            path: /chat/completions
            policies:
              - name: retry-on-status
                version: v1
                params:
                  enabled: true
                  status: 418
                  attempts: 2
      """
    Then the response should be successful
    And I wait for the endpoint "http://localhost:8080/par-cap/v1.0/chat/completions" to be ready with method "POST" and body '{"model":"m","messages":[]}'
    And I reset the mock LLMs
    And the mock LLM "openai-a" is set to "status:418"
    When I send a POST request to "http://localhost:8080/par-cap/v1.0/chat/completions" with body:
      """
      {"model": "m", "messages": []}
      """
    Then the response status code should be 418
    And the response header "x-retry-attempt" should be "2"
    And the mock LLM "openai-a" should have received 2 requests
    Given I authenticate using basic auth as "admin"
    When I delete the API "par-cap"
    Then the response should be successful

  Scenario: Attempt headers a client sends are removed and change nothing
    When I deploy an API with the following configuration:
      """
      apiVersion: gateway.api-platform.wso2.com/v1
      kind: RestApi
      metadata:
        name: par-forge
      spec:
        displayName: par-forge
        version: v1.0
        context: /par-forge/$version
        upstream:
          main:
            url: http://mock-llm-openai-a:8080
        operations:
          - method: POST
            path: /chat/completions
            policies:
              - name: retry-on-status
                version: v1
                params:
                  enabled: true
                  status: 418
                  attempts: 2
      """
    Then the response should be successful
    And I wait for the endpoint "http://localhost:8080/par-forge/v1.0/chat/completions" to be ready with method "POST" and body '{"model":"m","messages":[]}'
    And I reset the mock LLMs
    When I send a POST request to "http://localhost:8080/par-forge/v1.0/chat/completions" with header "x-wso2-attempt-retry" value "forged" with body:
      """
      {"model": "m", "messages": []}
      """
    Then the response status code should be 200
    And the mock LLM "openai-a" should have received 1 request
    And the mock LLM "openai-a" last request should not have header "x-wso2-attempt-retry"
    Given I authenticate using basic auth as "admin"
    When I delete the API "par-forge"
    Then the response should be successful

  # ==================== OAuth2 refresh as a policy-only change (US3) ====================
  # oauth2-generator declares retryBehavior in its definition; the gateway has
  # no code for it. mock-oauth2-idp's /protected rejects tokens issued before
  # minToken, standing in for a backend whose IdP rotated the cached token.

  Scenario: A 401 for a rotated token is resent once with a new token
    When I deploy an API with the following configuration:
      """
      apiVersion: gateway.api-platform.wso2.com/v1
      kind: RestApi
      metadata:
        name: par-oauth-refresh
      spec:
        displayName: par-oauth-refresh
        version: v1.0
        context: /par-oauth-refresh/$version
        upstream:
          main:
            url: http://mock-oauth2-idp:9601
        operations:
          - method: GET
            path: /protected
            policies:
              - name: oauth2-generator
                version: v0
                params:
                  # ttl=3600 keeps the token clear of the default expiryBuffer.
                  tokenEndpoint: http://mock-oauth2-idp:9601/oauth2/token?ttl=3600
                  clientId: test-client
                  clientSecret: test-secret
                  retryOnUnauthorized: true
          - method: GET
            path: /healthz
      """
    Then the response should be successful
    And I wait for the endpoint "http://localhost:8080/par-oauth-refresh/v1.0/healthz" to be ready
    When I send a POST request to the "mock-oauth2-idp" service at "/debug/reset" with body:
      """
      {}
      """
    When I send a POST request to the "mock-oauth2-idp" service at "/debug/protected" with body:
      """
      {"minToken": 2}
      """
    When I send a GET request to "http://localhost:8080/par-oauth-refresh/v1.0/protected"
    Then the response status code should be 200
    And the JSON response field "tokenSeq" should be 2
    When I send a GET request to the "mock-oauth2-idp" service at "/debug/stats"
    Then the JSON response field "tokenRequestCount" should be 2
    And the JSON response field "protectedRequestCount" should be 2
    Given I authenticate using basic auth as "admin"
    When I delete the API "par-oauth-refresh"
    Then the response should be successful

  Scenario: Concurrent requests rejected with the same token share one refresh
    When I deploy an API with the following configuration:
      """
      apiVersion: gateway.api-platform.wso2.com/v1
      kind: RestApi
      metadata:
        name: par-oauth-burst
      spec:
        displayName: par-oauth-burst
        version: v1.0
        context: /par-oauth-burst/$version
        upstream:
          main:
            url: http://mock-oauth2-idp:9601
        operations:
          - method: GET
            path: /protected
            policies:
              - name: oauth2-generator
                version: v0
                params:
                  # ttl=3600 keeps the token clear of the default expiryBuffer.
                  tokenEndpoint: http://mock-oauth2-idp:9601/oauth2/token?ttl=3600
                  clientId: test-client
                  clientSecret: test-secret
                  retryOnUnauthorized: true
          - method: GET
            path: /healthz
      """
    Then the response should be successful
    And I wait for the endpoint "http://localhost:8080/par-oauth-burst/v1.0/healthz" to be ready
    When I send a POST request to the "mock-oauth2-idp" service at "/debug/reset" with body:
      """
      {}
      """
    When I send a GET request to "http://localhost:8080/par-oauth-burst/v1.0/protected"
    Then the response status code should be 200
    When I send a POST request to the "mock-oauth2-idp" service at "/debug/protected" with body:
      """
      {"minToken": 2}
      """
    When I send 50 concurrent GET requests to "http://localhost:8080/par-oauth-burst/v1.0/protected"
    Then all concurrent responses should have status code 200
    When I send a GET request to the "mock-oauth2-idp" service at "/debug/stats"
    Then the JSON response field "tokenRequestCount" should be 2
    Given I authenticate using basic auth as "admin"
    When I delete the API "par-oauth-burst"
    Then the response should be successful

  Scenario: A new token rejected too ends in a fixed gateway error after two attempts
    When I deploy an API with the following configuration:
      """
      apiVersion: gateway.api-platform.wso2.com/v1
      kind: RestApi
      metadata:
        name: par-oauth-reject
      spec:
        displayName: par-oauth-reject
        version: v1.0
        context: /par-oauth-reject/$version
        upstream:
          main:
            url: http://mock-oauth2-idp:9601
        operations:
          - method: GET
            path: /protected
            policies:
              - name: oauth2-generator
                version: v0
                params:
                  # ttl=3600 keeps the token clear of the default expiryBuffer.
                  tokenEndpoint: http://mock-oauth2-idp:9601/oauth2/token?ttl=3600
                  clientId: test-client
                  clientSecret: test-secret
                  retryOnUnauthorized: true
          - method: GET
            path: /healthz
      """
    Then the response should be successful
    And I wait for the endpoint "http://localhost:8080/par-oauth-reject/v1.0/healthz" to be ready
    When I send a POST request to the "mock-oauth2-idp" service at "/debug/reset" with body:
      """
      {}
      """
    When I send a POST request to the "mock-oauth2-idp" service at "/debug/protected" with body:
      """
      {"minToken": 999}
      """
    When I send a GET request to "http://localhost:8080/par-oauth-reject/v1.0/protected"
    Then the response status code should be 502
    And the response body should contain "upstream_auth_failed"
    And the response body should not contain "invalid_token"
    And the response header "x-wso2-attempt-retry" should not exist
    When I send a GET request to the "mock-oauth2-idp" service at "/debug/stats"
    Then the JSON response field "tokenRequestCount" should be 2
    And the JSON response field "protectedRequestCount" should be 2
    Given I authenticate using basic auth as "admin"
    When I delete the API "par-oauth-reject"
    Then the response should be successful

  Scenario: A 403 is not retried
    When I deploy an API with the following configuration:
      """
      apiVersion: gateway.api-platform.wso2.com/v1
      kind: RestApi
      metadata:
        name: par-oauth-forbidden
      spec:
        displayName: par-oauth-forbidden
        version: v1.0
        context: /par-oauth-forbidden/$version
        upstream:
          main:
            url: http://mock-oauth2-idp:9601
        operations:
          - method: GET
            path: /protected
            policies:
              - name: oauth2-generator
                version: v0
                params:
                  # ttl=3600 keeps the token clear of the default expiryBuffer.
                  tokenEndpoint: http://mock-oauth2-idp:9601/oauth2/token?ttl=3600
                  clientId: test-client
                  clientSecret: test-secret
                  retryOnUnauthorized: true
          - method: GET
            path: /healthz
      """
    Then the response should be successful
    And I wait for the endpoint "http://localhost:8080/par-oauth-forbidden/v1.0/healthz" to be ready
    When I send a POST request to the "mock-oauth2-idp" service at "/debug/reset" with body:
      """
      {}
      """
    When I send a POST request to the "mock-oauth2-idp" service at "/debug/protected" with body:
      """
      {"status": 403}
      """
    When I send a GET request to "http://localhost:8080/par-oauth-forbidden/v1.0/protected"
    Then the response status code should be 403
    When I send a GET request to the "mock-oauth2-idp" service at "/debug/stats"
    Then the JSON response field "tokenRequestCount" should be 1
    And the JSON response field "protectedRequestCount" should be 1
    Given I authenticate using basic auth as "admin"
    When I delete the API "par-oauth-forbidden"
    Then the response should be successful

  Scenario: With retryOnUnauthorized off a 401 reaches the client and the next request refreshes
    When I deploy an API with the following configuration:
      """
      apiVersion: gateway.api-platform.wso2.com/v1
      kind: RestApi
      metadata:
        name: par-oauth-off
      spec:
        displayName: par-oauth-off
        version: v1.0
        context: /par-oauth-off/$version
        upstream:
          main:
            url: http://mock-oauth2-idp:9601
        operations:
          - method: GET
            path: /protected
            policies:
              - name: oauth2-generator
                version: v0
                params:
                  # ttl=3600 keeps the token clear of the default expiryBuffer.
                  tokenEndpoint: http://mock-oauth2-idp:9601/oauth2/token?ttl=3600
                  clientId: test-client
                  clientSecret: test-secret
          - method: GET
            path: /healthz
      """
    Then the response should be successful
    And I wait for the endpoint "http://localhost:8080/par-oauth-off/v1.0/healthz" to be ready
    When I send a POST request to the "mock-oauth2-idp" service at "/debug/reset" with body:
      """
      {}
      """
    When I send a POST request to the "mock-oauth2-idp" service at "/debug/protected" with body:
      """
      {"minToken": 2}
      """
    When I send a GET request to "http://localhost:8080/par-oauth-off/v1.0/protected"
    Then the response status code should be 401
    When I send a GET request to "http://localhost:8080/par-oauth-off/v1.0/protected"
    Then the response status code should be 200
    When I send a GET request to the "mock-oauth2-idp" service at "/debug/stats"
    Then the JSON response field "tokenRequestCount" should be 2
    And the JSON response field "protectedRequestCount" should be 2
    Given I authenticate using basic auth as "admin"
    When I delete the API "par-oauth-off"
    Then the response should be successful

  # ==================== Two retrying policies on one operation (US4) ====================

  Scenario: model-failover and OAuth2 refresh share one operation's attempts
    When I create this LLM provider:
      """
      apiVersion: gateway.api-platform.wso2.com/v1
      kind: LlmProvider
      metadata:
        name: par-combo
      spec:
        displayName: par-combo
        version: v1.0
        template: openai
        context: /par-combo
        upstream:
          url: http://mock-llm-openai-a:8080
          auth:
            type: api-key
            header: Authorization
            value: Bearer par-combo-key
        accessControl:
          mode: allow_all
        operationPolicies:
          - name: model-failover
            version: v0
            paths:
              - path: /chat/completions
                methods: [POST]
                params:
                  chains:
                    - primary: {model: gpt-a1}
                      fallbacks:
                        - model: gpt-a2
          - name: oauth2-generator
            version: v0
            paths:
              - path: /chat/completions
                methods: [POST]
                params:
                  tokenEndpoint: http://mock-oauth2-idp:9601/oauth2/token?ttl=3600
                  clientId: test-client
                  clientSecret: test-secret
                  headerName: X-Upstream-Token
                  retryOnUnauthorized: true
      """
    Then the response status code should be 201
    And I wait for the endpoint "http://localhost:8080/par-combo/chat/completions" to be ready with method "POST" and body '{"model":"client","messages":[]}'
    And I reset the mock LLMs
    When I send a POST request to the "mock-oauth2-idp" service at "/debug/reset" with body:
      """
      {}
      """
    # gpt-a1 rejects the cached token, then fails with 503 on the new one;
    # gpt-a2 serves. The OAuth2 retry repeats gpt-a1 rather than moving on.
    And the mock LLM "openai-a" is set to "seq:status:401,status:503,ok"
    When I send a POST request to "http://localhost:8080/par-combo/chat/completions" with body:
      """
      {"model": "gpt-a1", "messages": [{"role": "user", "content": "hi"}]}
      """
    Then the response status code should be 200
    And the response header "x-wso2-attempt-retry" should not exist
    And the mock LLM "openai-a" should have received 3 requests
    And the mock LLM "openai-a" last request body should contain "gpt-a2"
    And the mock LLM "openai-a" last request header "Authorization" should be "Bearer par-combo-key"
    When I send a GET request to the "mock-oauth2-idp" service at "/debug/stats"
    Then the JSON response field "tokenRequestCount" should be 1
    Given I authenticate using basic auth as "admin"
    When I send a DELETE request to the "gateway-controller" service at "/llm-providers/par-combo"
    Then the response should be successful

  Scenario: Retrying policies that together exceed the gateway's retry cap are rejected
    When I create this LLM provider:
      """
      apiVersion: gateway.api-platform.wso2.com/v1
      kind: LlmProvider
      metadata:
        name: par-cap
      spec:
        displayName: par-cap
        version: v1.0
        template: openai
        context: /par-cap
        upstream:
          url: http://mock-llm-openai-a:8080
        accessControl:
          mode: allow_all
        operationPolicies:
          - name: model-failover
            version: v0
            paths:
              - path: /chat/completions
                methods: [POST]
                params:
                  chains:
                    - primary: {model: m0}
                      fallbacks:
                        - {model: m1}
                        - {model: m2}
                        - {model: m3}
                        - {model: m4}
                        - {model: m5}
                        - {model: m6}
                        - {model: m7}
                        - {model: m8}
                        - {model: m9}
          - name: oauth2-generator
            version: v0
            paths:
              - path: /chat/completions
                methods: [POST]
                params:
                  tokenEndpoint: http://mock-oauth2-idp:9601/oauth2/token
                  clientId: test-client
                  clientSecret: test-secret
                  retryOnUnauthorized: true
          - name: retry-on-status
            version: v1
            paths:
              - path: /chat/completions
                methods: [POST]
                params:
                  enabled: true
                  status: 418
                  attempts: 2
      """
    Then the response status code should be 400
    And the response body should contain "11 retries"
    And the response body should contain "at most 10"

  # ==================== Per-attempt policies that don't retry (US5) ====================

  Scenario: A per-attempt signer signs each attempt afresh while retrying is another policy's
    When I deploy an API with the following configuration:
      """
      apiVersion: gateway.api-platform.wso2.com/v1
      kind: RestApi
      metadata:
        name: par-sign
      spec:
        displayName: par-sign
        version: v1.0
        context: /par-sign/$version
        upstream:
          main:
            url: http://mock-llm-openai-a:8080
        operations:
          - method: POST
            path: /chat/completions
            policies:
              - name: retry-on-status
                version: v1
                params:
                  enabled: true
                  status: 418
                  attempts: 2
              - name: sign-per-attempt
                version: v1
                params:
                  key: 0123456789abcdef0123456789abcdef
          - method: GET
            path: /health
      """
    Then the response should be successful
    And I wait for the endpoint "http://localhost:8080/par-sign/v1.0/chat/completions" to be ready with method "POST" and body '{"model":"m","messages":[]}'
    And I reset the mock LLMs
    And the mock LLM "openai-a" is set to "seq:status:418,ok"
    When I send a POST request to "http://localhost:8080/par-sign/v1.0/chat/completions" with body:
      """
      {"model": "m", "messages": []}
      """
    Then the response status code should be 200
    And the mock LLM "openai-a" should have received 2 requests
    And the mock LLM "openai-a" last request header "x-retry-attempt" should be "2"
    And the mock LLM "openai-a" last request header "x-signature" should contain ",a=2,v1="
    Given I authenticate using basic auth as "admin"
    When I delete the API "par-sign"
    Then the response should be successful
