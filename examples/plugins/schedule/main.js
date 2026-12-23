// 阑山计划 (com.lanmountain.schedule)
// Ported from legacy LanMountainDesktop.SchedulePlugin to the pure goja JS sandbox.
// Three linked widgets share one persistent local schedule store via host.storage:
//   - next_plan      (2x2)
//   - today_timeline (4x2, Canvas 2D timeline axis + live now cursor)
//   - today_board    (4x4, interactive checklist)

var STORE_KEY = "schedule_items_v1";
var QUICK_SEQ_KEY = "schedule_quick_seq";

var QUICK_TEMPLATES = [
  { title: "番茄专注 25m", kind: "focus", priority: "high", duration: 25 },
  { title: "快速回顾邮件", kind: "task", priority: "normal", duration: 20 },
  { title: "起身拉伸休息", kind: "event", priority: "low", duration: 10 },
  { title: "整理明日重点", kind: "task", priority: "normal", duration: 30 }
];

function pad2(n) {
  return n < 10 ? "0" + n : String(n);
}

function nowDate(unixSec) {
  if (unixSec && unixSec > 0) return new Date(unixSec * 1000);
  if (typeof host !== "undefined" && host.nowUnix) return new Date(host.nowUnix() * 1000);
  return new Date();
}

function todayKey(d) {
  return d.getFullYear() + "-" + pad2(d.getMonth() + 1) + "-" + pad2(d.getDate());
}

function currentMinutes(d) {
  return d.getHours() * 60 + d.getMinutes();
}

function parseMinutes(hhmm) {
  if (!hhmm) return -1;
  var parts = String(hhmm).split(":");
  if (parts.length < 2) return -1;
  var h = parseInt(parts[0], 10);
  var m = parseInt(parts[1], 10);
  if (isNaN(h) || isNaN(m)) return -1;
  return h * 60 + m;
}

function formatMinutes(total) {
  var clamped = total;
  if (clamped < 0) clamped = 0;
  if (clamped >= 1440) clamped = 1439;
  return pad2(Math.floor(clamped / 60)) + ":" + pad2(clamped % 60);
}

function timeLabel(it) {
  if (!it.start) return "全天";
  if (!it.end) return it.start;
  return it.start + "–" + it.end;
}

function kindLabel(kind) {
  if (kind === "focus") return "专注";
  if (kind === "event") return "日程";
  return "待办";
}

function kindColor(kind, fallbackAccent) {
  if (kind === "focus") return fallbackAccent || "#2563eb";
  if (kind === "event") return "#0ea5e9";
  return "#10b981";
}

function priorityMark(priority) {
  if (priority === "high") return "!";
  return "";
}

function seedDemoItems(dateStr) {
  return [
    { id: "p1", title: "晨间深度专注", date: dateStr, start: "09:30", end: "10:30", kind: "focus", status: "active", priority: "high" },
    { id: "p2", title: "同步项目进展", date: dateStr, start: "11:00", end: "11:30", kind: "event", status: "active", priority: "normal" },
    { id: "p3", title: "设计稿与组件评审", date: dateStr, start: "14:00", end: "15:30", kind: "event", status: "active", priority: "high" },
    { id: "p4", title: "整理代码与测试用例", date: dateStr, start: "16:00", end: "16:45", kind: "focus", status: "active", priority: "normal" },
    { id: "p5", title: "梳理明日计划", date: dateStr, start: "", end: "", kind: "task", status: "active", priority: "low" }
  ];
}

function loadItems(d) {
  var dateStr = todayKey(d);
  if (!host.hasPermission("storage")) {
    return seedDemoItems(dateStr);
  }
  var raw = host.storage.get(STORE_KEY);
  if (!raw) {
    var seeded = seedDemoItems(dateStr);
    saveItems(seeded);
    return seeded;
  }
  try {
    var parsed = JSON.parse(raw);
    if (Array.isArray(parsed)) {
      return parsed;
    }
  } catch (e) {
    host.log("schedule parse error: " + e);
  }
  var fallback = seedDemoItems(dateStr);
  saveItems(fallback);
  return fallback;
}

function saveItems(items) {
  if (host.hasPermission("storage")) {
    host.storage.set(STORE_KEY, JSON.stringify(items));
  }
}

