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
	solrv1beta1 "github.com/apache/solr-operator/api/v1beta1"
	"github.com/apache/solr-operator/controllers/util"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/utils/pointer"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// The fixtures in this file set every option of the SolrCloud and SolrPrometheusExporter CRDs, spread over a few variants
// because some options cannot be used together. TestEveryOptionFixturesSetEveryOption checks that together they set
// every field, so a new option has to be added to one of them.
//
// Where an option passes Kubernetes types through to the resources the operator creates, the values deliberately leave
// out the fields that Kubernetes fills in with a default, e.g. a probe's timeouts or a port's protocol.
// The operator has to accept those defaults instead of trying to remove them on every reconcile.
// Do not "fix" these values by filling in the defaults.

const (
	everyOptionTLSSecret          = "every-option-tls"
	everyOptionClientTLSSecret    = "every-option-client-tls"
	everyOptionTLSPasswordKey     = "keystore-password"
	everyOptionBasicAuthSecret    = "every-option-basic-auth"
	everyOptionSecurityJsonSecret = "every-option-security-json"
	everyOptionSolrConfigMap      = "every-option-solr-config"
	everyOptionExporterConfigMap  = "every-option-exporter-config"
)

func everyOptionTLSOptions(secretName string, clientAuth solrv1beta1.ClientAuthType) *solrv1beta1.SolrTLSOptions {
	return &solrv1beta1.SolrTLSOptions{
		PKCS12Secret: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: secretName},
			Key:                  util.DefaultPkcs12KeystoreFile,
		},
		KeyStorePasswordSecret: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: secretName},
			Key:                  everyOptionTLSPasswordKey,
		},
		TrustStoreSecret: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: secretName},
			Key:                  util.DefaultPkcs12TruststoreFile,
		},
		TrustStorePasswordSecret: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: secretName},
			Key:                  everyOptionTLSPasswordKey,
		},
		ClientAuth:               clientAuth,
		VerifyClientHostname:     true,
		CheckPeerName:            true,
		RestartOnTLSSecretUpdate: true,
	}
}

func everyOptionMountedTLSOptions(path string, passwordsInFiles bool) *solrv1beta1.SolrTLSOptions {
	dir := &solrv1beta1.MountedTLSDirectory{
		Path:           path,
		KeystoreFile:   util.DefaultPkcs12KeystoreFile,
		TruststoreFile: util.DefaultPkcs12TruststoreFile,
	}
	if passwordsInFiles {
		dir.KeystorePasswordFile = "keystore-password"
		dir.TruststorePasswordFile = "truststore-password"
	} else {
		dir.KeystorePassword = "keystore password"
		dir.TruststorePassword = "truststore password"
	}
	return &solrv1beta1.SolrTLSOptions{
		MountedTLSDir:        dir,
		ClientAuth:           solrv1beta1.Need,
		VerifyClientHostname: true,
		CheckPeerName:        true,
	}
}

// everyOptionImage sets every ContainerImage option. The tag is a Solr version, since the operator requires one for Solr images.
func everyOptionImage(name string) *solrv1beta1.ContainerImage {
	return &solrv1beta1.ContainerImage{
		Repository:      "every-option/" + name,
		Tag:             solrv1beta1.DefaultSolrVersion,
		PullPolicy:      corev1.PullIfNotPresent,
		ImagePullSecret: name + "-pull-secret",
	}
}

func everyOptionMeta(kind string) (labels map[string]string, annotations map[string]string) {
	return map[string]string{"every-option/" + kind + "-label": "value"},
		map[string]string{"every-option/" + kind + "-annotation": "value"}
}

// everyOptionServiceOptions sets every ServiceOption. Without a sessionAffinityConfig, Kubernetes defaults it.
func everyOptionServiceOptions(kind string, withSessionAffinityConfig bool) *solrv1beta1.ServiceOptions {
	labels, annotations := everyOptionMeta(kind)
	options := &solrv1beta1.ServiceOptions{
		Labels:          labels,
		Annotations:     annotations,
		SessionAffinity: corev1.ServiceAffinityClientIP,
	}
	if withSessionAffinityConfig {
		options.SessionAffinityConfig = &corev1.SessionAffinityConfig{ClientIP: &corev1.ClientIPConfig{TimeoutSeconds: pointer.Int32(600)}}
	}
	return options
}

