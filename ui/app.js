const $ = (id) => document.getElementById(id);
const fragment = location.hash.slice(1);
if (fragment) {
  sessionStorage.setItem("access", fragment);
  history.replaceState(null, "", "/");
}
const access = sessionStorage.getItem("access") || "";
let state;
let extensionsSignature = "";
let browsersSignature = "";
let dismissedError = "";
let dismissedSelfUpdateVersion = "";
const dirtyBrowsers = new Set();

async function request(path, body) {
  const headers = { Authorization: `Bearer ${access}` };
  if (body) headers["Content-Type"] = "application/json";
  const response = await fetch(path, {
    method: body ? "POST" : "GET",
    headers,
    body: body ? JSON.stringify(body) : undefined,
  });
  if (!response.ok) throw new Error((await response.text()).trim());
  return response.json();
}
function showError(error, allowDismissed = false) {
  const text = t(error.message || String(error));
  if (!allowDismissed && dismissedError && dismissedError === text) return;
  $("error-text").textContent = text;
  $("error").hidden = false;
}
function clearError() {
  dismissedError = "";
  $("error").hidden = true;
}
$("error-dismiss").onclick = () => {
  dismissedError = $("error-text").textContent;
  $("error").hidden = true;
};

async function act(action, values = {}) {
  try {
    await request("/api/action", { action, ...values });
    clearError();
    await refresh();
    return true;
  } catch (error) {
    showError(error, true);
    return false;
  }
}
function element(tag, text, className) {
  const node = document.createElement(tag);
  if (text) node.textContent = t(text);
  if (className) node.className = className;
  return node;
}
function button(label, fn, className) {
  const node = element("button", label, className);
  node.type = "button";
  node.disabled = state.busy;
  node.onclick = fn;
  return node;
}
function assetPatternValue(extension) {
  if (!extension.asset || extension.asset === "*.zip" || extension.asset.toLowerCase() === "auto") {
    return "";
  }
  return extension.asset;
}
function assetPatternLabel(extension) {
  const value = assetPatternValue(extension);
  return value || t("自动识别");
}
function releaseLatestVersion(release) {
  return (release && (release.latestVersion || release.latest_version)) || "";
}
function releaseLatestAsset(release) {
  return (release && (release.latestAsset || release.latest_asset)) || "";
}
function versionFromRevision(revision) {
  return revision ? revision.split("/")[0] : "—";
}
function generalizeAssetPattern(filename, tag) {
  if (!filename) return "";
  let pattern = filename;
  if (tag) {
    const cleanTag = tag.replace(/^v/i, "");
    const variants = [tag, `v${cleanTag}`, cleanTag].filter(Boolean);
    for (const v of variants) {
      if (pattern.includes(v)) {
        pattern = pattern.replace(v, "*");
        break;
      }
    }
  }
  if (pattern === filename) {
    pattern = pattern.replace(/v?\d+\.\d+(?:\.\d+){0,2}(?:-[0-9A-Za-z.]+)?/g, "*");
  }
  return pattern.replace(/\*+/g, "*");
}

function renderCandidateChips(container, candidates, tag, onPick, recommended = "") {
  container.replaceChildren();
  if (!candidates || !candidates.length) {
    container.hidden = true;
    return;
  }
  container.hidden = false;
  container.append(element("span", "选择安装包：", "candidate-label"));
  for (const name of candidates) {
    const pattern = generalizeAssetPattern(name, tag);
    const chip = document.createElement("button");
    chip.type = "button";
    chip.className = "candidate-chip" + (recommended && name === recommended ? " recommended" : "");
    chip.textContent = name;
    chip.title = `${t("安装包匹配规则")}: ${pattern}`;
    chip.disabled = Boolean(state && state.busy);
    chip.onclick = () => onPick(name, pattern);
    container.append(chip);
  }
}

