"use strict";
const rangeDialog = $("range-dialog");
const wheelStep = 38;
const wheelLimit = (i) => (i ? 60 : 24);
const wheelOffset = 2;
const wheelPosition = (n) => (n + wheelOffset) * wheelStep;
const timeFields = [$("hours"), $("minutes")];
const wheels = [$("hour-wheel"), $("minute-wheel")];
let dates, endpoint, monthView;
function minute(date) {
  return new Date(Math.floor(date.getTime() / 60000) * 60000);
}
function updateRangeLabels() {
  for (const [i, b] of [...$("endpoints").children].entries())
    b.lastElementChild.textContent = stamp(dates[i]);
  const minutes = (dates[1] - dates[0]) / 60000 + 1;
  $("range-hint").textContent =
    minutes > 0
      ? "共 " + (minutes % 60 === 0 ? number(minutes / 60) + " 小时" : number(minutes) + " 分钟")
      : "";
  if (minutes === 1) $("range-hint").textContent = "仅此一分钟";
  $("apply-range").disabled = minutes < 1;
  message("range-error", minutes < 1 ? "结束时间不能早于开始时间" : "");
}
function showCalendar() {
  const y = monthView.getFullYear(),
    m = monthView.getMonth();
  $("year").value = String(y);
  $("month").value = String(m);
  syncChoice($("year"));
  syncChoice($("month"));
  $("prev-month").disabled = y === 1970 && m === 0;
  $("next-month").disabled = y === maxYear && m === 11;
  const root = $("days"),
    today = formatDate(new Date());
  const days = Array.from("一二三四五六日", (day) => element("span", "", day));
  for (let i = 0; i < (new Date(y, m, 1).getDay() + 6) % 7; i++) days.push(element("i"));
  for (let d = 1; d <= new Date(y, m + 1, 0).getDate(); d++) {
    const date = new Date(y, m, d);
    const b = element("button", "", String(d));
    b.setAttribute("aria-label", formatDate(date));
    b.setAttribute("aria-pressed", formatDate(dates[endpoint]) === formatDate(date));
    b.classList.toggle("today", today === formatDate(date));
    b.classList.toggle(
      "between",
      formatDate(date) >= formatDate(dates[0]) && formatDate(date) <= formatDate(dates[1]),
    );
    b.onclick = () => {
      dates[endpoint].setFullYear(y, m, d);
      showEndpoint(endpoint);
      $("days").querySelector("[aria-pressed=true]")?.focus({ preventScroll: true });
    };
    days.push(b);
  }
  root.replaceChildren(...days);
}
function showEndpoint(index) {
  endpoint = index;
  segment($("endpoints"), index);
  const date = dates[index];
  monthView = new Date(date.getFullYear(), date.getMonth(), 1);
  showCalendar();
  updateRangeLabels();
  [date.getHours(), date.getMinutes()].forEach((n, i) => {
    timeFields[i].value = pad(n);
    highlightWheel(i, n);
    wheels[i].scrollTop = wheelPosition(n);
  });
}
function highlightWheel(i, n) {
  const w = wheels[i];
  w.querySelector('[aria-pressed="true"]')?.setAttribute("aria-pressed", false);
  w.children[n + wheelOffset]?.setAttribute("aria-pressed", true);
}
function setPart(i, n) {
  const date = dates[endpoint];
  if (i === 0) date.setHours(n);
  else date.setMinutes(n);
  const actual = i === 0 ? date.getHours() : date.getMinutes();
  timeFields[i].value = pad(actual);
  highlightWheel(i, actual);
  updateRangeLabels();
}
function finishTime(i) {
  const v = timeFields[i].value;
  const date = dates[endpoint];
  const n = /^\d{1,2}$/.test(v) && +v < (i ? 60 : 24) ? +v : i ? date.getMinutes() : date.getHours();
  setPart(i, n);
  wheels[i].scrollTop = wheelPosition(n);
}
wheels.forEach((wheel, i) => {
  const limit = wheelLimit(i);
  let snapTimer;
  for (let pos = -wheelOffset; pos < limit + wheelOffset; pos++) {
    const n = (pos + limit) % limit;
    const b = element("button", "", pad(n));
    b.tabIndex = -1;
    b.setAttribute("aria-label", n + (i ? " 分" : " 时"));
    b.onclick = () => {
      setPart(i, n);
      wheel.scrollTop = wheelPosition(n);
    };
    wheel.append(b);
  }
  wheel.onscroll = () => {
    if (!rangeDialog.open) return;
    const pos = Math.round(wheel.scrollTop / wheelStep) - wheelOffset;
    const n = (pos + limit) % limit;
    if (wheel.children[n + wheelOffset]?.getAttribute("aria-pressed") !== "true") setPart(i, n);
    clearTimeout(snapTimer);
    if (pos < 0 || pos >= limit)
      snapTimer = setTimeout(() => {
        if (rangeDialog.open && Math.round(wheel.scrollTop / wheelStep) - wheelOffset === pos)
          wheel.scrollTop = wheelPosition(n);
      }, 110);
  };
  const input = timeFields[i];
  input.onfocus = () => input.select();
  input.onblur = () => finishTime(i);
  input.oninput = () => {
    const v = input.value;
    if (/^\d{2}$/.test(v) && +v < limit) {
      setPart(i, +v);
      wheel.scrollTop = wheelPosition(+v);
    }
  };
  input.onkeydown = (e) => {
    if (e.key === "Enter") {
      e.preventDefault();
      input.blur();
    }
    const delta = e.key === "ArrowUp" ? 1 : e.key === "ArrowDown" ? -1 : 0;
    if (delta) {
      e.preventDefault();
      input.value = (Number(input.value) + delta + limit) % limit;
      finishTime(i);
      input.select();
    }
  };
});
const maxYear = new Date().getFullYear() + 1;
for (let year = maxYear; year >= 1970; year--) $("year").add(new Option(year + " 年", year));
for (let m = 0; m < 12; m++) $("month").add(new Option(m + 1 + " 月", m));
$("year").onchange = $("month").onchange = () => {
  monthView = new Date(+$("year").value, +$("month").value, 1);
  showCalendar();
};
$("prev-month").onclick = () => {
  monthView.setMonth(monthView.getMonth() - 1);
  showCalendar();
};
$("next-month").onclick = () => {
  monthView.setMonth(monthView.getMonth() + 1);
  showCalendar();
};
$("from").onclick = () => showEndpoint(0);
$("to").onclick = () => showEndpoint(1);
function today() {
  const now = new Date();
  return [
    new Date(now.getFullYear(), now.getMonth(), now.getDate()),
    new Date(now.getFullYear(), now.getMonth(), now.getDate(), 23, 59),
  ];
}
$("range").onclick = () => {
  dates = state.end ? [new Date(state.start), new Date(state.end - 60000)] : today();
  openDialog(rangeDialog);
  showEndpoint(0);
};
$("last-hour").onclick = () => {
  const now = minute(new Date());
  dates = [new Date(now.getTime() - 59 * 60000), now];
  showEndpoint(0);
};
$("today").onclick = () => {
  dates = today();
  showEndpoint(0);
};
$("one-minute").onclick = () => {
  dates[1 - endpoint] = new Date(dates[endpoint]);
  showEndpoint(endpoint);
};
function changeRange(clear) {
  if (rangeDialog.open) closeDialog(rangeDialog);
  state.start = clear ? 0 : dates[0].getTime();
  state.end = clear ? 0 : dates[1].getTime() + 60000;
  $("range-label").textContent = clear
    ? "时间筛选"
    : formatDate(dates[0]) === formatDate(dates[1])
      ? formatDate(dates[0]).slice(5) + " " + formatClock(dates[0]) + " – " + formatClock(dates[1])
      : formatDate(dates[0]).slice(5) + " – " + formatDate(dates[1]).slice(5);
  $("range").title = clear ? "时间筛选" : dates.map(stamp).join(" – ");
  $("range").classList.toggle("active", !clear);
  $("range-clear").hidden = clear;
  restart();
}
$("range-clear").onclick = $("reset-range").onclick = () => changeRange(true);
$("apply-range").onclick = () => changeRange(false);