// everyOptionContainers returns containers that set every commonly used field, leaving out the fields that Kubernetes defaults
func everyOptionContainers(prefix string) []corev1.Container {
	return []corev1.Container{
		{
			// The image has no tag, so Kubernetes defaults the ImagePullPolicy to Always
			Name:       prefix + "-1",
			Image:      "every-option-" + prefix,
			Command:    []string{"/bin/sh"},
			Args:       []string{"-c", "sleep infinity"},
			WorkingDir: "/tmp",
			// No protocol
			Ports: []corev1.ContainerPort{{Name: "http", ContainerPort: 8080}},
			Env: []corev1.EnvVar{
				{Name: "VALUE", Value: "value"},
				// No APIVersion
				{Name: "POD_NAME", ValueFrom: &corev1.EnvVarSource{FieldRef: &corev1.ObjectFieldSelector{FieldPath: "metadata.name"}}},
				{Name: "CPU_LIMIT", ValueFrom: &corev1.EnvVarSource{ResourceFieldRef: &corev1.ResourceFieldSelector{Resource: "limits.cpu"}}},
				{Name: "FROM_SECRET", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: "every-option-env"}, Key: "key",
				}}},
				{Name: "FROM_CONFIGMAP", ValueFrom: &corev1.EnvVarSource{ConfigMapKeyRef: &corev1.ConfigMapKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: "every-option-env"}, Key: "key",
				}}},
			},
			EnvFrom: []corev1.EnvFromSource{
				{Prefix: "CM_", ConfigMapRef: &corev1.ConfigMapEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: "every-option-env"}}},
				{Prefix: "SECRET_", SecretRef: &corev1.SecretEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: "every-option-env"}}},
			},
			// Only limits, so Kubernetes defaults the requests to the limits
			Resources: corev1.ResourceRequirements{Limits: corev1.ResourceList{
				corev1.ResourceCPU:    resource.MustParse("100m"),
				corev1.ResourceMemory: resource.MustParse("64Mi"),
			}},
			VolumeMounts: []corev1.VolumeMount{{Name: "every-option-empty-dir", MountPath: "/every-option/" + prefix}},
			// No timeouts, periods or thresholds, and no scheme
			LivenessProbe:  &corev1.Probe{ProbeHandler: corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{Path: "/health", Port: intstr.FromInt32(8080)}}},
			ReadinessProbe: &corev1.Probe{ProbeHandler: corev1.ProbeHandler{TCPSocket: &corev1.TCPSocketAction{Port: intstr.FromString("http")}}},
			// No service
			StartupProbe: &corev1.Probe{ProbeHandler: corev1.ProbeHandler{GRPC: &corev1.GRPCAction{Port: 8081}}},
			Lifecycle: &corev1.Lifecycle{
				PostStart: &corev1.LifecycleHandler{Exec: &corev1.ExecAction{Command: []string{"true"}}},
				// No scheme
				PreStop: &corev1.LifecycleHandler{HTTPGet: &corev1.HTTPGetAction{Path: "/stop", Port: intstr.FromInt32(8080)}},
			},
			SecurityContext: &corev1.SecurityContext{RunAsNonRoot: pointer.Bool(true), ReadOnlyRootFilesystem: pointer.Bool(true)},
			Stdin:           true,
			TTY:             true,
		},
		{
			// The image has the latest tag, so Kubernetes defaults the ImagePullPolicy to Always
			Name:  prefix + "-2",
			Image: "every-option-" + prefix + ":latest",
		},
	}
}

// everyOptionInitContainers returns init containers that set every commonly used field, leaving out the fields that
// Kubernetes defaults. The first one is a native sidecar, since only those may have probes and lifecycle hooks.
func everyOptionInitContainers(prefix string) []corev1.Container {
	containers := everyOptionContainers(prefix)
	containers[0].RestartPolicy = &everyOptionSidecarRestartPolicy
	return containers
}

var everyOptionSidecarRestartPolicy = corev1.ContainerRestartPolicyAlways

