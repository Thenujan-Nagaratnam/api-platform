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

Feature: Usage budget management API
  Background:
    Given the gateway services are running
    And I authenticate using basic auth as "admin"

  Scenario: Create, read, replace, list and delete a usage budget
    When I set header "Content-Type" to "application/json"
    And I send a POST request to the "gateway-controller" service at "/usage-budgets" with body:
      """
      {"id":"it-app-weekly","scope":"application","metric":"tokens","limit":5000000,
       "window":{"type":"calendar","unit":"week","timeZone":"Asia/Colombo"},
       "filters":{"api":["it-api"]},"message":"Weekly budget used."}
      """
    Then the response status should be 201
    And the JSON response field "id" should be "it-app-weekly"
    And the JSON response field "mode" should be "each"

    When I send a GET request to the "gateway-controller" service at "/usage-budgets/it-app-weekly"
    Then the response status should be 200
    And the JSON response field "window.timeZone" should be "Asia/Colombo"

    When I send a PUT request to the "gateway-controller" service at "/usage-budgets/it-app-weekly" with body:
      """
      {"scope":"application","metric":"cost","limit":12.5,"window":{"type":"rolling","duration":"24h"}}
      """
    Then the response status should be 200
    And the JSON response field "metric" should be "cost"

    When I send a GET request to the "gateway-controller" service at "/usage-budgets"
    Then the response status should be 200

    When I send a DELETE request to the "gateway-controller" service at "/usage-budgets/it-app-weekly"
    Then the response status should be 204
    When I send a GET request to the "gateway-controller" service at "/usage-budgets/it-app-weekly"
    Then the response status should be 404

  Scenario: Invalid budgets are rejected
    When I set header "Content-Type" to "application/json"
    And I send a POST request to the "gateway-controller" service at "/usage-budgets" with body:
      """
      {"id":"it-bad","scope":"project","mode":"total","metric":"tokens","limit":1,"window":{"type":"calendar","unit":"day"}}
      """
    Then the response status should be 400
