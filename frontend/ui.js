"use strict";
const $ = (id) => document.getElementById(id);
const reduced = matchMedia("(prefers-reduced-motion: reduce)");
const systemDark = matchMedia("(prefers-color-scheme: dark)");
const pad = (n) => String(n).padStart(2, "0");
const formatClock = (d) => pad(d.getHours()) + ":" + pad(d.getMinutes());
const formatDate = (d) => d.getFullYear() + "/" + pad(d.getMonth() + 1) + "/" + pad(d.getDate());
const stamp = (d) => formatDate(d) + " " + formatClock(d);
const number = (n) => n.toLocaleString("zh-CN");
let api;

function element(tag, className = "", text = "") {
  const n = document.createElement(tag);
  if (className) n.className = className;
  if (text) n.textContent = text;
  return n;
}
function icon(name, extra = "") {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("aria-hidden", "true");
  svg.setAttribute("class", "icon " + extra);
  const use = document.createElementNS(svg.namespaceURI, "use");
  use.setAttribute("href", "#i-" + name);
  svg.append(use);
  return svg;
}
function button(label, symbol, cls = "icon-button") {
  const b = element("button", cls);
  b.setAttribute("aria-label", label);
  b.title = label;
  if (symbol) b.append(icon(symbol));
  return b;
}
function size(bytes) {
  if (bytes < 1024) return bytes + " B";
  const i = Math.min(4, Math.floor(Math.log2(bytes) / 10));
  return (bytes / 1024 ** i).toFixed(1) + " " + ["B", "KiB", "MiB", "GiB", "TiB"][i];
}
function errorText(error) {
  const message = typeof error === "string" ? error : error?.message;
  return message?.trim().replace(/[。．.]+$/u, "") || "操作失败，请重试";
}
function message(id, value) {
  $(id).hidden = !value;
  $(id).textContent = value ? errorText(value) : "";
}
let toastTimer, toastHide;
function toast(text) {
  clearTimeout(toastTimer);
  clearTimeout(toastHide);
  const node = $("snackbar");
  node.classList.remove("leaving");
  node.hidden = false;
  node.textContent = text;
  toastTimer = setTimeout(() => {
    node.classList.add("leaving");
    toastHide = setTimeout(() => (node.hidden = true), 150);
  }, 1900);
}
function showError(err) {
  toast(errorText(err));
}
function segment(group, index) {
  group.style.setProperty("--index", index);
  [...group.children].forEach((b, i) => b.setAttribute("aria-pressed", i === index));
}
function openDialog(el) {
  $("snackbar").hidden = true;
  closePop(true);
  if (!el.open) {
    el.classList.remove("leaving");
    el.showModal();
    el.querySelector(".dialog-body")?.scrollTo(0, 0);
  }
}
function closeDialog(el, result = "") {
  if (!el.open || el.classList.contains("leaving") || el.hasAttribute("aria-busy")) return;
  closeChoices();
  el.classList.add("leaving");
  setTimeout(
    () => {
      el.close(result);
      el.classList.remove("leaving");
    },
    reduced.matches ? 0 : 160,
  );
}
for (const dialog of document.querySelectorAll("dialog")) {
  dialog.addEventListener("cancel", (ev) => {
    ev.preventDefault();
    closeDialog(dialog);
  });
  dialog.addEventListener("click", (ev) => {
    if (ev.target.closest("[data-close]")) closeDialog(dialog);
    if (ev.target === dialog) {
      const r = dialog.getBoundingClientRect();
      if (ev.clientX < r.left || ev.clientX > r.right || ev.clientY < r.top || ev.clientY > r.bottom)
        closeDialog(dialog);
    }
  });
}
function confirmAction(title, description, action) {
  return new Promise((resolve) => {
    const d = $("confirm");
    $("confirm-title").textContent = title;
    $("confirm-message").textContent = description;
    $("confirm-ok").textContent = action;
    $("confirm-ok").onclick = () => closeDialog(d, "yes");
    d.addEventListener("close", () => resolve(d.returnValue === "yes"), { once: true });
    openDialog(d);
  });
}

