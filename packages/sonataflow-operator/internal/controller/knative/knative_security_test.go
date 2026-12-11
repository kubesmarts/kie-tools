/*
 * Licensed to the Apache Software Foundation (ASF) under one
 * or more contributor license agreements.  See the NOTICE file
 * distributed with this work for additional information
 * regarding copyright ownership.  The ASF licenses this file
 * to you under the Apache License, Version 2.0 (the
 * "License"); you may not use this file except in compliance
 * with the License.  You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing,
 * software distributed under the License is distributed on an
 * "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
 * KIND, either express or implied.  See the License for the
 * specific language governing permissions and limitations
 * under the License.
 */

package knative

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"knative.dev/pkg/apis"
)

func TestValidateSinkURL(t *testing.T) {
	ok := []string{
		"http://my-service.my-ns.svc.cluster.local/path",
		"https://example.com",
		"http://10.0.0.5:8080",
	}
	for _, u := range ok {
		parsed, err := apis.ParseURL(u)
		assert.NoError(t, err)
		assert.NoError(t, ValidateSinkURL(parsed), u)
	}
	bad := []string{
		"http://169.254.169.254/latest/meta-data",
		"http://[fe80::1]/",
		"http://127.0.0.1:8080",
		"http://[::1]/",
		"http://0.0.0.0/",
		"ftp://example.com",
		"file:///etc/passwd",
	}
	for _, u := range bad {
		parsed, err := apis.ParseURL(u)
		assert.NoError(t, err)
		assert.Error(t, ValidateSinkURL(parsed), u)
	}
	assert.Error(t, ValidateSinkURL(nil))
}