function sortItems(items) {
  var copy = items.slice();
  copy.sort(function (a, b) {
    var sa = a.start ? parseMinutes(a.start) : 9999;
    var sb = b.start ? parseMinutes(b.start) : 9999;
    if (sa !== sb) return sa - sb;
    return String(a.id).localeCompare(String(b.id));
  });
  return copy;
}

function countStats(items) {
  var done = 0;
  var active = 0;
  var skipped = 0;
  for (var i = 0; i < items.length; i++) {
    if (items[i].status === "done") done++;
    else if (items[i].status === "skipped") skipped++;
    else active++;
  }
  return { total: items.length, done: done, active: active, skipped: skipped };
}

function findNextPlan(items, nowMin) {
  var sorted = sortItems(items);
  var inProgress = null;
  var upcoming = null;
  var untimed = null;
  for (var i = 0; i < sorted.length; i++) {
    var it = sorted[i];
    if (it.status !== "active") continue;
    if (!it.start) {
      if (!untimed) untimed = it;
      continue;
    }
    var st = parseMinutes(it.start);
    var ed = it.end ? parseMinutes(it.end) : st + 30;
    if (nowMin >= st && nowMin < ed) {
      inProgress = it;
      break;
    }
    if (nowMin < st && !upcoming) {
      upcoming = it;
    }
  }
  if (inProgress) return { item: inProgress, state: "running" };
  if (upcoming) return { item: upcoming, state: "upcoming" };
  if (untimed) return { item: untimed, state: "untimed" };
  return { item: null, state: "clear" };
}

function formatCountdown(minDiff) {
  if (minDiff <= 0) return "即将开始";
  if (minDiff < 60) return minDiff + " 分钟后";
  var h = Math.floor(minDiff / 60);
  var m = minDiff % 60;
  return m === 0 ? h + " 小时后" : h + "h " + m + "m 后";
}

function isBoolCfg(cfg, key, defVal) {
  if (!cfg || cfg[key] === undefined || cfg[key] === "") return defVal;
  var v = String(cfg[key]).toLowerCase();
  return v !== "false" && v !== "0" && v !== "no";
}

function intCfg(cfg, key, defVal, minV, maxV) {
  var n = parseInt((cfg && cfg[key]) || "", 10);
  if (isNaN(n)) n = defVal;
  if (n < minV) n = minV;
  if (n > maxV) n = maxV;
  return n;
}

function renderNextPlan(ctx, items, d) {
  var cfg = ctx.config || {};
  var title = cfg.title || "下一件事";
  var accent = cfg.accent || "#2563eb";
  var showCountdown = isBoolCfg(cfg, "showCountdown", true);
  var nowMin = currentMinutes(d);
  var stats = countStats(items);
  var picked = findNextPlan(items, nowMin);

  if (!picked.item) {
    return {
      type: "column",
      style: { padding: 12, gap: 8, grow: 1, justify: "between" },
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
                { type: "text", text: title, style: { fontSize: 12, fontWeight: "semibold", color: "secondary", singleLine: true } }
              ]
            },
            { type: "text", text: stats.done + "/" + stats.total, style: { fontSize: 11, fontWeight: "semibold", color: "muted" } }
          ]
        },
        {
          type: "column",
          style: { gap: 4, align: "center" },
          children: [
            { type: "icon", icon: "check", style: { width: 22, color: "success" } },
            { type: "text", text: "今日日程已清空", style: { fontSize: 14, fontWeight: "semibold", color: "primary" } },
            { type: "text", text: "保持轻松节奏", style: { fontSize: 11, color: "muted" } }
          ]
        },
        {
          type: "row",
          style: { justify: "center" },
          children: [
            { type: "button", icon: "rotate", text: "恢复示例", action: "reset_demo" }
          ]
        }
      ]
    };
  }

  var it = picked.item;
  var meta = timeLabel(it);
  var ratio = stats.total > 0 ? stats.done / stats.total : 0;
  var badgeText = "进行中";
  if (picked.state === "running") {
    var st = parseMinutes(it.start);
    var ed = it.end ? parseMinutes(it.end) : st + 30;
    if (ed > st) ratio = Math.max(0, Math.min(1, (nowMin - st) / (ed - st)));
    badgeText = showCountdown ? ("剩余 " + Math.max(1, ed - nowMin) + "m") : "进行中";
  } else if (picked.state === "upcoming") {
    var diff = parseMinutes(it.start) - nowMin;
    badgeText = showCountdown ? formatCountdown(diff) : kindLabel(it.kind);
  } else {
    badgeText = kindLabel(it.kind);
  }

  return {
    type: "column",
    style: { padding: 12, gap: 6, grow: 1, justify: "between" },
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
              { type: "text", text: title, style: { fontSize: 12, fontWeight: "semibold", color: "secondary", singleLine: true } }
            ]
          },
          { type: "text", text: badgeText, style: { fontSize: 10, fontWeight: "semibold", color: accent, singleLine: true } }
        ]
      },
      {
        type: "column",
        style: { gap: 4 },
        children: [
          { type: "text", text: (priorityMark(it.priority) ? "● " : "") + it.title, style: { fontSize: 15, fontWeight: "bold", color: "primary", singleLine: true } },
          { type: "text", text: meta + " · " + kindLabel(it.kind), style: { fontSize: 11, color: "muted", singleLine: true } },
          { type: "progress", value: ratio, style: { height: 5, color: kindColor(it.kind, accent) } }
        ]
      },
      {
        type: "row",
        style: { gap: 6, align: "center", justify: "between" },
        children: [
          { type: "button", icon: "check", text: "完成", action: "done", payload: it.id },
          { type: "button", icon: "chevronRight", text: "跳过", action: "skip", payload: it.id }
        ]
      }
    ]
  };
}

