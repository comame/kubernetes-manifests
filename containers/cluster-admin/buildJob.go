package main

import (
	"context"
	"errors"
	"log"
	"slices"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

type buildParam struct {
	Repo            string
	Tags            []string
	ContextDir      string
	BuildIdentifier string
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

var buildJobNamespace = "cluster-admin-build"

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
	// Pending, Running, Completed, Failed
	Status string
}

func createClientset(kubeConfig string) (*kubernetes.Clientset, error) {
	config, err := clientcmd.RESTConfigFromKubeConfig([]byte(kubeConfig))
	if err != nil {
		return nil, err
	}

	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, err
	}

	return clientset, nil
}

// ビルドジョブの一覧を取る
func listAbstractJobs(ctx context.Context, clientset *kubernetes.Clientset) ([]abstractJob, error) {
	panic("TODO: implement")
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
	// TODO: 遅いのでちゃんと取得する
	workloads, err := listWorkloads(ctx, clientset)
	if err != nil {
		return err
	}

	// 引数として渡された abstractWorkload のビルド用指示は信頼せず、マニフェストから引き直す
	var target *abstractWorkload
	for _, w := range workloads {
		if w.Kind == unsafeWorkload.Kind &&
			w.Name == unsafeWorkload.Name &&
			w.Namespace == unsafeWorkload.Namespace {
			target = &w
		}
	}
	if target == nil {
		return errors.New("workload not found")
	}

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
			Tags:            []string{repo + ":test"}, // TODO: 時刻ベースとlatestがいいかな
			ContextDir:      context,
			BuildIdentifier: target.Builds,
		})
	}

	for _, param := range params {
		if err := createBuildJob(ctx, clientset, param); err != nil {
			return err
		}
	}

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
							"type=image,name=$(IMAGE_TAGS),push=true",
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
				},
			},
		},
	}
}
