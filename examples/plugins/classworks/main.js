// Classworks 作业 (com.lanmountain.classworks)
// One-stop homework board: embedded WebView login, direct token login,
// account/password auth, local completion toggles, and two-way KV sync
// (preserving attendance & any non-homework fields). Stores only x-app-token.

var DEFAULT_KV_BASE = "https://kv-service.houlang.cloud";
var DEFAULT_APP_ID = "d158067f53627d2b98babe8bffd2fd7d";
var DEFAULT_OAUTH_URL = "https://zerocat.dev/oauth";

var TOKEN_KEY = "cw_token";
var BASE_KEY = "cw_base_url";
var NS_KEY = "cw_namespace";
var APP_ID_KEY = "cw_app_id";
var ITEMS_KEY = "cw_items_v1";
var DONE_KEY = "cw_done_map_v1";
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

function loadDoneMap() {
  var raw = host.storage.get(DONE_KEY);
  if (!raw) return {};
  try {
    var obj = JSON.parse(raw);
    return obj && typeof obj === "object" ? obj : {};
  } catch (e) {
    return {};
  }
}

function saveDoneMap(map) {
  host.storage.set(DONE_KEY, JSON.stringify(map || {}));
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

function saveDirectToken(token, baseUrl) {
  var tk = String(token || "").trim();
  if (!tk) return { ok: false, error: "请粘贴有效的 x-app-token" };
  host.storage.set(TOKEN_KEY, tk);
  host.storage.set(BASE_KEY, normBase(baseUrl));
  return { ok: true };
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

function syncBoardToCloud(items, baseUrl) {
  var token = host.storage.get(TOKEN_KEY) || "";
  if (!token) return { synced: false, error: "尚未登录" };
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
  var hw = {};
  for (var i = 0; i < items.length; i++) {
    var it = items[i];
    if (!it.subject) continue;
    hw[it.subject] = { content: String(it.content || "") };
  }
  board.homework = hw;

  var pResp = host.httpRequest({
    method: "POST",
    url: url,
    headers: { "x-app-token": token, "Content-Type": "application/json" },
    body: JSON.stringify(board)
  });
  if (!pResp || pResp.error || pResp.status < 200 || pResp.status >= 300) {
    return { synced: false, error: (pResp && pResp.error) || ("HTTP " + (pResp ? pResp.status : 0)) };
  }
  return { synced: true };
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
  var sr = syncBoardToCloud(items, baseUrl);
  return { ok: true, synced: sr.synced, error: sr.error };
}

function removeHomework(subject, baseUrl) {
  var title = String(subject || "").trim();
  var items = loadItems();
  var kept = [];
  for (var i = 0; i < items.length; i++) {
    if (items[i].subject !== title) kept.push(items[i]);
  }
  saveItems(kept);
  var sr = syncBoardToCloud(kept, baseUrl);
  return { ok: true, synced: sr.synced, error: sr.error };
}

function renderBoard(ctx) {
  var cfg = ctx.config || {};
  var title = cfg.title || "班级作业";
  var accent = cfg.accent || "#2563eb";
  var items = loadItems();
  var doneMap = loadDoneMap();
  var hasToken = !!(host.storage.get(TOKEN_KEY));
  var ns = host.storage.get(NS_KEY) || "";
  var updated = host.storage.get(UPDATED_KEY) || "未同步";
  var dayKey = todayCompact(ctx.nowUnix);

  var bodyRows = [];
  if (!hasToken && items.length === 0) {
    bodyRows.push({
      type: "column",
      style: { grow: 1, align: "center", justify: "center", gap: 8 },
      children: [
        { type: "icon", icon: "graduation", style: { width: 22, color: "muted" } },
        { type: "text", text: "连接班级空间，或直接本地新建作业", style: { fontSize: 12, color: "muted" } },
        {
          type: "row",
          style: { gap: 6 },
          children: [
            { type: "button", icon: "login", text: "一键登录", action: "open_auth", style: { background: accent, color: "#ffffff" } },
            { type: "button", icon: "plus", text: "新建作业", action: "open_edit" }
          ]
        }
      ]
    });
  } else if (items.length === 0) {
    bodyRows.push({
      type: "column",
      style: { grow: 1, align: "center", justify: "center", gap: 6 },
      children: [
        { type: "text", text: "今日暂无作业记录", style: { fontSize: 12, color: "muted" } },
        { type: "button", icon: "plus", text: "新建作业", action: "open_edit", style: { background: accent, color: "#ffffff" } }
      ]
    });
  } else {
    for (var i = 0; i < items.length && i < 6; i++) {
      var it = items[i];
      var isDone = !!doneMap[dayKey + ":" + it.subject];
      bodyRows.push({
        type: "row",
        style: { align: "center", justify: "between", gap: 6 },
        children: [
          {
            type: "checkbox",
            text: it.subject + "  " + (it.content || "（无内容）"),
            checked: isDone,
            action: "toggle_done",
            payload: dayKey + ":" + it.subject
          },
          { type: "button", icon: "eye", text: "详情", action: "open_detail", payload: String(i) }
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
              { type: "icon", icon: "graduation", style: { width: 15, color: accent } },
              { type: "text", text: title, style: { fontSize: 13, fontWeight: "bold", color: "primary", singleLine: true } }
            ]
          },
          {
            type: "row",
            style: { align: "center", gap: 5 },
            children: [
              { type: "button", icon: "refresh", text: "刷新", action: "refresh" },
              { type: "button", icon: "login", text: "登录", action: "open_auth" }
            ]
          }
        ]
      },
      { type: "divider" },
      {
        type: "column",
        style: { gap: 5, grow: 1 },
        children: bodyRows
      },
      {
        type: "row",
        style: { align: "center", justify: "between" },
        children: [
          { type: "text", text: ns ? (ns + " · " + updated) : (hasToken ? ("已连接 · " + updated) : ("本地模式 · " + updated)), style: { fontSize: 10, color: "muted" } },
          { type: "button", icon: "plus", text: "新建作业", action: "open_edit" }
        ]
      }
    ]
  };
}

function renderAuthWindow(ctx) {
  var cfg = ctx.config || {};
  var inputs = ctx.inputs || {};
  var mode = cfg.mode || "webview"; // "webview" | "password" | "token"
  var ns = inputs.namespace !== undefined ? inputs.namespace : (host.storage.get(NS_KEY) || "");
  var appId = inputs.appId !== undefined ? inputs.appId : (host.storage.get(APP_ID_KEY) || DEFAULT_APP_ID);
  var baseUrl = inputs.baseUrl !== undefined ? inputs.baseUrl : (host.storage.get(BASE_KEY) || DEFAULT_KV_BASE);
  var oauthUrl = cfg.oauthUrl || DEFAULT_OAUTH_URL;
  var hasToken = !!(host.storage.get(TOKEN_KEY));
  var accent = "#2563eb";

  var tabBtn = function (id, lbl, ic) {
    return {
      type: "button",
      icon: ic,
      text: lbl,
      action: "auth_mode",
      payload: id,
      style: mode === id ? { background: accent, color: "#ffffff" } : {}
    };
  };

  var bodyContent;
  if (mode === "webview") {
    bodyContent = {
      type: "column",
      style: { gap: 8, grow: 1 },
      children: [
        { type: "text", text: "在下方网页完成登录后复制 Token 粘贴到输入框，一键完成连接。", style: { fontSize: 11, color: "muted" } },
        { type: "webview", action: "cw_oauth_web", url: oauthUrl, style: { grow: 1, radius: 8 } },
        {
          type: "row",
          style: { gap: 8, align: "center" },
          children: [
            { type: "column", style: { grow: 1 }, children: [{ type: "input", action: "token", text: inputs.token || "", placeholder: "登录后粘贴 x-app-token" }] },
            { type: "button", icon: "check", text: "保存并同步", action: "save_token", style: { background: accent, color: "#ffffff" } }
          ]
        }
      ]
    };
  } else if (mode === "token") {
    bodyContent = {
      type: "column",
      style: { gap: 8, grow: 1 },
      children: [
        { type: "text", text: "KV 服务地址", style: { fontSize: 11, fontWeight: "semibold", color: "secondary" } },
        { type: "input", action: "baseUrl", text: baseUrl, placeholder: DEFAULT_KV_BASE },
        { type: "text", text: "App Token (x-app-token)", style: { fontSize: 11, fontWeight: "semibold", color: "secondary" } },
        { type: "input", action: "token", text: inputs.token || "", placeholder: "粘贴你的 KV App Token" }
      ]
    };
  } else {
    bodyContent = {
      type: "column",
      style: { gap: 7, grow: 1 },
      children: [
        { type: "text", text: "仅保存登录换取的 Token，不会在本地存储明文密码。", style: { fontSize: 11, color: "muted" } },
        { type: "text", text: "命名空间 (Namespace)", style: { fontSize: 11, fontWeight: "semibold", color: "secondary" } },
        { type: "input", action: "namespace", text: ns, placeholder: "例如：class-2026-1" },
        { type: "text", text: "访问密码", style: { fontSize: 11, fontWeight: "semibold", color: "secondary" } },
        { type: "input", action: "password", text: inputs.password || "", placeholder: "输入班级密码" },
        { type: "text", text: "App ID", style: { fontSize: 11, fontWeight: "semibold", color: "secondary" } },
        { type: "input", action: "appId", text: appId, placeholder: DEFAULT_APP_ID },
        { type: "text", text: "KV 服务地址", style: { fontSize: 11, fontWeight: "semibold", color: "secondary" } },
        { type: "input", action: "baseUrl", text: baseUrl, placeholder: DEFAULT_KV_BASE }
      ]
    };
  }

  var rightBtns = [{ type: "button", icon: "close", text: "关闭", action: "close" }];
  if (mode === "password") {
    rightBtns.push({ type: "button", icon: "login", text: "登录并同步", action: "login", style: { background: accent, color: "#ffffff" } });
  } else if (mode === "token") {
    rightBtns.push({ type: "button", icon: "check", text: "保存并同步", action: "save_token", style: { background: accent, color: "#ffffff" } });
  }

  return {
    type: "column",
    style: { gap: 10, grow: 1, justify: "between" },
    children: [
      {
        type: "row",
        style: { gap: 6, align: "center", justify: "between" },
        children: [
          {
            type: "row",
            style: { gap: 6 },
            children: [
              tabBtn("webview", "网页登录", "globe"),
              tabBtn("password", "账号密码", "user"),
              tabBtn("token", "直接 Token", "key")
            ]
          },
          hasToken ? { type: "button", icon: "logout", text: "退出登录", action: "logout" } : { type: "spacer", style: { width: 1 } }
        ]
      },
      bodyContent,
      {
        type: "row",
        style: { gap: 8, justify: "end", align: "center" },
        children: rightBtns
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
          { type: "button", icon: "close", text: "取消", action: "close" },
          { type: "button", icon: "check", text: "保存并同步", action: "save_hw", style: { background: accent, color: "#ffffff" } }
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
        style: { gap: 8, justify: "between" },
        children: [
          { type: "button", icon: "trash", text: "删除", action: "delete_hw", payload: cfg.subject || "" },
          {
            type: "row",
            style: { gap: 8 },
            children: [
              { type: "button", icon: "edit", text: "编辑", action: "to_edit", payload: cfg.subject || "" },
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
    return renderBoard(ctx);
  },

  renderWindow: function (ctx) {
    if (ctx.windowId === "cw_auth") return renderAuthWindow(ctx);
    if (ctx.windowId === "cw_edit") return renderEditWindow(ctx);
    return renderDetailWindow(ctx);
  },

  onAction: function (ev) {
    var base = (ev.config && ev.config.kvBaseUrl) || DEFAULT_KV_BASE;
    var oauthUrl = (ev.config && ev.config.oauthUrl) || DEFAULT_OAUTH_URL;
    if (ev.action === "refresh") {
      var res = fetchHomework(base);
      if (res.ok) return { refreshWidgets: true, toast: "已同步 " + res.items.length + " 项作业" };
      return { toast: "同步失败（" + res.error + "）" };
    }
    if (ev.action === "toggle_done") {
      var dm = loadDoneMap();
      dm[ev.payload] = !dm[ev.payload];
      saveDoneMap(dm);
      return { refreshWidgets: true };
    }
    if (ev.action === "open_auth") {
      return {
        openWindow: {
          id: "cw_auth",
          title: "Classworks 一键登录与同步",
          width: 680,
          height: 540,
          config: { mode: "webview", oauthUrl: oauthUrl }
        }
      };
    }
    if (ev.action === "open_edit") {
      return {
        openWindow: { id: "cw_edit", title: "新建作业", width: 440, height: 280 }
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
    if (ev.action === "auth_mode") {
      return { configPatch: { mode: ev.payload || "webview" } };
    }
    if (ev.action === "logout") {
      host.storage.remove(TOKEN_KEY);
      return { closeWindow: ev.windowId, refreshWidgets: true, toast: "已退出登录" };
    }
    if (ev.action === "save_token") {
      var tRes = saveDirectToken(inputs.token, inputs.baseUrl);
      if (!tRes.ok) return { toast: tRes.error };
      var fRes = fetchHomework(inputs.baseUrl);
      if (!fRes.ok) return { closeWindow: ev.windowId, refreshWidgets: true, toast: "已保存 Token，同步失败：" + fRes.error };
      return { closeWindow: ev.windowId, refreshWidgets: true, toast: "已连接，同步 " + fRes.items.length + " 项作业" };
    }
    if (ev.action === "login") {
      var aRes = authenticate(inputs.namespace, inputs.password, inputs.appId, inputs.baseUrl);
      if (!aRes.ok) return { toast: "登录失败：" + aRes.error };
      var fRes2 = fetchHomework(inputs.baseUrl);
      if (!fRes2.ok) return { closeWindow: ev.windowId, refreshWidgets: true, toast: "已登录，拉取作业失败：" + fRes2.error };
      return { closeWindow: ev.windowId, refreshWidgets: true, toast: "登录成功，已同步 " + fRes2.items.length + " 项作业" };
    }
    if (ev.action === "to_edit") {
      var items = loadItems();
      var content = "";
      for (var i = 0; i < items.length; i++) {
        if (items[i].subject === ev.payload) { content = items[i].content; break; }
      }
      return {
        closeWindow: "cw_detail",
        openWindow: { id: "cw_edit", title: "编辑作业", width: 440, height: 280, config: { subject: ev.payload, content: content } }
      };
    }
    if (ev.action === "delete_hw") {
      var dRes = removeHomework(ev.payload, "");
      var dMsg = dRes.synced ? "已删除并同步到云端" : "已在本地删除";
      return { closeWindow: ev.windowId, refreshWidgets: true, toast: dMsg };
    }
    if (ev.action === "save_hw" || ev.action === "content_submit") {
      var sRes = upsertHomework(inputs.subject, inputs.content, "");
      if (!sRes.ok) return { toast: sRes.error };
      var msg = sRes.synced ? "已保存并同步到云端" : "已保存到本地（未登录或云端同步失败）";
      return { closeWindow: ev.windowId, refreshWidgets: true, toast: msg };
    }
    return {};
  }
};
