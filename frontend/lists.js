"use strict";

// Both lanes keep their own DOM, pagination and scroll position under a preview.
const panels = $("panels");
const otherPanel = $("history").cloneNode(true);
otherPanel.id = "companion";
otherPanel.className = "panel companion";
otherPanel.hidden = true;
otherPanel.querySelectorAll("[id]").forEach((n) => (n.id = "text-" + n.id));
$("history").after(otherPanel);
function makeLane(prefix, key) {
  const find = (id) => $(prefix + id);
  const select = find("page-size");
  const size = getLocal(key, 100);
  if ([50, 100, 200, 500].includes(size)) select.value = size;
  const lane = {
    root: select.closest("section"),
    list: find("history-list"),
    rows: new Map(),
    items: [],
    nav: find("pagination"),
    pages: find("pages"),
    jump: find("jump"),
    count: find("list-count"),
    bytes: find("list-size"),
    empty: find("list-empty"),
    title: find("empty-title"),
    hint: find("empty-hint"),
    reset: find("reset-filters"),
    page: 1,
    last: 1,
    size: Number(select.value),
  };
  const { list, jump } = lane;
  const move = (page) => {
    lane.page = Math.max(1, Math.min(lane.last, Math.floor(page) || 1));
    jump.value = lane.page;
    refresh({ reset: true, only: lane });
  };
  select.onchange = () => {
    lane.size = Number(select.value);
    saveLocal(key, lane.size);
    move(1);
  };
  jump.onfocus = () => jump.select();
  jump.onkeydown = (e) => {
    if (e.key === "Escape") jump.value = lane.page;
    else if (e.key !== "Enter") return;
    e.preventDefault();
    jump.blur();
  };
  jump.onchange = () => {
    if (/^\d+$/.test(jump.value.trim())) move(Number(jump.value));
    else jump.value = lane.page;
  };
  lane.move = move;
  new ResizeObserver(() => renderPages(lane)).observe(lane.nav);
  const itemAt = (row) => lane.items.find((item) => item.id === row?.dataset.id);
  list.onclick = (e) => {
    const row = e.target.closest(".row"),
      item = itemAt(row);
    if (!item) return;
    const trigger = e.target.closest(".row-copy");
    if (trigger) copyItem(item, trigger);
    else if (e.target.closest(".card-time")) toggleClock(e.target.closest(".card-time"));
    else choose(item);
  };
  list.oncontextmenu = (e) => {
    const row = e.target.closest(".row");
    if (!row) return;
    e.preventDefault();
    showMenu(
      itemAt(row),
      row.querySelector(".select"),
      e.clientX || e.clientY ? { x: e.clientX, y: e.clientY } : null,
    );
  };
  list.onscroll = () => {
    if (popOwner && list.contains(popOwner)) closePop(true);
  };
  list.onkeydown = (e) => {
    const delta = e.key === "ArrowUp" ? -1 : e.key === "ArrowDown" ? 1 : 0;
    if (!delta || !e.target.closest(".select")) return;
    e.preventDefault();
    const row = e.target.closest(".row");
    const next = delta > 0 ? row.nextElementSibling : row.previousElementSibling;
    if (next) {
      choose(itemAt(next), true);
      next.querySelector(".select").focus();
    }
  };
  return lane;
}
const primary = makeLane("", "page-size"),
  companion = makeLane("text-", "text-page-size");
const lanes = [primary, companion];
for (const s of document.querySelectorAll("select")) enhanceSelect(s);

function pageSteps(page, last, width) {
  if (last <= 1) return [1];
  const cap = width < 410 || last > 999 ? 3 : width < 500 || last > 99 ? 5 : 7;
  if (last <= cap) return Array.from({ length: last }, (_, i) => i + 1);
  if (cap === 3) {
    const result = [1];
    if (page > 2) result.push("…");
    if (page > 1 && page < last) result.push(page);
    if (page < last - 1) result.push("…");
    result.push(last);
    return result;
  }
  const set = new Set([1, last, page]);
  if (cap === 7) {
    set.add(Math.max(2, page - 1));
    set.add(Math.min(last - 1, page + 1));
    if (page <= 3) {
      set.add(2);
      set.add(3);
      set.add(last - 1);
    }
    if (page >= last - 2) {
      set.add(last - 1);
      set.add(last - 2);
      set.add(2);
    }
  } else if (page === 1) set.add(2);
  else if (page === last) set.add(last - 1);
  const result = [];
  for (const n of [...set].sort((a, b) => a - b)) {
    if (n - result.at(-1) > 1) result.push("…");
    result.push(n);
  }
  return result;
}

