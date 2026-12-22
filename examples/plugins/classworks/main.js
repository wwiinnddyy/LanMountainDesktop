// Classworks 作业 (com.lanmountain.classworks)
// Syncs daily homework board via Houlang Cloud KV API.
// Stores ONLY the issued x-app-token (never persists plaintext password).

var DEFAULT_KV_BASE = "https://kv-service.houlang.cloud";
var DEFAULT_APP_ID = "d158067f53627d2b98babe8bffd2fd7d";

var TOKEN_KEY = "cw_token";
var BASE_KEY = "cw_base_url";
var NS_KEY = "cw_namespace";
var APP_ID_KEY = "cw_app_id";
var ITEMS_KEY = "cw_items_v1";
var UPDATED_KEY = "cw_updated_at";

function pad2(n) {
  return n < 10 ? "0" + n : String(n);
}

function todayCompact(unixSec) {
  var d = unixSec && unixSec > 0 ? new Date(unixSec * 1000) : new Date(host.nowUnix() * 1000);
  return d.getFullYear() + pad2(d.getMonth() + 1) + pad2(d.getDate());
}

function normBase(url) {
  var s = String(url || "").trim();
  if (!s) s = host.storage.get(BASE_KEY) || DEFAULT_KV_BASE;
  return s.replace(/\/+$/, "");
}

function loadItems() {
  var raw = host.storage.get(ITEMS_KEY);
  if (!raw) return [];
  try {
    var arr = JSON.parse(raw);
    return Array.isArray(arr) ? arr : [];
  } catch (e) {
    return [];
  }
}

function saveItems(items) {
  host.storage.set(ITEMS_KEY, JSON.stringify(items));
  var d = new Date(host.nowUnix() * 1000);
  host.storage.set(UPDATED_KEY, pad2(d.getHours()) + ":" + pad2(d.getMinutes()));
}

function parseBoardDoc(body) {
  var root = JSON.parse(body);
  if (root && root.value !== undefined && root.value !== null) {
    if (typeof root.value === "string" && root.value.trim() !== "") {
      return JSON.parse(root.value);
    }
    if (typeof root.value === "object") {
      return root.value;
    }
  }
  return root || {};
}

function authenticate(ns, password, appId, baseUrl) {
  var base = normBase(baseUrl);
  var resp = host.httpRequest({
    method: "POST",
    url: base + "/apps/auth/token",
    headers: { "Content-Type": "application/json", "Accept": "application/json" },
    body: JSON.stringify({
      namespace: String(ns || "").trim(),
      password: String(password || ""),
      appId: String(appId || DEFAULT_APP_ID).trim() || DEFAULT_APP_ID
    })
  });
  if (!resp || resp.error || resp.status < 200 || resp.status >= 300 || !resp.body) {
    var reason = (resp && resp.error) ? resp.error : ("HTTP " + (resp ? resp.status : 0));
    return { ok: false, error: reason };
  }
  try {
    var doc = JSON.parse(resp.body);
    var token = (doc && doc.token) || (doc && doc.data && doc.data.token) || "";
    if (!token) return { ok: false, error: "响应中缺少 token" };
    host.storage.set(TOKEN_KEY, String(token));
    host.storage.set(BASE_KEY, base);
    host.storage.set(NS_KEY, String(ns || "").trim());
    host.storage.set(APP_ID_KEY, String(appId || DEFAULT_APP_ID).trim() || DEFAULT_APP_ID);
    return { ok: true, token: String(token) };
  } catch (e) {
    return { ok: false, error: String(e) };
  }
}

function fetchHomework(baseUrl) {
  var token = host.storage.get(TOKEN_KEY) || "";
  if (!token) return { ok: false, error: "尚未登录" };
  var base = normBase(baseUrl);
  var key = "classworks-data-" + todayCompact(0);
  var resp = host.httpRequest({
    method: "GET",
    url: base + "/kv/" + encodeURIComponent(key),
    headers: { "x-app-token": token, "Accept": "application/json" }
  });
  if (!resp || resp.error || resp.status < 200 || resp.status >= 300) {
    if (resp && resp.status === 404) {
      saveItems([]);
      return { ok: true, items: [] };
    }
    var reason = (resp && resp.error) ? resp.error : ("HTTP " + (resp ? resp.status : 0));
    return { ok: false, error: reason };
  }
  try {
    var board = parseBoardDoc(resp.body || "{}");
    var hw = (board && board.homework) || {};
    var items = [];
    for (var subject in hw) {
      if (!Object.prototype.hasOwnProperty.call(hw, subject)) continue;
      var card = hw[subject];
      items.push({
        subject: subject,
        content: String((card && card.content) || "")
      });
    }
    saveItems(items);
    return { ok: true, items: items };
  } catch (e) {
    return { ok: false, error: String(e) };
  }
}