function renderExtensions() {
  const list = $("extension-list");
  list.replaceChildren();
  const extensions = Object.values(state.extensions).sort((a, b) =>
    a.repo.localeCompare(b.repo),
  );
  $("extension-count").textContent = `${extensions.length} ${t("个扩展")}`;
  if (!extensions.length) {
    list.append(
      element(
        "div",
        "添加一个 GitHub 扩展，再到“浏览器”启动 Chrome 或 Brave。",
        "empty",
      ),
    );
  }
  for (const extension of extensions) {
    const row = element("div", null, "extension-row");
    row.append(
      element(
        "div",
        extension.repo.split("/")[1][0].toUpperCase(),
        "extension-icon",
      ),
    );
    const details = element("div", null, "extension-details");
    const titleLine = element("div", null, "extension-title-line");
    titleLine.append(element("strong", extension.repo));
    const release = (state.releases || {})[extension.repo] || {};
    const latestVer = releaseLatestVersion(release);
    const latestAsset = releaseLatestAsset(release);
    const installedVersions = [];
    const installedRawVersions = [];
    for (const [key, value] of Object.entries(state.installed || {})) {
      if (key.endsWith("/" + extension.repo)) {
        const ver = versionFromRevision(value.revision);
        installedVersions.push(`${key.split("/")[0]} ${ver}`);
        installedRawVersions.push(ver);
      }
    }
    for (const item of Object.values(state.existing || {})) {
      if (item.repo === extension.repo && item.registeredRevision) {
        const ver = versionFromRevision(item.registeredRevision);
        installedVersions.push(`${item.browser} ${ver}`);
        installedRawVersions.push(ver);
      }
    }
    const hasUpdate =
      Boolean(latestVer) &&
      !release.error &&
      (installedRawVersions.length === 0 ||
        installedRawVersions.some((v) => v !== latestVer));
    if (hasUpdate && installedRawVersions.length > 0) {
      titleLine.append(
        element("span", `${t("可更新")} ${latestVer}`, "update-badge"),
      );
    }
    details.append(titleLine);

    const versionLine = `${t("已安装")}: ${installedVersions.length ? installedVersions.join(" · ") : t("未安装")}  |  ${t("最新")}: ${latestVer || t("未检查")}`;
    details.append(element("p", versionLine));
    details.append(
      element(
        "p",
        `${t("安装包")}: ${assetPatternLabel(extension)}${latestAsset ? ` · ${latestAsset}` : ""}`,
      ),
    );
    if (release.error) {
      details.append(element("p", release.error, "inline-error"));
    }
    if (release.candidates && release.candidates.length > 0) {
      const bar = element("div", null, "candidate-bar");
      renderCandidateChips(bar, release.candidates, latestVer, (_name, pattern) => {
        act("edit", {
          repo: extension.repo,
          newRepo: extension.repo,
          asset: pattern,
        });
      });
      details.append(bar);
    }
    row.append(details);

    const actions = element("div", null, "extension-actions");
    const settingsLabel = element("label", null, "check");
    const settingsInput = document.createElement("input");
    settingsInput.type = "checkbox";
    settingsInput.checked = extension.settings;
    settingsInput.disabled = state.busy;
    settingsInput.onchange = () =>
      act("settings", {
        repo: extension.repo,
        value: settingsInput.checked ? "on" : "off",
      });
    settingsLabel.append(
      settingsInput,
      document.createTextNode(t("同步扩展设置")),
    );
    actions.append(settingsLabel);
    if (hasUpdate) {
      actions.append(
        button(
          "更新此扩展",
          () => act("sync", { repo: extension.repo }),
          "small-action primary",
        ),
      );
    }
    actions.append(
      button(
        "检查更新",
        () => act("check", { repo: extension.repo }),
        "small-action",
      ),
    );
    actions.append(
      button("编辑", () => showEditForm(extension, row), "small-action"),
    );
    actions.append(
      button("移除", () => showRemoveConfirm(extension, row), "delete"),
    );
    row.append(actions);
    list.append(row);
    renderExistingInstallations(list, extension);
  }
}

function showRemoveConfirm(extension, row) {
  const existing = document.querySelector(
    `.remove-confirm[data-repo="${CSS.escape(extension.repo)}"]`,
  );
  if (existing) {
    existing.remove();
    return;
  }
  const panel = element("div", null, "card remove-confirm");
  panel.dataset.repo = extension.repo;
  panel.append(
    element(
      "p",
      currentLanguage === "zh-CN"
        ? `移除 ${extension.repo}：选择仅停止同步并保留浏览器中已安装的扩展，或同步卸载浏览器中的副本。`
        : `Remove ${extension.repo}: choose whether to stop managing while keeping it installed, or also uninstall connected browser copies.`,
    ),
  );
  const controls = element("div", null, "confirm-actions");
  controls.append(
    button("仅取消托管（保留扩展）", () => {
      panel.remove();
      act("remove", { repo: extension.repo, value: "keep" });
    }),
  );
  controls.append(
    button(
      "移除并卸载",
      () => {
        panel.remove();
        act("remove", { repo: extension.repo, value: "uninstall" });
      },
      "danger",
    ),
  );
  controls.append(button("取消", () => panel.remove()));
  panel.append(controls);
  row.after(panel);
}

