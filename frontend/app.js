"use strict";
const state = { kind: "", query: "", start: 0, end: 0, selected: "", split: false };
const content = $("detail-content"),
  encoder = new TextEncoder();
let revision = 0,
  detailRevision = 0,
  current,
  refreshTimer,
  searchTimer,
  background = false,
  dirty = false,
  copying = false;

function displayHeader(item) {
  const date = new Date(item.time);
  $("timestamp").textContent = stamp(date) + ":" + pad(date.getSeconds());
  $("detail-meta").textContent =
    (item.kind === "image" ? item.width + " × " + item.height + " · " : "") + size(item.bytes);
  $("favorite").setAttribute("aria-pressed", item.favorite);
  $("favorite").title = item.favorite ? "取消收藏" : "收藏";
  $("favorite").querySelector("span").textContent = item.favorite ? "已收藏" : "收藏";
  $("favorite").setAttribute("aria-label", $("favorite").title);
  $("pinned").setAttribute("aria-pressed", item.pinned);
  $("pinned").title = item.pinned ? "取消置顶" : "置顶";
  $("pinned").setAttribute("aria-label", $("pinned").title);
  current = item;
  $("detail").inert = false;
  $("detail").hidden = false;
  if (state.split) {
    const image = item.kind === "image";
    panels.classList.toggle("preview-right", image);
    panels.classList.toggle("preview-left", !image);
    primary.root.inert = !image;
    companion.root.inert = image;
  }
}
let nextDetail,
  fetching = false;
async function requestDetail(item) {
  const rev = ++detailRevision;
  nextDetail = null;
  if (current?.id === item.id) {
    displayHeader(item);
    return;
  }
  $("detail").inert = true;
  nextDetail = { item, rev };
  // At most one image is decoded at a time. A burst of clicks skips intermediate requests.
  if (fetching) return;
  fetching = true;
  try {
    while (nextDetail) {
      const { item, rev } = nextDetail;
      nextDetail = null;
      try {
        let body;
        if (item.kind === "image") {
          body = new Image();
          body.alt = "剪贴板图片";
          body.draggable = false;
          body.src = "/preview/" + encodeURIComponent(item.id);
          await body.decode();
        } else {
          const full = encoder.encode(item.preview).length === item.bytes && !item.preview.endsWith("…");
          const value = full ? item.preview : await api.Details(item.id);
          body = element("pre");
          body.textContent = value;
        }
        if (rev !== detailRevision || background) continue;
        displayHeader(item);
        content.classList.toggle("picture", item.kind === "image");
        content.replaceChildren(body);
        content.scrollTop = 0;
      } catch (e) {
        if (rev === detailRevision) {
          displayHeader(item);
          content.classList.remove("picture");
          content.replaceChildren(element("p", "notice", "无法打开这条记录"));
        }
      }
    }
  } finally {
    fetching = false;
  }
}

function selectItem(id) {
  for (const lane of lanes) {
    highlight(lane.rows.get(state.selected), false);
    highlight(lane.rows.get(id), true);
  }
  state.selected = id;
}
function resetDetail() {
  ++detailRevision;
  nextDetail = null;
  current = null;
  content.replaceChildren();
  $("detail").hidden = true;
  panels.classList.remove("show-detail", "preview-left", "preview-right");
  for (const lane of lanes) lane.root.inert = false;
}
function dismiss(restore = true) {
  closePop(true);
  const focus = panels.querySelector(".active .select");
  selectItem("");
  resetDetail();
  if (restore) focus?.focus({ preventScroll: true });
}
function choose(item, keyboard = false) {
  if (!item) return;
  closePop(true);
  selectItem(item.id);
  if (!state.split) panels.classList.add("show-detail");
  requestDetail(item);
  if (!keyboard && $("back").offsetWidth) $("back").focus({ preventScroll: true });
}
$("dismiss").onclick = () => dismiss();
$("back").onclick = () => {
  panels.classList.remove("show-detail");
  primary.rows.get(state.selected)?.querySelector(".select").focus({ preventScroll: true });
};
$("timestamp").onclick = () => current && showWhen(current);
$("source").onclick = () => current && showSource(current);

