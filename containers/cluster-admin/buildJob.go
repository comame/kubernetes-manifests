package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"slices"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

type buildParam struct {
	// GitHub レポジトリ
	Repo string
	// 成果物のレポジトリ+イメージタグ
	Tags []string
	// Dockerfile のある場所
	ContextDir      string
	BuildIdentifier string
	// ビルドキャッシュを保持しておく用のイメージのタグ
	CacheTag string
}

var excludeNamespaces = []string{
	"calico-system",
	"cert-manager",
	"kube-node-lease",
	"kube-public",
	"kube-system",
	"metallb-system",
	"tigera-operator",
	buildJobNamespace,
}

var (
	buildJobNamespace = "cluster-admin-build"
)

type abstractWorkload struct {
	Kind       string
	Name       string
	Namespace  string
	Repository string
	Builds     string
	// ビルドジョブとワークロードを紐づける。とりあえず cluster-admin.comame.dev/builds アノテーションをそのまま使っておく
	BuildIdentifier string
}

type abstractJob struct {
	Name string
	// epoc
	Created         int64
	BuildIdentifier string
	// Running, Completed, Failed
	Status string
}

func createClientset(kubeConfig string) (*kubernetes.Clientset, error) {
	clientConfig, err := clientcmd.NewClientConfigFromBytes([]byte(kubeConfig))
	if err != nil {
		return nil, err
	}

	rawConfig, err := clientConfig.RawConfig()
	if err != nil {
		return nil, err
	}

	var user string
	if ctx, exists := rawConfig.Contexts[rawConfig.CurrentContext]; exists {
		user = ctx.AuthInfo
	}

	if user != "cluster-admin-user" {
		return nil, errors.New("想定外のユーザー")
	}

	restConfig, err := clientConfig.ClientConfig()
	if err != nil {
		return nil, err
	}

	clientset, err := kubernetes.NewForConfig(restConfig)
	if err != nil {
		return nil, err
	}

	return clientset, nil
}

// ビルドジョブの一覧を取る
func listAbstractJobs(ctx context.Context, clientset *kubernetes.Clientset) ([]abstractJob, error) {
	jobs, err := listJobs(ctx, clientset)
	if err != nil {
		return nil, err
	}

	var s []abstractJob
	for _, job := range jobs {
		var status string

		active := job.Status.Active
		succeeded := job.Status.Succeeded
		failed := job.Status.Failed
		terminating := int32(0)
		if job.Status.Terminating != nil {
			terminating = *job.Status.Terminating
		}

		if active == 0 && succeeded == 0 && failed == 0 && terminating == 0 {
			status = "Runnging"
		} else {
			if active > 0 || terminating > 0 {
				status = "Running"
			} else if failed > 0 {
				status = "Failed"
			} else {
				status = "Completed"
			}
		}

		s = append(s, abstractJob{
			Name:            job.Name,
			Created:         job.CreationTimestamp.Unix(),
			BuildIdentifier: job.Annotations["build.cluster-admin.comame.dev/build-identifier"],
			Status:          status,
		})
	}

	return s, nil
}

// ワークロードを name, kind, namespace から取って残りのフィールドを埋める
func getWorkload(ctx context.Context, clientset *kubernetes.Clientset, w abstractWorkload) (*abstractWorkload, error) {
	var objectMeta *metav1.ObjectMeta

	switch w.Kind {
	case "Deployment":
		deployment, err := getDeployment(ctx, clientset, w.Namespace, w.Name)
		if err != nil {
			return nil, err
		}
		objectMeta = &deployment.ObjectMeta
	case "StatefulSet":
		set, err := getStatefulSet(ctx, clientset, w.Namespace, w.Name)
		if err != nil {
			return nil, err
		}
		objectMeta = &set.ObjectMeta
	}

	if objectMeta == nil {
		return nil, errors.New("unknown workload kind")
	}

	return &abstractWorkload{
		Namespace:       objectMeta.Namespace,
		Name:            objectMeta.Name,
		Kind:            w.Kind,
		Repository:      objectMeta.Annotations["cluster-admin.comame.dev/repository"],
		Builds:          objectMeta.Annotations["cluster-admin.comame.dev/builds"],
		BuildIdentifier: objectMeta.Annotations["cluster-admin.comame.dev/builds"],
	}, nil
}