function upsertHomework(subject, content, baseUrl) {
  var title = String(subject || "").trim();
  if (!title) return { ok: false, error: "请输入科目名称" };
  var items = loadItems();
  var updated = false;
  for (var i = 0; i < items.length; i++) {
    if (items[i].subject === title) {
      items[i].content = String(content || "");
      updated = true;
      break;
    }
  }
  if (!updated) items.push({ subject: title, content: String(content || "") });
  saveItems(items);

  var token = host.storage.get(TOKEN_KEY) || "";
  if (!token) {
    return { ok: true, synced: false };
  }
  var base = normBase(baseUrl);
  var key = "classworks-data-" + todayCompact(0);
  var url = base + "/kv/" + encodeURIComponent(key);

  var board = {};
  var gResp = host.httpRequest({
    method: "GET",
    url: url,
    headers: { "x-app-token": token, "Accept": "application/json" }
  });
  if (gResp && gResp.status >= 200 && gResp.status < 300 && gResp.body) {
    try { board = parseBoardDoc(gResp.body); } catch (e) { board = {}; }
  }
  if (!board.homework || typeof board.homework !== "object") board.homework = {};
  if (!board.homework[title] || typeof board.homework[title] !== "object") board.homework[title] = {};
  board.homework[title].content = String(content || "");

  var pResp = host.httpRequest({
    method: "POST",
    url: url,
    headers: { "x-app-token": token, "Content-Type": "application/json" },
    body: JSON.stringify(board)
  });
  if (!pResp || pResp.error || pResp.status < 200 || pResp.status >= 300) {
    return { ok: true, synced: false, error: (pResp && pResp.error) || ("HTTP " + (pResp ? pResp.status : 0)) };
  }
  return { ok: true, synced: true };
}

function renderBoard(ctx) {
  var cfg = ctx.config || {};
  var title = cfg.title || "班级作业";
  var accent = cfg.accent || "#2563eb";
  var items = loadItems();
  var hasToken = !!(host.storage.get(TOKEN_KEY));
  var ns = host.storage.get(NS_KEY) || "";
  var updated = host.storage.get(UPDATED_KEY) || "未同步";

  var bodyRows = [];
  if (!hasToken && items.length === 0) {
    bodyRows.push({
      type: "column",
      style: { grow: 1, align: "center", justify: "center", gap: 8 },
      children: [
        { type: "icon", icon: "layers", style: { width: 22, color: "muted" } },
        { type: "text", text: "连接班级空间以同步今日作业", style: { fontSize: 12, color: "muted" } },
        { type: "button", text: "登录与同步", action: "open_auth", style: { background: accent, color: "#ffffff" } }
      ]
    });
  } else if (items.length === 0) {
    bodyRows.push({
      type: "column",
      style: { grow: 1, align: "center", justify: "center", gap: 6 },
      children: [
        { type: "text", text: "今日暂无作业记录", style: { fontSize: 12, color: "muted" } },
        { type: "button", text: "+ 新增作业", action: "open_edit" }
      ]
    });
  } else {
    for (var i = 0; i < items.length && i < 6; i++) {
      var it = items[i];
      bodyRows.push({
        type: "row",
        style: { align: "center", justify: "between", gap: 8 },
        children: [
          {
            type: "column",
            style: { gap: 1, grow: 1 },
            children: [
              { type: "text", text: it.subject, style: { fontSize: 12, fontWeight: "bold", color: accent, singleLine: true } },
              { type: "text", text: it.content || "（无内容）", style: { fontSize: 11, color: "primary", singleLine: true } }
            ]
          },
          { type: "button", text: "详情", action: "open_detail", payload: String(i) }
        ]
      });
    }
  }

  return {
    type: "column",
    style: { padding: 13, gap: 8, grow: 1, justify: "between" },
    children: [
      {
        type: "row",
        style: { align: "center", justify: "between" },
        children: [
          {
            type: "row",
            style: { align: "center", gap: 6 },
            children: [
              { type: "icon", icon: "layers", style: { width: 14, color: accent } },
              { type: "text", text: title, style: { fontSize: 13, fontWeight: "bold", color: "primary", singleLine: true } }
            ]
          },
          {
            type: "row",
            style: { align: "center", gap: 6 },
            children: [
              { type: "button", text: "刷新", action: "refresh" },
              { type: "button", text: "设置", action: "open_auth" }
            ]
          }
        ]
      },
      { type: "divider" },
      {
        type: "column",
        style: { gap: 6, grow: 1 },
        children: bodyRows
      },
      {
        type: "row",
        style: { align: "center", justify: "between" },
        children: [
          { type: "text", text: ns ? (ns + " · " + updated) : ("更新：" + updated), style: { fontSize: 10, color: "muted" } },
          { type: "button", text: "+ 新增", action: "open_edit" }
        ]
      }
    ]
  };
}