function buildTimelineDraw(items, nowMin, startHour, endHour, w, h, dark, accent) {
  var cmds = [];
  var padX = 8;
  var trackW = Math.max(40, w - padX * 2);
  var axisY = Math.round(h * 0.56);
  var blockY = 6;
  var blockH = Math.max(12, axisY - 12);
  var startMin = startHour * 60;
  var spanMin = Math.max(60, (endHour - startHour) * 60);
  var gridColor = dark ? "#3f3f46" : "#d4d4d8";
  var trackColor = dark ? "#27272a" : "#e4e4e7";

  // Baseline axis
  cmds.push({ op: "fillRect", x: padX, y: axisY, w: trackW, h: 2, radius: 1, color: trackColor });

  // Hourly ticks
  var step = (endHour - startHour) > 12 ? 2 : 1;
  for (var hr = startHour; hr <= endHour; hr += step) {
    var tx = padX + ((hr * 60 - startMin) / spanMin) * trackW;
    cmds.push({ op: "line", x: tx, y: axisY - 3, x2: tx, y2: axisY + 5, strokeWidth: 1, color: gridColor });
  }

  // Schedule blocks
  for (var i = 0; i < items.length; i++) {
    var it = items[i];
    if (!it.start) continue;
    var st = parseMinutes(it.start);
    var ed = it.end ? parseMinutes(it.end) : st + 45;
    var cSt = Math.max(startMin, st);
    var cEd = Math.min(endHour * 60, ed);
    if (cEd <= cSt) continue;
    var bx = padX + ((cSt - startMin) / spanMin) * trackW;
    var bw = Math.max(8, ((cEd - cSt) / spanMin) * trackW);
    var col = kindColor(it.kind, accent);
    if (it.status !== "active") {
      col = dark ? "#52525b" : "#a1a1aa";
    }
    cmds.push({ op: "fillRect", x: bx, y: blockY, w: bw, h: blockH, radius: 4, color: col });
  }

  // Live "now" cursor
  if (nowMin >= startMin && nowMin <= endHour * 60) {
    var nx = padX + ((nowMin - startMin) / spanMin) * trackW;
    cmds.push({ op: "line", x: nx, y: 2, x2: nx, y2: axisY + 8, strokeWidth: 2, color: "#ef4444" });
    cmds.push({ op: "fillCircle", x: nx, y: axisY + 1, r: 3.5, color: "#ef4444" });
  }

  return cmds;
}