// everyOptionVolumes returns a volume of each kind that Kubernetes fills in defaults for, without those defaults
func everyOptionVolumes() []solrv1beta1.AdditionalVolume {
	return []solrv1beta1.AdditionalVolume{
		{
			Name:                  "every-option-empty-dir",
			Source:                corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}},
			DefaultContainerMount: &corev1.VolumeMount{MountPath: "/every-option/empty-dir"},
		},
		{
			// No source, so Kubernetes defaults it to an emptyDir
			Name: "every-option-no-source",
		},
		{
			// No defaultMode
			Name: "every-option-config-map",
			Source: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{
				LocalObjectReference: corev1.LocalObjectReference{Name: "every-option-volume"},
				Items:                []corev1.KeyToPath{{Key: "key", Path: "path"}},
			}},
			DefaultContainerMount: &corev1.VolumeMount{MountPath: "/every-option/config-map", ReadOnly: true},
		},
		{
			// No defaultMode
			Name:   "every-option-secret",
			Source: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: "every-option-volume"}},
		},
		{
			// No defaultMode, and no APIVersion in the fieldRef
			Name: "every-option-downward-api",
			Source: corev1.VolumeSource{DownwardAPI: &corev1.DownwardAPIVolumeSource{Items: []corev1.DownwardAPIVolumeFile{
				{Path: "labels", FieldRef: &corev1.ObjectFieldSelector{FieldPath: "metadata.labels"}},
			}}},
		},
		{
			// No defaultMode, no APIVersion in the fieldRef and no expirationSeconds for the token
			Name: "every-option-projected",
			Source: corev1.VolumeSource{Projected: &corev1.ProjectedVolumeSource{Sources: []corev1.VolumeProjection{
				{ConfigMap: &corev1.ConfigMapProjection{LocalObjectReference: corev1.LocalObjectReference{Name: "every-option-volume"}}},
				{Secret: &corev1.SecretProjection{LocalObjectReference: corev1.LocalObjectReference{Name: "every-option-volume"}}},
				{DownwardAPI: &corev1.DownwardAPIProjection{Items: []corev1.DownwardAPIVolumeFile{
					{Path: "name", FieldRef: &corev1.ObjectFieldSelector{FieldPath: "metadata.name"}},
				}}},
				{ServiceAccountToken: &corev1.ServiceAccountTokenProjection{Path: "token"}},
			}}},
		},
		{
			// No type
			Name:   "every-option-host-path",
			Source: corev1.VolumeSource{HostPath: &corev1.HostPathVolumeSource{Path: "/every-option/host-path"}},
		},
		{
			Name:   "every-option-pvc",
			Source: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "every-option"}},
		},
		{
			// No iscsiInterface
			Name: "every-option-iscsi",
			Source: corev1.VolumeSource{ISCSI: &corev1.ISCSIVolumeSource{
				TargetPortal: "10.0.0.1:3260",
				IQN:          "iqn.2001-04.com.example:storage",
				Lun:          0,
			}},
		},
		{
			// No cachingMode, fsType, readOnly or kind
			Name: "every-option-azure-disk",
			Source: corev1.VolumeSource{AzureDisk: &corev1.AzureDiskVolumeSource{
				DiskName:    "every-option",
				DataDiskURI: "https://example.blob.core.windows.net/vhds/every-option.vhd",
			}},
		},
		{
			Name: "every-option-csi",
			Source: corev1.VolumeSource{CSI: &corev1.CSIVolumeSource{
				Driver:           "every-option.example.com",
				VolumeAttributes: map[string]string{"key": "value"},
			}},
		},
	}
}