function renderAuthWindow(ctx) {
  var inputs = ctx.inputs || {};
  var ns = inputs.namespace !== undefined ? inputs.namespace : (host.storage.get(NS_KEY) || "");
  var appId = inputs.appId !== undefined ? inputs.appId : (host.storage.get(APP_ID_KEY) || DEFAULT_APP_ID);
  var baseUrl = inputs.baseUrl !== undefined ? inputs.baseUrl : (host.storage.get(BASE_KEY) || DEFAULT_KV_BASE);
  var hasToken = !!(host.storage.get(TOKEN_KEY));
  var accent = "#2563eb";

  return {
    type: "column",
    style: { gap: 10, grow: 1, justify: "between" },
    children: [
      {
        type: "column",
        style: { gap: 8 },
        children: [
          { type: "text", text: hasToken ? "已登录（可重新登录刷新 Token）" : "登录班级空间后自动同步（仅保存 Token，不存明文密码）", style: { fontSize: 11, color: "muted" } },
          { type: "text", text: "命名空间 (Namespace)", style: { fontSize: 11, fontWeight: "semibold", color: "secondary" } },
          { type: "input", action: "namespace", text: ns, placeholder: "例如：class-2026-1" },
          { type: "text", text: "访问密码", style: { fontSize: 11, fontWeight: "semibold", color: "secondary" } },
          { type: "input", action: "password", text: inputs.password || "", placeholder: "输入班级密码" },
          { type: "text", text: "App ID", style: { fontSize: 11, fontWeight: "semibold", color: "secondary" } },
          { type: "input", action: "appId", text: appId, placeholder: DEFAULT_APP_ID },
          { type: "text", text: "KV 服务地址", style: { fontSize: 11, fontWeight: "semibold", color: "secondary" } },
          { type: "input", action: "baseUrl", text: baseUrl, placeholder: DEFAULT_KV_BASE }
        ]
      },
      {
        type: "row",
        style: { gap: 8, justify: "between", align: "center" },
        children: [
          hasToken ? { type: "button", text: "退出登录", action: "logout" } : { type: "spacer", style: { width: 1 } },
          {
            type: "row",
            style: { gap: 8 },
            children: [
              { type: "button", text: "取消", action: "close" },
              { type: "button", text: "登录并同步", action: "login", style: { background: accent, color: "#ffffff" } }
            ]
          }
        ]
      }
    ]
  };
}

function renderEditWindow(ctx) {
  var cfg = ctx.config || {};
  var inputs = ctx.inputs || {};
  var accent = "#2563eb";
  return {
    type: "column",
    style: { gap: 10, grow: 1, justify: "between" },
    children: [
      {
        type: "column",
        style: { gap: 8 },
        children: [
          { type: "text", text: "科目名称", style: { fontSize: 12, fontWeight: "semibold", color: "secondary" } },
          { type: "input", action: "subject", text: inputs.subject !== undefined ? inputs.subject : (cfg.subject || ""), placeholder: "如：数学 / 语文 / 英语" },
          { type: "text", text: "作业内容", style: { fontSize: 12, fontWeight: "semibold", color: "secondary" } },
          { type: "input", action: "content", text: inputs.content !== undefined ? inputs.content : (cfg.content || ""), placeholder: "例如：完成练习册第 12 页 1-5 题" }
        ]
      },
      {
        type: "row",
        style: { gap: 8, justify: "end" },
        children: [
          { type: "button", text: "取消", action: "close" },
          { type: "button", text: "保存并同步", action: "save_hw", style: { background: accent, color: "#ffffff" } }
        ]
      }
    ]
  };
}

