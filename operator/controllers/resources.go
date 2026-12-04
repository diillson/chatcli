package controllers

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"

	platformv1alpha1 "github.com/diillson/chatcli/operator/api/v1alpha1"
	"github.com/diillson/chatcli/pkg/pqtls"
)

func labels(instance *platformv1alpha1.Instance) map[string]string {
	return map[string]string{
		"app.kubernetes.io/name":       "chatcli",
		"app.kubernetes.io/instance":   instance.Name,
		"app.kubernetes.io/managed-by": "chatcli-operator",
	}
}

// reconcileDeployment creates or updates the ChatCLI Deployment.
func (r *InstanceReconciler) reconcileDeployment(ctx context.Context, instance *platformv1alpha1.Instance) error {
	deploy := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      instance.Name,
			Namespace: instance.Namespace,
		},
	}

	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, deploy, func() error {
		// Set owner reference
		if err := controllerutil.SetControllerReference(instance, deploy, r.Scheme); err != nil {
			return err
		}

		replicas := int32(1)
		if instance.Spec.Replicas != nil {
			replicas = *instance.Spec.Replicas
		}

		deploy.Labels = labels(instance)

		// Compute hashes of config inputs so that changes trigger a rolling
		// update (the pod reads envFrom and config files only at startup).
		podAnnotations := map[string]string{}
		if sched := instance.Spec.Scheduling; sched != nil {
			for k, v := range sched.PodAnnotations {
				podAnnotations[k] = v
			}
		}
		if instance.Spec.Watcher != nil && instance.Spec.Watcher.Enabled && len(instance.Spec.Watcher.Targets) > 0 {
			yaml := buildWatchConfigYAML(instance.Spec.Watcher)
			hash := fmt.Sprintf("%x", sha256.Sum256([]byte(yaml)))
			podAnnotations["chatcli.io/watch-config-hash"] = hash[:16]
		}

		// Hash the main ConfigMap so env var changes trigger a rollout.
		{
			var cm corev1.ConfigMap
			key := types.NamespacedName{Name: instance.Name, Namespace: instance.Namespace}
			if err := r.Get(ctx, key, &cm); err == nil {
				raw := fmt.Sprintf("%v", cm.Data)
				hash := fmt.Sprintf("%x", sha256.Sum256([]byte(raw)))
				podAnnotations["chatcli.io/configmap-hash"] = hash[:16]
			}
		}

		// Hash the API keys Secret so creating/updating it triggers a rollout.
		if instance.Spec.APIKeys != nil {
			var secret corev1.Secret
			key := types.NamespacedName{Name: instance.Spec.APIKeys.Name, Namespace: instance.Namespace}
			if err := r.Get(ctx, key, &secret); err == nil {
				raw := fmt.Sprintf("%v", secret.Data)
				hash := fmt.Sprintf("%x", sha256.Sum256([]byte(raw)))
				podAnnotations["chatcli.io/secret-hash"] = hash[:16]
			}
		}

		// Hash the TLS Secret so certificate rotation triggers a rollout.
		if instance.Spec.Server.TLS != nil && instance.Spec.Server.TLS.Enabled && instance.Spec.Server.TLS.SecretName != "" {
			var secret corev1.Secret
			key := types.NamespacedName{Name: instance.Spec.Server.TLS.SecretName, Namespace: instance.Namespace}
			if err := r.Get(ctx, key, &secret); err == nil {
				raw := fmt.Sprintf("%v", secret.Data)
				hash := fmt.Sprintf("%x", sha256.Sum256([]byte(raw)))
				podAnnotations["chatcli.io/tls-hash"] = hash[:16]
			}
		}

		// Hash the credential Secrets the server reads at startup (token,
		// JWT material, client CA, CA bundle, encryption key, extraEnv
		// secret refs) so rotating any of them rolls the pods.
		credHash, err := hashSecretUses(ctx, r.Client, instance.Namespace, podCredentialSecretUses(instance))
		if err != nil {
			return err
		}
		if credHash != "" {
			podAnnotations[credentialsHashAnnotation] = credHash
		}

		// Hash the ConfigMaps mounted as files (MCP servers, agents,
		// skills): the server reads them only at startup.
		cmHash, err := hashMountedConfigMaps(ctx, r.Client, instance.Namespace, mountedConfigMapNames(instance))
		if err != nil {
			return err
		}
		if cmHash != "" {
			podAnnotations[mountedConfigMapsHashAnnotation] = cmHash
		}

		deploy.Spec = appsv1.DeploymentSpec{
			Replicas: &replicas,
			Strategy: deploymentStrategy(instance),
			Selector: &metav1.LabelSelector{
				MatchLabels: labels(instance),
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels:      labels(instance),
					Annotations: podAnnotations,
				},
				Spec: r.buildPodSpec(instance),
			},
		}
		return nil
	})
	return err
}

// deploymentStrategy picks how pods are replaced. The sessions PVC is
// ReadWriteOnce: a surge pod scheduled on another node would wait forever
// on Multi-Attach while the old pod holds the volume, so persistence uses
// Recreate. Without persistence the API server default (RollingUpdate) is
// kept.
func deploymentStrategy(instance *platformv1alpha1.Instance) appsv1.DeploymentStrategy {
	if instance.Spec.Persistence != nil && instance.Spec.Persistence.Enabled {
		return appsv1.DeploymentStrategy{Type: appsv1.RecreateDeploymentStrategyType}
	}
	return appsv1.DeploymentStrategy{}
}

// envShutdownDelay makes the server keep serving after SIGTERM, health
// already NOT_SERVING, before it stops.
const envShutdownDelay = "CHATCLI_SERVER_SHUTDOWN_DELAY"

// rollingShutdownDelay covers the endpoint and DNS propagation of a pod
// that is going away (the cluster DNS caches Service records for 5s).
const rollingShutdownDelay = "5s"

// shutdownDrainEnv turns the drain on when pods are replaced one by one
// (RollingUpdate, no persistence): a new connection that still resolves an
// old pod is then answered instead of refused. With persistence the
// Deployment uses Recreate, every old pod stops before any new one starts,
// and a drain would only lengthen the downtime. A value in spec.extraEnv
// wins.
func shutdownDrainEnv(instance *platformv1alpha1.Instance) []corev1.EnvVar {
	if deploymentStrategy(instance).Type == appsv1.RecreateDeploymentStrategyType {
		return nil
	}
	for _, e := range instance.Spec.ExtraEnv {
		if e.Name == envShutdownDelay {
			return nil
		}
	}
	return []corev1.EnvVar{{Name: envShutdownDelay, Value: rollingShutdownDelay}}
}