function showEditForm(extension, row) {
  const existing = Array.from(
    document.querySelectorAll(".extension-edit"),
  ).find((item) => item.dataset.repo === extension.repo);
  if (existing) {
    existing.remove();
    return;
  }
  const form = element("form", null, "card extension-edit");
  form.dataset.repo = extension.repo;
  const fields = element("div", null, "extension-edit-grid");
  const repoLabel = element("label", t("仓库"));
  const repoInput = document.createElement("input");
  repoInput.name = "repo";
  repoInput.required = true;
  repoInput.value = extension.repo;
  repoLabel.append(repoInput);
  const assetLabel = element("label", t("安装包匹配规则"));
  const assetInput = document.createElement("input");
  assetInput.name = "asset";
  assetInput.placeholder = t("留空自动识别，或如 *_chrome.zip");
  assetInput.value = assetPatternValue(extension);
  assetLabel.append(assetInput);
  const actions = element("div", null, "edit-buttons");
  const previewBtn = document.createElement("button");
  previewBtn.type = "button";
  previewBtn.textContent = t("预览安装包");
  const save = document.createElement("button");
  save.type = "submit";
  save.className = "primary";
  save.textContent = t("保存");
  const cancel = document.createElement("button");
  cancel.type = "button";
  cancel.className = "cancel-edit";
  cancel.textContent = t("取消");
  actions.append(previewBtn, save, cancel);
  fields.append(repoLabel, assetLabel, actions);
  const previewBar = element("div", null, "candidate-bar");
  previewBar.hidden = true;
  form.append(fields, previewBar);

  previewBtn.onclick = async () => {
    const targetRepo = repoInput.value.trim();
    if (!targetRepo) return;
    previewBtn.disabled = true;
    try {
      const info = await request("/api/action", {
        action: "preview-assets",
        repo: targetRepo,
      });
      renderCandidateChips(
        previewBar,
        info.assets,
        info.tag,
        (_name, pattern) => {
          assetInput.value = pattern;
        },
        info.recommended,
      );
      if (!info.assets || !info.assets.length) {
        previewBar.hidden = false;
        previewBar.textContent = t("未在最新 Release 中找到 ZIP 文件");
      }
    } catch (error) {
      showError(error, true);
    } finally {
      previewBtn.disabled = false;
    }
  };
  form.onsubmit = (event) => {
    event.preventDefault();
    const data = new FormData(form);
    form.remove();
    act("edit", {
      repo: extension.repo,
      newRepo: data.get("repo").trim(),
      asset: data.get("asset").trim(),
    });
  };
  cancel.onclick = () => form.remove();
  row.after(form);
}

function existingStatusText(item) {
  const seen = Boolean(item.activeRevision);
  const current = item.activeRevision === item.revision;
  const recent = seen && Date.now() - new Date(item.seen).getTime() < 180000;
  return !seen
    ? "等待在浏览器中加载"
    : !current
      ? "等待重新加载"
      : recent
        ? "已连接"
        : "等待浏览器连接";
}

function renderExistingInstallations(list, extension) {
  const existing = Object.values(state.existing || {}).filter(
    (item) =>
      item.repo === extension.repo &&
      item.status !== "detached" &&
      state.browsers.some(
        (b) =>
          b.name === item.browser &&
          b.mode !== "managed" &&
          b.profile === item.profile,
      ),
  );
  for (const item of existing) {
    const block = element("div", null, "existing-install");
    const seen = Boolean(item.activeRevision);
    const status = existingStatusText(item);
    const heading = element("strong", `${item.browser} · ${item.profile} · ${t(status)}`);
    heading.dataset.existingStatus = `${item.browser}@${item.profile}/${item.repo}`;
    block.append(heading);
    const path = element("input");
    path.value = item.path;
    path.readOnly = true;
    path.setAttribute("aria-label", "扩展加载目录");
    block.append(path);
    const controls = element("div", null, "install-controls");
    const copyBtn = button("复制目录", async () => {
      try {
        await navigator.clipboard.writeText(item.path);
        const orig = copyBtn.textContent;
        copyBtn.textContent = t("已复制 ✓");
        copyBtn.classList.add("copied");
        setTimeout(() => {
          copyBtn.textContent = orig;
          copyBtn.classList.remove("copied");
        }, 1800);
      } catch (error) {
        path.select();
        showError(new Error("请选中上方目录并复制"), true);
      }
    });
    controls.append(copyBtn);
    if (!seen && state.automaticInstall) {
      controls.append(
        button("自动安装到此资料", () =>
          act("install-browser", { browser: item.browser, repo: item.repo }),
        ),
      );
    }
    controls.append(
      button("打开扩展管理页", () =>
        act("install-page", { browser: item.browser }),
      ),
    );
    block.append(controls);
    list.append(block);
  }
}

