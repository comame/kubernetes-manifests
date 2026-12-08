// @ts-check

const kubeConfigInput = /** @type {HTMLInputElement} */ (
  document.getElementById("kube-config-input")
);
kubeConfigInput.addEventListener("input", onLoadKubernetesConfig);

const listJobsButton = /** @type {HTMLButtonElement} */ (
  document.getElementById("list-jobs")
);

const workloadsUl = /** @type {HTMLUListElement} */ (
  document.getElementById("workloads")
);

window.addEventListener("load", onLoad);

/**
 * @typedef {{
 *  Kind: string,
 *  Name: string,
 *  Namespace: string,
 *  Repository: string,
 *  Builds: string,
 *  BuildIdentifier: string,
 * }} workload abstractWorkload in buildJob.go
 *
 * @type {workload[]}
 */
let workloads = [];

/** ロード時にワークロードの一覧を取って表示する */
async function onLoad() {
  const config = getKubernetesConfig();
  if (!config) {
    return;
  }

  /** @type {{Items: workload[]}} */
  const workloadsRes = await fetch("/api/list-workloads", {
    method: "POST",
    body: JSON.stringify({
      KubeConfig: config,
    }),
  }).then((res) => res.json());
  workloads = workloadsRes.Items;

  for (const item of workloads) {
    const li = renderWorkload(item);
    workloadsUl.appendChild(li);
  }
}

/**
 * @param {workload} workload
 * @return {HTMLLIElement}
 */
function renderWorkload(workload) {
  const li = document.createElement("li");

  const buildTriggerButton = document.createElement("button");
  buildTriggerButton.className = "trigger-build";
  buildTriggerButton.dataset["namespace"] = workload.Namespace;
  buildTriggerButton.dataset["name"] = workload.Name;
  buildTriggerButton.dataset["kind"] = workload.Kind;
  buildTriggerButton.innerText = "ビルドをトリガー";
  buildTriggerButton.addEventListener("click", onClickTriggerBuild);

  const canTriggerBuild = workload.Repository && workload.Builds;
  li.innerHTML = `
        <div>${workload.Namespace}: ${workload.Kind}/${workload.Name}</div>
        <div><a href="${workload.Repository}">${workload.Repository}</a></div>
        <div><code>${workload.Builds}</code></div>
  `;
  if (canTriggerBuild) {
    li.appendChild(buildTriggerButton);
  }
  // TODO: ビルド状態をアタッチする

  return li;
}

/**
 * @param {MouseEvent} e
 */
async function onClickTriggerBuild(e) {
  if (!confirm("OK?")) {
    return;
  }

  const config = getKubernetesConfig();
  if (!config) {
    return;
  }

  const currentTarget = /** @type {HTMLButtonElement} */ (e.currentTarget);

  const namespace = currentTarget.getAttribute("data-namespace");
  const name = currentTarget.getAttribute("data-name");
  const kind = currentTarget.getAttribute("data-kind");

  if (!namespace || !name || !kind) {
    return;
  }

  await fetch("/api/start-build", {
    method: "POST",
    body: JSON.stringify({
      KubeConfig: config,
      Kind: kind,
      Name: name,
      Namespace: namespace,
    }),
  });
}

/**
 * @param {InputEvent} e
 */
async function onLoadKubernetesConfig(e) {
  const files = /** @type {HTMLInputElement} */ (e.currentTarget).files;

  if (files === null || files.length < 1) {
    return;
  }

  if (files[0].name != "config") {
    return;
  }

  const content = await files[0].text();

  localStorage.setItem("kube-config", content);

  location.reload();
}

/**
 * @return string|null
 */
function getKubernetesConfig() {
  return localStorage.getItem("kube-config");
}