func (r *InstanceReconciler) buildPodSpec(instance *platformv1alpha1.Instance) corev1.PodSpec {
	// Build container args
	args := r.buildContainerArgs(instance)

	// Image — tag resolution order:
	//   1. instance.Spec.Image.Tag (explicit user pin — honored verbatim)
	//   2. CHATCLI_OPERATOR_APP_VERSION env var (set by the Helm chart to .Chart.AppVersion
	//      so a helm upgrade of the operator rolls managed Instances automatically)
	//   3. "latest" (final fallback when neither is present — e.g. make deploy without Helm)
	repo := "ghcr.io/diillson/chatcli"
	tag := "latest"
	pullPolicy := corev1.PullIfNotPresent
	if instance.Spec.Image.Repository != "" {
		repo = instance.Spec.Image.Repository
	}
	if instance.Spec.Image.Tag != "" {
		tag = instance.Spec.Image.Tag
	} else if v := os.Getenv("CHATCLI_OPERATOR_APP_VERSION"); v != "" {
		tag = v
	}
	if instance.Spec.Image.PullPolicy != "" {
		pullPolicy = instance.Spec.Image.PullPolicy
	}

	port := int32(50051)
	if instance.Spec.Server.Port > 0 {
		port = instance.Spec.Server.Port
	}

	metricsPort := int32(9090)
	if instance.Spec.Server.MetricsPort > 0 {
		metricsPort = instance.Spec.Server.MetricsPort
	}

	container := corev1.Container{
		Name:            "chatcli",
		Image:           fmt.Sprintf("%s:%s", repo, tag),
		ImagePullPolicy: pullPolicy,
		Command:         []string{"chatcli", "server"},
		Args:            args,
		Ports: []corev1.ContainerPort{
			{
				Name:          "grpc",
				ContainerPort: port,
				Protocol:      corev1.ProtocolTCP,
			},
			{
				Name:          "metrics",
				ContainerPort: metricsPort,
				Protocol:      corev1.ProtocolTCP,
			},
		},
		Resources:       instance.Spec.Resources,
		SecurityContext: restrictedContainerSecurityContext(),
		StartupProbe:    serverStartupProbe(),
		ReadinessProbe:  serverReadinessProbe(),
		LivenessProbe:   serverLivenessProbe(),
	}

	// HOME must be set explicitly: the container runs as UID 1000 which may not
	// have a passwd entry, so os.UserHomeDir() would fall back to "/" and the
	// read-only root filesystem would prevent log/session directory creation.
	container.Env = append(container.Env, corev1.EnvVar{
		Name:  "HOME",
		Value: "/home/chatcli",
	})

	// EnvFrom: ConfigMap (optional so the pod starts even if the ConfigMap is not yet created)
	container.EnvFrom = append(container.EnvFrom, corev1.EnvFromSource{
		ConfigMapRef: &corev1.ConfigMapEnvSource{
			LocalObjectReference: corev1.LocalObjectReference{Name: instance.Name},
			Optional:             boolPtr(true),
		},
	})

	// EnvFrom: API Keys Secret (optional so the pod starts before the Secret exists)
	if instance.Spec.APIKeys != nil {
		container.EnvFrom = append(container.EnvFrom, corev1.EnvFromSource{
			SecretRef: &corev1.SecretEnvSource{
				LocalObjectReference: corev1.LocalObjectReference{Name: instance.Spec.APIKeys.Name},
				Optional:             boolPtr(true),
			},
		})
	}

	// ExtraEnv: arbitrary env vars from spec.extraEnv (security config, custom vars, etc.)
	if len(instance.Spec.ExtraEnv) > 0 {
		container.Env = append(container.Env, instance.Spec.ExtraEnv...)
	}

	// JWT Secret reference from spec.server.security.jwtSecretRef
	if sec := instance.Spec.Server.Security; sec != nil && sec.JWTSecretRef != nil {
		container.Env = append(container.Env, corev1.EnvVar{
			Name: "CHATCLI_JWT_SECRET",
			ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: sec.JWTSecretRef.Name},
					Key:                  sec.JWTSecretRef.Key,
					Optional:             boolPtr(true),
				},
			},
		})
	}

	// Pipeline RPCs (server-hosted turn engine)
	if instance.Spec.Pipeline != nil && instance.Spec.Pipeline.Enabled {
		container.Env = append(container.Env, corev1.EnvVar{Name: "CHATCLI_SERVER_PIPELINE", Value: "true"})
	}

	container.Env = append(container.Env, featureEnv(instance.Spec.Features)...)
	container.Env = append(container.Env, atrestKeyEnv(instance)...)
	container.Env = append(container.Env, shutdownDrainEnv(instance)...)

	// RS256 verification key, issuer and audience from spec.server.security
	if sec := instance.Spec.Server.Security; sec != nil {
		if sec.JWTPublicKeyRef != nil {
			container.Env = append(container.Env, corev1.EnvVar{
				Name: "CHATCLI_JWT_PUBLIC_KEY",
				ValueFrom: &corev1.EnvVarSource{
					SecretKeyRef: &corev1.SecretKeySelector{
						LocalObjectReference: corev1.LocalObjectReference{Name: sec.JWTPublicKeyRef.Name},
						Key:                  sec.JWTPublicKeyRef.Key,
						Optional:             boolPtr(true),
					},
				},
			})
		}
		if sec.JWTIssuer != "" {
			container.Env = append(container.Env, corev1.EnvVar{Name: "CHATCLI_JWT_ISSUER", Value: sec.JWTIssuer})
		}
		if sec.JWTAudience != "" {
			container.Env = append(container.Env, corev1.EnvVar{Name: "CHATCLI_JWT_AUDIENCE", Value: sec.JWTAudience})
		}
		if sec.MTLSRole != "" {
			container.Env = append(container.Env, corev1.EnvVar{Name: "CHATCLI_MTLS_ROLE", Value: sec.MTLSRole})
		}
		if sec.TLSPostQuantum != "" {
			container.Env = append(container.Env, corev1.EnvVar{Name: pqtls.EnvMode, Value: sec.TLSPostQuantum})
		}
	}

	// Server token from spec.server.token
	if instance.Spec.Server.Token != nil {
		container.Env = append(container.Env, corev1.EnvVar{
			Name: "CHATCLI_SERVER_TOKEN",
			ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: instance.Spec.Server.Token.Name},
					Key:                  instance.Spec.Server.Token.Key,
					Optional:             boolPtr(true),
				},
			},
		})
	}

	volumeMounts, volumes, initContainers := r.buildInstanceVolumes(instance)
	container.VolumeMounts = volumeMounts

	podSpec := corev1.PodSpec{
		ServiceAccountName: instance.Name,
		InitContainers:     initContainers,
		Containers:         []corev1.Container{container},
		Volumes:            volumes,
	}
	// The server reads the operator-managed encryption key through the
	// API with its service account token, so the token must be mounted
	// even where a mutating policy defaults it off.
	if operatorManagedAtrestKey(instance) {
		podSpec.AutomountServiceAccountToken = boolPtr(true)
	}
	if sched := instance.Spec.Scheduling; sched != nil {
		podSpec.NodeSelector = sched.NodeSelector
		podSpec.Tolerations = sched.Tolerations
		podSpec.Affinity = sched.Affinity
		podSpec.ImagePullSecrets = sched.ImagePullSecrets
		podSpec.PriorityClassName = sched.PriorityClassName
	}

	if instance.Spec.SecurityContext != nil {
		podSpec.SecurityContext = instance.Spec.SecurityContext
	} else {
		// Default security context. FSGroup matches RunAsUser so the
		// sessions/plugins volumes are writable whatever ownership the
		// storage provisioner gives a fresh volume; OnRootMismatch skips
		// the recursive chown once the root already has the group.
		fsChange := corev1.FSGroupChangeOnRootMismatch
		podSpec.SecurityContext = &corev1.PodSecurityContext{
			RunAsNonRoot:        boolPtr(true),
			RunAsUser:           int64Ptr(1000),
			FSGroup:             int64Ptr(1000),
			FSGroupChangePolicy: &fsChange,
			SeccompProfile: &corev1.SeccompProfile{
				Type: corev1.SeccompProfileTypeRuntimeDefault,
			},
		}
	}

	return podSpec
}

