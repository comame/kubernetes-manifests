// @ts-check

const kubeConfigInput = /** @type {HTMLInputElement} */ (
  document.getElementById("kube-config-input")
);
kubeConfigInput.addEventListener("change", onLoadKubernetesConfig);

const listJobsButton = /** @type {HTMLButtonElement} */ (
  document.getElementById("list-jobs")
);

const workloadsUl = /** @type {HTMLUListElement} */ (
  document.getElementById("workloads")
);

window.addEventListener("load", onLoad);

/**
 * @typedef {{
 *  Name: string,
 *  Created: number,
 *  BuildIdentifier: string,
 *  Status: 'Running'|'Completed'|'Failed'
 * }} job abstractJob at buildJob.go
 */

async function triggerUpdateJobs() {
  const config = getKubernetesConfig();
  if (!config) {
    return;
  }

  /** @type {{Items: job[]}} */
  const jobs = await fetch("/api/list-jobs", {
    method: "POST",
    body: JSON.stringify({
      KubeConfig: config,
    }),
  }).then((res) => res.json());

  /** @type {HTMLElement[]} */
  const jobStatusElements = Array.from(
    document.querySelectorAll("ul.build-status"),
  );
  for (const el of jobStatusElements) {
    el.innerHTML = "";
    const buildIdentifier = el.dataset["buildIdentifier"];
    const thisJobs = jobs.Items.filter(
      (j) => j.BuildIdentifier === buildIdentifier,
    );
    thisJobs.sort((a, b) => a.Created - b.Created);
    for (const job of thisJobs) {
      const li = document.createElement("li");
      const a = document.createElement("a");
      a.href = `#`;
      a.textContent = `${new Date(job.Created * 1000).toISOString()}: ${job.Name}: ${job.Status}`;
      a.addEventListener("click", async () => {
        const dialog = document.createElement("dialog");
        dialog.id = "log-dialog";
        const textarea = document.createElement("textarea");
        textarea.readOnly = true;
        dialog.appendChild(textarea);
        dialog.closedBy = "any";
        workloadsUl.appendChild(dialog);

        const fetchLog = async () => {
          const log = await fetch(`/api/job/logs/${job.Name}`, {
            method: "POST",
            body: JSON.stringify({
              KubeConfig: config,
            }),
          }).then((res) => res.text());

          textarea.value = log;
        };
        const intervalID = setInterval(() => {
          fetchLog();
        }, 1000);
        dialog.addEventListener("close", () => {
          clearInterval(intervalID);
        });

        dialog.showModal();
      });
      li.appendChild(a);
      el.appendChild(li);
    }
  }
}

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

  triggerUpdateJobs();
  setInterval(triggerUpdateJobs, 5 * 1000);
}

/**
 * @param {workload} workload
 * @return {HTMLLIElement}
 */
function renderWorkload(workload) {
  const li = document.createElement("li");
  li.className = "workload";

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

  const buildStatus = document.createElement("ul");
  buildStatus.className = "build-status";
  buildStatus.dataset["buildIdentifier"] = workload.BuildIdentifier;
  li.appendChild(buildStatus);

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
 * @param {Event} e
 */
async function onLoadKubernetesConfig(e) {
  const files = /** @type {HTMLInputElement} */ (e.currentTarget).files;

  if (files === null || files.length < 1) {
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
