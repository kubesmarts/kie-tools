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
	duckv1 "knative.dev/pkg/apis/duck/v1"

	operatorapi "github.com/apache/incubator-kie-tools/packages/sonataflow-operator/api/v1alpha08"
	"github.com/apache/incubator-kie-tools/packages/sonataflow-operator/test"
)

func TestIsNamespaceAllowedForReference(t *testing.T) {
	t.Setenv(AllowedReferenceNamespacesEnvVar, "")
	// same namespace, and the defaulted (empty) namespace, never need authorization
	assert.True(t, IsNamespaceAllowedForReference("ns-a", "ns-a"))
	assert.True(t, IsNamespaceAllowedForReference("", "ns-a"))
	// by default any other namespace is rejected
	assert.False(t, IsNamespaceAllowedForReference("ns-b", "ns-a"))

	t.Setenv(AllowedReferenceNamespacesEnvVar, "ns-b, ns-c ,")
	assert.True(t, IsNamespaceAllowedForReference("ns-b", "ns-a"))
	assert.True(t, IsNamespaceAllowedForReference("ns-c", "ns-a"))
	assert.False(t, IsNamespaceAllowedForReference("ns-d", "ns-a"))
	// no partial or wildcard matches
	assert.False(t, IsNamespaceAllowedForReference("ns", "ns-a"))
	assert.False(t, IsNamespaceAllowedForReference("ns-bb", "ns-a"))
	t.Setenv(AllowedReferenceNamespacesEnvVar, "*")
	assert.False(t, IsNamespaceAllowedForReference("ns-b", "ns-a"))
}

func TestValidateReferenceNamespace(t *testing.T) {
	t.Setenv(AllowedReferenceNamespacesEnvVar, "")
	assert.NoError(t, ValidateReferenceNamespace("ns-a", "ns-a"))
	err := ValidateReferenceNamespace("ns-b", "ns-a")
	assert.ErrorContains(t, err, "not allowed")
	assert.ErrorContains(t, err, AllowedReferenceNamespacesEnvVar)

	t.Setenv(AllowedReferenceNamespacesEnvVar, "ns-b")
	assert.NoError(t, ValidateReferenceNamespace("ns-b", "ns-a"))
}

func TestGetWorkflowSinkNamespaceValidation(t *testing.T) {
	brokerRef := func(namespace string) *duckv1.Destination {
		return &duckv1.Destination{Ref: &duckv1.KReference{
			Name: "b", Namespace: namespace, APIVersion: "eventing.knative.dev/v1", Kind: "Broker"}}
	}
	workflow := test.GetVetEventSonataFlow("tenant")
	t.Setenv(AllowedReferenceNamespacesEnvVar, "")

	// workflow sink
	workflow.Spec.Sink = brokerRef("")
	sink, err := GetWorkflowSink(workflow, nil)
	assert.NoError(t, err)
	assert.Equal(t, "tenant", sink.Ref.Namespace) // defaulted to the workflow namespace

	workflow.Spec.Sink = brokerRef("other")
	sink, err = GetWorkflowSink(workflow, nil)
	assert.ErrorContains(t, err, "not allowed")
	assert.Nil(t, sink)

	// platform broker used as sink
	workflow.Spec.Sink = nil
	plf := test.GetBasePlatform()
	plf.Namespace = "tenant"
	plf.Spec.Eventing = &operatorapi.PlatformEventingSpec{Broker: brokerRef("other")}
	sink, err = GetWorkflowSink(workflow, plf)
	assert.ErrorContains(t, err, "not allowed")
	assert.Nil(t, sink)

	// authorized by the administrator
	t.Setenv(AllowedReferenceNamespacesEnvVar, "other")
	sink, err = GetWorkflowSink(workflow, plf)
	assert.NoError(t, err)
	assert.Equal(t, "other", sink.Ref.Namespace)
}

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