// everyOptionPodOptions sets every PodOption, with values that leave out the fields that Kubernetes defaults
func everyOptionPodOptions() *solrv1beta1.PodOptions {
	labels, annotations := everyOptionMeta("pod")
	// Only limits, so Kubernetes defaults the requests to the limits
	resources := corev1.ResourceRequirements{Limits: corev1.ResourceList{
		corev1.ResourceCPU:    resource.MustParse("2"),
		corev1.ResourceMemory: resource.MustParse("2Gi"),
	}}
	return &solrv1beta1.PodOptions{
		Affinity:  testAffinity,
		Resources: resources,
		Volumes:   everyOptionVolumes(),
		PodSecurityContext: &corev1.PodSecurityContext{
			RunAsUser:  pointer.Int64(8983),
			RunAsGroup: pointer.Int64(8983),
			FSGroup:    pointer.Int64(8983),
		},
		ContainerSecurityContext: &corev1.SecurityContext{AllowPrivilegeEscalation: pointer.Bool(false)},
		EnvVariables:             everyOptionContainers("env")[0].Env,
		EnvFrom:                  everyOptionContainers("env")[0].EnvFrom,
		Annotations:              annotations,
		Labels:                   labels,
		// No operator
		Tolerations:  []corev1.Toleration{{Key: "every-option", Value: "value", Effect: corev1.TaintEffectNoSchedule}},
		NodeSelector: map[string]string{"every-option": "value"},
		// No scheme, and no timeouts, periods or thresholds
		LivenessProbe: &corev1.Probe{ProbeHandler: corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{
			Path:        "/solr/admin/info/health",
			Port:        intstr.FromInt32(8983),
			HTTPHeaders: []corev1.HTTPHeader{{Name: "Host", Value: "solr.example.com"}},
		}}},
		ReadinessProbe: &corev1.Probe{ProbeHandler: corev1.ProbeHandler{TCPSocket: &corev1.TCPSocketAction{Port: intstr.FromInt32(8983)}}},
		StartupProbe:   &corev1.Probe{ProbeHandler: corev1.ProbeHandler{Exec: &corev1.ExecAction{Command: []string{"true"}}}},
		Lifecycle: &corev1.Lifecycle{
			// No scheme
			PostStart: &corev1.LifecycleHandler{HTTPGet: &corev1.HTTPGetAction{Path: "/started", Port: intstr.FromInt32(8983)}},
			PreStop:   &corev1.LifecycleHandler{Exec: &corev1.ExecAction{Command: []string{"true"}}},
		},
		SidecarContainers:                   everyOptionContainers("sidecar"),
		InitContainers:                      everyOptionInitContainers("init"),
		ImagePullSecrets:                    []corev1.LocalObjectReference{{Name: "every-option-pull-secret"}},
		TerminationGracePeriodSeconds:       pointer.Int64(90),
		ServiceAccountName:                  "every-option",
		ShareProcessNamespace:               true,
		EnableServiceLinks:                  pointer.Bool(false),
		TopologySpreadConstraints:           testTopologySpreadConstraints,
		DefaultInitContainerResources:       resources,
		DefaultInitContainerSecurityContext: &corev1.SecurityContext{RunAsNonRoot: pointer.Bool(true)},
		PriorityClassName:                   "every-option",
	}
}

func everyOptionZookeeperACL(name string) *solrv1beta1.ZookeeperACL {
	return &solrv1beta1.ZookeeperACL{SecretRef: "every-option-zk-" + name, UsernameKey: "username", PasswordKey: "password"}
}

func everyOptionProvidedZookeeper(persistent bool) *solrv1beta1.ZookeeperSpec {
	labels, annotations := everyOptionMeta("zookeeper")
	zkVolumes := []corev1.Volume{{
		// No defaultMode
		Name:         "every-option-zk",
		VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{LocalObjectReference: corev1.LocalObjectReference{Name: "every-option-volume"}}},
	}}
	spec := &solrv1beta1.ZookeeperSpec{
		Replicas: pointer.Int32(3),
		Image:    everyOptionImage("zookeeper"),
		Labels:   labels,
		ZookeeperPod: solrv1beta1.ZookeeperPodPolicy{
			Affinity:                      testAffinity,
			NodeSelector:                  map[string]string{"every-option": "value"},
			Tolerations:                   []corev1.Toleration{{Key: "every-option", Value: "value", Effect: corev1.TaintEffectNoSchedule}},
			Env:                           everyOptionContainers("env")[0].Env,
			Resources:                     corev1.ResourceRequirements{Limits: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("1")}},
			ServiceAccountName:            "every-option-zk",
			Labels:                        labels,
			Annotations:                   annotations,
			SecurityContext:               &corev1.PodSecurityContext{RunAsUser: pointer.Int64(1000)},
			TerminationGracePeriodSeconds: 45,
			ImagePullSecrets:              []corev1.LocalObjectReference{{Name: "every-option-zk-pull-secret"}},
			TopologySpreadConstraints:     testTopologySpreadConstraints,
		},
		ChRoot:      "/every-option",
		AllACL:      everyOptionZookeeperACL("all"),
		ReadOnlyACL: everyOptionZookeeperACL("read-only"),
		Config: solrv1beta1.ZookeeperConfig{
			InitLimit:                10,
			TickTime:                 2000,
			SyncLimit:                2,
			GlobalOutstandingLimit:   1000,
			PreAllocSize:             65536,
			SnapCount:                10000,
			CommitLogCount:           500,
			SnapSizeLimitInKb:        4194304,
			MaxCnxns:                 100,
			MaxClientCnxns:           60,
			MinSessionTimeout:        4000,
			MaxSessionTimeout:        40000,
			AutoPurgeSnapRetainCount: 3,
			AutoPurgePurgeInterval:   1,
			QuorumListenOnAllIPs:     true,
			AdditionalConfig:         map[string]string{"every.option": "value"},
		},
		Probes:                 &testZkProbes,
		Volumes:                zkVolumes,
		VolumeMounts:           []corev1.VolumeMount{{Name: "every-option-zk", MountPath: "/every-option/zk"}},
		MaxUnavailableReplicas: 1,
		Containers:             everyOptionContainers("zk-sidecar")[1:],
		InitContainers:         everyOptionInitContainers("zk-init")[1:],
		AdminServerService:     testZKAdminServerServicePolicy,
		ClientService:          testZKClientServicePolicy,
		HeadlessService:        testZKHeadlessServicePolicy,
	}
	if persistent {
		spec.Persistence = &solrv1beta1.ZKPersistence{
			VolumeReclaimPolicy: solrv1beta1.VolumeReclaimPolicyDelete,
			// No volumeMode
			PersistentVolumeClaimSpec: corev1.PersistentVolumeClaimSpec{
				AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
				Resources:   corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("1Gi")}},
			},
			Annotations: annotations,
		}
	} else {
		spec.Ephemeral = &solrv1beta1.ZKEphemeral{EmptyDirVolumeSource: corev1.EmptyDirVolumeSource{Medium: corev1.StorageMediumMemory}}
	}
	return spec
}

