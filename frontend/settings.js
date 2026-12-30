"use strict";
// The palettes, contrast pairs and previews follow WebRuleAnalyzer 3.x.
const palettes = {
  violet: ["鸢尾紫", "#694c99", "#cdb5ff", "#287a69", "#8ed6c3", "#7357a3"],
  blue: ["海湾蓝", "#38618c", "#a3c9f5", "#67557a", "#d6bde9"],
  green: ["青苔绿", "#42664f", "#a9d4b4", "#3c6471", "#a4d0de"],
  rose: ["蔷薇红", "#88525f", "#f4b7c5", "#735b32", "#e1c18c"],
  amber: ["琥珀金", "#7b5f21", "#ebc466", "#4a654b", "#b1ceae"],
  teal: ["深海青", "#006a6a", "#4ddad9", "#4b607c", "#b3c8e8"],
  cyan: ["冰川青", "#00677c", "#58d6f5", "#5a5d7e", "#c2c1e9"],
  indigo: ["群青蓝", "#4b5f9e", "#b7c4ff", "#75546f", "#e3bad9"],
  coral: ["珊瑚橙", "#9b442a", "#ffb59f", "#6c5d2f", "#d9c58d"],
  slate: ["岩灰蓝", "#52606f", "#b9c8da", "#6d5a72", "#d8bfdc"],
};
const modes = { light: ["浅色", "sun"], dark: ["深色", "moon"], system: ["跟随系统", "system"] };
const units = { day: ["天", 3650], week: ["周", 520], month: ["月", 120], year: ["年", 10] };
const usage = {
  0: "不限制普通记录数量",
  1000: "按每天复制 10–30 次估算，每月约 300–900 条",
  3000: "按每天复制 30–100 次估算，每月约 900–3,000 条",
  10000: "按每天复制 100–300 次估算，每月约 3,000–9,000 条",
  30000: "按每天复制 300–1,000 次估算，每月约 9,000–30,000 条",
  custom: "可自定义 1 到 100,000 条",
};
let saved, draft;
const settingsDialog = $("settings-dialog");
function appearance(prefs) {
  const root = document.documentElement;
  const [, light, dark, secondary, secondaryDark] = palettes[prefs.color];
  root.classList.toggle(
    "dark",
    prefs.theme === "dark" || (prefs.theme === "system" && systemDark.matches),
  );
  for (const [name, value] of Object.entries({ light, dark, secondary, "secondary-dark": secondaryDark }))
    root.style.setProperty("--" + name, value);
}
systemDark.addEventListener("change", () => {
  if (saved) appearance(settingsDialog.open ? draft : saved.prefs);
});
function makeOption(group, key, label) {
  const option = element("label", "theme-option"),
    radio = element("input");
  radio.type = "radio";
  radio.name = group;
  radio.value = key;
  radio.setAttribute("aria-label", label);
  radio.onchange = () => {
    draft[group] = key;
    updateAppearance();
  };
  option.append(radio);
  return option;
}
for (const [key, [label, symbol]] of Object.entries(modes)) {
  const option = makeOption("theme", key, label);
  const preview = element("span", "theme-preview preview-" + key);
  preview.append(element("i"), element("i"), element("i"));
  const name = element("span", "theme-mode-name");
  name.append(icon(symbol), label);
  option.append(preview, name);
  $("modes").append(option);
}
for (const [key, [label, light, , , , swatch]] of Object.entries(palettes)) {
  const option = makeOption("color", key, label);
  const dot = element("span", "theme-swatch");
  dot.style.backgroundColor = swatch || light;
  option.append(dot, label);
  $("colors").append(option);
}
function updateAppearance() {
  appearance(draft);
  $("theme-summary").textContent = modes[draft.theme][0] + " · " + palettes[draft.color][0];
  $("mode-summary").textContent = modes[draft.theme][0];
  $("color-summary").textContent = palettes[draft.color][0];
  for (const radio of settingsDialog.querySelectorAll("input[type=radio]")) {
    const checked = radio.value === draft[radio.name];
    radio.checked = checked;
    radio.parentElement.dataset.checked = checked;
    if (radio.name === "color")
      radio.nextElementSibling.replaceChildren(...(checked ? [icon("check")] : []));
  }
}
const disclosures = [...$("sections").querySelectorAll(".disclosure[aria-expanded]")];
function expand(b, value) {
  b.setAttribute("aria-expanded", value);
  b.nextElementSibling.inert = !value;
}
for (const b of disclosures) {
  b.onclick = () => {
    const open = b.getAttribute("aria-expanded") !== "true";
    expand(b, open);
    if (open)
      setTimeout(() => {
        if (!settingsDialog.open || b.nextElementSibling.inert) return;
        const end = b.nextElementSibling.getBoundingClientRect().bottom;
        const area = $("sections").getBoundingClientRect();
        if (end > area.bottom)
          $("sections").scrollBy({
            top: Math.min(end - area.bottom, b.getBoundingClientRect().top - area.top),
            behavior: reduced.matches ? "auto" : "smooth",
          });
      }, 250);
  };
}
function updateRetention() {
  const r = draft.retention;
  const [name, limit] = units[r.unit];
  const unit = r.unit === "month" ? "个月" : name;
  const custom = $("count").value === "custom";
  $("custom-count").hidden = !custom;
  $("age").disabled = !$("age-on").checked;
  $("age-hint").textContent = "最多 " + number(limit) + " " + unit + "，关闭后不限时长";
  $("count-hint").textContent = usage[$("count").value];
  segment($("units"), Object.keys(units).indexOf(r.unit));
  const read = (input, max) =>
    /^[0-9]+$/.test(input.value) && Number(input.value) >= 1 && Number(input.value) <= max
      ? Number(input.value)
      : null;
  r.age = $("age-on").checked ? read($("age"), limit) : 0;
  r.count = custom ? read($("custom-count"), 100000) : Number($("count").value);
  const issue =
    r.age === null
      ? "留存时长请输入 1 到 " + number(limit) + " 的整数"
      : r.count === null
        ? "留存条数请输入 1 到 100,000 的整数"
        : "";
  $("save").disabled = !!issue;
  $("retention-summary").textContent =
    issue ||
    [r.age ? r.age + " " + unit : "时长不限", r.count ? number(r.count) + " 条" : "条数不限"].join(" · ");
  message("settings-error", issue);
  return !issue;
}
function updateStartup() {
  const tray = draft.closeAction === "tray";
  segment($("close-options"), tray ? 0 : 1);
  $("startup-summary").textContent =
    ($("auto-start").checked ? "开机自启" : "手动启动") +
    " · " +
    (tray && saved.trayAvailable ? "收至托盘" : "关闭时退出");
  $("auto-hint").textContent = saved.startupError
    ? errorText(saved.startupError)
    : saved.startupOtherPath
      ? "自启指向另一份应用，关闭并保存后再开启可切换到当前版本"
      : "登录系统后自动启动应用";
  $("tray-hint").textContent = saved.trayAvailable
    ? "收至托盘后继续在后台记录"
    : "托盘不可用，关闭窗口将退出应用";
  $("close-options").firstElementChild.disabled = !saved.trayAvailable;
}
$("auto-start").onchange = updateStartup;
for (const b of $("close-options").children)
  b.onclick = () => {
    draft.closeAction = b.dataset.closeAction;
    updateStartup();
  };
