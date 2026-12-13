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

	solrv1beta1 "github.com/apache/solr-operator/api/v1beta1"
	"github.com/apache/solr-operator/controllers/util"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// expectEvent waits until at least one Event of the given type and reason has been recorded against
// the given object. Events are matched on the involved object's UID so that events left over from
// other specs (cleanupTest does not delete Events) cannot cause a false positive.
func expectEvent(ctx context.Context, involvedObject client.Object, eventType, reason string, additionalOffset ...int) {
	EventuallyWithOffset(resolveOffset(additionalOffset), func(g Gomega) {
		eventList := &corev1.EventList{}
		g.Expect(k8sClient.List(ctx, eventList, client.InNamespace(involvedObject.GetNamespace()))).To(Succeed())
		found := false
		for i := range eventList.Items {
			e := &eventList.Items[i]
			if e.InvolvedObject.UID == involvedObject.GetUID() && e.Type == eventType && e.Reason == reason {
				found = true
				break
			}
		}
		g.Expect(found).To(BeTrue(), fmt.Sprintf("expected a %q event with reason %q on %s/%s", eventType, reason, involvedObject.GetNamespace(), involvedObject.GetName()))
	}).Should(Succeed())
}

var _ = FDescribe("SolrCloud controller - Events", func() {
	var (
		solrCloud *solrv1beta1.SolrCloud
	)

	BeforeEach(func() {
		solrCloud = &solrv1beta1.SolrCloud{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "events",
				Namespace: "default",
			},
			Spec: solrv1beta1.SolrCloudSpec{
				ZookeeperRef: &solrv1beta1.ZookeeperRef{
					ConnectionInfo: &solrv1beta1.ZookeeperConnectionInfo{
						InternalConnectionString: "host:7271",
					},
				},
			},
		}
	})

	AfterEach(func(ctx context.Context) {
		cleanupTest(ctx, solrCloud)
	})

	FContext("with a scheduled restart configured", func() {
		BeforeEach(func() {
			solrCloud.Spec.UpdateStrategy = solrv1beta1.SolrUpdateStrategy{
				RestartSchedule: "@every 10h",
			}
		})

		FIt("records a RestartScheduled event on the SolrCloud", func(ctx context.Context) {
			By("creating the SolrCloud")
			Expect(k8sClient.Create(ctx, solrCloud)).To(Succeed())

			By("waiting for the SolrCloud to be fully defaulted")
			expectSolrCloudWithChecks(ctx, solrCloud, func(g Gomega, found *solrv1beta1.SolrCloud) {
				g.Expect(found.WithDefaults(logger)).To(BeFalse(), "The SolrCloud spec should not need to be defaulted eventually")
			})

			By("checking that a RestartScheduled event was recorded")
			expectEvent(ctx, solrCloud, corev1.EventTypeNormal, "RestartScheduled")
		})
	})

	FContext("with a provided ConfigMap that is missing the required keys", func() {
		var providedConfigMap *corev1.ConfigMap

		BeforeEach(func() {
			providedConfigMap = &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "invalid-provided-config",
					Namespace: solrCloud.Namespace,
				},
				// Neither "solr.xml" nor "log4j2.xml" is present, which is invalid.
				Data: map[string]string{"unrelated-key": "unrelated-value"},
			}
			solrCloud.Spec.CustomSolrKubeOptions = solrv1beta1.CustomSolrKubeOptions{
				ConfigMapOptions: &solrv1beta1.ConfigMapOptions{
					ProvidedConfigMap: providedConfigMap.Name,
				},
			}
		})

		FIt("records an InvalidConfigMap event on the SolrCloud", func(ctx context.Context) {
			By("creating the invalid ConfigMap")
			Expect(k8sClient.Create(ctx, providedConfigMap)).To(Succeed())

			By("creating the SolrCloud")
			Expect(k8sClient.Create(ctx, solrCloud)).To(Succeed())

			By("waiting for the SolrCloud to be fully defaulted")
			expectSolrCloudWithChecks(ctx, solrCloud, func(g Gomega, found *solrv1beta1.SolrCloud) {
				g.Expect(found.WithDefaults(logger)).To(BeFalse(), "The SolrCloud spec should not need to be defaulted eventually")
			})

			By("checking that an InvalidConfigMap event was recorded")
			expectEvent(ctx, solrCloud, corev1.EventTypeWarning, "InvalidConfigMap")
		})
	})

	FContext("with a provided ConfigMap whose solr.xml is missing the port placeholder", func() {
		var providedConfigMap *corev1.ConfigMap

		BeforeEach(func() {
			providedConfigMap = &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "invalid-solrxml-config",
					Namespace: solrCloud.Namespace,
				},
				// solr.xml is present but does not contain the required port placeholder.
				Data: map[string]string{"solr.xml": "<solr></solr>"},
			}
			solrCloud.Spec.CustomSolrKubeOptions = solrv1beta1.CustomSolrKubeOptions{
				ConfigMapOptions: &solrv1beta1.ConfigMapOptions{
					ProvidedConfigMap: providedConfigMap.Name,
				},
			}
		})

		FIt("records an InvalidConfigMap event on the SolrCloud", func(ctx context.Context) {
			By("creating the invalid ConfigMap")
			Expect(k8sClient.Create(ctx, providedConfigMap)).To(Succeed())

			By("creating the SolrCloud")
			Expect(k8sClient.Create(ctx, solrCloud)).To(Succeed())

			By("waiting for the SolrCloud to be fully defaulted")
			expectSolrCloudWithChecks(ctx, solrCloud, func(g Gomega, found *solrv1beta1.SolrCloud) {
				g.Expect(found.WithDefaults(logger)).To(BeFalse(), "The SolrCloud spec should not need to be defaulted eventually")
			})

			By("checking that an InvalidConfigMap event was recorded")
			expectEvent(ctx, solrCloud, corev1.EventTypeWarning, "InvalidConfigMap")
		})
	})

	FContext("when podPort is changed on an existing SolrCloud", func() {
		FIt("records a PodPortChangeNotSupported event and stops reconciling until podPort is set back", func(ctx context.Context) {
			By("creating the SolrCloud")
			Expect(k8sClient.Create(ctx, solrCloud)).To(Succeed())

			By("waiting for the StatefulSet with the default podPort")
			expectStatefulSetWithChecks(ctx, solrCloud, solrCloud.StatefulSetName(), func(g Gomega, found *appsv1.StatefulSet) {
				port, hasPort := util.DeployedSolrPodPort(found)
				g.Expect(hasPort).To(BeTrue(), "The Solr container has no client port")
				g.Expect(port).To(Equal(8983), "The StatefulSet should use the default podPort")
			})

			By("changing podPort, and a pod annotation along with it")
			expectSolrCloudWithChecks(ctx, solrCloud, func(g Gomega, found *solrv1beta1.SolrCloud) {
				found.Spec.SolrAddressability.PodPort = 8984
				found.Spec.CustomSolrKubeOptions.PodOptions = &solrv1beta1.PodOptions{Annotations: map[string]string{"podport-test": "changed"}}
				g.Expect(k8sClient.Update(ctx, found)).To(Succeed(), "Change podPort and a pod annotation of the SolrCloud")
			})

			By("checking that a PodPortChangeNotSupported event was recorded")
			expectEvent(ctx, solrCloud, corev1.EventTypeWarning, "PodPortChangeNotSupported")

			By("checking that the StatefulSet is not changed at all")
			expectStatefulSetWithConsistentChecks(ctx, solrCloud, solrCloud.StatefulSetName(), func(g Gomega, found *appsv1.StatefulSet) {
				port, _ := util.DeployedSolrPodPort(found)
				g.Expect(port).To(Equal(8983), "The StatefulSet podPort should not change")
				g.Expect(found.Spec.Template.Annotations).ToNot(HaveKey("podport-test"), "The SolrCloud should not be reconciled while podPort differs")
			})

			By("setting podPort back, after which the other change is applied")
			expectSolrCloudWithChecks(ctx, solrCloud, func(g Gomega, found *solrv1beta1.SolrCloud) {
				found.Spec.SolrAddressability.PodPort = 8983
				g.Expect(k8sClient.Update(ctx, found)).To(Succeed(), "Set podPort of the SolrCloud back")
			})
			expectStatefulSetWithChecks(ctx, solrCloud, solrCloud.StatefulSetName(), func(g Gomega, found *appsv1.StatefulSet) {
				g.Expect(found.Spec.Template.Annotations).To(HaveKeyWithValue("podport-test", "changed"), "The SolrCloud should be reconciled again")
			})
		})
	})

	FContext("on Solr 10 with a provided solr.xml that contains hostContext", func() {
		var providedConfigMap *corev1.ConfigMap

		BeforeEach(func() {
			providedConfigMap = &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "solr9-solrxml-config",
					Namespace: solrCloud.Namespace,
				},
				Data: map[string]string{"solr.xml": `<solr><solrcloud><str name="hostContext">${hostContext:solr}</str>` +
					`<int name="hostPort">${solr.port.advertise:80}</int></solrcloud></solr>`},
			}
			solrCloud.Spec.SolrImage = &solrv1beta1.ContainerImage{Tag: "10.0.0"}
			solrCloud.Spec.CustomSolrKubeOptions = solrv1beta1.CustomSolrKubeOptions{
				ConfigMapOptions: &solrv1beta1.ConfigMapOptions{
					ProvidedConfigMap: providedConfigMap.Name,
				},
			}
		})

		FIt("records an InvalidConfigMap event but still reconciles the SolrCloud", func(ctx context.Context) {
			By("creating the ConfigMap")
			Expect(k8sClient.Create(ctx, providedConfigMap)).To(Succeed())

			By("creating the SolrCloud")
			Expect(k8sClient.Create(ctx, solrCloud)).To(Succeed())

			By("checking that an InvalidConfigMap event was recorded")
			expectEvent(ctx, solrCloud, corev1.EventTypeWarning, "InvalidConfigMap")

			By("checking that the StatefulSet was still created")
			expectStatefulSet(ctx, solrCloud, solrCloud.StatefulSetName())
		})
	})
})

