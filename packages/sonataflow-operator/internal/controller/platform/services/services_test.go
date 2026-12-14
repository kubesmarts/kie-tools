// Licensed to the Apache Software Foundation (ASF) under one
// or more contributor license agreements.  See the NOTICE file
// distributed with this work for additional information
// regarding copyright ownership.  The ASF licenses this file
// to you under the Apache License, Version 2.0 (the
// "License"); you may not use this file except in compliance
// with the License.  You may obtain a copy of the License at
//
//   http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing,
// software distributed under the License is distributed on an
// "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
// KIND, either express or implied.  See the License for the
// specific language governing permissions and limitations
// under the License.

package services

import (
	"testing"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
	duckv1 "knative.dev/pkg/apis/duck/v1"

	operatorapi "github.com/apache/incubator-kie-tools/packages/sonataflow-operator/api/v1alpha08"
	"github.com/apache/incubator-kie-tools/packages/sonataflow-operator/internal/controller/knative"
	"github.com/apache/incubator-kie-tools/packages/sonataflow-operator/test"
	"github.com/apache/incubator-kie-tools/packages/sonataflow-operator/utils"
)

func TestMergeContainerSpec(t *testing.T) {
	container := &corev1.Container{
		Env: []corev1.EnvVar{{Name: "var1", Value: "value1"}, {Name: "var2", Value: "value2"}},
	}
	containerSpec := &operatorapi.ContainerSpec{
		Env: []corev1.EnvVar{{Name: "var1", Value: "value1Changed"}, {Name: "var3", Value: "value3"}},
	}
	result, err := mergeContainerSpec(container, containerSpec)
	assert.Nil(t, err)
	assert.Len(t, result.Env, 3)
	assert.Equal(t, result.Env[0], corev1.EnvVar{Name: "var1", Value: "value1"})
	assert.Equal(t, result.Env[1], corev1.EnvVar{Name: "var2", Value: "value2"})
	assert.Equal(t, result.Env[2], corev1.EnvVar{Name: "var3", Value: "value3"})
}

func TestMergeContainerPreservingEnvVars(t *testing.T) {
	container1 := &corev1.Container{
		Env: []corev1.EnvVar{{Name: "var1", Value: "value1"}, {Name: "var2", Value: "value2"}},
	}
	container2 := &corev1.Container{
		Env: []corev1.EnvVar{{Name: "var1", Value: "value1Changed"}, {Name: "var3", Value: "value3"}},
	}
	err := mergeContainerPreservingEnvVars(container1, container2)
	assert.Nil(t, err)
	assert.Len(t, container1.Env, 3)
	assert.Equal(t, container1.Env[0], corev1.EnvVar{Name: "var1", Value: "value1"})
	assert.Equal(t, container1.Env[1], corev1.EnvVar{Name: "var2", Value: "value2"})
	assert.Equal(t, container1.Env[2], corev1.EnvVar{Name: "var3", Value: "value3"})
}

func newBrokerRef(name, namespace string) *duckv1.Destination {
	return &duckv1.Destination{Ref: &duckv1.KReference{
		Name: name, Namespace: namespace, APIVersion: "eventing.knative.dev/v1", Kind: "Broker"}}
}

