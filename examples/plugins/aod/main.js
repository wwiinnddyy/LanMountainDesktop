// 极简息屏 (com.lanmountain.aod)
// Minimal ambient clock widget + standalone large clock window with custom motto.

var MOTTO_KEY = "aod_motto";

function pad2(n) {
  return n < 10 ? "0" + n : String(n);
}

function getMotto(cfg) {
  var saved = host.storage.get(MOTTO_KEY);
  if (saved && String(saved).trim() !== "") return String(saved).trim();
  return (cfg && cfg.motto) || "保持专注，从容向前";
}

function dayInfo(unixSec) {
  var d = unixSec && unixSec > 0 ? new Date(unixSec * 1000) : new Date(host.nowUnix() * 1000);
  var weeks = ["周日", "周一", "周二", "周三", "周四", "周五", "周六"];
  var elapsed = d.getHours() * 3600 + d.getMinutes() * 60 + d.getSeconds();
  var pct = Math.max(0, Math.min(1, elapsed / 86400));
  return {
    hm: pad2(d.getHours()) + ":" + pad2(d.getMinutes()),
    sec: pad2(d.getSeconds()),
    date: (d.getMonth() + 1) + "月" + d.getDate() + "日 · " + weeks[d.getDay()],
    pct: pct,
    pctText: Math.round(pct * 100) + "%"
  };
}

function renderWidget(ctx) {
  var cfg = ctx.config || {};
  var accent = cfg.accent || "#71717a";
  var info = dayInfo(ctx.nowUnix);
  var motto = getMotto(cfg);

  return {
    type: "column",
    style: { padding: 14, gap: 6, grow: 1, justify: "between" },
    children: [
      {
        type: "row",
        style: { align: "center", justify: "between" },
        children: [
          {
            type: "row",
            style: { align: "center", gap: 5 },
            children: [
              { type: "icon", icon: "clock", style: { width: 13, color: accent } },
              { type: "text", text: info.date, style: { fontSize: 11, fontWeight: "medium", color: "muted" } }
            ]
          },
          { type: "button", icon: "expand", text: "大屏窗口", action: "open_aod" }
        ]
      },
      {
        type: "row",
        style: { align: "end", gap: 6 },
        children: [
          { type: "text", text: info.hm, style: { fontSize: 34, fontWeight: "bold", color: "primary" } },
          { type: "text", text: info.sec, style: { fontSize: 14, fontWeight: "medium", color: "muted" } }
        ]
      },
      {
        type: "column",
        style: { gap: 4 },
        children: [
          { type: "progress", value: info.pct, style: { height: 4, color: accent } },
          {
            type: "row",
            style: { align: "center", justify: "between" },
            children: [
              { type: "text", text: motto, style: { fontSize: 11, color: "secondary", singleLine: true } },
              { type: "text", text: "今日已过 " + info.pctText, style: { fontSize: 10, color: "muted" } }
            ]
          }
        ]
      }
    ]
  };
}

function renderAmbientWindow(ctx) {
  var inputs = ctx.inputs || {};
  var info = dayInfo(ctx.nowUnix);
  var motto = getMotto(ctx.config);

  return {
    type: "column",
    style: { padding: 12, gap: 18, grow: 1, align: "center", justify: "between" },
    children: [
      { type: "text", text: info.date, style: { fontSize: 14, fontWeight: "medium", color: "muted" } },
      {
        type: "column",
        style: { align: "center", gap: 8 },
        children: [
          { type: "text", text: info.hm + ":" + info.sec, style: { fontSize: 64, fontWeight: "bold", color: "primary" } },
          { type: "text", text: motto, style: { fontSize: 15, color: "secondary" } }
        ]
      },
      {
        type: "column",
        style: { gap: 10 },
        children: [
          { type: "progress", value: info.pct, style: { height: 5, color: "accent" } },
          {
            type: "row",
            style: { gap: 8, align: "center" },
            children: [
              { type: "column", style: { grow: 1 }, children: [{ type: "input", action: "motto", text: inputs.motto || "", placeholder: "自定义一句话座右铭…" }] },
              { type: "button", icon: "floppy", text: "保存", action: "save_motto" },
              { type: "button", icon: "close", text: "关闭", action: "close" }
            ]
          }
        ]
      }
    ]
  };
}

module.exports = {
  render: function (ctx) {
    return renderWidget(ctx);
  },

  renderWindow: function (ctx) {
    return renderAmbientWindow(ctx);
  },

  onAction: function (ev) {
    if (ev.action === "open_aod") {
      return {
        openWindow: {
          id: "ambient_screen",
          title: "极简息屏",
          width: 620,
          height: 360
        }
      };
    }
    return {};
  },

  onWindowAction: function (ev) {
    if (ev.action === "close") {
      return { closeWindow: ev.windowId || "ambient_screen" };
    }
    if (ev.action === "save_motto" || ev.action === "motto_submit") {
      var val = String((ev.inputs && ev.inputs.motto) || "").trim();
      if (val) {
        host.storage.set(MOTTO_KEY, val);
        return { refreshWidgets: true, toast: "已更新座右铭" };
      }
      return { toast: "请输入内容" };
    }
    return {};
  }
};