const pop = $("pop");
let popOwner, popTimer, relativeTimer;
function closePop(immediate = false) {
  clearTimeout(popTimer);
  clearInterval(relativeTimer);
  popOwner?.removeAttribute("aria-expanded");
  popOwner = null;
  if (pop.hidden) return;
  function finish() {
    pop.hidden = true;
    pop.replaceChildren();
    pop.className = "pop";
  }
  if (immediate || reduced.matches) finish();
  else {
    pop.classList.add("leaving");
    popTimer = setTimeout(finish, 135);
  }
}
function openPop(owner, role, children, point) {
  if (popOwner === owner && !point) {
    closePop();
    return false;
  }
  closePop(true);
  popOwner = owner;
  owner.setAttribute("aria-expanded", "true");
  pop.setAttribute("role", role);
  pop.classList.toggle("info", role !== "menu");
  pop.replaceChildren(...children);
  pop.hidden = false;
  const r = owner.getBoundingClientRect();
  const x = point?.x ?? r.left;
  const y = point?.y ?? r.bottom + 5;
  const top = y + pop.offsetHeight + 8 > innerHeight ? (point?.y ?? r.top) - pop.offsetHeight - 5 : y;
  pop.style.left = Math.max(8, Math.min(x, innerWidth - pop.offsetWidth - 8)) + "px";
  pop.style.top = Math.max(8, Math.min(top, innerHeight - pop.offsetHeight - 8)) + "px";
  if (role === "menu") pop.firstElementChild.focus({ preventScroll: true });
  return true;
}
document.addEventListener(
  "pointerdown",
  (e) => {
    if (popOwner && !pop.contains(e.target) && !popOwner.contains(e.target)) closePop();
    if (!$("zoom").contains(e.target)) setZoomOpen(false);
  },
  true,
);
window.addEventListener("blur", () => closePop(true));
window.addEventListener("resize", () => {
  closePop(true);
  scheduleWindowState();
});
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape") {
    setZoomOpen(false);
    if (popOwner) {
      popOwner.focus({ preventScroll: true });
      closePop();
      e.preventDefault();
    }
  }
  if (popOwner && pop.contains(e.target)) {
    if (e.key === "Tab") {
      closePop();
      return;
    }
    const d = e.key === "ArrowDown" ? 1 : e.key === "ArrowUp" ? -1 : 0;
    if (d) {
      e.preventDefault();
      const b = [...pop.children];
      b[(b.indexOf(e.target) + d + b.length) % b.length].focus();
    }
  }
});
function relative(time, now = Date.now()) {
  const seconds = Math.max(0, Math.floor((now - Date.parse(time)) / 1000));
  for (const [step, label] of [
    [31536000, "年"],
    [86400, "天"],
    [3600, "小时"],
    [60, "分钟"],
  ]) {
    if (seconds >= step) return Math.floor(seconds / step) + label + "前";
  }
  return seconds + "秒前";
}
function showWhen(item) {
  const value = element("strong", "", relative(item.time));
  if (openPop($("timestamp"), "status", [value])) {
    relativeTimer = setInterval(() => (value.textContent = relative(item.time)), 1000);
  }
}
function showSource(item) {
  const label = item.reused ? "从历史再次复制 · 原始来源" : "复制来源";
  openPop($("source"), "status", [
    element("small", "", label),
    element("strong", "", item.source || "来源未知"),
  ]);
}
let windowTimer, zoomTimer;
function scheduleWindowState() {
  clearTimeout(windowTimer);
  windowTimer = setTimeout(async () => {
    if (!window.runtime?.WindowIsMaximised) return;
    try {
      const max = await window.runtime.WindowIsMaximised();
      const b = $("window-maximize");
      b.title = max ? "还原" : "最大化";
      b.setAttribute("aria-label", b.title);
      b.replaceChildren(icon(max ? "restore" : "maximize"));
    } catch (err) {
      showError(err);
    }
  }, 60);
}
function toggleMax() {
  window.runtime?.WindowToggleMaximise();
  scheduleWindowState();
}
$("titlebar").ondblclick = (e) => {
  if (!e.target.closest("button, #search-box")) toggleMax();
};
$("window-minimize").onclick = () => window.runtime?.WindowMinimise();
$("window-maximize").onclick = toggleMax;
$("window-close").onclick = () => window.runtime?.Quit();
window.addEventListener("focus", scheduleWindowState);
function getLocal(key, fallback) {
  try {
    return Number(localStorage.getItem(key)) || fallback;
  } catch {
    return fallback;
  }
}
function saveLocal(key, value) {
  try {
    localStorage.setItem(key, value);
  } catch {}
}
let zoom = getLocal("zoom", 100);
function zoomTo(value) {
  zoom = Math.max(80, Math.min(140, value));
  $("zoom-value").textContent = zoom + "%";
  document.documentElement.style.setProperty("--zoom", zoom / 100);
  $("minus").disabled = zoom === 80;
  $("plus").disabled = zoom === 140;
  saveLocal("zoom", zoom);
}
function setZoomOpen(open) {
  clearTimeout(zoomTimer);
  $("zoom").classList.toggle("expanded", open);
  $("zoom-value").setAttribute("aria-expanded", open);
  if (open) zoomTimer = setTimeout(() => setZoomOpen(false), 3200);
}
$("zoom-value").onclick = () => {
  const open = $("zoom").classList.contains("expanded");
  if (open) zoomTo(100);
  setZoomOpen(!open);
};
$("minus").onclick = () => {
  zoomTo(zoom - 10);
  setZoomOpen(true);
};
$("plus").onclick = () => {
  zoomTo(zoom + 10);
  setZoomOpen(true);
};
zoomTo(zoom);