func TestGenerateKnativeResourcesCrossNamespaceRequiresAdministratorAuthorization(t *testing.T) {
	const platformNamespace = "tenant"
	const otherNamespace = "other"

	newPlatform := func() *operatorapi.SonataFlowPlatform {
		plf := test.GetBasePlatformWithBroker()
		plf.Namespace = platformNamespace
		plf.Spec.Services = &operatorapi.ServicesPlatformSpec{
			DataIndex:  &operatorapi.DataIndexServiceSpec{},
			JobService: &operatorapi.JobServiceServiceSpec{},
		}
		return plf
	}
	setBrokers := func(namespaces ...string) {
		builder := test.NewKogitoClientBuilderWithOpenShift()
		for _, ns := range namespaces {
			builder = builder.WithRuntimeObjects(test.GetDefaultBroker(ns))
		}
		utils.SetClient(builder.Build())
	}

	tests := []struct {
		name     string
		handler  func(plf *operatorapi.SonataFlowPlatform) PlatformServiceHandler
		setup    func(plf *operatorapi.SonataFlowPlatform)
		expected int
	}{
		{
			name:    "data index source broker",
			handler: NewDataIndexHandler,
			setup: func(plf *operatorapi.SonataFlowPlatform) {
				plf.Spec.Services.DataIndex.Source = newBrokerRef("default", otherNamespace)
			},
			expected: 7,
		},
		{
			name:    "data index platform broker",
			handler: NewDataIndexHandler,
			setup: func(plf *operatorapi.SonataFlowPlatform) {
				plf.Spec.Eventing.Broker = newBrokerRef("default", otherNamespace)
			},
			expected: 7,
		},
		{
			name:    "job service source broker",
			handler: NewJobServiceHandler,
			setup: func(plf *operatorapi.SonataFlowPlatform) {
				plf.Spec.Services.JobService.Source = newBrokerRef("default", otherNamespace)
				plf.Spec.Services.JobService.Sink = newBrokerRef("default", platformNamespace)
			},
			expected: 3,
		},
		{
			name:    "job service sink broker",
			handler: NewJobServiceHandler,
			setup: func(plf *operatorapi.SonataFlowPlatform) {
				plf.Spec.Services.JobService.Source = newBrokerRef("default", platformNamespace)
				plf.Spec.Services.JobService.Sink = newBrokerRef("default", otherNamespace)
			},
			expected: 3,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name+" is rejected by default", func(t *testing.T) {
			t.Setenv(knative.AllowedReferenceNamespacesEnvVar, "")
			setBrokers(platformNamespace, otherNamespace)
			plf := newPlatform()
			tt.setup(plf)
			objs, event, err := tt.handler(plf).GenerateKnativeResources(plf, map[string]string{})
			assert.ErrorContains(t, err, "not allowed")
			assert.Empty(t, objs)
			if assert.NotNil(t, event) {
				assert.Equal(t, corev1.EventTypeWarning, event.Type)
				assert.Contains(t, event.Message, knative.AllowedReferenceNamespacesEnvVar)
			}
		})
		t.Run(tt.name+" is accepted when the administrator allows the namespace", func(t *testing.T) {
			t.Setenv(knative.AllowedReferenceNamespacesEnvVar, otherNamespace)
			setBrokers(platformNamespace, otherNamespace)
			plf := newPlatform()
			tt.setup(plf)
			objs, event, err := tt.handler(plf).GenerateKnativeResources(plf, map[string]string{})
			assert.NoError(t, err)
			assert.Nil(t, event)
			assert.Len(t, objs, tt.expected)
		})
	}
}

func TestGenerateKnativeResourcesSameNamespaceNeedsNoAuthorization(t *testing.T) {
	t.Setenv(knative.AllowedReferenceNamespacesEnvVar, "")
	utils.SetClient(test.NewKogitoClientBuilderWithOpenShift().WithRuntimeObjects(test.GetDefaultBroker("tenant")).Build())
	plf := test.GetBasePlatformWithBroker()
	plf.Namespace = "tenant"
	plf.Spec.Eventing.Broker = newBrokerRef("default", "")
	plf.Spec.Services = &operatorapi.ServicesPlatformSpec{
		DataIndex:  &operatorapi.DataIndexServiceSpec{},
		JobService: &operatorapi.JobServiceServiceSpec{},
	}
	for _, handler := range []PlatformServiceHandler{NewDataIndexHandler(plf), NewJobServiceHandler(plf)} {
		objs, event, err := handler.GenerateKnativeResources(plf, map[string]string{})
		assert.NoError(t, err)
		assert.Nil(t, event)
		assert.NotEmpty(t, objs)
	}
}
