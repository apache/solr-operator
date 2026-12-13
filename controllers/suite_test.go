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
	"github.com/go-logr/logr"
	zkApi "github.com/pravega/zookeeper-operator/api/v1beta1"
	"os"
	"path/filepath"
	ctrl "sigs.k8s.io/controller-runtime"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"

	solrv1beta1 "github.com/apache/solr-operator/api/v1beta1"
	//+kubebuilder:scaffold:imports
)

// These tests use Ginkgo (BDD-style Go testing framework). Refer to
// http://onsi.github.io/ginkgo/ to learn more about Ginkgo.

var (
	cfg       *rest.Config
	logger    logr.Logger
	k8sClient client.Client // You'll be using this client in your tests.
	// The client the reconcilers use, which records the writes they send
	reconcilerClient *writeRecordingClient
	testEnv          *envtest.Environment
	ctx              context.Context
	cancel           context.CancelFunc
)

func TestAPIs(t *testing.T) {
	RegisterFailHandler(Fail)

	// "make unit-tests" saves machine-readable reports of the run next to the test output
	_, reporterConfig := GinkgoConfiguration()
	if outputDir := os.Getenv("UNIT_TEST_OUTPUT_DIR"); outputDir != "" {
		reporterConfig.JUnitReport = filepath.Join(outputDir, "junit.xml")
		reporterConfig.JSONReport = filepath.Join(outputDir, "report.json")
	}
	RunSpecs(t, "Controller Suite", reporterConfig)
}

var _ = BeforeSuite(func(ctx context.Context) {
	// Define testing timeouts/durations and intervals.
	const (
		timeout  = time.Second * 5
		duration = time.Millisecond * 500
		interval = time.Millisecond * 250
	)
	SetDefaultConsistentlyDuration(duration)
	SetDefaultConsistentlyPollingInterval(interval)
	SetDefaultEventuallyTimeout(timeout)
	SetDefaultEventuallyPollingInterval(interval)

	logger = zap.New(zap.WriteTo(GinkgoWriter), zap.UseDevMode(true))
	logf.SetLogger(logger)

	ctx, cancel = context.WithCancel(context.TODO())

	By("bootstrapping test environment")
	testEnv = &envtest.Environment{
		CRDDirectoryPaths: []string{
			filepath.Join("..", "config", "crd", "bases"),
			filepath.Join("..", "config", "dependencies"), // Add ZookeeperCluster CRD
		},
		ErrorIfCRDPathMissing: true,
	}

	cfg, err := testEnv.Start()
	Expect(err).NotTo(HaveOccurred())
	Expect(cfg).NotTo(BeNil())

	err = solrv1beta1.AddToScheme(scheme.Scheme)
	err = zkApi.AddToScheme(scheme.Scheme)
	Expect(err).NotTo(HaveOccurred())

	//+kubebuilder:scaffold:scheme
	UseZkCRD(true)

	k8sClient, err = client.New(cfg, client.Options{Scheme: scheme.Scheme})
	Expect(err).NotTo(HaveOccurred())
	Expect(k8sClient).NotTo(BeNil())

	k8sManager, err := ctrl.NewManager(cfg, ctrl.Options{
		Scheme: scheme.Scheme,
		Client: client.Options{FieldOwner: FieldManager},
	})
	Expect(err).ToNot(HaveOccurred())

	// Start up Reconcilers
	By("starting the reconcilers")
	reconcilerClient = &writeRecordingClient{Client: k8sManager.GetClient()}
	Expect((&SolrCloudReconciler{
		Client:   reconcilerClient,
		Scheme:   k8sManager.GetScheme(),
		Recorder: k8sManager.GetEventRecorderFor("solr-operator"),
	}).SetupWithManager(k8sManager)).To(Succeed())

	Expect((&SolrPrometheusExporterReconciler{
		Client:   reconcilerClient,
		Scheme:   k8sManager.GetScheme(),
		Recorder: k8sManager.GetEventRecorderFor("solr-operator"),
	}).SetupWithManager(k8sManager)).To(Succeed())

	Expect((&SolrBackupReconciler{
		Client:   reconcilerClient,
		Scheme:   k8sManager.GetScheme(),
		Recorder: k8sManager.GetEventRecorderFor("solr-operator"),
	}).SetupWithManager(k8sManager)).To(Succeed())

	go func() {
		defer GinkgoRecover()
		err = k8sManager.Start(ctx)
		Expect(err).ToNot(HaveOccurred(), "failed to run manager")
	}()

})

// Every Update the operator sends should change the object it is sent for.
// One that does not means the operator's comparison misses a default that Kubernetes fills in, so the operator would
// send that same Update on every reconcile. The operator logs which field it thinks changed, just before the Update.
var _ = AfterEach(func() {
	Expect(reconcilerClient.takeNoOpUpdates()).To(BeEmpty(), "The operator sent Updates that did not change anything. "+
		"Look for the \"Update required because field changed\" log just before each one to find the field that is compared wrongly")
})

var _ = AfterSuite(func() {
	cancel()
	By("tearing down the test environment")
	Expect(testEnv.Stop()).To(Succeed())
})