// buildInstanceVolumes assembles the volume mounts, volumes and init
// containers an Instance pod needs: the writable tmp/data dirs required by
// the read-only root filesystem, then one optional block per feature
// (sessions PVC, TLS, watcher config, agents, skills, MCP, plugins).
func (r *InstanceReconciler) buildInstanceVolumes(instance *platformv1alpha1.Instance) ([]corev1.VolumeMount, []corev1.Volume, []corev1.Container) {
	var volumeMounts []corev1.VolumeMount
	var volumes []corev1.Volume

	// /tmp for read-only rootfs
	volumeMounts = append(volumeMounts, corev1.VolumeMount{
		Name:      "tmp",
		MountPath: "/tmp",
	})
	volumes = append(volumes, corev1.Volume{
		Name: "tmp",
		VolumeSource: corev1.VolumeSource{
			EmptyDir: &corev1.EmptyDirVolumeSource{
				SizeLimit: resourceQuantity("100Mi"),
			},
		},
	})

	// Writable data dir for logs and plugins (readOnlyRootFilesystem blocks writes to image layers)
	volumeMounts = append(volumeMounts, corev1.VolumeMount{
		Name:      "data",
		MountPath: "/home/chatcli/.chatcli",
	})
	volumes = append(volumes, corev1.Volume{
		Name: "data",
		VolumeSource: corev1.VolumeSource{
			EmptyDir: &corev1.EmptyDirVolumeSource{
				SizeLimit: resourceQuantity("200Mi"),
			},
		},
	})

	// Sessions PVC
	if instance.Spec.Persistence != nil && instance.Spec.Persistence.Enabled {
		volumeMounts = append(volumeMounts, corev1.VolumeMount{
			Name:      "sessions",
			MountPath: "/home/chatcli/.chatcli/sessions",
		})
		volumes = append(volumes, corev1.Volume{
			Name: "sessions",
			VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
					ClaimName: instance.Name + "-sessions",
				},
			},
		})
	}

	// TLS Secret
	if instance.Spec.Server.TLS != nil && instance.Spec.Server.TLS.Enabled && instance.Spec.Server.TLS.SecretName != "" {
		volumeMounts = append(volumeMounts, corev1.VolumeMount{
			Name:      "tls",
			MountPath: "/etc/chatcli/tls",
			ReadOnly:  true,
		})
		volumes = append(volumes, corev1.Volume{
			Name: "tls",
			VolumeSource: corev1.VolumeSource{
				Secret: &corev1.SecretVolumeSource{
					SecretName: instance.Spec.Server.TLS.SecretName,
				},
			},
		})
	}

	// Corporate CA bundle for every outbound TLS connection
	if f := instance.Spec.Features; f != nil && f.CABundleSecretName != "" {
		volumeMounts = append(volumeMounts, corev1.VolumeMount{
			Name:      "ca-bundle",
			MountPath: "/etc/chatcli/ca",
			ReadOnly:  true,
		})
		volumes = append(volumes, corev1.Volume{
			Name: "ca-bundle",
			VolumeSource: corev1.VolumeSource{
				Secret: &corev1.SecretVolumeSource{
					SecretName: f.CABundleSecretName,
				},
			},
		})
	}

	// Client CA for mutual TLS
	if tls := instance.Spec.Server.TLS; tls != nil && tls.Enabled && tls.ClientCASecretName != "" {
		volumeMounts = append(volumeMounts, corev1.VolumeMount{
			Name:      "client-ca",
			MountPath: "/etc/chatcli/client-ca",
			ReadOnly:  true,
		})
		volumes = append(volumes, corev1.Volume{
			Name: "client-ca",
			VolumeSource: corev1.VolumeSource{
				Secret: &corev1.SecretVolumeSource{
					SecretName: tls.ClientCASecretName,
				},
			},
		})
	}

	// Watch config volume (multi-target mode)
	if instance.Spec.Watcher != nil && instance.Spec.Watcher.Enabled && len(instance.Spec.Watcher.Targets) > 0 {
		volumeMounts = append(volumeMounts, corev1.VolumeMount{
			Name:      "watch-config",
			MountPath: "/etc/chatcli/watch",
			ReadOnly:  true,
		})
		volumes = append(volumes, corev1.Volume{
			Name: "watch-config",
			VolumeSource: corev1.VolumeSource{
				ConfigMap: &corev1.ConfigMapVolumeSource{
					LocalObjectReference: corev1.LocalObjectReference{
						Name: instance.Name + "-watch-config",
					},
				},
			},
		})
	}

	// Agents ConfigMap volume
	if instance.Spec.Agents != nil && instance.Spec.Agents.ConfigMapRef != nil {
		volumeMounts = append(volumeMounts, corev1.VolumeMount{
			Name:      "agents",
			MountPath: "/home/chatcli/.chatcli/agents",
			ReadOnly:  true,
		})
		volumes = append(volumes, corev1.Volume{
			Name: "agents",
			VolumeSource: corev1.VolumeSource{
				ConfigMap: &corev1.ConfigMapVolumeSource{
					LocalObjectReference: corev1.LocalObjectReference{
						Name: *instance.Spec.Agents.ConfigMapRef,
					},
				},
			},
		})
	}

	// Skills ConfigMap volume
	if instance.Spec.Agents != nil && instance.Spec.Agents.SkillsConfigMapRef != nil {
		volumeMounts = append(volumeMounts, corev1.VolumeMount{
			Name:      "skills",
			MountPath: "/home/chatcli/.chatcli/skills",
			ReadOnly:  true,
		})
		volumes = append(volumes, corev1.Volume{
			Name: "skills",
			VolumeSource: corev1.VolumeSource{
				ConfigMap: &corev1.ConfigMapVolumeSource{
					LocalObjectReference: corev1.LocalObjectReference{
						Name: *instance.Spec.Agents.SkillsConfigMapRef,
					},
				},
			},
		})
	}

	// MCP ConfigMap volume
	if instance.Spec.MCP != nil && instance.Spec.MCP.Enabled {
		mcpConfigMapName := instance.Name + "-mcp"
		if instance.Spec.MCP.ExistingConfigMap != "" {
			mcpConfigMapName = instance.Spec.MCP.ExistingConfigMap
		}
		volumeMounts = append(volumeMounts, corev1.VolumeMount{
			Name:      "mcp-config",
			MountPath: "/etc/chatcli/mcp",
			ReadOnly:  true,
		})
		volumes = append(volumes, corev1.Volume{
			Name: "mcp-config",
			VolumeSource: corev1.VolumeSource{
				ConfigMap: &corev1.ConfigMapVolumeSource{
					LocalObjectReference: corev1.LocalObjectReference{
						Name: mcpConfigMapName,
					},
				},
			},
		})
	}

	// Plugins volume (PVC or emptyDir for init container)
	var initContainers []corev1.Container
	if instance.Spec.Plugins != nil {
		if instance.Spec.Plugins.PVCName != "" {
			// Mount existing PVC with plugin binaries
			volumeMounts = append(volumeMounts, corev1.VolumeMount{
				Name:      "plugins",
				MountPath: "/home/chatcli/.chatcli/plugins",
			})
			volumes = append(volumes, corev1.Volume{
				Name: "plugins",
				VolumeSource: corev1.VolumeSource{
					PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
						ClaimName: instance.Spec.Plugins.PVCName,
					},
				},
			})
		} else if instance.Spec.Plugins.Image != "" {
			// Init container copies plugins from image to emptyDir
			volumeMounts = append(volumeMounts, corev1.VolumeMount{
				Name:      "plugins",
				MountPath: "/home/chatcli/.chatcli/plugins",
			})
			pluginsVolume := corev1.Volume{
				Name: "plugins",
				VolumeSource: corev1.VolumeSource{
					EmptyDir: &corev1.EmptyDirVolumeSource{
						SizeLimit: resourceQuantity("500Mi"),
					},
				},
			}
			volumes = append(volumes, pluginsVolume)

			// Provider plugins come from /providers/ in the same image.
			volumeMounts = append(volumeMounts, corev1.VolumeMount{
				Name:      "providers",
				MountPath: "/home/chatcli/.chatcli/providers",
			})
			volumes = append(volumes, corev1.Volume{
				Name: "providers",
				VolumeSource: corev1.VolumeSource{
					EmptyDir: &corev1.EmptyDirVolumeSource{
						SizeLimit: resourceQuantity("500Mi"),
					},
				},
			})

			initContainers = append(initContainers, corev1.Container{
				Name:  "plugin-loader",
				Image: instance.Spec.Plugins.Image,
				Command: []string{"sh", "-c",
					"cp -a /plugins/* /target-plugins/ 2>/dev/null || true; " +
						"cp -a /providers/* /target-providers/ 2>/dev/null || true"},
				// Same restricted context as the server container: the copy
				// only writes to the emptyDir, and a pod whose init container
				// lacks it is rejected under the restricted Pod Security
				// Standard.
				SecurityContext: restrictedContainerSecurityContext(),
				VolumeMounts: []corev1.VolumeMount{
					{
						Name:      "plugins",
						MountPath: "/target-plugins",
					},
					{
						Name:      "providers",
						MountPath: "/target-providers",
					},
				},
			})
		}

		// Publisher keys become the managed trusted-keys directory, which
		// every plugin load (tool and provider) trusts.
		if cm := instance.Spec.Plugins.TrustedKeysConfigMap; cm != "" {
			volumeMounts = append(volumeMounts, corev1.VolumeMount{
				Name:      "trusted-keys",
				MountPath: managedTrustedKeysDir,
				ReadOnly:  true,
			})
			volumes = append(volumes, corev1.Volume{
				Name: "trusted-keys",
				VolumeSource: corev1.VolumeSource{
					ConfigMap: &corev1.ConfigMapVolumeSource{
						LocalObjectReference: corev1.LocalObjectReference{Name: cm},
					},
				},
			})
		}
	}

	return volumeMounts, volumes, initContainers
}