// ワークロードの一覧を取る
func listWorkloads(ctx context.Context, clientset *kubernetes.Clientset) ([]abstractWorkload, error) {
	namespaces, err := listNamespaces(ctx, clientset)
	if err != nil {
		return nil, err
	}

	var list []abstractWorkload

	for _, ns := range namespaces {
		if slices.Contains(excludeNamespaces, ns) {
			continue
		}

		deployments, err := listDeployments(ctx, clientset, ns)
		if err != nil {
			return nil, err
		}
		for _, deploy := range deployments {
			list = append(list, abstractWorkload{
				Kind:            "Deployment",
				Name:            deploy.Name,
				Namespace:       ns,
				Repository:      deploy.Annotations["cluster-admin.comame.dev/repository"],
				Builds:          deploy.Annotations["cluster-admin.comame.dev/builds"],
				BuildIdentifier: deploy.Annotations["cluster-admin.comame.dev/builds"],
			})
		}

		statefulsets, err := listStatefulSets(ctx, clientset, ns)
		if err != nil {
			return nil, err
		}
		for _, statefulset := range statefulsets {
			list = append(list, abstractWorkload{
				Kind:            "StatefulSet",
				Name:            statefulset.Name,
				Namespace:       ns,
				Repository:      statefulset.Annotations["cluster-admin.comame.dev/repository"],
				Builds:          statefulset.Annotations["cluster-admin.comame.dev/builds"],
				BuildIdentifier: statefulset.Annotations["cluster-admin.comame.dev/builds"],
			})
		}
	}

	return list, nil
}

// 指定したワークロードのビルドをリクエストする
func requestBuildJob(ctx context.Context, clientset *kubernetes.Clientset, unsafeWorkload abstractWorkload) error {
	target, err := getWorkload(ctx, clientset, unsafeWorkload)
	if err != nil {
		return err
	}

	timeTag := time.Now().Local().Format("20060102-150405")

	var params []buildParam
	for _, build := range strings.Split(target.Builds, ",") {
		tag := strings.Split(build, "=")
		if len(tag) != 2 {
			return errors.New("melformed builds in manifest")
		}

		repo := tag[0]
		context := tag[1]

		if !strings.HasPrefix(repo, "registry.comame.dev/") {
			return errors.New("melformed builds in manifest")
		}
		if !strings.HasPrefix(context, "/") {
			return errors.New("melformed builds in manifest")
		}

		params = append(params, buildParam{
			Repo:            target.Repository,
			Tags:            []string{repo + ":latest", repo + ":" + timeTag},
			ContextDir:      context,
			BuildIdentifier: target.Builds,
			CacheTag:        "registry.comame.dev/build-cache:" + hashString(repo),
		})
	}

	for _, param := range params {
		if err := createBuildJob(ctx, clientset, param); err != nil {
			return err
		}
	}

	return nil
}

func tailBuildJobLog(ctx context.Context, clientset *kubernetes.Clientset, name string, w io.Writer) error {
	pod, err := getJobPods(ctx, clientset, name)
	if err != nil {
		return err
	}

	req := clientset.CoreV1().Pods(buildJobNamespace).GetLogs(pod.Name, &corev1.PodLogOptions{})
	logStream, err := req.Stream(ctx)
	if err != nil {
		return err
	}
	defer logStream.Close()

	io.Copy(w, logStream)

	return nil
}

func listNamespaces(ctx context.Context, clientset *kubernetes.Clientset) ([]string, error) {
	list, err := clientset.CoreV1().Namespaces().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}

	var s []string
	for _, item := range list.Items {
		s = append(s, item.Name)
	}

	return s, nil
}

func getDeployment(ctx context.Context, clientset *kubernetes.Clientset, namespace, name string) (*appsv1.Deployment, error) {
	deploy, err := clientset.AppsV1().Deployments(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}

	return deploy, nil
}

func listDeployments(ctx context.Context, clientset *kubernetes.Clientset, namespace string) ([]appsv1.Deployment, error) {
	list, err := clientset.AppsV1().Deployments(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}

	return list.Items, nil
}

func getStatefulSet(ctx context.Context, clientset *kubernetes.Clientset, namespace, name string) (*appsv1.StatefulSet, error) {
	statefulset, err := clientset.AppsV1().StatefulSets(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}

	return statefulset, nil
}

func listStatefulSets(ctx context.Context, clientset *kubernetes.Clientset, namespace string) ([]appsv1.StatefulSet, error) {
	list, err := clientset.AppsV1().StatefulSets(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}

	return list.Items, nil
}

func listJobs(ctx context.Context, clientset *kubernetes.Clientset) ([]batchv1.Job, error) {
	list, err := clientset.BatchV1().Jobs(buildJobNamespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}

	return list.Items, nil
}

func getJobPods(ctx context.Context, clientset *kubernetes.Clientset, name string) (*corev1.Pod, error) {
	pods, err := clientset.CoreV1().Pods(buildJobNamespace).List(ctx, metav1.ListOptions{
		LabelSelector: fmt.Sprintf("job-name=%s", name),
	})
	if err != nil {
		return nil, err
	}
	if len(pods.Items) == 0 {
		return nil, errors.New("no pods")
	}
	if len(pods.Items) > 1 {
		return nil, errors.New("too many pods")
	}

	return &pods.Items[0], nil
}