for (const b of $("units").children)
  b.onclick = () => {
    draft.retention.unit = b.dataset.unit;
    updateRetention();
  };
$("age-on").onchange = () => {
  $("age").value = $("age-on").checked
    ? { day: 30, week: 4, month: 1, year: 1 }[draft.retention.unit]
    : "";
  updateRetention();
  if ($("age-on").checked) $("age").select();
};
$("count").onchange = () => {
  updateRetention();
  if (!$("custom-count").hidden) $("custom-count").select();
};
$("age").oninput = $("custom-count").oninput = updateRetention;
$("folder").onclick = () => api.OpenFolder().catch((e) => message("settings-error", e));
async function settingsOpen() {
  try {
    saved = await api.Settings();
    draft = { ...saved.prefs, retention: { ...saved.prefs.retention } };
    const r = draft.retention;
    $("version").textContent = "v" + saved.version;
    $("auto-start").checked = saved.startupEnabled;
    $("auto-start").disabled = !!saved.startupError;
    $("age-on").checked = r.age > 0;
    $("age").value = r.age || "";
    $("count").value = Object.hasOwn(usage, r.count) ? String(r.count) : "custom";
    $("custom-count").value = $("count").value === "custom" ? r.count : "";
    updateAppearance();
    updateRetention();
    updateStartup();
    syncChoice($("count"));
    disclosures.forEach((b) => expand(b, false));
    openDialog(settingsDialog);
  } catch (err) {
    showError(err);
  }
}
settingsDialog.addEventListener("close", () => appearance(saved.prefs));
$("settings").onclick = () => settingsOpen();
for (const link of ["github", "license"])
  $(link).onclick = () => api.OpenProjectLink(link).catch((e) => message("settings-error", e));
$("save").onclick = async () => {
  if (!updateRetention()) return;
  settingsDialog.setAttribute("aria-busy", "true");
  $("sections").inert = true;
  $("save").disabled = true;
  let success = false,
    changedStartup = false;
  try {
    const count = await api.PruneCount(draft.retention);
    if (
      count &&
      !(await confirmAction(
        "确认清理 " + number(count) + " 条记录？",
        "按新的留存规则，这些较早的普通记录会立即删除，操作无法撤销。收藏和置顶会保留",
        "清理并保存",
      ))
    )
      return;
    if ($("auto-start").checked !== saved.startupEnabled) {
      await api.SetStartup($("auto-start").checked);
      changedStartup = true;
    }
    await api.SaveSettings(draft, count);
    saved.prefs = draft;
    success = true;
  } catch (err) {
    if (changedStartup) {
      try {
        await api.SetStartup(saved.startupEnabled);
      } catch {
        message("settings-error", "设置保存失败，请重新检查开机自启状态");
        return;
      }
    }
    message(
      "settings-error",
      errorText(err) === "需要确认清理历史" ? "历史已变化，请重新保存并确认清理数量" : err,
    );
  } finally {
    settingsDialog.removeAttribute("aria-busy");
    $("sections").inert = false;
    $("save").disabled = false;
    if (success) {
      closeDialog(settingsDialog, "save");
      refresh();
      toast("已保存设置");
    }
  }
};