func everyOptionCustomSolrKubeOptions(providedConfigMap string, withSessionAffinityConfig bool) solrv1beta1.CustomSolrKubeOptions {
	statefulSetLabels, statefulSetAnnotations := everyOptionMeta("statefulset")
	configMapLabels, configMapAnnotations := everyOptionMeta("configmap")
	ingressLabels, ingressAnnotations := everyOptionMeta("ingress")
	return solrv1beta1.CustomSolrKubeOptions{
		PodOptions: everyOptionPodOptions(),
		StatefulSetOptions: &solrv1beta1.StatefulSetOptions{
			Labels:              statefulSetLabels,
			Annotations:         statefulSetAnnotations,
			PodManagementPolicy: "Parallel",
		},
		CommonServiceOptions:   everyOptionServiceOptions("common-service", withSessionAffinityConfig),
		HeadlessServiceOptions: everyOptionServiceOptions("headless-service", withSessionAffinityConfig),
		NodeServiceOptions:     everyOptionServiceOptions("node-service", withSessionAffinityConfig),
		ConfigMapOptions: &solrv1beta1.ConfigMapOptions{
			Labels:            configMapLabels,
			Annotations:       configMapAnnotations,
			ProvidedConfigMap: providedConfigMap,
		},
		IngressOptions: &solrv1beta1.IngressOptions{
			Labels:           ingressLabels,
			Annotations:      ingressAnnotations,
			IngressClassName: pointer.String("every-option"),
		},
	}
}

func everyOptionBackupRepositories() []solrv1beta1.SolrBackupRepository {
	secretKey := func(key string) *corev1.SecretKeySelector {
		return &corev1.SecretKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: "every-option-backup"}, Key: key}
	}
	return []solrv1beta1.SolrBackupRepository{
		{
			Name: "gcs",
			GCS: &solrv1beta1.GcsRepository{
				Bucket:              "every-option",
				GcsCredentialSecret: secretKey("service-account-key.json"),
				BaseLocation:        "/backups",
			},
		},
		{
			Name: "s3",
			S3: &solrv1beta1.S3Repository{
				Region: "us-west-2",
				Bucket: "every-option",
				Credentials: &solrv1beta1.S3Credentials{
					AccessKeyIdSecret:     secretKey("access-key-id"),
					SecretAccessKeySecret: secretKey("secret-access-key"),
					SessionTokenSecret:    secretKey("session-token"),
					CredentialsFileSecret: secretKey("credentials"),
				},
				BaseLocation: "/backups",
				Endpoint:     "https://s3.example.com",
				ProxyUrl:     "https://proxy.example.com",
			},
		},
		{
			Name: "volume",
			Volume: &solrv1beta1.VolumeRepository{
				// No type
				Source:    corev1.VolumeSource{HostPath: &corev1.HostPathVolumeSource{Path: "/every-option/backups"}},
				Directory: "backups",
			},
		},
	}
}