function renderTodayTimeline(ctx, items, d) {
  var cfg = ctx.config || {};
  var title = cfg.title || "今日时间线";
  var accent = cfg.accent || "#2563eb";
  var startHour = intCfg(cfg, "startHour", 8, 0, 12);
  var endHour = intCfg(cfg, "endHour", 22, startHour + 4, 24);
  var nowMin = currentMinutes(d);
  var stats = countStats(items);
  var sorted = sortItems(items);

  var canvasW = Math.max(180, (ctx.width || 320) - 24);
  var canvasH = 44;
  var drawCmds = buildTimelineDraw(sorted, nowMin, startHour, endHour, canvasW, canvasH, !!ctx.dark, accent);

  var previewRows = [];
  var shown = 0;
  for (var i = 0; i < sorted.length && shown < 2; i++) {
    var it = sorted[i];
    if (it.status !== "active") continue;
    shown++;
    previewRows.push({
      type: "row",
      style: { align: "center", justify: "between", gap: 8 },
      children: [
        {
          type: "row",
          style: { align: "center", gap: 6, grow: 1 },
          children: [
            { type: "text", text: timeLabel(it), style: { fontSize: 11, fontWeight: "semibold", color: kindColor(it.kind, accent), singleLine: true } },
            { type: "text", text: it.title, style: { fontSize: 12, color: "primary", singleLine: true } }
          ]
        },
        { type: "button", text: "完成", action: "done", payload: it.id }
      ]
    });
  }
  if (previewRows.length === 0) {
    previewRows.push({
      type: "text",
      text: "今日所有待办已完成",
      style: { fontSize: 12, color: "muted", singleLine: true }
    });
  }

  return {
    type: "column",
    style: { padding: 12, gap: 6, grow: 1, justify: "between" },
    children: [
      {
        type: "row",
        style: { align: "center", justify: "between" },
        children: [
          {
            type: "row",
            style: { align: "center", gap: 6 },
            children: [
              { type: "icon", icon: "activity", style: { width: 14, color: accent } },
              { type: "text", text: title, style: { fontSize: 13, fontWeight: "semibold", color: "primary", singleLine: true } }
            ]
          },
          { type: "text", text: formatMinutes(nowMin) + " · 已完成 " + stats.done + "/" + stats.total, style: { fontSize: 11, color: "muted", singleLine: true } }
        ]
      },
      {
        type: "canvas",
        style: { height: canvasH },
        draw: drawCmds
      },
      {
        type: "row",
        style: { align: "center", justify: "between" },
        children: [
          { type: "text", text: pad2(startHour) + ":00", style: { fontSize: 10, color: "muted" } },
          { type: "text", text: pad2(Math.round((startHour + endHour) / 2)) + ":00", style: { fontSize: 10, color: "muted" } },
          { type: "text", text: pad2(endHour) + ":00", style: { fontSize: 10, color: "muted" } }
        ]
      },
      {
        type: "column",
        style: { gap: 4 },
        children: previewRows
      }
    ]
  };
}

function renderTodayBoard(ctx, items, d) {
  var cfg = ctx.config || {};
  var title = cfg.title || "今日作战板";
  var accent = cfg.accent || "#2563eb";
  var showCompleted = isBoolCfg(cfg, "showCompleted", true);
  var sorted = sortItems(items);
  var stats = countStats(sorted);
  var ratio = stats.total > 0 ? stats.done / stats.total : 0;

  var listChildren = [];
  var maxRows = 6;
  var rendered = 0;
  for (var i = 0; i < sorted.length && rendered < maxRows; i++) {
    var it = sorted[i];
    if (!showCompleted && it.status === "done") continue;
    rendered++;
    var label = timeLabel(it) + "  " + it.title;
    listChildren.push({
      type: "row",
      style: { align: "center", justify: "between", gap: 6 },
      children: [
        {
          type: "checkbox",
          text: label,
          checked: it.status === "done",
          action: "toggle",
          payload: it.id,
          style: { dimmed: it.status === "skipped" }
        },
        {
          type: "text",
          text: it.status === "skipped" ? "已跳过" : kindLabel(it.kind),
          style: { fontSize: 10, fontWeight: "semibold", color: it.status === "done" ? "muted" : kindColor(it.kind, accent), singleLine: true }
        }
      ]
    });
  }

  if (listChildren.length === 0) {
    listChildren.push({
      type: "text",
      text: "暂无待办事项，点击下方「+ 新增」添加",
      style: { fontSize: 12, color: "muted" }
    });
  }

  return {
    type: "column",
    style: { padding: 14, gap: 8, grow: 1, justify: "between" },
    children: [
      {
        type: "column",
        style: { gap: 6 },
        children: [
          {
            type: "row",
            style: { align: "center", justify: "between" },
            children: [
              {
                type: "row",
                style: { align: "center", gap: 6 },
                children: [
                  { type: "icon", icon: "checkSquare", style: { width: 15, color: accent } },
                  { type: "text", text: title, style: { fontSize: 14, fontWeight: "bold", color: "primary", singleLine: true } }
                ]
              },
              { type: "text", text: todayKey(d) + " · " + stats.done + "/" + stats.total, style: { fontSize: 11, fontWeight: "medium", color: "muted", singleLine: true } }
            ]
          },
          { type: "progress", value: ratio, style: { height: 6, color: accent } }
        ]
      },
      { type: "divider" },
      {
        type: "column",
        style: { gap: 5, grow: 1 },
        children: listChildren
      },
      {
        type: "row",
        style: { gap: 6, align: "center", justify: "between" },
        children: [
          { type: "button", icon: "plus", text: "新建", action: "open_new_plan" },
          { type: "button", icon: "trash", text: "清除已完成", action: "clear_done" },
          { type: "button", icon: "rotate", text: "重置示例", action: "reset_demo" }
        ]
      }
    ]
  };
}