// managedTrustedKeysDir is where chatcli reads administrator-managed
// publisher keys on Linux (next to /etc/chatcli/managed.env).
const managedTrustedKeysDir = "/etc/chatcli/trusted-keys"

func (r *InstanceReconciler) buildContainerArgs(instance *platformv1alpha1.Instance) []string {
	var args []string

	port := int32(50051)
	if instance.Spec.Server.Port > 0 {
		port = instance.Spec.Server.Port
	}
	args = append(args, "--port", strconv.Itoa(int(port)))

	// Metrics port (default 9090, enables Prometheus endpoint)
	metricsPort := int32(9090)
	if instance.Spec.Server.MetricsPort > 0 {
		metricsPort = instance.Spec.Server.MetricsPort
	}
	args = append(args, "--metrics-port", strconv.Itoa(int(metricsPort)))

	if instance.Spec.Provider != "" {
		args = append(args, "--provider", instance.Spec.Provider)
	}
	if instance.Spec.Model != "" {
		args = append(args, "--model", instance.Spec.Model)
	}

	// TLS args
	if instance.Spec.Server.TLS != nil && instance.Spec.Server.TLS.Enabled {
		args = append(args, "--tls-cert", "/etc/chatcli/tls/tls.crt")
		args = append(args, "--tls-key", "/etc/chatcli/tls/tls.key")
		if instance.Spec.Server.TLS.ClientCASecretName != "" {
			args = append(args, "--tls-client-ca", "/etc/chatcli/client-ca/ca.crt")
		}
	}

	// MCP args
	if instance.Spec.MCP != nil && instance.Spec.MCP.Enabled {
		args = append(args, "--mcp-config", "/etc/chatcli/mcp/mcp_servers.json")
	}

	// Watcher args
	if instance.Spec.Watcher != nil && instance.Spec.Watcher.Enabled {
		if len(instance.Spec.Watcher.Targets) > 0 {
			// Multi-target mode: use config file
			args = append(args, "--watch-config", "/etc/chatcli/watch/watch-config.yaml")
		} else if instance.Spec.Watcher.Deployment != "" {
			// Legacy single-target mode
			args = append(args, "--watch-deployment", instance.Spec.Watcher.Deployment)
			if instance.Spec.Watcher.Namespace != "" {
				args = append(args, "--watch-namespace", instance.Spec.Watcher.Namespace)
			}
			if instance.Spec.Watcher.Interval != "" {
				args = append(args, "--watch-interval", instance.Spec.Watcher.Interval)
			}
			if instance.Spec.Watcher.Window != "" {
				args = append(args, "--watch-window", instance.Spec.Watcher.Window)
			}
			if instance.Spec.Watcher.MaxLogLines > 0 {
				args = append(args, "--watch-max-log-lines", strconv.Itoa(int(instance.Spec.Watcher.MaxLogLines)))
			}
		}
	}

	return args
}