// everyOptionSolrClouds are SolrClouds that between them set every option.
// The objects that they reference, that the operator checks, are created by createEveryOptionReferencedObjects.
func everyOptionSolrClouds() map[string]solrv1beta1.SolrCloudSpec {
	pvcLabels, pvcAnnotations := everyOptionMeta("pvc")
	return map[string]solrv1beta1.SolrCloudSpec{
		"persistent storage, a provided ZooKeeper, an Ingress, TLS from secrets and bootstrapped basic auth": {
			Replicas: pointer.Int32(2),
			ZookeeperRef: &solrv1beta1.ZookeeperRef{
				ProvidedZookeeper: everyOptionProvidedZookeeper(true),
			},
			SolrImage: everyOptionImage("solr"),
			StorageOptions: solrv1beta1.SolrDataStorageOptions{
				PersistentStorage: &solrv1beta1.SolrPersistentDataStorageOptions{
					VolumeReclaimPolicy: solrv1beta1.VolumeReclaimPolicyDelete,
					PersistentVolumeClaimTemplate: solrv1beta1.PersistentVolumeClaimTemplate{
						ObjectMeta: solrv1beta1.TemplateMeta{Name: "every-option-data", Labels: pvcLabels, Annotations: pvcAnnotations},
						// No volumeMode
						Spec: corev1.PersistentVolumeClaimSpec{
							AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
							Resources:   corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("5Gi")}},
						},
					},
				},
			},
			CustomSolrKubeOptions: everyOptionCustomSolrKubeOptions("", false),
			SolrAddressability: solrv1beta1.SolrAddressabilityOptions{
				External: &solrv1beta1.ExternalAddressability{
					Method:                solrv1beta1.Ingress,
					UseExternalAddress:    true,
					DomainName:            "every-option.example.com",
					AdditionalDomainNames: []string{"every-option-2.example.com"},
					NodePortOverride:      443,
				},
				PodPort:           8984,
				CommonServicePort: 8443,
				KubeDomain:        "every-option.local",
			},
			UpdateStrategy: solrv1beta1.SolrUpdateStrategy{
				Method: solrv1beta1.ManagedUpdate,
				ManagedUpdateOptions: solrv1beta1.ManagedUpdateOptions{
					MaxPodsUnavailable:          &intstr.IntOrString{Type: intstr.String, StrVal: "50%"},
					MaxShardReplicasUnavailable: &intstr.IntOrString{Type: intstr.Int, IntVal: 2},
				},
				RestartSchedule: "@every 24h",
			},
			Availability: solrv1beta1.SolrAvailabilityOptions{
				PodDisruptionBudget: solrv1beta1.SolrPodDisruptionBudgetOptions{
					Enabled: pointer.Bool(true),
					Method:  solrv1beta1.ClusterWidePDB,
				},
			},
			Scaling: solrv1beta1.SolrScalingOptions{
				VacatePodsOnScaleDown: pointer.Bool(true),
				PopulatePodsOnScaleUp: pointer.Bool(true),
			},
			BusyBoxImage:       everyOptionImage("busybox"),
			SolrJavaMem:        "-Xms1g -Xmx1g",
			SolrOpts:           "-Devery.option=true",
			SolrZkOpts:         "-Devery.option.zk=true",
			SolrLogLevel:       "WARN",
			SolrGCTune:         "-XX:+UseG1GC",
			SolrTLS:            everyOptionTLSOptions(everyOptionTLSSecret, solrv1beta1.Want),
			SolrClientTLS:      everyOptionTLSOptions(everyOptionClientTLSSecret, solrv1beta1.None),
			SolrSecurity:       &solrv1beta1.SolrSecurityOptions{AuthenticationType: solrv1beta1.Basic, ProbesRequireAuth: true},
			BackupRepositories: everyOptionBackupRepositories(),
			SolrModules:        []string{"ltr", "sql"},
			AdditionalLibs:     []string{"/every-option/libs"},
		},
		"ephemeral hostPath storage, a ZooKeeper connection string, ExternalDNS, mounted TLS and user-provided basic auth": {
			ZookeeperRef: &solrv1beta1.ZookeeperRef{
				ConnectionInfo: &solrv1beta1.ZookeeperConnectionInfo{
					InternalConnectionString: "zk-0.zk:2181,zk-1.zk:2181",
					ExternalConnectionString: pointer.String("zk.example.com:2181"),
					ChRoot:                   "/every-option",
					AllACL:                   everyOptionZookeeperACL("all"),
					ReadOnlyACL:              everyOptionZookeeperACL("read-only"),
				},
			},
			StorageOptions: solrv1beta1.SolrDataStorageOptions{
				EphemeralStorage: &solrv1beta1.SolrEphemeralDataStorageOptions{
					// No type
					HostPath: &corev1.HostPathVolumeSource{Path: "/every-option/data"},
				},
			},
			CustomSolrKubeOptions: everyOptionCustomSolrKubeOptions(everyOptionSolrConfigMap, true),
			SolrAddressability: solrv1beta1.SolrAddressabilityOptions{
				External: &solrv1beta1.ExternalAddressability{
					Method:     solrv1beta1.ExternalDNS,
					HideCommon: true,
					HideNodes:  true,
					DomainName: "every-option.example.com",
				},
			},
			UpdateStrategy: solrv1beta1.SolrUpdateStrategy{Method: solrv1beta1.StatefulSetUpdate},
			SolrTLS:        everyOptionMountedTLSOptions("/every-option/tls", true),
			SolrClientTLS:  everyOptionMountedTLSOptions("/every-option/client-tls", false),
			SolrSecurity: &solrv1beta1.SolrSecurityOptions{
				AuthenticationType: solrv1beta1.Basic,
				BasicAuthSecret:    everyOptionBasicAuthSecret,
				BootstrapSecurityJson: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: everyOptionSecurityJsonSecret},
					Key:                  util.SecurityJsonFile,
				},
			},
		},
		"ephemeral emptyDir storage, a provided ZooKeeper without persistence and an Ingress terminating TLS with the default secret": {
			ZookeeperRef: &solrv1beta1.ZookeeperRef{
				ProvidedZookeeper: everyOptionProvidedZookeeper(false),
			},
			StorageOptions: solrv1beta1.SolrDataStorageOptions{
				EphemeralStorage: &solrv1beta1.SolrEphemeralDataStorageOptions{
					EmptyDir: &corev1.EmptyDirVolumeSource{Medium: corev1.StorageMediumMemory},
				},
			},
			CustomSolrKubeOptions: everyOptionCustomSolrKubeOptions("", false),
			SolrAddressability: solrv1beta1.SolrAddressabilityOptions{
				External: &solrv1beta1.ExternalAddressability{
					Method:                solrv1beta1.Ingress,
					DomainName:            "every-option.example.com",
					IngressTLSTermination: &solrv1beta1.SolrIngressTLSTermination{UseDefaultTLSSecret: true},
				},
			},
			UpdateStrategy: solrv1beta1.SolrUpdateStrategy{Method: solrv1beta1.ManualUpdate},
		},
		"an Ingress terminating TLS with a secret": {
			ZookeeperRef: &solrv1beta1.ZookeeperRef{
				ConnectionInfo: &solrv1beta1.ZookeeperConnectionInfo{InternalConnectionString: "zk-0.zk:2181"},
			},
			CustomSolrKubeOptions: everyOptionCustomSolrKubeOptions("", true),
			SolrAddressability: solrv1beta1.SolrAddressabilityOptions{
				External: &solrv1beta1.ExternalAddressability{
					Method:                solrv1beta1.Ingress,
					DomainName:            "every-option.example.com",
					IngressTLSTermination: &solrv1beta1.SolrIngressTLSTermination{TLSSecret: everyOptionTLSSecret},
				},
			},
		},
		"mounted TLS with the passwords in the spec": {
			ZookeeperRef: &solrv1beta1.ZookeeperRef{
				ConnectionInfo: &solrv1beta1.ZookeeperConnectionInfo{InternalConnectionString: "zk-0.zk:2181"},
			},
			SolrTLS:       everyOptionMountedTLSOptions("/every-option/tls", false),
			SolrClientTLS: everyOptionMountedTLSOptions("/every-option/client-tls", true),
		},
	}
}

