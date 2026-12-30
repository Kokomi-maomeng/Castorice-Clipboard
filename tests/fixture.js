// In-memory synthetic records only. This script is outside the embedded frontend.
(() => {
  const texts = [
    "产品评审 · 交互与视觉设计\n\n本周需要确认的内容\n\n01    核对浅色和深色模式的阅读体验\n02    确认不同屏幕尺寸下的按钮位置\n03    补齐键盘快捷键和空状态提示\n\n周五下午 15:30，在三楼会议室同步进度。",
    "灵感备忘录 · 海湾蓝、鸢尾紫、青苔绿",
    null,
    "把每一次值得保留的灵感，放回触手可及的地方。",
    "https://example.org/design/components/",
    "图标尺寸 20 px，按钮圆角 10 px，卡片间距 14 px",
    "git status --short --branch",
    "下周计划：整理访谈记录，准备交互原型",
    null,
    "交付清单 · 文字、图片与导出文件",
    "🌿 一起去看春天的第一片新叶",
    "猫".repeat(300) + "end of message",
  ];
  const now = new Date();
  now.setHours(16, 30, 0, 0);
  const rows = Array.from({ length: 857 }, (_, i) => {
    const data = i < texts.length ? texts[i] : i % 5 === 0 ? null : "归档笔记 " + i + " · 设计记录";
    const image = data === null;
    return {
      id: "demo" + i,
      kind: image ? "image" : "text",
      bytes: image ? 112635 : new TextEncoder().encode(data).length,
      width: 1280,
      height: 720,
      time: new Date(now - 17 * 60000 * i).toISOString(),
      preview: data?.slice(0, 95) || "",
      pinned: i < 2,
      favorite: [0, 3, 8].includes(i),
      source: "Notes",
      data,
    };
  });
  const config = {
    version: window.fixtureVersion,
    platform: "windows",
    startupEnabled: false,
    trayAvailable: true,
    prefs: {
      closeAction: "tray",
      theme: "light",
      color: "violet",
      retention: { unit: "day", age: 0, count: 0 },
    },
  };
  const find = (id) => rows.find((r) => r.id === id);
  window.runtime = {
    EventsOn() {},
    WindowIsMaximised() {
      return false;
    },
  };
  window.go = {
    main: {
      App: {
        async Info() {
          return { directory: "history/", hidden: false, error: "" };
        },
        async OpenProjectLink(link) {
          window.projectLink = link;
        },
        async Settings() {
          return config;
        },
        async SaveSettings(p, n) {
          config.prefs = p;
        },
        async SetStartup(enabled) {
          config.startupEnabled = enabled;
        },
        async PruneCount(r) {
          return r.count === 1 ? 850 : 0;
        },
        async List(q) {
          const data = rows
            .filter(
              (r) =>
                (!q.kind || r.kind === q.kind || (q.kind === "favorite" && r.favorite)) &&
                (!q.query || r.data?.includes(q.query)) &&
                (!q.end || (Date.parse(r.time) >= q.start && Date.parse(r.time) < q.end)),
            )
            .sort((a, b) => Number(b.pinned) - Number(a.pinned));
          const page = Math.max(1, Math.min(q.page, Math.ceil(data.length / q.size)));
          return {
            items: data.slice((page - 1) * q.size, page * q.size),
            total: rows.length,
            matched: data.length,
            page,
            bytes: rows.reduce((s, r) => s + r.bytes, 0),
          };
        },
        async Details(id) {
          return find(id).data;
        },
        async Mark(id, key, value) {
          find(id)[key] = value;
        },
        async Delete(id) {
          rows.splice(rows.indexOf(find(id)), 1);
        },
        async Copy(id) {
          window.lastCopied = id;
          return id;
        },
        async ViewImage(id) {
          window.viewed = id;
        },
        async Export() {
          return true;
        },
      },
    },
  };
})();