function updateExistingStatusesInPlace() {
  for (const item of Object.values(state.existing || {})) {
    const key = `${item.browser}@${item.profile}/${item.repo}`;
    const heading = document.querySelector(
      `[data-existing-status="${CSS.escape(key)}"]`,
    );
    if (heading) {
      heading.textContent = `${item.browser} · ${item.profile} · ${t(existingStatusText(item))}`;
    }
  }
}

function renderBrowsers() {
  const list = $("browser-list");
  list.replaceChildren();
  const names = {
    brave: "Brave",
    chrome: "Google Chrome",
    edge: "Microsoft Edge",
    chromium: "Chromium",
  };
  for (const browser of state.browsers) {
    const card = element("div", null, "card browser-card");
    const title = element("div", null, "section-title");
    title.append(
      element("h3", names[browser.name]),
      element(
        "span",
        browser.configured
          ? "已添加"
          : browser.available
            ? "已检测到"
            : "未检测到",
        "badge",
      ),
    );
    card.append(title);
    card.append(
      element(
        "p",
        browser.mode === "managed"
          ? "使用程序创建的独立资料目录。"
          : "使用现有的登录状态、书签和扩展。",
      ),
    );
    if (browser.configured) {
      const mode = element("select");
      mode.setAttribute("aria-label", names[browser.name] + " 资料模式");
      for (const [value, label] of [
        ["existing", "现有用户资料（默认）"],
        ["managed", "程序专用资料"],
      ]) {
        const option = element("option", label);
        option.value = value;
        mode.append(option);
      }
      mode.value = browser.mode;
      const profile = element("select");
      profile.setAttribute("aria-label", names[browser.name] + " 用户资料");
      for (const item of browser.profiles) {
        const option = element("option", `${item.name} · ${item.directory}`);
        option.value = item.directory;
        profile.append(option);
      }
      profile.value = browser.profile;
      profile.disabled = mode.value === "managed";
      mode.onchange = () => {
        profile.disabled = mode.value === "managed";
        dirtyBrowsers.add(browser.name);
      };
      profile.onchange = () => {
        dirtyBrowsers.add(browser.name);
      };
      card.append(mode, profile);
      card.append(
        button("应用资料选择", () => {
          dirtyBrowsers.delete(browser.name);
          act("profile", {
            browser: browser.name,
            mode: mode.value,
            profile: profile.value,
          });
        }),
      );
    }
    const control = button(
      browser.configured ? "打开所选资料" : "添加浏览器",
      () =>
        act(browser.configured ? "start" : "browser", {
          browser: browser.name,
        }),
    );
    control.disabled =
      state.busy || (!browser.available && !browser.configured);
    card.append(control);
    if (browser.configured && browser.mode !== "managed") {
      const waiting = Object.values(state.existing || {}).some(
        (item) =>
          item.browser === browser.name &&
          item.profile === browser.profile &&
          item.status !== "detached" &&
          !item.activeRevision,
      );
      if (waiting && state.automaticInstall) {
        card.append(
          button("安装待加载扩展", () =>
            act("install-browser", { browser: browser.name }),
          ),
        );
      }
      card.append(
        button("重启浏览器", () =>
          act("restart-browser", { browser: browser.name }),
        ),
      );
    }
    list.append(card);
  }
}

function stableExistingSummary(existing) {
  const result = {};
  for (const [k, v] of Object.entries(existing || {})) {
    result[k] = {
      repo: v.repo,
      browser: v.browser,
      profile: v.profile,
      path: v.path,
      revision: v.revision,
      activeRevision: v.activeRevision,
      registeredRevision: v.registeredRevision,
      status: v.status,
    };
  }
  return result;
}

