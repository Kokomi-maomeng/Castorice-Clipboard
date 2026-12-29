"use strict";

const $ = (id) => document.getElementById(id);
const date = new Intl.DateTimeFormat("zh-CN", {
  year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit",
});
const timeOfDay = new Intl.DateTimeFormat("zh-CN", { hour: "2-digit", minute: "2-digit" });
const filters = [...document.querySelectorAll(".filter")];
const state = { kind: "", query: "", selected: "", revision: 0, detailRevision: 0 };
let api;
let refreshTimer;
let toastTimer;
let windowStateTimer;
let deleting;
let savedSettings;
let settingsBusy = false;
const closeActions = [...document.querySelectorAll('input[name="close-action"]')];

function icon(name) {
  const ns = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(ns, "svg");
  svg.classList.add("icon");
  svg.setAttribute("aria-hidden", "true");
  const use = document.createElementNS(ns, "use");
  use.setAttribute("href", "#i-" + name);
  svg.append(use);
  return svg;
}

function size(bytes) {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KiB`;
  return `${(bytes / 1024 / 1024).toFixed(1)} MiB`;
}

function toast(text) {
  clearTimeout(toastTimer);
  $("snackbar").textContent = text;
  $("snackbar").hidden = false;
  toastTimer = setTimeout(() => { $("snackbar").hidden = true; }, 4000);
}

function showError(error) {
  toast(errorText(error));
}

function errorText(error) {
  const message = typeof error === "string" ? error : error?.message;
  return message?.trim().replace(/[。．.]+$/u, "") || "操作失败，请重试";
}

function showSettingsError(error) {
  const message = $("settings-error");
  message.textContent = error ? errorText(error) : "";
  message.hidden = !error;
}

function renderSettings() {
  const toggle = $("auto-start");
  toggle.checked = savedSettings?.startupEnabled ?? false;
  toggle.disabled = settingsBusy || !savedSettings || Boolean(savedSettings.startupError);
  $("close-options").disabled = settingsBusy || !savedSettings;
  for (const action of closeActions) action.checked = action.value === (savedSettings?.closeAction || "tray");
  $("auto-start-description").textContent = savedSettings?.startupOtherPath
    ? "当前自启指向另一份应用，关闭后重新开启可切换到此版本"
    : "登录 Windows 后在托盘启动，自动记录剪贴板";
  const note = $("settings-note");
  note.hidden = !savedSettings || savedSettings.trayAvailable;
  note.textContent = note.hidden ? "" : "系统托盘暂不可用，关闭窗口会退出应用";
}

function scheduleWindowState() {
  if (!window.runtime) return;
  clearTimeout(windowStateTimer);
  windowStateTimer = setTimeout(async () => {
    try {
      const maximized = await window.runtime.WindowIsMaximised();
      const button = $("window-maximize");
      button.title = maximized ? "还原" : "最大化";
      button.setAttribute("aria-label", button.title);
      button.querySelector("use").setAttribute("href", maximized ? "#i-restore" : "#i-maximize");
    } catch (error) {
      showError(error);
    }
  }, 50);
}

function toggleMaximize() {
  window.runtime?.WindowToggleMaximise();
  scheduleWindowState();
}

async function updateSettings(save) {
  if (settingsBusy) return;
  const activeControl = document.activeElement;
  settingsBusy = true;
  renderSettings();
  showSettingsError("");
  try {
    if (save) await save();
    savedSettings = await api.Settings();
    showSettingsError(savedSettings.startupError);
  } catch (error) {
    showSettingsError(error);
  } finally {
    settingsBusy = false;
    renderSettings();
    if ($("settings-dialog").open && activeControl !== document.body && document.activeElement === document.body) {
      activeControl.focus();
    }
  }
}

function listTime(value) {
  const when = new Date(value);
  return when.toDateString() === new Date().toDateString()
    ? timeOfDay.format(when)
    : date.format(when);
}

function renderList(items) {
  const list = $("history-list");
  const focused = list.contains(document.activeElement) ? document.activeElement.dataset.id : "";
  const fragment = document.createDocumentFragment();
  let restoreFocus;
  for (const item of items) {
    const li = document.createElement("li");
    const button = document.createElement("button");
    button.type = "button";
    button.className = "clip-row";
    button.dataset.id = item.id;
    if (item.id === state.selected) button.setAttribute("aria-current", "true");
    const type = document.createElement("span");
    type.className = "clip-type " + item.kind;
    type.append(icon(item.kind));
    const label = document.createElement("div");
    label.className = "clip-label";
    const title = document.createElement("div");
    title.className = "clip-name";
    title.textContent = item.kind === "image" ? `图片 · ${item.width} × ${item.height}` : (item.preview.trim() || "空白文本");
    const meta = document.createElement("div");
    meta.className = "clip-meta";
    meta.textContent = `${listTime(item.time)} · ${size(item.bytes)}`;
    label.append(title, meta);
    button.append(type, label, icon("chevron"));
    button.addEventListener("click", () => {
      const previous = list.querySelector('[aria-current="true"]');
      previous?.removeAttribute("aria-current");
      button.setAttribute("aria-current", "true");
      state.selected = item.id;
      $("panels").classList.add("show-detail");
      renderDetail(item);
      if (matchMedia("(max-width: 700px)").matches) $("back").focus();
    });
    if (item.id === focused) restoreFocus = button;
    li.append(button);
    fragment.append(li);
  }
  const scroll = list.scrollTop;
  list.replaceChildren(fragment);
  list.scrollTop = scroll;
  if (focused) (restoreFocus || list.querySelector('[aria-current="true"]') || $("search")).focus({ preventScroll: true });
}

function renderEmpty(total) {
  state.detailRevision++;
  $("panels").classList.remove("show-detail");
  $("detail").hidden = true;
  $("detail-content").replaceChildren();
  $("empty-preview").hidden = false;
  $("empty-title").textContent = total ? "没有匹配的记录" : "还没有剪贴板记录";
  $("empty-subtitle").textContent = total
    ? "试试其他关键词，或切换内容类型"
    : "按 Ctrl+C 复制一段文字或截取一张图片，这里就会显示你的第一条记录";
}

async function renderDetail(item) {
  const revision = ++state.detailRevision;
  $("empty-preview").hidden = true;
  $("detail").hidden = false;
  $("detail-title").textContent = item.kind === "image" ? "图片预览" : "文字预览";
  const resolution = item.kind === "image" ? ` · ${item.width} × ${item.height}` : "";
  $("detail-meta").textContent = `${date.format(new Date(item.time))}${resolution} · ${size(item.bytes)}`;
  const content = $("detail-content");
  const message = document.createElement("p");
  message.className = "preview-message";
  message.textContent = "正在载入…";
  content.classList.toggle("picture", item.kind === "image");
  content.replaceChildren(message);
  try {
    const value = await api.Details(item.id);
    if (revision !== state.detailRevision) return;
    const element = document.createElement(item.kind === "image" ? "img" : "pre");
    if (item.kind === "image") {
      element.src = value;
      element.alt = "剪贴板图片";
    } else {
      element.textContent = value;
    }
    content.replaceChildren(element);
    content.scrollTop = 0;
  } catch (error) {
    if (revision === state.detailRevision) message.textContent = "无法读取这条记录";
  }
}

async function refresh() {
  const revision = ++state.revision;
  try {
    const result = await api.List(state.kind, state.query);
    if (revision !== state.revision) return;
    const items = result.items || [];
    const previous = state.selected;
    const item = items.find((entry) => entry.id === previous) || items[0];
    state.selected = item?.id || "";
    $("list-count").textContent = `${items.length} 条`;
    $("list-empty").textContent = result.total
      ? "当前筛选下没有记录"
      : "复制的文字与图片会自动出现在这里";
    $("list-empty").hidden = items.length > 0;
    renderList(items);
    if (!item) renderEmpty(result.total);
    else if (item.id !== previous) renderDetail(item);
  } catch (error) {
    if (revision === state.revision) showError(error);
  }
}

function scheduleRefresh() {
  clearTimeout(refreshTimer);
  refreshTimer = setTimeout(refresh, 75);
}

async function init() {
  scheduleWindowState();
  api = window.go?.main?.App;
  if (!api) {
    $("listener").classList.add("failed");
    $("listener-text").textContent = "桌面连接失败";
    return;
  }
  const info = await api.Info();
  $("listener").classList.add(info.listening ? "active" : "failed");
  $("listener-text").textContent = info.listening ? "正在监听" : "监听未启用";
  $("folder").disabled = !info.directory;
  if (info.error) {
    $("notice").textContent = errorText(info.error);
    $("notice").hidden = false;
  }
  window.runtime.EventsOn("history:changed", scheduleRefresh);
  window.runtime.EventsOn("history:error", showError);
  await refresh();
}

$("titlebar-drag").addEventListener("dblclick", toggleMaximize);
$("window-minimize").addEventListener("click", () => window.runtime?.WindowMinimise());
$("window-maximize").addEventListener("click", toggleMaximize);
$("window-close").addEventListener("click", () => window.runtime?.Quit());
window.addEventListener("resize", scheduleWindowState);
window.addEventListener("focus", scheduleWindowState);

for (const button of filters) {
  button.addEventListener("click", () => {
    if (state.kind === button.dataset.kind) return;
    state.kind = button.dataset.kind;
    if (state.kind === "image" && state.query) {
      state.query = "";
      $("search").value = "";
    }
    for (const filter of filters) filter.setAttribute("aria-pressed", filter === button);
    refresh();
  });
}
$("search").addEventListener("input", () => {
  state.query = $("search").value;
  if (state.query.trim() && state.kind === "image") {
    state.kind = "";
    for (const filter of filters) filter.setAttribute("aria-pressed", filter.dataset.kind === "");
  }
  state.revision++;
  scheduleRefresh();
});
$("export").addEventListener("click", async () => {
  if (!state.selected) return;
  $("export").disabled = true;
  try {
    if (await api.Export(state.selected)) toast("已导出记录");
  } catch (error) {
    showError(error);
  } finally {
    $("export").disabled = false;
  }
});
$("copy").addEventListener("click", async () => {
  if (!state.selected) return;
  $("copy").disabled = true;
  try {
    await api.Copy(state.selected);
    toast("已复制到剪贴板");
  } catch (error) {
    showError(error);
  } finally {
    $("copy").disabled = false;
  }
});
$("settings").addEventListener("click", () => {
  $("settings-dialog").showModal();
  updateSettings();
});
$("folder").addEventListener("click", () => api?.OpenFolder().catch(showSettingsError));
$("auto-start").addEventListener("change", (event) => {
  const enabled = event.target.checked;
  updateSettings(() => api.SetStartup(enabled));
});
for (const action of closeActions) {
  action.addEventListener("change", () => {
    if (action.checked) updateSettings(() => api.SetCloseAction(action.value));
  });
}
$("delete").addEventListener("click", () => {
  if (!state.selected) return;
  deleting = state.selected;
  $("delete-dialog").returnValue = "";
  $("delete-dialog").showModal();
});
$("delete-dialog").addEventListener("close", async () => {
  if ($("delete-dialog").returnValue !== "delete") return;
  try {
    await api.Delete(deleting);
    await refresh();
    toast("已删除记录");
  } catch (error) {
    showError(error);
  }
});
$("back").addEventListener("click", () => {
  $("panels").classList.remove("show-detail");
  $("history-list").querySelector('[aria-current="true"]')?.focus();
});
document.addEventListener("keydown", (event) => {
  if (event.ctrlKey && event.key.toLowerCase() === "k" && !$("delete-dialog").open && !$("settings-dialog").open) {
    event.preventDefault();
    $("panels").classList.remove("show-detail");
    $("search").focus();
    $("search").select();
  }
});
window.addEventListener("DOMContentLoaded", () => init().catch(showError));