func everyOptionCustomExporterKubeOptions(providedConfigMap string, withSessionAffinityConfig bool) solrv1beta1.CustomExporterKubeOptions {
	deploymentLabels, deploymentAnnotations := everyOptionMeta("deployment")
	configMapLabels, configMapAnnotations := everyOptionMeta("configmap")
	return solrv1beta1.CustomExporterKubeOptions{
		PodOptions:        everyOptionPodOptions(),
		DeploymentOptions: &solrv1beta1.DeploymentOptions{Labels: deploymentLabels, Annotations: deploymentAnnotations},
		ServiceOptions:    everyOptionServiceOptions("service", withSessionAffinityConfig),
		ConfigMapOptions: &solrv1beta1.ConfigMapOptions{
			Labels:            configMapLabels,
			Annotations:       configMapAnnotations,
			ProvidedConfigMap: providedConfigMap,
		},
	}
}

// everyOptionReferencedSolrCloud is the SolrCloud that the exporter variant referencing a SolrCloud by name uses
const everyOptionReferencedSolrCloud = "every-option-cloud"

// everyOptionExporters are SolrPrometheusExporters that between them set every option.
// The objects that they reference, that the operator checks, are created by createEveryOptionReferencedObjects.
func everyOptionExporters() map[string]solrv1beta1.SolrPrometheusExporterSpec {
	return map[string]solrv1beta1.SolrPrometheusExporterSpec{
		"a ZooKeeper connection string, TLS from secrets, basic auth and a custom config": {
			SolrReference: solrv1beta1.SolrReference{
				Cloud: &solrv1beta1.SolrCloudReference{
					ZookeeperConnectionInfo: &solrv1beta1.ZookeeperConnectionInfo{
						InternalConnectionString: "zk-0.zk:2181",
						ExternalConnectionString: pointer.String("zk.example.com:2181"),
						ChRoot:                   "/every-option",
						AllACL:                   everyOptionZookeeperACL("all"),
						ReadOnlyACL:              everyOptionZookeeperACL("read-only"),
					},
				},
				SolrTLS:         everyOptionTLSOptions(everyOptionTLSSecret, solrv1beta1.Want),
				BasicAuthSecret: everyOptionBasicAuthSecret,
			},
			Image:              everyOptionImage("exporter"),
			CustomKubeOptions:  everyOptionCustomExporterKubeOptions("", false),
			ExporterEntrypoint: "/every-option/solr-exporter",
			NumThreads:         4,
			ScrapeInterval:     30,
			Config:             "<config/>",
			BusyBoxImage:       everyOptionImage("busybox"),
			RestartSchedule:    "@every 24h",
		},
		"a SolrCloud referenced by name, mounted TLS and a provided ConfigMap": {
			SolrReference: solrv1beta1.SolrReference{
				Cloud: &solrv1beta1.SolrCloudReference{
					Name:      everyOptionReferencedSolrCloud,
					Namespace: "default",
				},
				SolrTLS: everyOptionMountedTLSOptions("/every-option/tls", true),
			},
			CustomKubeOptions: everyOptionCustomExporterKubeOptions(everyOptionExporterConfigMap, true),
		},
		"a standalone Solr and mounted TLS with the passwords in the spec": {
			SolrReference: solrv1beta1.SolrReference{
				Standalone: &solrv1beta1.StandaloneSolrReference{Address: "https://solr.example.com:8983/solr"},
				SolrTLS:    everyOptionMountedTLSOptions("/every-option/tls", false),
			},
		},
	}
}