function renderPages(lane) {
  const { page: p, last, nav, pages, jump } = lane;
  const width = nav.clientWidth;
  if (!width) return;
  const steps = pageSteps(p, last, width);
  const key = [p, last, ...steps].join("/");
  if (pages.dataset.key !== key) {
    pages.dataset.key = key;
    const arrow = (label, symbol, to) => {
      const b = button(label, symbol, "arrow");
      b.disabled = to < 1 || to > last;
      b.onclick = () => lane.move(to);
      return b;
    };
    const nodes = steps.map((n) => {
      if (typeof n !== "number") return element("span", "", n);
      const b = element("button", "", String(n));
      b.setAttribute("aria-label", "第 " + n + " 页");
      if (n === p) b.setAttribute("aria-current", "page");
      b.onclick = () => lane.move(n);
      return b;
    });
    pages.replaceChildren(arrow("上一页", "left", p - 1), ...nodes, arrow("下一页", "chevron", p + 1));
  }
  if (document.activeElement !== jump) jump.value = p;
  jump.title = "共 " + number(last) + " 页，按回车跳转";
}

// Drop decoded thumbnails outside the viewport. Scroll back uses the bounded Go cache.
panels.addEventListener(
  "error",
  (event) => {
    const img = event.target;
    if (img.classList?.contains("thumbnail") && img.hasAttribute("src")) img.alt = "图片预览不可用";
  },
  true,
);
function loadThumb(img) {
  if (!img.hasAttribute("src")) img.src = "/thumb/" + encodeURIComponent(img.closest(".row").dataset.id);
}
function unloadThumb(img) {
  img.removeAttribute("src");
}
const thumbs = new IntersectionObserver(
  (entries) => {
    for (const { target, isIntersecting } of entries) {
      if (isIntersecting && target.isConnected && !background && !document.hidden) loadThumb(target);
      else unloadThumb(target);
    }
  },
  { rootMargin: "240px 0px" },
);
function observeImages(visible) {
  for (const img of panels.querySelectorAll(".thumbnail")) {
    if (visible) thumbs.observe(img);
    else {
      thumbs.unobserve(img);
      unloadThumb(img);
    }
  }
}
const clockButtons = new Set();
let clockTimer;
function updateClocks() {
  clearInterval(clockTimer);
  if (!clockButtons.size || background || document.hidden) return;
  const tick = () => {
    for (const b of clockButtons) b.textContent = relative(b.dataset.time);
  };
  tick();
  clockTimer = setInterval(tick, 1000);
}
function fullTime(value) {
  const d = new Date(value);
  return stamp(d) + ":" + pad(d.getSeconds());
}
function toggleClock(b) {
  if (!clockButtons.delete(b)) clockButtons.add(b);
  else b.textContent = fullTime(b.dataset.time);
  b.setAttribute("aria-pressed", clockButtons.has(b));
  b.title = clockButtons.has(b) ? "查看具体时间" : "查看相对时间";
  updateClocks();
}
const rowTemplates = new Map();
function buildRow(item, card) {
  const key = item.kind + (card ? "-card" : "");
  if (!rowTemplates.has(key)) rowTemplates.set(key, makeRow(item.kind === "image", card));
  const row = rowTemplates.get(key).cloneNode(true);
  row.dataset.id = item.id;
  const name = row.querySelector(".name");
  if (name)
    name.textContent =
      item.kind === "image"
        ? item.width + " × " + item.height
        : item.preview.trim().replace(/\s*\n\s*/g, "\n") || "空白文本";
  const img = row.querySelector("img");
  if (img) thumbs.observe(img);
  return row;
}
function makeRow(image, card) {
  const row = element("li", image ? "row image" : "row text");
  const select = element("button", "select");
  const copy = button("复制此条记录", "copy");
  copy.classList.add("row-copy");
  const flags = element("span", "flags");
  if (card) {
    const header = element("div", "card-head");
    const clock = element("button", "card-time");
    clock.title = "查看相对时间";
    clock.setAttribute("aria-pressed", "false");
    header.append(flags, clock, copy);
    row.append(header, select);
  }
  if (image) {
    const img = element("img", "thumbnail");
    img.alt = "图片";
    img.decoding = "async";
    img.draggable = false;
    select.append(img);
  } else if (!card) {
    const type = element("span", "type");
    type.append(icon("text"));
    select.append(type);
  }
  const label = element("span", "label");
  const name = element("span", "name");
  name.dir = "auto";
  const meta = element("small");
  meta.append(element("span", "description"));
  if (!card) meta.append(flags);
  if (!image || !card) label.append(name);
  label.append(meta);
  select.append(label);
  if (!card) row.append(select, copy);
  return row;
}
function renderRow(lane, item, card) {
  let row = lane.rows.get(item.id);
  if (!row) {
    row = buildRow(item, card);
    lane.rows.set(item.id, row);
  }
  const key = [item.time, item.pinned, item.favorite, new Date().getDate()].join("/");
  if (row.dataset.key !== key) {
    row.dataset.key = key;
    const d = new Date(item.time);
    const date = d.toDateString() === new Date().toDateString() ? "今天 " + formatClock(d) : stamp(d);
    if (card) {
      const b = row.querySelector(".card-time");
      b.dataset.time = item.time;
      b.textContent = clockButtons.has(b) ? relative(item.time) : fullTime(item.time);
    }
    const flags = row.querySelector(".flags");
    flags.replaceChildren();
    if (item.pinned) flags.append(icon("pin"));
    if (item.favorite) flags.append(icon("star", "starred"));
    const info = card ? (item.kind === "image" ? item.width + " × " + item.height : "") : date;
    row.querySelector(".description").textContent = (info ? info + " · " : "") + size(item.bytes);
    row
      .querySelector(".select")
      .setAttribute(
        "aria-description",
        [item.pinned ? "已置顶" : "", item.favorite ? "已收藏" : ""].filter(Boolean).join("，"),
      );
  }
  return row;
}
function highlight(row, selected) {
  if (!row || row.classList.contains("active") === selected) return;
  row.classList.toggle("active", selected);
  const b = row.querySelector(".select");
  if (selected) b.setAttribute("aria-current", "true");
  else b.removeAttribute("aria-current");
}
function reconcile(lane, items, reset, mode, selected) {
  const { list, rows } = lane;
  const ids = new Set(items.map((i) => i.id));
  const hadItems = rows.size > 0;
  const scroll = reset ? 0 : list.scrollTop;
  const focused = list.contains(document.activeElement) ? document.activeElement : null;
  const card = mode !== "list";
  const changing = card !== list.classList.contains("cards");
  list.classList.toggle("cards", card);
  list.classList.toggle("gallery", mode === "gallery");
  for (const [id, node] of rows) {
    if (!changing && ids.has(id)) continue;
    const img = node.querySelector("img");
    if (img) thumbs.unobserve(img);
    clockButtons.delete(node.querySelector(".card-time"));
    node.remove();
    rows.delete(id);
  }
  if (!clockButtons.size) clearInterval(clockTimer);
  let ref = list.firstChild;
  for (const item of items) {
    const isNew = !rows.has(item.id);
    const node = renderRow(lane, item, card);
    highlight(node, item.id === selected);
    if (node !== ref) list.insertBefore(node, ref);
    if (isNew && hadItems && !reset && !changing) node.classList.add("added");
    ref = node.nextSibling;
  }
  if (scroll || reset) list.scrollTop = scroll;
  if (focused?.isConnected && document.activeElement !== focused) focused.focus({ preventScroll: true });
}
function renderLane(lane, result, reset, mode, selected) {
  const items = result.items || [];
  lane.page = result.page;
  lane.last = Math.max(1, Math.ceil(result.matched / lane.size));
  lane.items = items;
  const split = mode === "split";
  const kind = lane === primary ? "image" : "text";
  const name = split ? (lane === primary ? "图片" : "文字") : "剪贴板历史";
  lane.root.setAttribute("aria-label", name);
  lane.root.querySelector("h1").textContent = name;
  const symbol = lane.root.querySelector(".panel-head use");
  const href = "#i-" + (split ? kind : "history");
  if (symbol.getAttribute("href") !== href) symbol.setAttribute("href", href);
  lane.count.textContent = number(result.matched) + " 条";
  lane.bytes.textContent = split
    ? ""
    : (result.total === result.matched ? "" : "共 " + number(result.total) + " 条 · ") +
      size(result.bytes);
  lane.empty.hidden = items.length > 0;
  lane.nav.hidden = !items.length;
  if (!items.length) {
    const filtered = state.start || state.end || (state.query && (!split || kind === "text"));
    lane.reset.hidden = split ? !filtered : !result.total;
    lane.title.textContent = split
      ? "暂无" + name + "记录"
      : result.total
        ? "未找到对应内容"
        : "还没有剪贴板记录";
    lane.hint.textContent =
      split && !filtered
        ? ""
        : filtered || result.total
          ? "请调整搜索内容或筛选条件"
          : "复制文字或图片后，即可在这里预览";
  }
  reconcile(lane, items, reset, mode, selected);
  renderPages(lane);
}
