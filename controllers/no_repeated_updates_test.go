/*
 * Licensed to the Apache Software Foundation (ASF) under one or more
 * contributor license agreements.  See the NOTICE file distributed with
 * this work for additional information regarding copyright ownership.
 * The ASF licenses this file to You under the Apache License, Version 2.0
 * (the "License"); you may not use this file except in compliance with
 * the License.  You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package controllers

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	solrv1beta1 "github.com/apache/solr-operator/api/v1beta1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	zkApi "github.com/pravega/zookeeper-operator/api/v1beta1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	netv1 "k8s.io/api/networking/v1"
	policyv1 "k8s.io/api/policy/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Kubernetes fills in defaults for fields that the operator leaves unset. If the operator compares its desired resources
// against them without accounting for that, it sends an Update on every reconcile that changes nothing.
// These specs create each every-option fixture, let the operator settle, make it reconcile once more, and then check,
// for each type of resource the operator manages, that it did not send any such Update.
var _ = FDescribe("No repeated Updates", func() {
	solrClouds := everyOptionSolrClouds()
	for _, variant := range sortedKeys(solrClouds) {
		spec := solrClouds[variant]
		FContext("SolrCloud with "+variant, Ordered, func() {
			solrCloud := &solrv1beta1.SolrCloud{
				ObjectMeta: metav1.ObjectMeta{Name: "foo", Namespace: "default"},
				Spec:       *spec.DeepCopy(),
			}
			usesIngress := spec.SolrAddressability.External != nil && spec.SolrAddressability.External.Method == solrv1beta1.Ingress
			usesPDB := spec.Availability.PodDisruptionBudget.Enabled == nil || *spec.Availability.PodDisruptionBudget.Enabled
			usesProvidedZookeeper := spec.ZookeeperRef != nil && spec.ZookeeperRef.ProvidedZookeeper != nil
			expectNoRepeatedUpdates(solrCloud, false, []managedResourceType{
				{name: "StatefulSet", list: &appsv1.StatefulSetList{}, object: &appsv1.StatefulSet{}, alwaysCreated: true},
				{name: "Services", list: &corev1.ServiceList{}, object: &corev1.Service{}, alwaysCreated: true},
				{name: "ConfigMap", list: &corev1.ConfigMapList{}, object: &corev1.ConfigMap{}, alwaysCreated: true},
				{name: "Ingress", list: &netv1.IngressList{}, object: &netv1.Ingress{}, alwaysCreated: usesIngress},
				{name: "PodDisruptionBudget", list: &policyv1.PodDisruptionBudgetList{}, object: &policyv1.PodDisruptionBudget{}, alwaysCreated: usesPDB},
				{name: "ZookeeperCluster", list: &zkApi.ZookeeperClusterList{}, object: &zkApi.ZookeeperCluster{}, alwaysCreated: usesProvidedZookeeper},
			})
		})
	}

	exporters := everyOptionExporters()
	for _, variant := range sortedKeys(exporters) {
		spec := exporters[variant]
		FContext("SolrPrometheusExporter with "+variant, Ordered, func() {
			exporter := &solrv1beta1.SolrPrometheusExporter{
				ObjectMeta: metav1.ObjectMeta{Name: "foo", Namespace: "default"},
				Spec:       *spec.DeepCopy(),
			}
			usesGeneratedConfigMap := spec.Config != ""
			referencesSolrCloud := spec.SolrReference.Cloud != nil && spec.SolrReference.Cloud.Name != ""
			expectNoRepeatedUpdates(exporter, referencesSolrCloud, []managedResourceType{
				{name: "Deployment", list: &appsv1.DeploymentList{}, object: &appsv1.Deployment{}, alwaysCreated: true},
				{name: "Service", list: &corev1.ServiceList{}, object: &corev1.Service{}, alwaysCreated: true},
				{name: "ConfigMap", list: &corev1.ConfigMapList{}, object: &corev1.ConfigMap{}, alwaysCreated: usesGeneratedConfigMap},
			})
		})
	}
})

// managedResourceType is a type of resource that the operator creates for a SolrCloud or SolrPrometheusExporter
type managedResourceType struct {
	name   string
	list   client.ObjectList
	object client.Object
	// Whether the fixture is expected to make the operator create a resource of this type
	alwaysCreated bool
}

// expectNoRepeatedUpdates adds the specs that check that the operator stops updating the given resource,
// and every type of resource that it creates for it, once they match what the operator wants.
// It must be called in an Ordered container. withSolrCloud also creates the SolrCloud that fixtures can reference by name.
func expectNoRepeatedUpdates(parent client.Object, withSolrCloud bool, resourceTypes []managedResourceType) {
	var (
		// The Updates that did not change anything, by the resource they were sent for
		noOpUpdatesByResource map[string][]string
		// The names of the resources of each type that the operator created for the parent
		managedResources map[string][]string
	)

	BeforeAll(func(ctx context.Context) {
		Expect(reconcilerClient.takeNoOpUpdates()).To(BeEmpty(), "Updates that did not change anything were left over from a previous spec")

		By("creating the objects that the fixture references")
		for _, obj := range everyOptionReferencedObjects(parent.GetNamespace(), withSolrCloud) {
			if err := k8sClient.Create(ctx, obj); !errors.IsAlreadyExists(err) {
				Expect(err).ToNot(HaveOccurred(), "Could not create %T %s", obj, obj.GetName())
			}
		}

		By("creating the " + kindOf(parent))
		Expect(k8sClient.Create(ctx, parent)).To(Succeed())

		By("waiting for the operator to create the resources")
		managedResources = map[string][]string{}
		Eventually(func(g Gomega) {
			for _, resourceType := range resourceTypes {
				names := managedResourceNames(ctx, g, parent, resourceType.list)
				if resourceType.alwaysCreated {
					g.Expect(names).ToNot(BeEmpty(), "The operator should have created a %s for the %s", resourceType.name, kindOf(parent))
				}
				managedResources[resourceType.name] = names
			}
		}).Should(Succeed())

		By("waiting for the operator to stop writing to the resources")
		Eventually(func(g Gomega) {
			writes := reconcilerClient.recorded()
			reconcilerClient.reset()
			g.Expect(writes).To(BeEmpty(), "The operator should stop writing once the resources match what it wants. "+
				"If this times out, the operator is changing a resource back and forth")
		}).WithTimeout(time.Second * 30).Should(Succeed())

		By("reconciling again, without changing the spec")
		// Annotating the resource triggers a reconcile, but does not change what the operator wants its resources to be
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(parent), parent)).To(Succeed())
		orig := parent.DeepCopyObject().(client.Object)
		parent.SetAnnotations(map[string]string{"test.solr.apache.org/reconcile": "again"})
		Expect(k8sClient.Patch(ctx, parent, client.MergeFrom(orig))).To(Succeed())
		// There is nothing to wait for, since a reconcile that does what it should does not write anything
		time.Sleep(time.Second)

		noOpUpdatesByResource = map[string][]string{}
		for _, update := range reconcilerClient.takeNoOpUpdates() {
			resource := strings.TrimPrefix(update, "Update ")
			noOpUpdatesByResource[resource] = append(noOpUpdatesByResource[resource], update)
		}
	})

	AfterAll(func(ctx context.Context) {
		cleanupTest(ctx, parent)
	})

	// takeNoOpUpdates removes and returns the Updates that did not change anything, sent for the given resources
	takeNoOpUpdates := func(object client.Object, names []string) (noOpUpdates []string) {
		for _, name := range names {
			resource := fmt.Sprintf("%T %s/%s", object, parent.GetNamespace(), name)
			noOpUpdates = append(noOpUpdates, noOpUpdatesByResource[resource]...)
			delete(noOpUpdatesByResource, resource)
		}
		return noOpUpdates
	}

	FIt("does not keep updating the "+kindOf(parent), func() {
		Expect(takeNoOpUpdates(parent, []string{parent.GetName()})).To(BeEmpty(), noOpUpdatesMessage)
	})

	for _, resourceType := range resourceTypes {
		FIt("does not keep updating its "+resourceType.name, func() {
			Expect(takeNoOpUpdates(resourceType.object, managedResources[resourceType.name])).To(BeEmpty(), noOpUpdatesMessage)
		})
	}

	// Must be the last spec, so that the others have taken the Updates for the resources they check
	FIt("does not keep updating any other resource", func() {
		var noOpUpdates []string
		for _, updates := range noOpUpdatesByResource {
			noOpUpdates = append(noOpUpdates, updates...)
		}
		Expect(noOpUpdates).To(BeEmpty(), noOpUpdatesMessage)
	})
}

const noOpUpdatesMessage = "The operator sent Updates that did not change anything, so it would send them on every reconcile. " +
	"Look for the \"Update required because field changed\" log just before each one to find the field that is compared wrongly"

// managedResourceNames returns the names of the resources in the list's type that are controlled by the given parent
func managedResourceNames(ctx context.Context, g Gomega, parent client.Object, list client.ObjectList) (names []string) {
	g.Expect(k8sClient.List(ctx, list, client.InNamespace(parent.GetNamespace()))).To(Succeed())
	items, err := meta.ExtractList(list)
	g.Expect(err).ToNot(HaveOccurred())
	for _, item := range items {
		obj := item.(client.Object)
		if metav1.IsControlledBy(obj, parent) {
			names = append(names, obj.GetName())
		}
	}
	sort.Strings(names)
	return names
}

func kindOf(obj client.Object) string {
	return strings.TrimPrefix(fmt.Sprintf("%T", obj), "*v1beta1.")
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