function renderNewPlanWindow(ctx) {
  var cfg = ctx.config || {};
  var kind = cfg.kind || "focus";
  var priority = cfg.priority || "normal";
  var inputs = ctx.inputs || {};
  var accent = "#2563eb";
  var d = nowDate(ctx.nowUnix);
  var defStart = formatMinutes(Math.min(23 * 60, Math.ceil(currentMinutes(d) / 15) * 15));
  var defEnd = formatMinutes(Math.min(23 * 60 + 55, parseMinutes(defStart) + 45));

  var kindBtn = function (id, lbl, ic) {
    var active = kind === id;
    return {
      type: "button",
      icon: ic,
      text: lbl,
      action: "set_kind",
      payload: id,
      style: active ? { background: accent, color: "#ffffff" } : {}
    };
  };
  var priBtn = function (id, lbl) {
    var active = priority === id;
    return {
      type: "button",
      text: lbl,
      action: "set_priority",
      payload: id,
      style: active ? { background: "accent", color: "#ffffff" } : {}
    };
  };

  return {
    type: "column",
    style: { gap: 12, grow: 1, justify: "between" },
    children: [
      {
        type: "column",
        style: { gap: 10 },
        children: [
          {
            type: "column",
            style: { gap: 4 },
            children: [
              { type: "text", text: "日程标题", style: { fontSize: 12, fontWeight: "semibold", color: "secondary" } },
              { type: "input", action: "title", text: inputs.title || "", placeholder: "例如：准备产品周会、专注写代码" }
            ]
          },
          {
            type: "row",
            style: { gap: 10 },
            children: [
              {
                type: "column",
                style: { gap: 4, grow: 1 },
                children: [
                  { type: "text", text: "开始时间（留空为全天）", style: { fontSize: 11, color: "muted" } },
                  { type: "input", action: "start", text: inputs.start !== undefined ? inputs.start : defStart, placeholder: "HH:mm" }
                ]
              },
              {
                type: "column",
                style: { gap: 4, grow: 1 },
                children: [
                  { type: "text", text: "结束时间", style: { fontSize: 11, color: "muted" } },
                  { type: "input", action: "end", text: inputs.end !== undefined ? inputs.end : defEnd, placeholder: "HH:mm" }
                ]
              }
            ]
          },
          {
            type: "column",
            style: { gap: 4 },
            children: [
              { type: "text", text: "类型", style: { fontSize: 12, fontWeight: "semibold", color: "secondary" } },
              {
                type: "row",
                style: { gap: 8 },
                children: [
                  kindBtn("focus", "专注", "zap"),
                  kindBtn("event", "日程", "calendar"),
                  kindBtn("task", "待办", "checkSquare")
                ]
              }
            ]
          },
          {
            type: "column",
            style: { gap: 4 },
            children: [
              { type: "text", text: "优先级", style: { fontSize: 12, fontWeight: "semibold", color: "secondary" } },
              {
                type: "row",
                style: { gap: 8 },
                children: [
                  priBtn("high", "重要"),
                  priBtn("normal", "普通"),
                  priBtn("low", "低")
                ]
              }
            ]
          }
        ]
      },
      {
        type: "row",
        style: { gap: 8, justify: "end", align: "center" },
        children: [
          { type: "button", icon: "close", text: "取消", action: "cancel_win" },
          { type: "button", icon: "plus", text: "添加到日程", action: "save_plan", style: { background: accent, color: "#ffffff" } }
        ]
      }
    ]
  };
}