var _ = FDescribe("SolrPrometheusExporter controller - Events", func() {
	var (
		solrPrometheusExporter *solrv1beta1.SolrPrometheusExporter
	)

	BeforeEach(func() {
		solrPrometheusExporter = &solrv1beta1.SolrPrometheusExporter{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "events",
				Namespace: "default",
			},
			Spec: solrv1beta1.SolrPrometheusExporterSpec{
				SolrReference: solrv1beta1.SolrReference{
					Cloud: &solrv1beta1.SolrCloudReference{
						ZookeeperConnectionInfo: &solrv1beta1.ZookeeperConnectionInfo{
							InternalConnectionString: "host:2181",
						},
					},
				},
				RestartSchedule: "@every 10h",
			},
		}
	})

	AfterEach(func(ctx context.Context) {
		cleanupTest(ctx, solrPrometheusExporter)
	})

	FIt("records a RestartScheduled event on the SolrPrometheusExporter", func(ctx context.Context) {
		By("creating the SolrPrometheusExporter")
		Expect(k8sClient.Create(ctx, solrPrometheusExporter)).To(Succeed())

		By("waiting for the SolrPrometheusExporter to be fully defaulted")
		expectSolrPrometheusExporterWithChecks(ctx, solrPrometheusExporter, func(g Gomega, found *solrv1beta1.SolrPrometheusExporter) {
			g.Expect(found.WithDefaults()).To(BeFalse(), "The SolrPrometheusExporter spec should not need to be defaulted eventually")
		})

		By("checking that a RestartScheduled event was recorded")
		expectEvent(ctx, solrPrometheusExporter, corev1.EventTypeNormal, "RestartScheduled")
	})

	FContext("with a provided ConfigMap missing the required key", func() {
		var providedConfigMap *corev1.ConfigMap

		BeforeEach(func() {
			providedConfigMap = &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "invalid-exporter-config",
					Namespace: solrPrometheusExporter.Namespace,
				},
				// The required exporter config key is absent, which is invalid.
				Data: map[string]string{"unrelated-key": "unrelated-value"},
			}
			solrPrometheusExporter.Spec.CustomKubeOptions = solrv1beta1.CustomExporterKubeOptions{
				ConfigMapOptions: &solrv1beta1.ConfigMapOptions{
					ProvidedConfigMap: providedConfigMap.Name,
				},
			}
		})

		FIt("records an InvalidConfigMap event on the SolrPrometheusExporter", func(ctx context.Context) {
			By("creating the invalid ConfigMap")
			Expect(k8sClient.Create(ctx, providedConfigMap)).To(Succeed())

			By("creating the SolrPrometheusExporter")
			Expect(k8sClient.Create(ctx, solrPrometheusExporter)).To(Succeed())

			By("checking that an InvalidConfigMap event was recorded")
			expectEvent(ctx, solrPrometheusExporter, corev1.EventTypeWarning, "InvalidConfigMap")
		})
	})

	FContext("with a Solr 10 image", func() {
		BeforeEach(func() {
			solrPrometheusExporter.Spec.Image = &solrv1beta1.ContainerImage{Tag: "10.0.0"}
		})

		FIt("records an UnsupportedSolrVersion event and creates no Deployment", func(ctx context.Context) {
			By("creating the SolrPrometheusExporter")
			Expect(k8sClient.Create(ctx, solrPrometheusExporter)).To(Succeed())

			By("checking that an UnsupportedSolrVersion event was recorded")
			expectEvent(ctx, solrPrometheusExporter, corev1.EventTypeWarning, "UnsupportedSolrVersion")

			By("checking that no Deployment or Service was created")
			expectNoDeployment(ctx, solrPrometheusExporter, solrPrometheusExporter.MetricsDeploymentName())
			expectNoService(ctx, solrPrometheusExporter, solrPrometheusExporter.MetricsServiceName(), "Metrics Service should not exist for a Solr 10 exporter")
		})
	})

	FContext("referencing a SolrCloud that is upgraded to Solr 10", func() {
		var solrCloud *solrv1beta1.SolrCloud

		BeforeEach(func(ctx context.Context) {
			solrCloud = &solrv1beta1.SolrCloud{
				ObjectMeta: metav1.ObjectMeta{Name: "events-cloud", Namespace: solrPrometheusExporter.Namespace},
				Spec: solrv1beta1.SolrCloudSpec{
					SolrImage: &solrv1beta1.ContainerImage{Tag: "9.10.0"},
					ZookeeperRef: &solrv1beta1.ZookeeperRef{
						ConnectionInfo: &solrv1beta1.ZookeeperConnectionInfo{InternalConnectionString: "host:2181"},
					},
				},
			}
			Expect(k8sClient.Create(ctx, solrCloud)).To(Succeed())
			solrPrometheusExporter.Spec.SolrReference = solrv1beta1.SolrReference{
				Cloud: &solrv1beta1.SolrCloudReference{Name: solrCloud.Name},
			}
		})

		FIt("keeps the existing Deployment unchanged, marks the exporter not ready and records an UnsupportedSolrVersion event", func(ctx context.Context) {
			By("creating the SolrPrometheusExporter")
			Expect(k8sClient.Create(ctx, solrPrometheusExporter)).To(Succeed())

			By("waiting for the Solr 9 Deployment and marking it ready")
			deploymentName := solrPrometheusExporter.MetricsDeploymentName()
			// Earlier specs use the same exporter name, so make sure to update this exporter's Deployment
			Eventually(func(g Gomega) {
				deployment := &appsv1.Deployment{}
				g.Expect(k8sClient.Get(ctx, resourceKey(solrPrometheusExporter, deploymentName), deployment)).To(Succeed())
				g.Expect(deployment.OwnerReferences).To(ContainElement(HaveField("UID", solrPrometheusExporter.UID)))
				g.Expect(deployment.Spec.Template.Spec.Containers[0].Image).To(HaveSuffix(":9.10.0"))
				deployment.Status.Replicas = 1
				deployment.Status.ReadyReplicas = 1
				g.Expect(k8sClient.Status().Update(ctx, deployment)).To(Succeed())
			}).Should(Succeed())
			expectSolrPrometheusExporterWithChecks(ctx, solrPrometheusExporter, func(g Gomega, found *solrv1beta1.SolrPrometheusExporter) {
				g.Expect(found.Status.Ready).To(BeTrue(), "The exporter should be ready while its Deployment is ready")
			})

			By("upgrading the SolrCloud to Solr 10")
			Eventually(func(g Gomega) {
				found := &solrv1beta1.SolrCloud{}
				g.Expect(k8sClient.Get(ctx, resourceKey(solrCloud, solrCloud.Name), found)).To(Succeed())
				found.Spec.SolrImage.Tag = "10.0.0"
				g.Expect(k8sClient.Update(ctx, found)).To(Succeed())
			}).Should(Succeed())

			By("checking the event, the exporter status and the unchanged Deployment")
			expectEvent(ctx, solrPrometheusExporter, corev1.EventTypeWarning, "UnsupportedSolrVersion")
			expectSolrPrometheusExporterWithChecks(ctx, solrPrometheusExporter, func(g Gomega, found *solrv1beta1.SolrPrometheusExporter) {
				g.Expect(found.Status.Ready).To(BeFalse(), "The exporter should not be ready once its SolrCloud runs Solr 10")
			})
			expectDeploymentWithConsistentChecks(ctx, solrPrometheusExporter, deploymentName, func(g Gomega, found *appsv1.Deployment) {
				g.Expect(found.Spec.Template.Spec.Containers[0].Image).To(HaveSuffix(":9.10.0"), "The existing Deployment should not be updated")
			})
		})
	})
})