function isErrorShownInline(message) {
  if (!message || !state || !state.releases) return false;
  const inlineErrors = new Set(
    Object.values(state.releases)
      .map((r) => (r.error || "").trim())
      .filter(Boolean),
  );
  if (!inlineErrors.size) return false;
  const lines = message
    .split("\n")
    .map((line) => line.replace(/^Error:\s*/i, "").trim())
    .filter(Boolean);
  return lines.length > 0 && lines.every((line) => inlineErrors.has(line));
}

async function refresh() {
  try {
    state = await request("/api/state");
    currentLanguage = state.language;
    translatePage();
    $("language").value = state.languagePreference;
    $("status").textContent = state.busy
      ? t("正在处理，请稍候…")
      : t(state.message);
    $("last-sync").textContent = state.lastSync.startsWith("0001")
      ? t("尚未同步")
      : `${t("上次同步")} ${new Date(state.lastSync).toLocaleTimeString()}`;
    $("daemon").textContent = state.paused
      ? t("自动同步已暂停")
      : t("后台运行中");
    $("pause").textContent = state.paused
      ? t("恢复自动同步")
      : t("暂停自动同步");
    $("startup-toggle").checked = state.startOnLogin;
    $("app-version").textContent = state.version
      ? `AddonBridge ${state.version}`
      : "AddonBridge";
    renderSelfUpdateBanner();
    $("gist-state").textContent = state.gist ? t("已连接") : t("未连接");
    $("credential-state").textContent = state.credentials
      ? t("凭据已就绪。密码和 Token 不会回显。")
      : t("尚未设置同步凭据。");
    if (document.activeElement !== $("gist-id"))
      $("gist-id").value = state.gist;
    if (document.activeElement !== $("interval"))
      $("interval").value = state.interval;
    if (state.failed) {
      if (isErrorShownInline(state.message)) {
        showError(new Error("部分扩展检查或同步失败，请查看下方卡片详情。"));
      } else {
        showError(new Error(state.message));
      }
    }
    for (const node of document.querySelectorAll("form button,#sync-now,#check-updates"))
      node.disabled = state.busy;
    $("gist-create").disabled = state.busy || Boolean(state.gist);

    const stableExisting = stableExistingSummary(state.existing);
    const nextExtSig = JSON.stringify([
      state.extensions,
      state.installed,
      stableExisting,
      state.releases,
      state.browsers,
      state.automaticInstall,
      state.busy,
      state.language,
    ]);
    const hasOpenEditor = Boolean(
      document.querySelector(".extension-edit, .remove-confirm"),
    );
    if (nextExtSig !== extensionsSignature && !hasOpenEditor) {
      extensionsSignature = nextExtSig;
      renderExtensions();
    } else {
      updateExistingStatusesInPlace();
    }

    const nextBrowserSig = JSON.stringify([
      state.browsers,
      stableExisting,
      state.automaticInstall,
      state.busy,
      state.language,
    ]);
    if (nextBrowserSig !== browsersSignature && dirtyBrowsers.size === 0) {
      browsersSignature = nextBrowserSig;
      renderBrowsers();
    }
  } catch (error) {
    showError(error);
  }
}