// reconcileService creates or updates the Service for gRPC.
// When replicas > 1, a headless Service is created to enable gRPC client-side load balancing.
func (r *InstanceReconciler) reconcileService(ctx context.Context, instance *platformv1alpha1.Instance) error {
	wantHeadless := instance.Spec.Replicas != nil && *instance.Spec.Replicas > 1

	// ClusterIP is immutable — if switching between regular ↔ headless, delete and recreate.
	existing := &corev1.Service{}
	if err := r.Get(ctx, types.NamespacedName{Name: instance.Name, Namespace: instance.Namespace}, existing); err == nil {
		isHeadless := existing.Spec.ClusterIP == corev1.ClusterIPNone
		if wantHeadless != isHeadless {
			if err := r.Delete(ctx, existing); err != nil && !errors.IsNotFound(err) {
				return fmt.Errorf("deleting Service for ClusterIP transition: %w", err)
			}
		}
	}

	svc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      instance.Name,
			Namespace: instance.Namespace,
		},
	}

	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, svc, func() error {
		if err := controllerutil.SetControllerReference(instance, svc, r.Scheme); err != nil {
			return err
		}

		port := int32(50051)
		if instance.Spec.Server.Port > 0 {
			port = instance.Spec.Server.Port
		}

		metricsPort := int32(9090)
		if instance.Spec.Server.MetricsPort > 0 {
			metricsPort = instance.Spec.Server.MetricsPort
		}

		svc.Labels = labels(instance)
		svc.Spec = corev1.ServiceSpec{
			Type:     corev1.ServiceTypeClusterIP,
			Selector: labels(instance),
			Ports: []corev1.ServicePort{
				{
					Name:       "grpc",
					Port:       port,
					TargetPort: intstr.FromString("grpc"),
					Protocol:   corev1.ProtocolTCP,
				},
				{
					Name:       "metrics",
					Port:       metricsPort,
					TargetPort: intstr.FromString("metrics"),
					Protocol:   corev1.ProtocolTCP,
				},
			},
		}
		if wantHeadless {
			svc.Spec.ClusterIP = corev1.ClusterIPNone
		}
		return nil
	})
	return err
}

// reconcileMCPConfigMap creates or updates a ConfigMap with mcp_servers.json for MCP integration.
func (r *InstanceReconciler) reconcileMCPConfigMap(ctx context.Context, instance *platformv1alpha1.Instance) error {
	if instance.Spec.MCP == nil || !instance.Spec.MCP.Enabled {
		return nil
	}
	// If using existing ConfigMap, nothing to create
	if instance.Spec.MCP.ExistingConfigMap != "" {
		return nil
	}

	// Build mcp_servers.json from spec
	type mcpServerJSON struct {
		Name      string            `json:"name"`
		Transport string            `json:"transport"`
		Command   string            `json:"command,omitempty"`
		Args      []string          `json:"args,omitempty"`
		Env       map[string]string `json:"env,omitempty"`
		URL       string            `json:"url,omitempty"`
		Enabled   bool              `json:"enabled"`
		Overrides []string          `json:"overrides,omitempty"`
	}
	type mcpConfig struct {
		Servers []mcpServerJSON `json:"mcpServers"`
	}

	cfg := mcpConfig{}
	for _, s := range instance.Spec.MCP.Servers {
		cfg.Servers = append(cfg.Servers, mcpServerJSON{
			Name:      s.Name,
			Transport: s.Transport,
			Command:   s.Command,
			Args:      s.Args,
			Env:       s.Env,
			URL:       s.URL,
			Enabled:   s.Enabled,
			Overrides: s.Overrides,
		})
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal MCP config: %w", err)
	}

	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      instance.Name + "-mcp",
			Namespace: instance.Namespace,
		},
	}

	_, err = ctrl.CreateOrUpdate(ctx, r.Client, cm, func() error {
		cm.Labels = labels(instance)
		cm.Data = map[string]string{
			"mcp_servers.json": string(data),
		}
		return ctrl.SetControllerReference(instance, cm, r.Scheme)
	})
	return err
}