function renderDetailWindow(ctx) {
  var cfg = ctx.config || {};
  return {
    type: "column",
    style: { gap: 10, grow: 1, justify: "between" },
    children: [
      {
        type: "column",
        style: { gap: 6 },
        children: [
          { type: "text", text: cfg.subject || "作业详情", style: { fontSize: 18, fontWeight: "bold", color: "primary" } },
          { type: "divider" },
          { type: "text", text: cfg.content || "（暂无内容）", style: { fontSize: 13, color: "secondary" } }
        ]
      },
      {
        type: "row",
        style: { gap: 8, justify: "end" },
        children: [
          { type: "button", text: "编辑", action: "to_edit", payload: cfg.subject || "" },
          { type: "button", text: "关闭", action: "close" }
        ]
      }
    ]
  };
}

module.exports = {
  render: function (ctx) {
    return renderBoard(ctx);
  },

  renderWindow: function (ctx) {
    if (ctx.windowId === "cw_auth") return renderAuthWindow(ctx);
    if (ctx.windowId === "cw_edit") return renderEditWindow(ctx);
    return renderDetailWindow(ctx);
  },

  onAction: function (ev) {
    var base = (ev.config && ev.config.kvBaseUrl) || DEFAULT_KV_BASE;
    if (ev.action === "refresh") {
      var res = fetchHomework(base);
      if (res.ok) {
        return { refreshWidgets: true, toast: "已同步 " + res.items.length + " 项作业" };
      }
      return { toast: "同步失败（" + res.error + "）" };
    }
    if (ev.action === "open_auth") {
      return {
        openWindow: { id: "cw_auth", title: "Classworks 登录与同步", width: 440, height: 420 }
      };
    }
    if (ev.action === "open_edit") {
      return {
        openWindow: { id: "cw_edit", title: "新增作业", width: 430, height: 280 }
      };
    }
    if (ev.action === "open_detail") {
      var items = loadItems();
      var idx = parseInt(ev.payload || "0", 10);
      if (isNaN(idx) || idx < 0 || idx >= items.length) return {};
      return {
        openWindow: {
          id: "cw_detail",
          title: "作业详情",
          width: 420,
          height: 260,
          config: { subject: items[idx].subject, content: items[idx].content }
        }
      };
    }
    return {};
  },

  onWindowAction: function (ev) {
    var inputs = ev.inputs || {};
    if (ev.action === "close") return { closeWindow: ev.windowId };
    if (ev.action === "logout") {
      host.storage.remove(TOKEN_KEY);
      return { closeWindow: ev.windowId, refreshWidgets: true, toast: "已退出登录" };
    }
    if (ev.action === "login") {
      var aRes = authenticate(inputs.namespace, inputs.password, inputs.appId, inputs.baseUrl);
      if (!aRes.ok) return { toast: "登录失败：" + aRes.error };
      var fRes = fetchHomework(inputs.baseUrl);
      if (!fRes.ok) return { closeWindow: ev.windowId, refreshWidgets: true, toast: "已登录，拉取作业失败：" + fRes.error };
      return { closeWindow: ev.windowId, refreshWidgets: true, toast: "登录成功，已同步 " + fRes.items.length + " 项作业" };
    }
    if (ev.action === "to_edit") {
      var items = loadItems();
      var content = "";
      for (var i = 0; i < items.length; i++) {
        if (items[i].subject === ev.payload) { content = items[i].content; break; }
      }
      return {
        closeWindow: "cw_detail",
        openWindow: { id: "cw_edit", title: "编辑作业", width: 430, height: 280, config: { subject: ev.payload, content: content } }
      };
    }
    if (ev.action === "save_hw") {
      var sRes = upsertHomework(inputs.subject, inputs.content, "");
      if (!sRes.ok) return { toast: sRes.error };
      var msg = sRes.synced ? "已保存并同步到云端" : "已保存到本地（未登录或云端同步失败）";
      return { closeWindow: ev.windowId, refreshWidgets: true, toast: msg };
    }
    return {};
  }
};