document.querySelectorAll("[data-tab]").forEach(
  (node) =>
    (node.onclick = () => {
      document
        .querySelectorAll(".tab")
        .forEach((tab) => (tab.hidden = tab.id !== node.dataset.tab));
      document
        .querySelectorAll("[data-tab]")
        .forEach((tab) => tab.classList.toggle("selected", tab === node));
      $("heading").textContent = node.textContent;
    }),
);
$("sync-now").onclick = () => act("sync");
$("check-updates").onclick = () => act("check");
function renderSelfUpdateBanner() {
  const banner = $("self-update");
  const info = state && state.selfUpdate;
  if (!info || !info.available || info.latestVersion === dismissedSelfUpdateVersion) {
    banner.hidden = true;
    return;
  }
  $("self-update-text").textContent =
    currentLanguage === "zh-CN"
      ? `发现 AddonBridge 新版本 ${info.latestVersion}（当前 ${info.currentVersion}）`
      : `AddonBridge ${info.latestVersion} is available (current: ${info.currentVersion})`;
  const dlBtn = $("self-update-download");
  if (info.downloadUrl) {
    dlBtn.hidden = false;
    const isInstaller = /\.(exe|dmg)$/i.test(info.downloadName || info.downloadUrl);
    dlBtn.textContent = t(isInstaller ? "下载安装版" : "下载新版");
    dlBtn.onclick = () => act("open-url", { value: info.downloadUrl });
  } else {
    dlBtn.hidden = true;
  }
  const notesBtn = $("self-update-notes");
  notesBtn.textContent = t("查看说明");
  notesBtn.onclick = () => act("open-url", { value: info.releaseUrl });
  $("self-update-dismiss").onclick = () => {
    dismissedSelfUpdateVersion = info.latestVersion;
    banner.hidden = true;
  };
  banner.hidden = false;
}
$("check-self-update").onclick = async () => {
  const btn = $("check-self-update");
  const statusEl = $("self-update-status");
  btn.disabled = true;
  statusEl.textContent = t("正在检查…");
  try {
    const info = await request("/api/action", { action: "check-self-update" });
    state.selfUpdate = info;
    if (info.available) {
      dismissedSelfUpdateVersion = "";
      renderSelfUpdateBanner();
      statusEl.textContent = "";
    } else if (info.latestVersion) {
      statusEl.textContent =
        currentLanguage === "zh-CN"
          ? `已是最新版本（${info.latestVersion}）`
          : `Up to date (${info.latestVersion})`;
    } else {
      statusEl.textContent = "";
    }
  } catch (error) {
    statusEl.textContent = "";
    showError(error, true);
  } finally {
    btn.disabled = false;
  }
};
$("pause").onclick = () => act("pause");
$("startup-toggle").onchange = () =>
  act("startup", { value: $("startup-toggle").checked ? "on" : "off" });

$("preview-add-assets").onclick = async () => {
  const repo = $("repo").value.trim();
  if (!repo) {
    $("repo").focus();
    return;
  }
  const btn = $("preview-add-assets");
  const bar = $("add-asset-preview");
  btn.disabled = true;
  try {
    const info = await request("/api/action", {
      action: "preview-assets",
      repo,
    });
    renderCandidateChips(
      bar,
      info.assets,
      info.tag,
      (_name, pattern) => {
        $("asset").value = pattern;
      },
      info.recommended,
    );
    if (!info.assets || !info.assets.length) {
      bar.hidden = false;
      bar.textContent = t("未在最新 Release 中找到 ZIP 文件");
    }
  } catch (error) {
    showError(error, true);
  } finally {
    btn.disabled = false;
  }
};

$("add-form").onsubmit = async (event) => {
  event.preventDefault();
  if (
    await act("add", {
      repo: $("repo").value.trim(),
      asset: $("asset").value.trim(),
    })
  ) {
    $("repo").value = "";
    $("asset").value = "";
    $("add-asset-preview").hidden = true;
    $("add-asset-preview").replaceChildren();
  }
};
$("interval-form").onsubmit = (event) => {
  event.preventDefault();
  act("interval", { value: $("interval").value });
};
$("credentials-form").onsubmit = async (event) => {
  event.preventDefault();
  if (
    await act("credentials", {
      token: $("token").value,
      password: $("password").value,
      remember: $("remember").checked,
    })
  ) {
    $("token").value = "";
    $("password").value = "";
  }
};
$("gist-form").onsubmit = (event) => {
  event.preventDefault();
  act("gist", { value: $("gist-id").value.trim() });
};
$("gist-create").onclick = () => act("gist", { value: "create" });
$("language").onchange = () => act("language", { value: $("language").value });
$("export-sync").onclick = async () => {
  try {
    const configuration = await request("/api/action", { action: "export-sync" });
    const blob = new Blob([JSON.stringify(configuration, null, 2)], { type: "application/json" });
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = "addonbridge-sync.json";
    link.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  } catch (error) {
    showError(error, true);
  }
};
$("import-sync").onchange = async () => {
  const file = $("import-sync").files[0];
  if (!file) return;
  try {
    const configuration = JSON.parse(await file.text());
    if (!configuration.githubToken || !configuration.password || !configuration.gist) throw new Error("配置文件缺少 Gist、Token 或密码");
    if (!confirm(t("导入将替换当前的 Gist、GitHub Token、同步密码和浏览器清单，是否继续？"))) return;
    await act("import-sync", { value: JSON.stringify(configuration) });
  } catch (error) {
    showError(new Error("同步配置文件无效或无法读取"), true);
  } finally {
    $("import-sync").value = "";
  }
};
refresh();
setInterval(() => {
  if (!document.hidden) refresh();
}, 2000);