// reconcileConfigMap creates or updates the ConfigMap with LLM/watcher env vars.
func (r *InstanceReconciler) reconcileConfigMap(ctx context.Context, instance *platformv1alpha1.Instance) error {
	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      instance.Name,
			Namespace: instance.Namespace,
		},
	}

	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, cm, func() error {
		if err := controllerutil.SetControllerReference(instance, cm, r.Scheme); err != nil {
			return err
		}

		cm.Labels = labels(instance)
		cm.Data = map[string]string{
			"LLM_PROVIDER": instance.Spec.Provider,
		}
		if instance.Spec.Model != "" {
			cm.Data["LLM_MODEL"] = instance.Spec.Model
		}
		if instance.Spec.Server.Port > 0 {
			cm.Data["CHATCLI_SERVER_PORT"] = strconv.Itoa(int(instance.Spec.Server.Port))
		}
		// Fallback chain configuration
		// A non-empty CHATCLI_FALLBACK_PROVIDERS is what turns the chain on
		// in the server; there is no separate enable switch to write.
		if instance.Spec.Fallback != nil && instance.Spec.Fallback.Enabled && len(instance.Spec.Fallback.Providers) > 0 {
			for k, v := range fallbackChainEnv(instance) {
				cm.Data[k] = v
			}

			// Always written: the CRD defaults an omitted maxRetries to 2, so
			// 0 here is an explicit "no retry, fail over at once" and must
			// not fall back to the server's own default.
			cm.Data["CHATCLI_FALLBACK_MAX_RETRIES"] = strconv.Itoa(int(instance.Spec.Fallback.MaxRetries))
			if instance.Spec.Fallback.CooldownBase != "" {
				cm.Data["CHATCLI_FALLBACK_COOLDOWN_BASE"] = instance.Spec.Fallback.CooldownBase
			}
			if instance.Spec.Fallback.CooldownMax != "" {
				cm.Data["CHATCLI_FALLBACK_COOLDOWN_MAX"] = instance.Spec.Fallback.CooldownMax
			}
		}

		// Security configuration from spec.server.security
		if sec := instance.Spec.Server.Security; sec != nil {
			if sec.RateLimitRPS != nil {
				cm.Data["CHATCLI_RATE_LIMIT_RPS"] = strconv.Itoa(int(*sec.RateLimitRPS))
			}
			if sec.RateLimitBurst != nil {
				cm.Data["CHATCLI_RATE_LIMIT_BURST"] = strconv.Itoa(int(*sec.RateLimitBurst))
			}
			if sec.MaxRecvMsgSize != nil {
				cm.Data["CHATCLI_MAX_RECV_MSG_SIZE"] = strconv.Itoa(int(*sec.MaxRecvMsgSize))
			}
			if sec.MaxSendMsgSize != nil {
				cm.Data["CHATCLI_MAX_SEND_MSG_SIZE"] = strconv.Itoa(int(*sec.MaxSendMsgSize))
			}
			if sec.MaxConcurrentStreams != nil {
				cm.Data["CHATCLI_MAX_CONCURRENT_STREAMS"] = strconv.Itoa(int(*sec.MaxConcurrentStreams))
			}
			if sec.BindAddress != "" {
				cm.Data["CHATCLI_BIND_ADDRESS"] = sec.BindAddress
			}
			if sec.AuditLogPath != "" {
				cm.Data["CHATCLI_AUDIT_LOG_PATH"] = sec.AuditLogPath
			}
			if sec.Debug {
				cm.Data["CHATCLI_DEBUG"] = "true"
			}
			if sec.EnableReflection {
				cm.Data["CHATCLI_GRPC_REFLECTION"] = "true"
			}
		}

		if instance.Spec.Watcher != nil && instance.Spec.Watcher.Enabled {
			cm.Data["CHATCLI_WATCH_DEPLOYMENT"] = instance.Spec.Watcher.Deployment
			cm.Data["CHATCLI_WATCH_NAMESPACE"] = instance.Spec.Watcher.Namespace
			if instance.Spec.Watcher.Interval != "" {
				cm.Data["CHATCLI_WATCH_INTERVAL"] = instance.Spec.Watcher.Interval
			}
			if instance.Spec.Watcher.Window != "" {
				cm.Data["CHATCLI_WATCH_WINDOW"] = instance.Spec.Watcher.Window
			}
			if instance.Spec.Watcher.MaxLogLines > 0 {
				cm.Data["CHATCLI_WATCH_MAX_LOG_LINES"] = strconv.Itoa(int(instance.Spec.Watcher.MaxLogLines))
			}
		}
		return nil
	})
	return err
}

// reconcileWatchConfigMap creates the ConfigMap with multi-target watch config YAML.
func (r *InstanceReconciler) reconcileWatchConfigMap(ctx context.Context, instance *platformv1alpha1.Instance) error {
	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      instance.Name + "-watch-config",
			Namespace: instance.Namespace,
		},
	}

	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, cm, func() error {
		if err := controllerutil.SetControllerReference(instance, cm, r.Scheme); err != nil {
			return err
		}

		cm.Labels = labels(instance)
		cm.Data = map[string]string{
			"watch-config.yaml": buildWatchConfigYAML(instance.Spec.Watcher),
		}
		return nil
	})
	return err
}

// buildWatchConfigYAML generates the multi-target watch config YAML from the CRD spec.
func buildWatchConfigYAML(watcher *platformv1alpha1.WatcherSpec) string {
	var b strings.Builder

	if watcher.Interval != "" {
		fmt.Fprintf(&b, "interval: %q\n", watcher.Interval)
	}
	if watcher.Window != "" {
		fmt.Fprintf(&b, "window: %q\n", watcher.Window)
	}
	if watcher.MaxLogLines > 0 {
		fmt.Fprintf(&b, "maxLogLines: %d\n", watcher.MaxLogLines)
	}
	if watcher.MaxContextChars > 0 {
		fmt.Fprintf(&b, "maxContextChars: %d\n", watcher.MaxContextChars)
	}

	b.WriteString("targets:\n")
	for i := range watcher.Targets {
		t := &watcher.Targets[i]
		fmt.Fprintf(&b, "  - deployment: %q\n", t.ResourceName())
		fmt.Fprintf(&b, "    kind: %q\n", t.ResourceKind())
		ns := t.Namespace
		if ns == "" {
			ns = "default"
		}
		fmt.Fprintf(&b, "    namespace: %q\n", ns)
		if t.MetricsPort > 0 {
			fmt.Fprintf(&b, "    metricsPort: %d\n", t.MetricsPort)
		}
		if t.MetricsPath != "" {
			fmt.Fprintf(&b, "    metricsPath: %q\n", t.MetricsPath)
		}
		if len(t.MetricsFilter) > 0 {
			b.WriteString("    metricsFilter:\n")
			for _, f := range t.MetricsFilter {
				fmt.Fprintf(&b, "      - %q\n", f)
			}
		}
	}

	return b.String()
}