// A single themed listbox is shared across the title view and modal dialogs.
// Keep the selected value in the form control, including programmatic changes.
const choices = element("div", "pop choices");
choices.id = "choices";
choices.setAttribute("role", "listbox");
let choiceOwner;
function closeChoices(restore = false) {
  if (!choiceOwner) return;
  const trigger = choiceOwner;
  choiceOwner = null;
  trigger.setAttribute("aria-expanded", "false");
  choices.remove();
  choices.replaceChildren();
  if (restore) trigger.focus({ preventScroll: true });
}
function syncChoice(select) {
  const trigger = $(select.id + "-choice");
  if (!trigger) return;
  const label = select.selectedOptions[0]?.textContent || "";
  trigger.firstElementChild.textContent = label;
  trigger.setAttribute("aria-label", select.getAttribute("aria-label") + "，" + label);
}
function enhanceSelect(select) {
  const trigger = element("button", "choice");
  trigger.id = select.id + "-choice";
  trigger.setAttribute("aria-haspopup", "listbox");
  trigger.setAttribute("aria-expanded", "false");
  trigger.append(element("span"), icon("down"));
  select.hidden = true;
  select.after(trigger);
  syncChoice(select);
  select.addEventListener("change", () => syncChoice(select));
  function show() {
    if (choiceOwner === trigger) {
      closeChoices(true);
      return;
    }
    closeChoices();
    closePop(true);
    choiceOwner = trigger;
    trigger.setAttribute("aria-expanded", "true");
    trigger.setAttribute("aria-controls", choices.id);
    choices.setAttribute("aria-label", select.getAttribute("aria-label"));
    for (const opt of select.options) {
      const row = element("button", "", opt.textContent);
      row.dataset.value = opt.value;
      row.setAttribute("role", "option");
      row.setAttribute("aria-selected", opt.selected);
      row.tabIndex = -1;
      if (opt.selected) row.append(icon("check"));
      row.onclick = () => {
        closeChoices(true);
        if (select.value !== opt.value) {
          select.value = opt.value;
          select.dispatchEvent(new Event("change", { bubbles: true }));
        }
      };
      choices.append(row);
    }
    const r = trigger.getBoundingClientRect();
    const below = innerHeight - r.bottom - 12,
      above = r.top - 12;
    const up = below < Math.min(245, select.length * 36 + 14) && above > below;
    choices.style.maxHeight = Math.min(290, up ? above : below) + "px";
    choices.style.minWidth = "0";
    choices.style.width = Math.max(select.id === "count" ? 180 : 124, r.width) + "px";
    (trigger.closest("dialog") || document.body).append(choices);
    choices.style.left = Math.max(6, Math.min(r.left, innerWidth - choices.offsetWidth - 6)) + "px";
    choices.style.top = (up ? r.top - choices.offsetHeight - 4 : r.bottom + 4) + "px";
    const active = choices.children[select.selectedIndex] || choices.firstElementChild;
    active.focus({ preventScroll: true });
    choices.scrollTop = active.offsetTop - (choices.clientHeight - active.offsetHeight) / 2;
  }
  trigger.onclick = show;
  trigger.onkeydown = (e) => {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      show();
    }
  };
}
choices.onkeydown = (e) => {
  if (e.key === "Tab" || e.key === "Escape") {
    if (e.key === "Escape") e.preventDefault();
    e.stopPropagation();
    closeChoices(true);
    return;
  }
  const items = [...choices.children],
    at = items.indexOf(e.target);
  const next = { Home: 0, End: items.length - 1, ArrowDown: at + 1, ArrowUp: at - 1 }[e.key];
  if (next !== undefined) {
    e.preventDefault();
    items[(next + items.length) % items.length].focus();
  }
};
document.addEventListener(
  "pointerdown",
  (e) => {
    if (choiceOwner && !choiceOwner.contains(e.target) && !choices.contains(e.target)) closeChoices();
  },
  true,
);
document.addEventListener(
  "scroll",
  (e) => {
    if (choiceOwner && e.target.contains?.(choiceOwner)) closeChoices();
  },
  true,
);
window.addEventListener("resize", () => closeChoices());
window.addEventListener("blur", () => closeChoices());
