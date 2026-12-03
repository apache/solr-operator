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
	"encoding/json"
	solrv1beta1 "github.com/apache/solr-operator/api/v1beta1"
	"github.com/apache/solr-operator/controllers/util"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

var _ = FDescribe("SolrCloud controller - Storage", func() {
	var (
		solrCloud *solrv1beta1.SolrCloud
	)

	BeforeEach(func() {
		solrCloud = &solrv1beta1.SolrCloud{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "foo",
				Namespace: "default",
			},
			Spec: solrv1beta1.SolrCloudSpec{
				ZookeeperRef: &solrv1beta1.ZookeeperRef{
					ConnectionInfo: &solrv1beta1.ZookeeperConnectionInfo{
						InternalConnectionString: "host:7271",
					},
				},
				SolrJavaMem: "-Xmx4G",
				SolrOpts:    "extra-opts",
				CustomSolrKubeOptions: solrv1beta1.CustomSolrKubeOptions{
					PodOptions: &solrv1beta1.PodOptions{
						EnvVariables:       extraVars,
						PodSecurityContext: &testPodSecurityContext,
						Volumes:            extraVolumes,
						Affinity:           testAffinity,
						Resources:          testResources,
					},
				},
			},
		}
	})

	JustBeforeEach(func(ctx context.Context) {
		By("creating the SolrCloud")
		Expect(k8sClient.Create(ctx, solrCloud)).To(Succeed())

		By("defaulting the missing SolrCloud values")
		expectSolrCloudWithChecks(ctx, solrCloud, func(g Gomega, found *solrv1beta1.SolrCloud) {
			g.Expect(found.WithDefaults(logger)).To(BeFalse(), "The SolrCloud spec should not need to be defaulted eventually")
		})
	})

	AfterEach(func(ctx context.Context) {
		cleanupTest(ctx, solrCloud)
	})

	FContext("Persistent Data - Custom name & labels", func() {
		BeforeEach(func() {
			solrCloud.Spec.StorageOptions = solrv1beta1.SolrDataStorageOptions{
				PersistentStorage: &solrv1beta1.SolrPersistentDataStorageOptions{
					VolumeReclaimPolicy: solrv1beta1.VolumeReclaimPolicyRetain,
					PersistentVolumeClaimTemplate: solrv1beta1.PersistentVolumeClaimTemplate{
						ObjectMeta: solrv1beta1.TemplateMeta{
							Name:   "other-data-1",
							Labels: map[string]string{"base": "here"},
						},
						Spec: corev1.PersistentVolumeClaimSpec{
							Resources: corev1.VolumeResourceRequirements{
								Requests: corev1.ResourceList{
									corev1.ResourceStorage: resource.MustParse("5Gi"),
								},
							},
						},
					},
				},
			}
		})
		FIt("has the correct resources", func(ctx context.Context) {
			By("testing the SolrCloud finalizers")
			expectSolrCloudWithConsistentChecks(ctx, solrCloud, func(g Gomega, found *solrv1beta1.SolrCloud) {
				g.Expect(found.GetFinalizers()).To(HaveLen(0), "The solrcloud should have no finalizers when the reclaim policy is Retain")
			})

			By("testing the Solr StatefulSet PVC Spec")
			expectStatefulSetWithChecks(ctx, solrCloud, solrCloud.StatefulSetName(), func(g Gomega, found *appsv1.StatefulSet) {
				g.Expect(found.Spec.Template.Spec.Volumes).To(HaveLen(3), "Pod has wrong number of volumes")
				g.Expect(found.Spec.VolumeClaimTemplates[0].Name).To(Equal(solrCloud.Spec.StorageOptions.PersistentStorage.PersistentVolumeClaimTemplate.ObjectMeta.Name), "Data volume claim doesn't exist")
				g.Expect(found.Spec.VolumeClaimTemplates[0].Labels[util.SolrPVCTechnologyLabel]).To(Equal("solr-cloud"), "PVC Technology label doesn't match")
				g.Expect(found.Spec.VolumeClaimTemplates[0].Labels[util.SolrPVCStorageLabel]).To(Equal("data"), "PVC Storage label doesn't match")
				g.Expect(found.Spec.VolumeClaimTemplates[0].Labels[util.SolrPVCInstanceLabel]).To(Equal(solrCloud.Name), "PVC Instance label doesn't match")
				g.Expect(found.Spec.VolumeClaimTemplates[0].Labels["base"]).To(Equal("here"), "Additional PVC label doesn't match")
				g.Expect(found.Spec.Template.Spec.Containers[0].VolumeMounts[0].Name).To(Equal(found.Spec.VolumeClaimTemplates[0].Name), "Custom PVC name not used in volume mount")
				g.Expect(found.Spec.Template.Spec.Containers[0].VolumeMounts[1]).To(Equal(corev1.VolumeMount{Name: "solr-xml", MountPath: "/var/solr/data/solr.xml", SubPath: util.SolrXmlFile, ReadOnly: true}), "The solr.xml must be mounted into the Solr home directory via a subPath")
				g.Expect(found.Spec.Template.Spec.ReadinessGates).To(Not(ContainElement(corev1.PodReadinessGate{ConditionType: util.SolrReplicasNotEvictedReadinessCondition})), "Persistent Data using Pods should not have a readiness gate to evict replicas.")
				g.Expect(found.Spec.Template.Spec.ReadinessGates).To(ContainElement(corev1.PodReadinessGate{ConditionType: util.SolrIsNotStoppedReadinessCondition}), "All pods should contain the isNotStopped readinessGate.")
			})
		})
	})

	FContext("Persistent Data - PVC Delete on Reclaim", func() {
		BeforeEach(func() {
			solrCloud.Spec.StorageOptions = solrv1beta1.SolrDataStorageOptions{
				PersistentStorage: &solrv1beta1.SolrPersistentDataStorageOptions{
					VolumeReclaimPolicy: solrv1beta1.VolumeReclaimPolicyDelete,
					PersistentVolumeClaimTemplate: solrv1beta1.PersistentVolumeClaimTemplate{
						ObjectMeta: solrv1beta1.TemplateMeta{
							Name:   "other-data-2",
							Labels: map[string]string{"base": "here"},
						},
						Spec: corev1.PersistentVolumeClaimSpec{
							Resources: corev1.VolumeResourceRequirements{
								Requests: corev1.ResourceList{
									corev1.ResourceStorage: resource.MustParse("5Gi"),
								},
							},
						},
					},
				},
			}
		})
		FIt("has the correct resources", func(ctx context.Context) {
			By("testing the SolrCloud finalizers")
			expectSolrCloudWithChecks(ctx, solrCloud, func(g Gomega, found *solrv1beta1.SolrCloud) {
				g.Expect(found.GetFinalizers()).To(HaveLen(1), "The solrcloud should have no finalizers when the reclaim policy is Retain")
				g.Expect(found.GetFinalizers()[0]).To(Equal(util.SolrStorageFinalizer), "Incorrect finalizer set for deleting persistent storage.")
			})

			By("testing the Solr StatefulSet PVC Spec")
			expectStatefulSetWithChecks(ctx, solrCloud, solrCloud.StatefulSetName(), func(g Gomega, found *appsv1.StatefulSet) {
				g.Expect(found.Spec.Template.Spec.Volumes).To(HaveLen(3), "Pod has wrong number of volumes")
				g.Expect(found.Spec.VolumeClaimTemplates[0].Name).To(Equal(solrCloud.Spec.StorageOptions.PersistentStorage.PersistentVolumeClaimTemplate.ObjectMeta.Name), "Data volume claim doesn't exist")
				g.Expect(found.Spec.VolumeClaimTemplates[0].Labels[util.SolrPVCTechnologyLabel]).To(Equal("solr-cloud"), "PVC Technology label doesn't match")
				g.Expect(found.Spec.VolumeClaimTemplates[0].Labels[util.SolrPVCStorageLabel]).To(Equal("data"), "PVC Storage label doesn't match")
				g.Expect(found.Spec.VolumeClaimTemplates[0].Labels[util.SolrPVCInstanceLabel]).To(Equal(solrCloud.Name), "PVC Instance label doesn't match")
				g.Expect(found.Spec.VolumeClaimTemplates[0].Labels["base"]).To(Equal("here"), "Additional PVC label doesn't match")
				g.Expect(found.Spec.Template.Spec.Containers[0].VolumeMounts[0].Name).To(Equal(found.Spec.VolumeClaimTemplates[0].Name), "Custom PVC name not used in volume mount")
				g.Expect(found.Spec.Template.Spec.Containers[0].VolumeMounts[1]).To(Equal(corev1.VolumeMount{Name: "solr-xml", MountPath: "/var/solr/data/solr.xml", SubPath: util.SolrXmlFile, ReadOnly: true}), "The solr.xml must be mounted into the Solr home directory via a subPath")
				g.Expect(found.Spec.Template.Spec.ReadinessGates).To(Not(ContainElement(corev1.PodReadinessGate{ConditionType: util.SolrReplicasNotEvictedReadinessCondition})), "Persistent Data using Pods should not have a readiness gate to evict replicas.")
				g.Expect(found.Spec.Template.Spec.ReadinessGates).To(ContainElement(corev1.PodReadinessGate{ConditionType: util.SolrIsNotStoppedReadinessCondition}), "All pods should contain the isNotStopped readinessGate.")
			})

			By("ensuring that the PVCs are deleted and the finalizer is removed when the SolrCloud is deleted")
			Expect(k8sClient.Delete(ctx, solrCloud)).To(Succeed(), "Could not delete solrCloud")

			Eventually(func() error {
				return k8sClient.Get(ctx, resourceKey(solrCloud, solrCloud.Name), &solrv1beta1.SolrCloud{})
			}).Should(MatchError("solrclouds.solr.apache.org \""+solrCloud.Name+"\" not found"), "Cloud has not been deleted, thus the finalizers have not been removed from the object.")
		})
	})

	FContext("Persistent Data - Scale up after PVC expansion", func() {
		BeforeEach(func() {
			solrCloud.Spec.StorageOptions = solrv1beta1.SolrDataStorageOptions{
				PersistentStorage: &solrv1beta1.SolrPersistentDataStorageOptions{
					PersistentVolumeClaimTemplate: solrv1beta1.PersistentVolumeClaimTemplate{
						Spec: corev1.PersistentVolumeClaimSpec{
							Resources: corev1.VolumeResourceRequirements{
								Requests: corev1.ResourceList{
									corev1.ResourceStorage: resource.MustParse("1Gi"),
								},
							},
						},
					},
				},
			}
		})
		var (
			statefulSetKey      types.NamespacedName
			savedStatefulSetKey types.NamespacedName
			originalStatefulSet *appsv1.StatefulSet
			deletedStatefulSet  *appsv1.StatefulSet
		)
		JustBeforeEach(func(ctx context.Context) {
			statefulSetKey = resourceKey(solrCloud, solrCloud.StatefulSetName())
			savedStatefulSetKey = resourceKey(solrCloud, util.SavedStatefulSetConfigMapName(solrCloud.StatefulSetName()))
			originalStatefulSet = &appsv1.StatefulSet{}
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, statefulSetKey, originalStatefulSet)).To(Succeed())
				g.Expect(originalStatefulSet.Spec.VolumeClaimTemplates[0].Spec.Resources.Requests.Storage().String()).To(Equal("1Gi"))
			}).Should(Succeed())

			By("expanding the data PVCs")
			Eventually(func(g Gomega) {
				found := &solrv1beta1.SolrCloud{}
				g.Expect(k8sClient.Get(ctx, resourceKey(solrCloud, solrCloud.Name), found)).To(Succeed())
				found.Spec.StorageOptions.PersistentStorage.PersistentVolumeClaimTemplate.Spec.Resources.Requests[corev1.ResourceStorage] = resource.MustParse("2Gi")
				g.Expect(k8sClient.Update(ctx, found)).To(Succeed())
			}).Should(Succeed())

			By("waiting for the StatefulSet to be deleted with its pods orphaned")
			// There is no garbage collector in the test environment, so the StatefulSet stays in this state
			deletedStatefulSet = &appsv1.StatefulSet{}
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, statefulSetKey, deletedStatefulSet)).To(Succeed())
				g.Expect(deletedStatefulSet.UID).To(Equal(originalStatefulSet.UID))
				g.Expect(deletedStatefulSet.DeletionTimestamp).ToNot(BeNil(), "StatefulSet is not being deleted after the PVC expansion")
				g.Expect(deletedStatefulSet.Finalizers).To(ConsistOf(metav1.FinalizerOrphanDependents, util.SolrStatefulSetRecreateFinalizer))
			}).Should(Succeed())
		})
		expectNoSavedStatefulSet := func(ctx context.Context) {
			Eventually(func() error {
				return k8sClient.Get(ctx, savedStatefulSetKey, &corev1.ConfigMap{})
			}).Should(Satisfy(errors.IsNotFound), "The ConfigMap that saves the StatefulSet has not been deleted")
		}
		FIt("recreates the StatefulSet with the expanded size in its volumeClaimTemplates", func(ctx context.Context) {
			By("orphaning the pods, and queueing a cluster operation")
			deletedStatefulSet.Annotations[util.ClusterOpsRetryQueueAnnotation] = `[{"operation":"BalanceReplicas","lastStartTime":"2024-01-01T00:00:00Z","metadata":"test"}]`
			controllerutil.RemoveFinalizer(deletedStatefulSet, metav1.FinalizerOrphanDependents)
			Expect(k8sClient.Update(ctx, deletedStatefulSet)).To(Succeed())

			By("checking the new StatefulSet")
			Eventually(func(g Gomega) {
				found := &appsv1.StatefulSet{}
				g.Expect(k8sClient.Get(ctx, statefulSetKey, found)).To(Succeed())
				g.Expect(found.UID).ToNot(Equal(originalStatefulSet.UID), "StatefulSet has not been recreated")
				g.Expect(found.DeletionTimestamp).To(BeNil())
				g.Expect(found.Finalizers).To(BeEmpty())
				g.Expect(found.Spec.VolumeClaimTemplates[0].Spec.Resources.Requests.Storage().String()).To(Equal("2Gi"), "New pods would not get the expanded PVC size")
				g.Expect(found.Annotations).To(HaveKeyWithValue(util.StorageMinimumSizeAnnotation, "2Gi"))
				g.Expect(found.Spec.Template.Annotations).To(HaveKeyWithValue(util.StorageMinimumSizeAnnotation, "2Gi"))
				g.Expect(found.Spec.Replicas).To(Equal(originalStatefulSet.Spec.Replicas))
				g.Expect(found.OwnerReferences).To(HaveLen(1))
				g.Expect(found.OwnerReferences[0].Name).To(Equal(solrCloud.Name), "New StatefulSet is not owned by the SolrCloud")
				clusterOp, err := GetCurrentClusterOp(found)
				g.Expect(err).ToNot(HaveOccurred())
				clusterOpQueue, err := GetClusterOpRetryQueue(found)
				g.Expect(err).ToNot(HaveOccurred())
				g.Expect(clusterOp != nil || len(clusterOpQueue) > 0).To(BeTrue(), "The queued cluster operation was lost in the recreation")
			}).Should(Succeed())
			expectNoSavedStatefulSet(ctx)
		})
		FIt("creates the saved StatefulSet when the recreation was interrupted after the StatefulSet was released", func(ctx context.Context) {
			By("saving a StatefulSet and releasing the deleted one, like an operator that is then interrupted")
			savedStatefulSet := &appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name:            deletedStatefulSet.Name,
					Namespace:       deletedStatefulSet.Namespace,
					Labels:          deletedStatefulSet.Labels,
					Annotations:     util.MergeLabelsOrAnnotations(deletedStatefulSet.Annotations, map[string]string{"test": "saved"}),
					OwnerReferences: deletedStatefulSet.OwnerReferences,
				},
				Spec: *deletedStatefulSet.Spec.DeepCopy(),
			}
			savedStatefulSet.Spec.Replicas = new(int32(2))
			savedJson, err := json.Marshal(savedStatefulSet)
			Expect(err).ToNot(HaveOccurred())
			Expect(k8sClient.Create(ctx, &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{Name: savedStatefulSetKey.Name, Namespace: savedStatefulSetKey.Namespace},
				Data:       map[string]string{util.SavedStatefulSetConfigMapKey: string(savedJson)},
			})).To(Succeed())
			deletedStatefulSet.Finalizers = nil
			Expect(k8sClient.Update(ctx, deletedStatefulSet)).To(Succeed())

			By("checking that the saved StatefulSet is created, instead of one generated from the SolrCloud")
			Eventually(func(g Gomega) {
				found := &appsv1.StatefulSet{}
				g.Expect(k8sClient.Get(ctx, statefulSetKey, found)).To(Succeed())
				g.Expect(found.UID).ToNot(Equal(originalStatefulSet.UID), "StatefulSet has not been recreated")
				g.Expect(found.Annotations).To(HaveKeyWithValue("test", "saved"))
				g.Expect(found.Spec.Replicas).To(HaveValue(BeEquivalentTo(2)), "The replicas of the StatefulSet were not kept")
			}).Should(Succeed())
			expectNoSavedStatefulSet(ctx)
		})
		FIt("deletes the orphaned pods when the SolrCloud is deleted during the recreation", func(ctx context.Context) {
			By("creating an orphaned pod and a pod that is still owned")
			newPod := func(name string) *corev1.Pod {
				return &corev1.Pod{
					ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: solrCloud.Namespace, Labels: deletedStatefulSet.Spec.Template.Labels},
					Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "solr", Image: "solr"}}},
				}
			}
			orphanedPod := newPod(solrCloud.GetSolrPodName(0))
			Expect(k8sClient.Create(ctx, orphanedPod)).To(Succeed())
			ownedPod := newPod(solrCloud.GetSolrPodName(1))
			Expect(controllerutil.SetControllerReference(deletedStatefulSet, ownedPod, k8sClient.Scheme())).To(Succeed())
			Expect(k8sClient.Create(ctx, ownedPod)).To(Succeed())

			By("deleting the SolrCloud and orphaning the pods")
			Expect(k8sClient.Delete(ctx, solrCloud)).To(Succeed())
			controllerutil.RemoveFinalizer(deletedStatefulSet, metav1.FinalizerOrphanDependents)
			Expect(k8sClient.Update(ctx, deletedStatefulSet)).To(Succeed())

			By("checking that the StatefulSet is released and not replaced, and only the orphaned pod is deleted")
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, statefulSetKey, &appsv1.StatefulSet{})).To(Satisfy(errors.IsNotFound), "The StatefulSet has not been released")
				g.Expect(k8sClient.Get(ctx, resourceKey(solrCloud, orphanedPod.Name), &corev1.Pod{})).To(Satisfy(errors.IsNotFound), "The orphaned pod has not been deleted")
			}).Should(Succeed())
			Consistently(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, statefulSetKey, &appsv1.StatefulSet{})).To(Satisfy(errors.IsNotFound), "The StatefulSet has been replaced")
				g.Expect(k8sClient.Get(ctx, resourceKey(solrCloud, ownedPod.Name), &corev1.Pod{})).To(Succeed(), "A pod that is still owned has been deleted")
			}).Should(Succeed())
			expectNoSavedStatefulSet(ctx)
		})
	})

	FContext("Persistent Data - PVC Delete on Reclaim with a deleted provided ConfigMap", func() {
		var providedConfigMap *corev1.ConfigMap

		BeforeEach(func(ctx context.Context) {
			providedConfigMap = &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "provided-config-deleted-first",
					Namespace: solrCloud.Namespace,
				},
				Data: map[string]string{
					util.SolrXmlFile: "<solr><int name=\"hostPort\">${solr.port.advertise:80}</int></solr>",
				},
			}
			Expect(k8sClient.Create(ctx, providedConfigMap)).To(Succeed())

			solrCloud.Spec.CustomSolrKubeOptions.ConfigMapOptions = &solrv1beta1.ConfigMapOptions{
				ProvidedConfigMap: providedConfigMap.Name,
			}
			solrCloud.Spec.StorageOptions = solrv1beta1.SolrDataStorageOptions{
				PersistentStorage: &solrv1beta1.SolrPersistentDataStorageOptions{
					VolumeReclaimPolicy: solrv1beta1.VolumeReclaimPolicyDelete,
					PersistentVolumeClaimTemplate: solrv1beta1.PersistentVolumeClaimTemplate{
						Spec: corev1.PersistentVolumeClaimSpec{
							Resources: corev1.VolumeResourceRequirements{
								Requests: corev1.ResourceList{
									corev1.ResourceStorage: resource.MustParse("5Gi"),
								},
							},
						},
					},
				},
			}
		})
		// dataClaim carries the StatefulSet selector labels; otherClaim only shares the cloud label and must survive.
		createClaims := func(ctx context.Context) (dataClaim, otherClaim *corev1.PersistentVolumeClaim) {
			claim := func(name string, labels map[string]string) *corev1.PersistentVolumeClaim {
				pvc := &corev1.PersistentVolumeClaim{
					ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: solrCloud.Namespace, Labels: labels},
					Spec: corev1.PersistentVolumeClaimSpec{
						AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
						Resources: corev1.VolumeResourceRequirements{
							Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("5Gi")},
						},
					},
				}
				Expect(k8sClient.Create(ctx, pvc)).To(Succeed())
				// envtest has no controller to drop the pvc-protection finalizer, so clear it to really remove the PVC.
				DeferCleanup(func(ctx context.Context) {
					found := &corev1.PersistentVolumeClaim{}
					if err := k8sClient.Get(ctx, resourceKey(solrCloud, name), found); errors.IsNotFound(err) {
						return
					}
					found.Finalizers = nil
					Expect(k8sClient.Update(ctx, found)).To(Succeed())
					_ = k8sClient.Delete(ctx, found)
				})
				return pvc
			}
			return claim("data-"+solrCloud.StatefulSetName()+"-0", util.SolrCloudSelectorLabels(solrCloud)), claim(solrCloud.Name+"-other-claim", solrCloud.SharedLabels())
		}

		deleteCloudAndCheckClaims := func(ctx context.Context, dataClaim, otherClaim *corev1.PersistentVolumeClaim) {
			By("deleting the SolrCloud")
			Expect(k8sClient.Delete(ctx, solrCloud)).To(Succeed(), "Could not delete solrCloud")

			Eventually(func() error {
				return k8sClient.Get(ctx, resourceKey(solrCloud, solrCloud.Name), &solrv1beta1.SolrCloud{})
			}).Should(MatchError("solrclouds.solr.apache.org \""+solrCloud.Name+"\" not found"), "Cloud has not been deleted, thus the finalizers have not been removed from the object.")

			// envtest runs no controller manager, so a deleted PVC may linger with only the pvc-protection finalizer.
			found := &corev1.PersistentVolumeClaim{}
			err := k8sClient.Get(ctx, resourceKey(solrCloud, dataClaim.Name), found)
			if err == nil {
				Expect(found.DeletionTimestamp).ToNot(BeNil(), "The Solr data PVC was not deleted")
			} else {
				Expect(errors.IsNotFound(err)).To(BeTrue(), "Unexpected error getting the Solr data PVC: %v", err)
			}

			Expect(k8sClient.Get(ctx, resourceKey(solrCloud, otherClaim.Name), found)).To(Succeed(), "A PVC outside the StatefulSet selector was deleted")
			Expect(found.DeletionTimestamp).To(BeNil(), "A PVC outside the StatefulSet selector was deleted")
		}

		FIt("removes the finalizer and the data PVCs even though the provided ConfigMap no longer exists", func(ctx context.Context) {
			By("waiting for the storage finalizer to be added")
			expectSolrCloudWithChecks(ctx, solrCloud, func(g Gomega, found *solrv1beta1.SolrCloud) {
				g.Expect(found.GetFinalizers()).To(ContainElement(util.SolrStorageFinalizer), "Storage finalizer was not added")
			})
			expectStatefulSet(ctx, solrCloud, solrCloud.StatefulSetName())
			dataClaim, otherClaim := createClaims(ctx)

			By("deleting the provided ConfigMap before the SolrCloud, as Helm can do")
			Expect(k8sClient.Delete(ctx, providedConfigMap)).To(Succeed())

			deleteCloudAndCheckClaims(ctx, dataClaim, otherClaim)
		})

		FIt("removes only the Solr data PVCs when the StatefulSet is already gone", func(ctx context.Context) {
			By("waiting for the storage finalizer to be added")
			expectSolrCloudWithChecks(ctx, solrCloud, func(g Gomega, found *solrv1beta1.SolrCloud) {
				g.Expect(found.GetFinalizers()).To(ContainElement(util.SolrStorageFinalizer), "Storage finalizer was not added")
			})
			statefulSet := expectStatefulSet(ctx, solrCloud, solrCloud.StatefulSetName())
			dataClaim, otherClaim := createClaims(ctx)

			By("deleting the provided ConfigMap, so the reconcile cannot recreate the StatefulSet")
			Expect(k8sClient.Delete(ctx, providedConfigMap)).To(Succeed())

			By("deleting the StatefulSet before the SolrCloud, as foreground deletion can do")
			Expect(k8sClient.Delete(ctx, statefulSet)).To(Succeed())
			Eventually(func() bool {
				return errors.IsNotFound(k8sClient.Get(ctx, resourceKey(solrCloud, statefulSet.Name), &appsv1.StatefulSet{}))
			}).Should(BeTrue(), "The StatefulSet was not deleted")

			deleteCloudAndCheckClaims(ctx, dataClaim, otherClaim)
		})
	})

	FContext("Ephemeral Data - Default", func() {
		BeforeEach(func() {
			solrCloud.Spec.StorageOptions = solrv1beta1.SolrDataStorageOptions{
				EphemeralStorage: &solrv1beta1.SolrEphemeralDataStorageOptions{},
			}
		})
		FIt("has the correct resources", func(ctx context.Context) {
			By("testing the SolrCloud finalizers")
			expectSolrCloudWithConsistentChecks(ctx, solrCloud, func(g Gomega, found *solrv1beta1.SolrCloud) {
				g.Expect(found.GetFinalizers()).To(HaveLen(0), "The solrcloud should have no finalizers when ephemeral storage is used")
			})

			By("testing the Solr StatefulSet Spec")
			expectStatefulSetWithChecks(ctx, solrCloud, solrCloud.StatefulSetName(), func(g Gomega, found *appsv1.StatefulSet) {
				g.Expect(found.Spec.Template.Spec.Volumes).To(HaveLen(4), "Pod has wrong number of volumes")
				g.Expect(found.Spec.VolumeClaimTemplates).To(HaveLen(0), "No data volume claims should exist when using ephemeral storage")
				dataVolume := found.Spec.Template.Spec.Volumes[2]
				g.Expect(dataVolume.EmptyDir).To(Not(BeNil()), "The data volume should be an empty-dir.")
				g.Expect(dataVolume.HostPath).To(BeNil(), "The data volume should not be a hostPath volume.")
				g.Expect(found.Spec.Template.Spec.Containers[0].VolumeMounts[0].Name).To(Equal(dataVolume.Name), "Ephemeral Data volume name not used in volume mount")
				g.Expect(found.Spec.Template.Spec.Containers[0].VolumeMounts[1]).To(Equal(corev1.VolumeMount{Name: "solr-xml", MountPath: "/var/solr/data/solr.xml", SubPath: util.SolrXmlFile, ReadOnly: true}), "The solr.xml must be mounted into the Solr home directory via a subPath")
				g.Expect(found.Spec.Template.Spec.ReadinessGates).To(ContainElement(corev1.PodReadinessGate{ConditionType: util.SolrReplicasNotEvictedReadinessCondition}), "Ephemeral Data using Pods should have a readiness gate to evict replicas.")
				g.Expect(found.Spec.Template.Spec.ReadinessGates).To(ContainElement(corev1.PodReadinessGate{ConditionType: util.SolrIsNotStoppedReadinessCondition}), "All pods should contain the isNotStopped readinessGate.")
			})
		})
	})

	FContext("Ephemeral Data - Nil EmptyDir", func() {
		BeforeEach(func() {
			solrCloud.Spec.StorageOptions = solrv1beta1.SolrDataStorageOptions{
				EphemeralStorage: &solrv1beta1.SolrEphemeralDataStorageOptions{
					EmptyDir: nil,
				},
			}
		})
		FIt("has the correct resources", func(ctx context.Context) {
			By("testing the SolrCloud finalizers")
			expectSolrCloudWithConsistentChecks(ctx, solrCloud, func(g Gomega, found *solrv1beta1.SolrCloud) {
				g.Expect(found.GetFinalizers()).To(HaveLen(0), "The solrcloud should have no finalizers when ephemeral storage is used")
			})

			By("testing the Solr StatefulSet Spec")
			expectStatefulSetWithChecks(ctx, solrCloud, solrCloud.StatefulSetName(), func(g Gomega, found *appsv1.StatefulSet) {
				g.Expect(found.Spec.Template.Spec.Volumes).To(HaveLen(4), "Pod has wrong number of volumes")
				g.Expect(found.Spec.VolumeClaimTemplates).To(HaveLen(0), "No data volume claims should exist when using ephemeral storage")
				dataVolume := found.Spec.Template.Spec.Volumes[2]
				g.Expect(dataVolume.EmptyDir).To(Not(BeNil()), "The data volume should be an empty-dir.")
				g.Expect(dataVolume.HostPath).To(BeNil(), "The data volume should not be a hostPath volume.")
				g.Expect(found.Spec.Template.Spec.Containers[0].VolumeMounts[0].Name).To(Equal(dataVolume.Name), "Ephemeral Data volume name not used in volume mount")
				g.Expect(found.Spec.Template.Spec.Containers[0].VolumeMounts[1]).To(Equal(corev1.VolumeMount{Name: "solr-xml", MountPath: "/var/solr/data/solr.xml", SubPath: util.SolrXmlFile, ReadOnly: true}), "The solr.xml must be mounted into the Solr home directory via a subPath")
				g.Expect(found.Spec.Template.Spec.ReadinessGates).To(ContainElement(corev1.PodReadinessGate{ConditionType: util.SolrReplicasNotEvictedReadinessCondition}), "Ephemeral Data using Pods should have a readiness gate to evict replicas.")
				g.Expect(found.Spec.Template.Spec.ReadinessGates).To(ContainElement(corev1.PodReadinessGate{ConditionType: util.SolrIsNotStoppedReadinessCondition}), "All pods should contain the isNotStopped readinessGate.")
			})
		})
	})

	FContext("Ephemeral Data - EmptyDir with Specs", func() {
		BeforeEach(func() {
			solrCloud.Spec.StorageOptions = solrv1beta1.SolrDataStorageOptions{
				EphemeralStorage: &solrv1beta1.SolrEphemeralDataStorageOptions{
					EmptyDir: &corev1.EmptyDirVolumeSource{
						Medium:    corev1.StorageMediumMemory,
						SizeLimit: resource.NewQuantity(1028*1028*1028, resource.BinarySI),
					},
				},
			}
		})
		FIt("has the correct resources", func(ctx context.Context) {
			By("testing the SolrCloud finalizers")
			expectSolrCloudWithChecks(ctx, solrCloud, func(g Gomega, found *solrv1beta1.SolrCloud) {
				g.Expect(found.GetFinalizers()).To(HaveLen(0), "The solrcloud should have no finalizers when ephemeral storage is used")
			})

			By("testing the Solr StatefulSet Spec")
			expectStatefulSetWithChecks(ctx, solrCloud, solrCloud.StatefulSetName(), func(g Gomega, found *appsv1.StatefulSet) {
				g.Expect(found.Spec.Template.Spec.Volumes).To(HaveLen(4), "Pod has wrong number of volumes")
				g.Expect(found.Spec.VolumeClaimTemplates).To(HaveLen(0), "No data volume claims should exist when using ephemeral storage")
				dataVolume := found.Spec.Template.Spec.Volumes[2]
				g.Expect(dataVolume.EmptyDir).To(Not(BeNil()), "The data volume should be an empty-dir.")
				g.Expect(dataVolume.HostPath).To(BeNil(), "The data volume should not be a hostPath volume.")
				g.Expect(dataVolume.EmptyDir).To(Equal(solrCloud.Spec.StorageOptions.EphemeralStorage.EmptyDir), "The empty dir settings do not match with what was provided.")
				g.Expect(found.Spec.Template.Spec.Containers[0].VolumeMounts[0].Name).To(Equal(dataVolume.Name), "Ephemeral Data volume name not used in volume mount")
				g.Expect(found.Spec.Template.Spec.Containers[0].VolumeMounts[1]).To(Equal(corev1.VolumeMount{Name: "solr-xml", MountPath: "/var/solr/data/solr.xml", SubPath: util.SolrXmlFile, ReadOnly: true}), "The solr.xml must be mounted into the Solr home directory via a subPath")
				g.Expect(found.Spec.Template.Spec.ReadinessGates).To(ContainElement(corev1.PodReadinessGate{ConditionType: util.SolrReplicasNotEvictedReadinessCondition}), "Ephemeral Data using Pods should have a readiness gate to evict replicas.")
				g.Expect(found.Spec.Template.Spec.ReadinessGates).To(ContainElement(corev1.PodReadinessGate{ConditionType: util.SolrIsNotStoppedReadinessCondition}), "All pods should contain the isNotStopped readinessGate.")
			})
		})
	})

	FContext("Ephemeral Data - HostPath with Specs", func() {
		hostPathType := corev1.HostPathDirectoryOrCreate
		BeforeEach(func() {
			solrCloud.Spec.StorageOptions = solrv1beta1.SolrDataStorageOptions{
				EphemeralStorage: &solrv1beta1.SolrEphemeralDataStorageOptions{
					HostPath: &corev1.HostPathVolumeSource{
						Path: "/tmp",
						Type: &hostPathType,
					},
				},
			}
		})
		FIt("has the correct resources", func(ctx context.Context) {
			By("testing the SolrCloud finalizers")
			expectSolrCloudWithConsistentChecks(ctx, solrCloud, func(g Gomega, found *solrv1beta1.SolrCloud) {
				g.Expect(found.GetFinalizers()).To(HaveLen(0), "The solrcloud should have no finalizers when ephemeral storage is used")
			})

			By("testing the Solr StatefulSet Spec")
			expectStatefulSetWithChecks(ctx, solrCloud, solrCloud.StatefulSetName(), func(g Gomega, found *appsv1.StatefulSet) {
				g.Expect(found.Spec.Template.Spec.Volumes).To(HaveLen(4), "Pod has wrong number of volumes")
				g.Expect(found.Spec.VolumeClaimTemplates).To(HaveLen(0), "No data volume claims should exist when using ephemeral storage")
				dataVolume := found.Spec.Template.Spec.Volumes[2]
				g.Expect(dataVolume.EmptyDir).To(BeNil(), "The data volume should not be an empty-dir.")
				g.Expect(dataVolume.HostPath).To(Not(BeNil()), "The data volume should be a hostPath volume.")
				g.Expect(dataVolume.HostPath).To(Equal(solrCloud.Spec.StorageOptions.EphemeralStorage.HostPath), "The hostPath  settings do not match with what was provided.")
				g.Expect(found.Spec.Template.Spec.Containers[0].VolumeMounts[0].Name).To(Equal(dataVolume.Name), "Ephemeral Data volume name not used in volume mount")
				g.Expect(found.Spec.Template.Spec.Containers[0].VolumeMounts[1]).To(Equal(corev1.VolumeMount{Name: "solr-xml", MountPath: "/var/solr/data/solr.xml", SubPath: util.SolrXmlFile, ReadOnly: true}), "The solr.xml must be mounted into the Solr home directory via a subPath")
				g.Expect(found.Spec.Template.Spec.ReadinessGates).To(ContainElement(corev1.PodReadinessGate{ConditionType: util.SolrReplicasNotEvictedReadinessCondition}), "Ephemeral Data using Pods should have a readiness gate to evict replicas.")
				g.Expect(found.Spec.Template.Spec.ReadinessGates).To(ContainElement(corev1.PodReadinessGate{ConditionType: util.SolrIsNotStoppedReadinessCondition}), "All pods should contain the isNotStopped readinessGate.")
			})
		})
	})

	FContext("Ephemeral Data - HostPath and EmptyDir (HostPath should win)", func() {
		hostPathType := corev1.HostPathDirectoryOrCreate
		BeforeEach(func() {
			solrCloud.Spec.StorageOptions = solrv1beta1.SolrDataStorageOptions{
				EphemeralStorage: &solrv1beta1.SolrEphemeralDataStorageOptions{
					HostPath: &corev1.HostPathVolumeSource{
						Path: "/tmp",
						Type: &hostPathType,
					},
					EmptyDir: &corev1.EmptyDirVolumeSource{
						Medium:    corev1.StorageMediumMemory,
						SizeLimit: resource.NewQuantity(1028*1028*1028, resource.BinarySI),
					},
				},
			}
		})
		FIt("has the correct resources", func(ctx context.Context) {
			By("testing the SolrCloud finalizers")
			expectSolrCloudWithChecks(ctx, solrCloud, func(g Gomega, found *solrv1beta1.SolrCloud) {
				g.Expect(found.GetFinalizers()).To(HaveLen(0), "The solrcloud should have no finalizers when ephemeral storage is used")
			})

			By("testing the Solr StatefulSet Spec")
			expectStatefulSetWithChecks(ctx, solrCloud, solrCloud.StatefulSetName(), func(g Gomega, found *appsv1.StatefulSet) {
				g.Expect(found.Spec.Template.Spec.Volumes).To(HaveLen(4), "Pod has wrong number of volumes")
				g.Expect(found.Spec.VolumeClaimTemplates).To(HaveLen(0), "No data volume claims should exist when using ephemeral storage")
				dataVolume := found.Spec.Template.Spec.Volumes[2]
				g.Expect(dataVolume.EmptyDir).To(BeNil(), "The data volume should not be an empty-dir.")
				g.Expect(dataVolume.HostPath).To(Not(BeNil()), "The data volume should be a hostPath volume.")
				g.Expect(dataVolume.HostPath).To(Equal(solrCloud.Spec.StorageOptions.EphemeralStorage.HostPath), "The hostPath  settings do not match with what was provided.")
				g.Expect(found.Spec.Template.Spec.Containers[0].VolumeMounts[0].Name).To(Equal(dataVolume.Name), "Ephemeral Data volume name not used in volume mount")
				g.Expect(found.Spec.Template.Spec.Containers[0].VolumeMounts[1]).To(Equal(corev1.VolumeMount{Name: "solr-xml", MountPath: "/var/solr/data/solr.xml", SubPath: util.SolrXmlFile, ReadOnly: true}), "The solr.xml must be mounted into the Solr home directory via a subPath")
				g.Expect(found.Spec.Template.Spec.ReadinessGates).To(ContainElement(corev1.PodReadinessGate{ConditionType: util.SolrReplicasNotEvictedReadinessCondition}), "Ephemeral Data using Pods should have a readiness gate to evict replicas.")
				g.Expect(found.Spec.Template.Spec.ReadinessGates).To(ContainElement(corev1.PodReadinessGate{ConditionType: util.SolrIsNotStoppedReadinessCondition}), "All pods should contain the isNotStopped readinessGate.")
			})
		})
	})
})