// reconcileServiceAccount creates or updates the ServiceAccount.
func (r *InstanceReconciler) reconcileServiceAccount(ctx context.Context, instance *platformv1alpha1.Instance) error {
	sa := &corev1.ServiceAccount{
		ObjectMeta: metav1.ObjectMeta{
			Name:      instance.Name,
			Namespace: instance.Namespace,
		},
	}

	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, sa, func() error {
		if err := controllerutil.SetControllerReference(instance, sa, r.Scheme); err != nil {
			return err
		}
		sa.Labels = labels(instance)
		// Merge the declared annotations over whatever is there: keys other
		// tools added (IRSA controllers, mesh injectors) survive.
		if instance.Spec.ServiceAccount != nil && len(instance.Spec.ServiceAccount.Annotations) > 0 {
			if sa.Annotations == nil {
				sa.Annotations = map[string]string{}
			}
			for k, v := range instance.Spec.ServiceAccount.Annotations {
				sa.Annotations[k] = v
			}
		}
		return nil
	})
	return err
}

// featureEnv renders spec.features as the server's own variables. Only
// what is set is rendered, so the server defaults keep applying otherwise.
func featureEnv(f *platformv1alpha1.FeaturesSpec) []corev1.EnvVar {
	if f == nil {
		return nil
	}
	var env []corev1.EnvVar
	add := func(name, value string) { env = append(env, corev1.EnvVar{Name: name, Value: value}) }
	if f.Memory != nil {
		add("CHATCLI_MEMORY_ENABLED", strconv.FormatBool(f.Memory.Enabled))
		if f.Memory.Mode != "" {
			add("CHATCLI_MEMORY_MODE", f.Memory.Mode)
		}
		if f.Memory.Vault != nil {
			add("CHATCLI_MEMORY_VAULT", strconv.FormatBool(*f.Memory.Vault))
		}
	}
	if f.Knowledge != nil {
		add("CHATCLI_CHAT_KNOWLEDGE", strconv.FormatBool(*f.Knowledge))
	}
	if f.Budget != nil {
		if f.Budget.SessionUSD != "" {
			add("CHATCLI_SESSION_BUDGET_USD", f.Budget.SessionUSD)
		}
		if f.Budget.DailyUSD != "" {
			add("CHATCLI_DAILY_BUDGET_USD", f.Budget.DailyUSD)
		}
		if f.Budget.HardStop {
			add("CHATCLI_BUDGET_HARD_STOP", "true")
		}
	}
	if f.Hub != nil {
		add("CHATCLI_HUB_ENABLED", strconv.FormatBool(*f.Hub))
	}
	if f.CABundleSecretName != "" {
		add("CHATCLI_CA_BUNDLE", "/etc/chatcli/ca/ca.crt")
	}
	if f.AllowHTTPProviders {
		add("CHATCLI_ALLOW_HTTP_PROVIDERS", "true")
	}
	if f.EncryptionKeyRef != nil {
		env = append(env, corev1.EnvVar{
			Name: "CHATCLI_ENCRYPTION_KEY",
			ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: f.EncryptionKeyRef.Name},
					Key:                  f.EncryptionKeyRef.Key,
					Optional:             boolPtr(true),
				},
			},
		})
	}
	if lr := f.LogRotation; lr != nil {
		if lr.MaxSizeMB > 0 {
			add("CHATCLI_LOG_MAX_SIZE_MB", strconv.Itoa(int(lr.MaxSizeMB)))
		}
		if lr.MaxBackups > 0 {
			add("CHATCLI_LOG_MAX_BACKUPS", strconv.Itoa(int(lr.MaxBackups)))
		}
		if lr.MaxAgeDays > 0 {
			add("CHATCLI_LOG_MAX_AGE_DAYS", strconv.Itoa(int(lr.MaxAgeDays)))
		}
		if lr.Compress {
			add("CHATCLI_LOG_COMPRESS", "true")
		}
	}
	return env
}

// watcherPolicyRules returns the RBAC rules needed by the K8s watcher.
func watcherPolicyRules() []rbacv1.PolicyRule {
	return []rbacv1.PolicyRule{
		{
			APIGroups: []string{""},
			Resources: []string{"pods", "pods/log", "events", "services", "endpoints"},
			Verbs:     []string{"get", "list", "watch"},
		},
		{
			APIGroups: []string{"apps"},
			Resources: []string{"deployments", "replicasets", "statefulsets", "daemonsets"},
			Verbs:     []string{"get", "list", "watch"},
		},
		{
			// Job and CronJob watch targets.
			APIGroups: []string{"batch"},
			Resources: []string{"jobs", "cronjobs"},
			Verbs:     []string{"get", "list", "watch"},
		},
		{
			APIGroups: []string{"autoscaling"},
			Resources: []string{"horizontalpodautoscalers"},
			Verbs:     []string{"get", "list", "watch"},
		},
		{
			APIGroups: []string{"networking.k8s.io"},
			Resources: []string{"ingresses"},
			Verbs:     []string{"get", "list", "watch"},
		},
		{
			APIGroups: []string{"metrics.k8s.io"},
			Resources: []string{"pods", "nodes"},
			Verbs:     []string{"get", "list"},
		},
		{
			APIGroups: []string{""},
			Resources: []string{"nodes"},
			Verbs:     []string{"get", "list", "watch"},
		},
	}
}

// needsClusterRBAC returns true when the watcher reads outside the
// Instance's namespace: multi-target watches spanning namespaces, or the
// legacy single target (watcher.deployment + watcher.namespace) pointing at
// another namespace. A namespaced Role cannot grant either.
func needsClusterRBAC(instance *platformv1alpha1.Instance) bool {
	w := instance.Spec.Watcher
	if w == nil {
		return false
	}
	if len(w.Targets) == 0 {
		if w.Deployment == "" {
			return false
		}
		// The server watches "default" when --watch-namespace is absent.
		ns := w.Namespace
		if ns == "" {
			ns = "default"
		}
		return ns != instance.Namespace
	}
	namespaces := make(map[string]struct{})
	for _, t := range instance.Spec.Watcher.Targets {
		ns := t.Namespace
		if ns == "" {
			ns = "default"
		}
		namespaces[ns] = struct{}{}
	}
	// ClusterRole needed when targets are in multiple namespaces OR
	// when any target is in a different namespace than the Instance itself.
	if len(namespaces) > 1 {
		return true
	}
	for ns := range namespaces {
		if ns != instance.Namespace {
			return true
		}
	}
	return false
}