async function refresh({ reset = false, select = "", only = null } = {}) {
  if (background) {
    dirty = true;
    return;
  }
  clearTimeout(refreshTimer);
  const rev = ++revision;
  const { kind, query, start, end } = state;
  const split = kind === "split";
  const changed = split !== state.split;
  const load = (lane, type, term) => {
    const { page, size } = lane;
    const q = { kind: type, query: term, start, end, page, size, companion: lane === companion };
    const key = JSON.stringify(q);
    if (only && only !== lane && !dirty && lane.key === key) return lane.result;
    return api.List(q).then((result) => ({ result, key }));
  };
  try {
    const [first, second] = await Promise.all([
      load(primary, split ? "image" : kind, split ? "" : query),
      split ? load(companion, "text", query) : null,
    ]);
    if (rev !== revision || background) return;
    const items = first.result.items || [];
    if (changed) {
      resetDetail();
      panels.classList.toggle("split", split);
      companion.root.hidden = !split;
      state.split = split;
      state.selected = "";
      if (!split) {
        reconcile(companion, [], true, "split", "");
        companion.items = [];
        companion.key = companion.result = null;
      }
    }
    const find = (id) => items.find((i) => i.id === id) || second?.result.items?.find((i) => i.id === id);
    const item =
      reset && (!only || !split || only.rows.has(state.selected)) ? null : find(select || state.selected);
    const selected = item || (!split ? items[0] : null);
    if (!selected || selected.id !== state.selected || reset) closePop(true);
    state.selected = selected?.id || "";
    panels.classList.toggle("no-records", !split && !items.length);
    function commit(lane, response, mode) {
      if (response === lane.result) return;
      lane.result = response;
      lane.key = response.key;
      renderLane(
        lane,
        response.result,
        changed || (reset && (!only || only === lane)),
        mode,
        state.selected,
      );
    }
    commit(primary, first, split ? "split" : kind === "image" ? "gallery" : "list");
    if (second) commit(companion, second, "split");
    dirty = false;
    if (selected) await requestDetail(selected);
    else resetDetail();
  } catch (e) {
    if (rev === revision) showError(e);
  }
}
function scheduleRefresh() {
  dirty = true;
  clearTimeout(refreshTimer);
  if (!background && !document.hidden) refreshTimer = setTimeout(refresh, 90);
}
function restart() {
  clearTimeout(searchTimer);
  primary.page = companion.page = 1;
  panels.classList.remove("show-detail");
  refresh({ reset: true });
}
function filter(kind) {
  state.kind = kind;
  segment(
    $("filters"),
    [...$("filters").children].findIndex((b) => b.dataset.kind === kind),
  );
  if (kind === "image") clearSearch(false);
  $("search").placeholder = kind === "split" ? "搜索右侧文字" : "搜索历史文字";
}
for (const lane of lanes)
  lane.reset.onclick = () => {
    clearSearch(false);
    if (!state.split) filter("");
    changeRange(true);
  };
for (const b of $("filters").children)
  b.onclick = () => {
    if (state.kind === b.dataset.kind) return;
    filter(b.dataset.kind);
    restart();
  };
const searchBox = $("search-box"),
  searchInput = $("search");
function expandSearch(value) {
  searchBox.classList.toggle("opened", value);
  $("find").setAttribute("aria-expanded", value);
  $("search-fields").inert = !value;
  if (value) {
    setZoomOpen(false);
    searchInput.focus();
    searchInput.select();
  }
}
function clearSearch(update = true) {
  clearTimeout(searchTimer);
  const hadQuery = state.query;
  searchInput.value = state.query = "";
  expandSearch(false);
  if (update && hadQuery) runSearch();
}
function runSearch() {
  if (state.kind === "split") {
    if (state.split && state.selected) dismiss(false);
    companion.page = 1;
    refresh({ reset: true, only: companion });
  } else restart();
}
searchInput.oninput = (e) => {
  state.query = e.target.value;
  if (state.query && state.kind === "image") filter("");
  revision++;
  clearTimeout(searchTimer);
  if (!e.isComposing) searchTimer = setTimeout(runSearch, 120);
};
searchInput.oncompositionend = () => {
  clearTimeout(searchTimer);
  searchTimer = setTimeout(runSearch, 120);
};
$("find").onclick = () => {
  if (!state.split) panels.classList.remove("show-detail");
  expandSearch(true);
};
$("search-close").onclick = () => {
  clearSearch();
  $("find").focus();
};
document.addEventListener(
  "pointerdown",
  (e) => {
    if (!searchBox.contains(e.target) && !searchInput.value) expandSearch(false);
  },
  true,
);
searchBox.onfocusout = (e) => {
  if (!searchBox.contains(e.relatedTarget) && !searchInput.value) expandSearch(false);
};
document.addEventListener("keydown", (e) => {
  if (e.defaultPrevented || e.isComposing || e.key !== "Escape" || document.querySelector("dialog[open]"))
    return;
  if (searchBox.contains(e.target) && searchBox.classList.contains("opened")) $("search-close").click();
  else if (state.split && state.selected) dismiss();
  else if (searchBox.classList.contains("opened")) $("search-close").click();
  else if ($("back").offsetWidth) $("back").click();
});