// everyOptionReferencedObjects returns the objects that the every-option fixtures reference, and that the operator
// requires to exist before it creates the resources for them.
func everyOptionReferencedObjects(namespace string, withSolrCloud bool) []client.Object {
	tlsSecret := func(name string) *corev1.Secret {
		return &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
			Data: map[string][]byte{
				util.DefaultPkcs12KeystoreFile:   []byte("mock keystore"),
				util.DefaultPkcs12TruststoreFile: []byte("mock truststore"),
				util.TLSCertKey:                  []byte("mock tls.crt"),
				everyOptionTLSPasswordKey:        []byte("mock password"),
			},
		}
	}
	objects := []client.Object{
		tlsSecret(everyOptionTLSSecret),
		tlsSecret(everyOptionClientTLSSecret),
		createBasicAuthSecret(everyOptionBasicAuthSecret, "every-option", namespace),
		&corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: everyOptionSecurityJsonSecret, Namespace: namespace},
			StringData: map[string]string{util.SecurityJsonFile: "{}"},
		},
		&corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Name: everyOptionSolrConfigMap, Namespace: namespace},
			Data:       map[string]string{util.LogXmlFile: "<Configuration/>"},
		},
		&corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Name: everyOptionExporterConfigMap, Namespace: namespace},
			Data:       map[string]string{util.PrometheusExporterConfigMapKey: "<config/>"},
		},
	}
	if withSolrCloud {
		objects = append(objects, &solrv1beta1.SolrCloud{
			ObjectMeta: metav1.ObjectMeta{Name: everyOptionReferencedSolrCloud, Namespace: namespace},
			Spec: solrv1beta1.SolrCloudSpec{
				ZookeeperRef: &solrv1beta1.ZookeeperRef{
					ConnectionInfo: &solrv1beta1.ZookeeperConnectionInfo{InternalConnectionString: "zk-0.zk:2181"},
				},
			},
		})
	}
	return objects
}