// reconcileRBAC creates Role + RoleBinding (or ClusterRole + ClusterRoleBinding for multi-namespace).
func (r *InstanceReconciler) reconcileRBAC(ctx context.Context, instance *platformv1alpha1.Instance) error {
	if needsClusterRBAC(instance) {
		return r.reconcileClusterRBAC(ctx, instance)
	}
	return r.reconcileNamespacedRBAC(ctx, instance)
}

// reconcileNamespacedRBAC creates Role + RoleBinding for single-namespace watcher access.
func (r *InstanceReconciler) reconcileNamespacedRBAC(ctx context.Context, instance *platformv1alpha1.Instance) error {
	role := &rbacv1.Role{
		ObjectMeta: metav1.ObjectMeta{
			Name:      instance.Name + "-watcher",
			Namespace: instance.Namespace,
		},
	}

	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, role, func() error {
		if err := controllerutil.SetControllerReference(instance, role, r.Scheme); err != nil {
			return err
		}
		role.Labels = labels(instance)
		role.Rules = watcherPolicyRules()
		return nil
	})
	if err != nil {
		return err
	}

	rb := &rbacv1.RoleBinding{
		ObjectMeta: metav1.ObjectMeta{
			Name:      instance.Name + "-watcher",
			Namespace: instance.Namespace,
		},
	}

	_, err = controllerutil.CreateOrUpdate(ctx, r.Client, rb, func() error {
		if err := controllerutil.SetControllerReference(instance, rb, r.Scheme); err != nil {
			return err
		}
		rb.Labels = labels(instance)
		rb.RoleRef = rbacv1.RoleRef{
			APIGroup: "rbac.authorization.k8s.io",
			Kind:     "Role",
			Name:     role.Name,
		}
		rb.Subjects = []rbacv1.Subject{
			{
				Kind:      "ServiceAccount",
				Name:      instance.Name,
				Namespace: instance.Namespace,
			},
		}
		return nil
	})
	return err
}

// SharedWatcherClusterRole is the name of the pre-provisioned ClusterRole used for
// multi-namespace watcher access. It is deployed by the Helm chart / kustomize overlay
// (see deploy/helm/chatcli-operator/templates/rbac.yaml) so the operator never needs
// create/update/delete permissions on ClusterRoles (Security H5).
const SharedWatcherClusterRole = "chatcli-watcher"

// reconcileClusterRBAC creates a per-Instance ClusterRoleBinding that references the
// pre-provisioned SharedWatcherClusterRole. The ClusterRole itself is NOT created here.
func (r *InstanceReconciler) reconcileClusterRBAC(ctx context.Context, instance *platformv1alpha1.Instance) error {
	crbName := instance.Namespace + "-" + instance.Name + "-watcher"
	log := log.FromContext(ctx)

	// Migration from pre-1.105.1 operators: the old reconciler created the CRB with
	// roleRef pointing at a per-Instance ClusterRole (same name as the CRB). Kubernetes
	// makes roleRef immutable, so CreateOrUpdate fails with "cannot change roleRef".
	// Detect and delete the stale CRB so the Create below rebuilds it against the
	// shared chatcli-watcher ClusterRole.
	existing := &rbacv1.ClusterRoleBinding{}
	if err := r.Get(ctx, types.NamespacedName{Name: crbName}, existing); err == nil {
		if existing.RoleRef.Name != SharedWatcherClusterRole {
			log.Info("Stale ClusterRoleBinding detected (migration from pre-1.105.1), recreating",
				"name", crbName, "oldRoleRef", existing.RoleRef.Name, "newRoleRef", SharedWatcherClusterRole)
			if err := r.Delete(ctx, existing); err != nil && !errors.IsNotFound(err) {
				return fmt.Errorf("deleting stale CRB %s for roleRef migration: %w", crbName, err)
			}
		}
	} else if !errors.IsNotFound(err) {
		return fmt.Errorf("getting CRB %s: %w", crbName, err)
	}

	crb := &rbacv1.ClusterRoleBinding{
		ObjectMeta: metav1.ObjectMeta{Name: crbName},
	}

	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, crb, func() error {
		crb.Labels = labels(instance)
		crb.RoleRef = rbacv1.RoleRef{
			APIGroup: "rbac.authorization.k8s.io",
			Kind:     "ClusterRole",
			Name:     SharedWatcherClusterRole,
		}
		crb.Subjects = []rbacv1.Subject{
			{
				Kind:      "ServiceAccount",
				Name:      instance.Name,
				Namespace: instance.Namespace,
			},
		}
		return nil
	})
	return err
}

// reconcilePVC creates the PersistentVolumeClaim for session persistence.
func (r *InstanceReconciler) reconcilePVC(ctx context.Context, instance *platformv1alpha1.Instance) error {
	pvcName := instance.Name + "-sessions"

	// Check if PVC already exists (PVCs are immutable after creation)
	existing := &corev1.PersistentVolumeClaim{}
	err := r.Get(ctx, types.NamespacedName{Name: pvcName, Namespace: instance.Namespace}, existing)
	if err == nil {
		// PVC already exists, nothing to do
		return nil
	}
	if !errors.IsNotFound(err) {
		return err
	}

	// Create new PVC
	size := "1Gi"
	if instance.Spec.Persistence.Size != "" {
		size = instance.Spec.Persistence.Size
	}

	pvc := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{
			Name:      pvcName,
			Namespace: instance.Namespace,
			Labels:    labels(instance),
		},
		Spec: corev1.PersistentVolumeClaimSpec{
			AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
			Resources: corev1.VolumeResourceRequirements{
				Requests: corev1.ResourceList{
					corev1.ResourceStorage: resource.MustParse(size),
				},
			},
		},
	}

	if instance.Spec.Persistence.StorageClassName != nil {
		pvc.Spec.StorageClassName = instance.Spec.Persistence.StorageClassName
	}

	if err := controllerutil.SetControllerReference(instance, pvc, r.Scheme); err != nil {
		return err
	}

	return r.Create(ctx, pvc)
}

func boolPtr(b bool) *bool {
	return &b
}

func int64Ptr(i int64) *int64 {
	return &i
}

func resourceQuantity(s string) *resource.Quantity {
	q := resource.MustParse(s)
	return &q
}