function feedback(node) {
  if (!node?.isConnected) return;
  node.classList.add("feedback");
  node.querySelector("use")?.setAttribute("href", "#i-check");
  clearTimeout(node.resetTimer);
  node.resetTimer = setTimeout(() => {
    node.classList.remove("feedback");
    node.querySelector("use")?.setAttribute("href", "#i-copy");
  }, 1000);
}
async function copyItem(item, trigger) {
  if (copying || !item) return;
  copying = true;
  try {
    const id = await api.Copy(item.id);
    feedback(trigger);
    toast("已复制到剪贴板");
    const follow = !state.split && state.kind !== "favorite" && !state.end;
    if (follow) {
      primary.page = 1;
      primary.list.scrollTop = 0;
    }
    await refresh({ select: follow && current?.id === item.id ? id : "" });
  } catch (e) {
    showError(e);
  } finally {
    copying = false;
  }
}
async function mark(item, flag) {
  const enabled = !item[flag];
  try {
    await api.Mark(item.id, flag, enabled, false);
  } catch (e) {
    if (errorText(e) !== "需要确认清理历史") throw e;
    if (
      !(await confirmAction(
        "取消保护并清理记录？",
        "取消标记后将应用留存规则，超限的普通记录会被永久删除",
        "继续",
      ))
    )
      return;
    await api.Mark(item.id, flag, enabled, true);
  }
  if (flag === "pinned" && enabled && !state.split) {
    primary.page = 1;
    primary.list.scrollTop = 0;
  }
  await refresh({ select: state.split ? "" : item.id });
  toast((enabled ? "已" : "已取消") + (flag === "pinned" ? "置顶" : "收藏"));
}
async function action(key, item, trigger) {
  if (!item) return;
  closePop(true);
  try {
    switch (key) {
      case "copy":
        return copyItem(item, trigger);
      case "favorite":
      case "pinned":
        await mark(item, key);
        break;
      case "export":
        if (await api.Export(item.id)) toast("已导出记录");
        break;
      case "open":
        await api.ViewImage(item.id);
        break;
      case "delete":
        if (!(await confirmAction("删除这条记录？", "这条记录将从本地历史中移除，操作无法撤销", "删除")))
          return;
        await api.Delete(item.id);
        await refresh();
        toast("已删除记录");
        break;
    }
  } catch (e) {
    showError(e);
  }
}
function showMenu(item, anchor, point) {
  if (!item) return;
  const commands = [
    ["copy", "复制", "copy"],
    ["export", "导出", "export"],
    ...(item.kind === "image" ? [["open", "用默认应用查看", "open"]] : []),
    ["favorite", item.favorite ? "取消收藏" : "收藏", "star"],
    ["pinned", item.pinned ? "取消置顶" : "置顶", item.pinned ? "unpin" : "pin"],
    ["delete", "删除", "trash"],
  ];
  const menu = commands.map(([key, label, symbol]) => {
    const b = element("button", key === "delete" ? "danger" : "");
    b.setAttribute("role", "menuitem");
    b.append(icon(symbol, key === "favorite" && item.favorite ? "starred" : ""), label);
    b.onclick = () => action(key, item);
    return b;
  });
  openPop(anchor, "menu", menu, point);
}

for (const key of ["copy", "export", "favorite", "delete", "pinned"])
  $(key).onclick = (e) => action(key, current, e.currentTarget);
content.oncontextmenu = (e) => {
  if (current?.kind === "image") {
    e.preventDefault();
    showMenu(current, content, { x: e.clientX, y: e.clientY });
  }
};
document.addEventListener("keydown", (e) => {
  if (document.querySelector("dialog[open]") || !(e.ctrlKey || e.metaKey)) return;
  const key = e.key.toLowerCase();
  if (["k", "f"].includes(key)) {
    e.preventDefault();
    $("find").click();
  }
  if (["+", "=", "-", "0"].includes(key)) {
    e.preventDefault();
    zoomTo(key === "0" ? 100 : zoom + (key === "-" ? -10 : 10));
    setZoomOpen(true);
  }
});
function suspend() {
  background = true;
  dirty = true;
  observeImages(false);
  updateClocks();
  closeChoices();
  ++revision;
  ++detailRevision;
  nextDetail = null;
  current = null;
  clearTimeout(refreshTimer);
  closePop(true);
  content.replaceChildren();
}
function resume() {
  background = false;
  observeImages(true);
  updateClocks();
  if (dirty) refresh();
}
document.addEventListener("visibilitychange", () => {
  observeImages(!document.hidden && !background);
  updateClocks();
  if (!document.hidden && !background && dirty) refresh();
});
async function init() {
  scheduleWindowState();
  api = window.go?.main?.App;
  if (!api) throw new Error("无法连接桌面应用");
  const [info, settings] = await Promise.all([api.Info(), api.Settings()]);
  background = info.hidden;
  saved = settings;
  appearance(saved.prefs);
  if (saved.platform === "darwin") $("find").title = "搜索历史文字（⌘ F）";
  $("folder-path").textContent = info.directory;
  $("folder").disabled = !info.directory;
  message("notice", info.error);
  window.runtime.EventsOn("history:changed", scheduleRefresh);
  window.runtime.EventsOn("history:error", showError);
  window.runtime.EventsOn("window:hidden", suspend);
  window.runtime.EventsOn("window:shown", resume);
  await refresh();
}
window.addEventListener("DOMContentLoaded", () =>
  init()
    .catch((err) => message("notice", err))
    .finally(() => document.body.classList.remove("booting")),
);
