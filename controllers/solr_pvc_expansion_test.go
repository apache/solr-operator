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
	"testing"

	solrv1beta1 "github.com/apache/solr-operator/api/v1beta1"
	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/utils/pointer"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

// pvcWithCondition builds a PVC carrying a single resize condition.
func pvcWithCondition(condType corev1.PersistentVolumeClaimConditionType, status corev1.ConditionStatus) *corev1.PersistentVolumeClaim {
	return &corev1.PersistentVolumeClaim{
		Status: corev1.PersistentVolumeClaimStatus{
			Conditions: []corev1.PersistentVolumeClaimCondition{{Type: condType, Status: status}},
		},
	}
}

// pvcWithAllocatedStatus builds a PVC carrying a storage allocatedResourceStatus.
func pvcWithAllocatedStatus(status corev1.ClaimResourceStatus) *corev1.PersistentVolumeClaim {
	return &corev1.PersistentVolumeClaim{
		Status: corev1.PersistentVolumeClaimStatus{
			AllocatedResourceStatuses: map[corev1.ResourceName]corev1.ClaimResourceStatus{
				corev1.ResourceStorage: status,
			},
		},
	}
}

// TestPvcControllerExpansionComplete verifies that the controller-side expansion is reported as
// complete for the "offline" provisioner signals (FileSystemResizePending condition or a pending/
// in-progress node resize status), so that the rolling restart is not gated on status.capacity.
func TestPvcControllerExpansionComplete(t *testing.T) {
	cases := []struct {
		name string
		pvc  *corev1.PersistentVolumeClaim
		want bool
	}{
		{"empty pvc", &corev1.PersistentVolumeClaim{}, false},
		{"filesystem resize pending (offline ready-to-restart)", pvcWithCondition(corev1.PersistentVolumeClaimFileSystemResizePending, corev1.ConditionTrue), true},
		{"filesystem resize pending but condition false", pvcWithCondition(corev1.PersistentVolumeClaimFileSystemResizePending, corev1.ConditionFalse), false},
		{"unrelated resizing condition", pvcWithCondition(corev1.PersistentVolumeClaimResizing, corev1.ConditionTrue), false},
		{"node resize pending status", pvcWithAllocatedStatus(corev1.PersistentVolumeClaimNodeResizePending), true},
		{"node resize in progress status", pvcWithAllocatedStatus(corev1.PersistentVolumeClaimNodeResizeInProgress), true},
		{"controller resize in progress status", pvcWithAllocatedStatus(corev1.PersistentVolumeClaimControllerResizeInProgress), false},
		{"controller resize infeasible status", pvcWithAllocatedStatus(corev1.PersistentVolumeClaimControllerResizeInfeasible), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := pvcControllerExpansionComplete(tc.pvc); got != tc.want {
				t.Errorf("pvcControllerExpansionComplete() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestPvcResizeInfeasible verifies that a backend-declared infeasible expansion is detected from the
// allocatedResourceStatuses (best-effort; populated on Kubernetes >= 1.34).
func TestPvcResizeInfeasible(t *testing.T) {
	cases := []struct {
		name string
		pvc  *corev1.PersistentVolumeClaim
		want bool
	}{
		{"empty pvc", &corev1.PersistentVolumeClaim{}, false},
		{"controller resize infeasible", pvcWithAllocatedStatus(corev1.PersistentVolumeClaimControllerResizeInfeasible), true},
		{"node resize infeasible", pvcWithAllocatedStatus(corev1.PersistentVolumeClaimNodeResizeInfeasible), true},
		{"node resize pending is not infeasible", pvcWithAllocatedStatus(corev1.PersistentVolumeClaimNodeResizePending), false},
		{"controller resize in progress is not infeasible", pvcWithAllocatedStatus(corev1.PersistentVolumeClaimControllerResizeInProgress), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := pvcResizeInfeasible(tc.pvc); got != tc.want {
				t.Errorf("pvcResizeInfeasible() = %v, want %v", got, tc.want)
			}
		})
	}
}

// storageClassTestReconciler builds a reconciler whose cached Client holds one data PVC that uses
// the "slow" StorageClass, and fails every StorageClass read, the way a namespace-restricted cache
// cannot serve a cluster-scoped object. The given APIReader is the only way to read the class.
func storageClassTestReconciler(t *testing.T, apiReader client.Reader) (*SolrCloudReconciler, *solrv1beta1.SolrCloud, map[string]string) {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	cloud := &solrv1beta1.SolrCloud{ObjectMeta: metav1.ObjectMeta{Name: "foo", Namespace: "team1"}}
	labels := map[string]string{"solr-cloud": "foo"}
	pvc := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Name: "data-foo-solrcloud-0", Namespace: "team1", Labels: labels},
		Spec:       corev1.PersistentVolumeClaimSpec{StorageClassName: pointer.String("slow")},
	}
	cached := fake.NewClientBuilder().WithScheme(scheme).WithObjects(pvc).WithInterceptorFuncs(interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if _, isStorageClass := obj.(*storagev1.StorageClass); isStorageClass {
				t.Error("the StorageClass must not be read through the cached client")
				return fmt.Errorf("no informer for cluster-scoped StorageClasses")
			}
			return c.Get(ctx, key, obj, opts...)
		},
	}).Build()
	return &SolrCloudReconciler{Client: cached, Scheme: scheme, APIReader: apiReader}, cloud, labels
}

// TestStorageClassAllowsExpansionReadsWithAPIReader verifies that the StorageClass is read with the
// uncached APIReader, so that a namespace-restricted operator never starts a cluster-wide informer
// that blocks the reconcile, and that a forbidden read is surfaced as an error the caller can skip.
func TestStorageClassAllowsExpansionReadsWithAPIReader(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	newAPIReader := func(allow *bool, getErr error) client.Reader {
		return fake.NewClientBuilder().WithScheme(scheme).WithObjects(&storagev1.StorageClass{
			ObjectMeta:           metav1.ObjectMeta{Name: "slow"},
			AllowVolumeExpansion: allow,
		}).WithInterceptorFuncs(interceptor.Funcs{
			Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				if getErr != nil {
					return getErr
				}
				return c.Get(ctx, key, obj, opts...)
			},
		}).Build()
	}
	forbidden := apierrors.NewForbidden(storagev1.Resource("storageclasses"), "slow", fmt.Errorf("not allowed"))

	cases := []struct {
		name          string
		reader        client.Reader
		wantAllowed   bool
		wantForbidden bool
	}{
		{"expansion allowed", newAPIReader(pointer.Bool(true), nil), true, false},
		{"expansion not allowed", newAPIReader(pointer.Bool(false), nil), false, false},
		{"expansion unset", newAPIReader(nil, nil), false, false},
		{"storage class not found", newAPIReader(nil, apierrors.NewNotFound(storagev1.Resource("storageclasses"), "slow")), true, false},
		{"storage class read forbidden", newAPIReader(nil, forbidden), false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, cloud, labels := storageClassTestReconciler(t, tc.reader)
			allowed, className, err := r.storageClassAllowsExpansion(context.Background(), cloud, labels)
			if className != "slow" {
				t.Errorf("className = %q, want %q", className, "slow")
			}
			if tc.wantForbidden {
				if !apierrors.IsForbidden(err) {
					t.Errorf("err = %v, want a Forbidden error", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if allowed != tc.wantAllowed {
				t.Errorf("allowed = %v, want %v", allowed, tc.wantAllowed)
			}
		})
	}
}
