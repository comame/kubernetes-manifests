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

async function onLoad() {
  const config = getKubernetesConfig();
  if (!config) {
    return;
  }

  const workloads = await fetch("/api/list-workloads", {
    method: "POST",
    body: JSON.stringify({
      KubeConfig: config,
    }),
  }).then((res) => res.json());

  for (const item of workloads.Items) {
    const li = document.createElement("li");

    const canTriggerBuild = item.Repository && item.Builds;
    const buildTriggerButton = `<button class="trigger-build" data-namespace="${item.Namespace}" data-name="${item.Name}" data-kind="${item.Kind}">ビルドをトリガー</button>`;

    li.innerHTML = `<div>
        <div>${item.Namespace}: ${item.Kind}/${item.Name}</div>
        <div><a href="${item.Repository}">${item.Repository}</a></div>
        <div><code>${item.Builds}</code></div>
        ${canTriggerBuild && buildTriggerButton}
    </div>`;

    workloadsUl.appendChild(li);
    document.querySelectorAll("button.trigger-build").forEach((button) => {
      /** @type {HTMLButtonElement} */ (button).addEventListener(
        "click",
        onClickTriggerBuild,
      );
    });
  }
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