func createBuildJob(ctx context.Context, clientset *kubernetes.Clientset, p buildParam) error {
	manifest := createJobManifest(p)

	created, err := clientset.BatchV1().Jobs(buildJobNamespace).Create(ctx, &manifest, metav1.CreateOptions{})
	if err != nil {
		return err
	}

	log.Println("created build job", created.Name, p)

	return nil
}

func createJobManifest(p buildParam) batchv1.Job {
	name := randomName()
	tags := strings.Join(p.Tags, ",")

	initContainerCommand := `apk update && apk add git
cat > /buildkit-config/buildkitd.toml <<'EOF'
[registry."docker.io"]
  mirrors = ["mirror.gcr.io"]
EOF
git clone --depth=1 $GITHUB_REPO.git /workspace
rm -rf /workspace/.git`

	return batchv1.Job{
		Name:      name,
		Namespace: buildJobNamespace,
		Annotations: map[string]string{
			"build.cluster-admin.comame.dev/build-identifier": p.BuildIdentifier,
		},
		Spec: batchv1.JobSpec{
			BackoffLimit: new(int32(0)),
			Template: corev1.PodTemplateSpec{
				Spec: corev1.PodSpec{
					RestartPolicy:                corev1.RestartPolicyNever,
					AutomountServiceAccountToken: new(false),
					InitContainers: []corev1.Container{{
						Name:            "create-dockerfile",
						Image:           "alpine:latest",
						ImagePullPolicy: corev1.PullAlways,
						Env: []corev1.EnvVar{{
							Name:  "GITHUB_REPO",
							Value: p.Repo,
						}},
						Command: []string{
							"sh",
							"-cx",
							initContainerCommand,
						},
						VolumeMounts: []corev1.VolumeMount{{
							Name:      "workspace",
							MountPath: "/workspace",
						}, {
							Name:      "buildkit-config",
							MountPath: "/buildkit-config",
						}},
					}},
					Containers: []corev1.Container{{
						Name:            "buildkit",
						Image:           "moby/buildkit:rootless",
						ImagePullPolicy: "Always",
						Env: []corev1.EnvVar{{
							Name:  "BUILDKITD_FLAGS",
							Value: "--oci-worker-no-process-sandbox --config /etc/buildkit/buildkitd.toml",
						}, {
							Name:  "CONFIG_DOCKER",
							Value: "/home/user/.docker",
						}, {
							Name:  "IMAGE_TAGS",
							Value: tags,
						}, {
							Name:  "CONTEXT_DIR",
							Value: p.ContextDir,
						}, {
							Name:  "CACHE_TAG",
							Value: p.CacheTag,
						}},
						Command: []string{"buildctl-daemonless.sh"},
						Args: []string{
							"build",
							"--frontend",
							"dockerfile.v0",
							"--local",
							"context=/workspace$(CONTEXT_DIR)",
							"--local",
							"dockerfile=/workspace$(CONTEXT_DIR)",
							"--output",
							"type=image,\"name=$(IMAGE_TAGS)\",push=true",
							"--export-cache",
							"type=registry,ref=$(CACHE_TAG),mode=max",
							"--import-cache",
							"type=registry,ref=$(CACHE_TAG)",
						},
						SecurityContext: &corev1.SecurityContext{
							RunAsUser:      new(int64(1000)),
							RunAsGroup:     new(int64(1000)),
							SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeUnconfined},
							AppArmorProfile: &corev1.AppArmorProfile{
								Type:             corev1.AppArmorProfileTypeLocalhost,
								LocalhostProfile: new("buildkit-rootless"),
							},
						},
						VolumeMounts: []corev1.VolumeMount{{
							Name:      "workspace",
							MountPath: "/workspace",
						}, {
							Name:      "docker-config",
							MountPath: "/home/user/.docker",
							ReadOnly:  true,
						}, {
							Name:      "buildkit-config",
							MountPath: "/etc/buildkit",
							ReadOnly:  true,
						}},
					}},
					Volumes: []corev1.Volume{{
						Name:     "workspace",
						EmptyDir: nil,
					}, {
						Name: "docker-config",
						Secret: &corev1.SecretVolumeSource{
							SecretName: "dockerconfigjson",
							Items: []corev1.KeyToPath{{
								Key:  ".dockerconfigjson",
								Path: "config.json",
							}},
						},
					}, {
						Name:     "buildkit-config",
						EmptyDir: nil,
					}},
					DNSPolicy: corev1.DNSNone,
					DNSConfig: &corev1.PodDNSConfig{
						Nameservers: []string{"192.168.0.153"},
					},
				},
			},
		},
	}
}