module.exports = {
  render: function (ctx) {
    var d = nowDate(ctx.nowUnix);
    var items = loadItems(d);
    if (ctx.widgetId === "today_timeline") {
      return renderTodayTimeline(ctx, items, d);
    }
    if (ctx.widgetId === "today_board") {
      return renderTodayBoard(ctx, items, d);
    }
    return renderNextPlan(ctx, items, d);
  },

  renderWindow: function (ctx) {
    return renderNewPlanWindow(ctx);
  },

  onWindowAction: function (ev) {
    var d = nowDate(0);
    var items = loadItems(d);
    if (ev.action === "set_kind") {
      return { configPatch: { kind: ev.payload || "focus" } };
    }
    if (ev.action === "set_priority") {
      return { configPatch: { priority: ev.payload || "normal" } };
    }
    if (ev.action === "cancel_win") {
      return { closeWindow: ev.windowId || "new_plan" };
    }
    if (ev.action === "save_plan" || ev.action === "title_submit") {
      var inputs = ev.inputs || {};
      var cfg = ev.config || {};
      var title = String(inputs.title || "").trim();
      if (!title) {
        return { toast: "请输入日程标题" };
      }
      var start = String(inputs.start || "").trim();
      var end = String(inputs.end || "").trim();
      if (start && parseMinutes(start) < 0) start = "";
      if (end && parseMinutes(end) < 0) end = "";
      var newItem = {
        id: "u_" + (host.nowUnix() % 100000) + "_" + items.length,
        title: title,
        date: todayKey(d),
        start: start,
        end: start ? end : "",
        kind: cfg.kind || "focus",
        status: "active",
        priority: cfg.priority || "normal"
      };
      items.push(newItem);
      saveItems(items);
      host.log("schedule window created: " + newItem.title);
      return {
        closeWindow: ev.windowId || "new_plan",
        refreshWidgets: true,
        toast: "已添加日程：" + newItem.title
      };
    }
    return {};
  },

  onAction: function (ev) {
    var d = nowDate(0);
    var items = loadItems(d);

    if (ev.action === "open_new_plan") {
      return {
        openWindow: {
          id: "new_plan",
          title: "新建日程",
          width: 440,
          height: 348,
          config: { kind: "focus", priority: "normal" }
        }
      };
    }

    if (ev.action === "toggle" || ev.action === "done" || ev.action === "skip") {
      for (var i = 0; i < items.length; i++) {
        if (items[i].id === ev.payload) {
          if (ev.action === "done") {
            items[i].status = "done";
            saveItems(items);
            return { toast: "已完成：" + items[i].title };
          }
          if (ev.action === "skip") {
            items[i].status = "skipped";
            saveItems(items);
            return { toast: "已跳过：" + items[i].title };
          }
          items[i].status = items[i].status === "done" ? "active" : "done";
          saveItems(items);
          return { toast: items[i].status === "done" ? ("已完成：" + items[i].title) : ("已恢复：" + items[i].title) };
        }
      }
      return {};
    }

    if (ev.action === "add_quick") {
      var seq = parseInt(host.storage.get(QUICK_SEQ_KEY) || "0", 10);
      if (isNaN(seq) || seq < 0) seq = 0;
      var tpl = QUICK_TEMPLATES[seq % QUICK_TEMPLATES.length];
      host.storage.set(QUICK_SEQ_KEY, String(seq + 1));

      var stMin = Math.min(23 * 60 + 30, Math.ceil(currentMinutes(d) / 15) * 15);
      var edMin = Math.min(23 * 60 + 55, stMin + tpl.duration);
      var newItem = {
        id: "q_" + (seq + 1) + "_" + (host.nowUnix() % 10000),
        title: tpl.title,
        date: todayKey(d),
        start: formatMinutes(stMin),
        end: formatMinutes(edMin),
        kind: tpl.kind,
        status: "active",
        priority: tpl.priority
      };
      items.push(newItem);
      saveItems(items);
      host.log("schedule quick added: " + newItem.title);
      return { toast: "已添加：" + newItem.title };
    }

    if (ev.action === "clear_done") {
      var kept = [];
      for (var j = 0; j < items.length; j++) {
        if (items[j].status !== "done") kept.push(items[j]);
      }
      var removed = items.length - kept.length;
      saveItems(kept);
      return { toast: removed > 0 ? ("已清理 " + removed + " 项已完成日程") : "没有可清理的已完成项" };
    }

    if (ev.action === "reset_demo") {
      saveItems(seedDemoItems(todayKey(d)));
      return { toast: "已恢复今日示例日程" };
    }

    return {};
  }
};
