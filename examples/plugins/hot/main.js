// 知乎热榜 (com.lanmountain.hot)
// Fetches Zhihu hot topics via host.httpGet, caches locally in host.storage,
// and opens a clean standalone detail window on item click.

var CACHE_KEY = "hot_cache_v1";
var UPDATED_KEY = "hot_updated_at";
var ZHIHU_API = "https://www.zhihu.com/api/v3/feed/topstory/hot-list-web";
var ZHIHU_PAGE = "https://www.zhihu.com/hot";

function loadCache() {
  var raw = host.storage.get(CACHE_KEY);
  if (!raw) return [];
  try {
    var arr = JSON.parse(raw);
    return Array.isArray(arr) ? arr : [];
  } catch (e) {
    return [];
  }
}

function saveCache(items) {
  host.storage.set(CACHE_KEY, JSON.stringify(items));
  var d = new Date(host.nowUnix() * 1000);
  var hh = d.getHours() < 10 ? "0" + d.getHours() : String(d.getHours());
  var mm = d.getMinutes() < 10 ? "0" + d.getMinutes() : String(d.getMinutes());
  host.storage.set(UPDATED_KEY, hh + ":" + mm);
}

function parseHotJSON(body) {
  var doc = JSON.parse(body);
  var list = (doc && doc.data) || [];
  var out = [];
  for (var i = 0; i < list.length && out.length < 15; i++) {
    var row = list[i];
    var target = row && row.target;
    if (!target || !target.title) continue;
    var url = target.url || ZHIHU_PAGE;
    if (url.indexOf("api.zhihu.com/questions/") >= 0) {
      var parts = url.split("/questions/");
      if (parts.length > 1) {
        url = "https://www.zhihu.com/question/" + parts[1].split("?")[0];
      }
    }
    out.push({
      rank: out.length + 1,
      title: String(target.title),
      excerpt: String(target.excerpt || ""),
      heat: String(row.detail_text || ""),
      url: url
    });
  }
  return out;
}

function fetchHotList() {
  var resp = host.httpGet(ZHIHU_API, {
    "Accept": "application/json, text/plain, */*",
    "Accept-Language": "zh-CN,zh;q=0.9,en;q=0.8",
    "Referer": ZHIHU_PAGE,
    "User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"
  });
  if (!resp || resp.error || resp.status !== 200 || !resp.body) {
    var reason = (resp && resp.error) ? resp.error : ("HTTP " + (resp ? resp.status : 0));
    return { ok: false, error: reason, items: loadCache() };
  }
  try {
    var items = parseHotJSON(resp.body);
    if (items.length > 0) {
      saveCache(items);
      return { ok: true, items: items };
    }
  } catch (e) {
    return { ok: false, error: String(e), items: loadCache() };
  }
  return { ok: false, error: "empty list", items: loadCache() };
}

function clampCount(cfg) {
  var n = parseInt((cfg && cfg.count) || "6", 10);
  if (isNaN(n)) n = 6;
  if (n < 3) n = 3;
  if (n > 8) n = 8;
  return n;
}

function renderList(ctx) {
  var cfg = ctx.config || {};
  var title = cfg.title || "知乎热榜";
  var accent = cfg.accent || "#2563eb";
  var maxCount = clampCount(cfg);
  var items = loadCache();
  var updated = host.storage.get(UPDATED_KEY) || "未刷新";

  var bodyNodes = [];
  if (items.length === 0) {
    bodyNodes.push({
      type: "column",
      style: { grow: 1, align: "center", justify: "center", gap: 6 },
      children: [
        { type: "icon", icon: "sparkles", style: { width: 20, color: "muted" } },
        { type: "text", text: "点击右上角「刷新」拉取最新热榜", style: { fontSize: 12, color: "muted" } }
      ]
    });
  } else {
    for (var i = 0; i < items.length && i < maxCount; i++) {
      var it = items[i];
      var rankColor = it.rank <= 3 ? accent : "muted";
      bodyNodes.push({
        type: "row",
        style: { align: "center", justify: "between", gap: 8 },
        children: [
          {
            type: "row",
            style: { align: "center", gap: 6, grow: 1 },
            children: [
              { type: "text", text: String(it.rank), style: { width: 16, fontSize: 12, fontWeight: "bold", color: rankColor } },
              { type: "text", text: it.title, style: { fontSize: 12, color: "primary", singleLine: true } }
            ]
          },
          { type: "button", text: "详情", action: "open_item", payload: String(i) }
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
              { type: "icon", icon: "sparkles", style: { width: 14, color: accent } },
              { type: "text", text: title, style: { fontSize: 14, fontWeight: "bold", color: "primary", singleLine: true } }
            ]
          },
          {
            type: "row",
            style: { align: "center", gap: 6 },
            children: [
              { type: "text", text: updated, style: { fontSize: 10, color: "muted" } },
              { type: "button", text: "刷新", action: "refresh" }
            ]
          }
        ]
      },
      { type: "divider" },
      {
        type: "column",
        style: { gap: 6, grow: 1 },
        children: bodyNodes
      },
      {
        type: "row",
        style: { align: "center", justify: "between" },
        children: [
          { type: "text", text: items.length > 0 ? ("共缓存 " + items.length + " 条") : "支持离线缓存", style: { fontSize: 10, color: "muted" } },
          { type: "button", text: "打开热榜网页", action: "open_home" }
        ]
      }
    ]
  };
}

function renderDetailWindow(ctx) {
  var cfg = ctx.config || {};
  var accent = "#2563eb";
  var title = cfg.title || "话题详情";
  var heat = cfg.heat || "";
  var excerpt = cfg.excerpt || "点击下方按钮在浏览器中阅读完整讨论。";
  var url = cfg.url || ZHIHU_PAGE;

  return {
    type: "column",
    style: { gap: 12, grow: 1, justify: "between" },
    children: [
      {
        type: "column",
        style: { gap: 8 },
        children: [
          { type: "text", text: title, style: { fontSize: 16, fontWeight: "bold", color: "primary" } },
          heat ? { type: "text", text: heat, style: { fontSize: 12, fontWeight: "semibold", color: accent } } : { type: "spacer", style: { height: 2 } },
          { type: "divider" },
          { type: "text", text: excerpt, style: { fontSize: 13, color: "secondary" } }
        ]
      },
      {
        type: "row",
        style: { gap: 8, justify: "end" },
        children: [
          { type: "button", text: "关闭", action: "close" },
          { type: "button", text: "在浏览器打开", action: "open_url", payload: url, style: { background: accent, color: "#ffffff" } }
        ]
      }
    ]
  };
}

module.exports = {
  render: function (ctx) {
    return renderList(ctx);
  },

  renderWindow: function (ctx) {
    return renderDetailWindow(ctx);
  },

  onAction: function (ev) {
    if (ev.action === "refresh") {
      var res = fetchHotList();
      if (res.ok) {
        return { refreshWidgets: true, toast: "已更新 " + res.items.length + " 条热榜" };
      }
      return { toast: "拉取热榜失败（" + res.error + "）" };
    }
    if (ev.action === "open_home") {
      host.openURL(ZHIHU_PAGE);
      return {};
    }
    if (ev.action === "open_item") {
      var items = loadCache();
      var idx = parseInt(ev.payload || "0", 10);
      if (isNaN(idx) || idx < 0 || idx >= items.length) {
        return {};
      }
      var it = items[idx];
      return {
        openWindow: {
          id: "hot_detail",
          title: "热榜 #" + it.rank,
          width: 480,
          height: 300,
          config: {
            title: it.title,
            heat: it.heat,
            excerpt: it.excerpt,
            url: it.url
          }
        }
      };
    }
    return {};
  },

  onWindowAction: function (ev) {
    if (ev.action === "open_url") {
      host.openURL(ev.payload || ZHIHU_PAGE);
      return {};
    }
    if (ev.action === "close") {
      return { closeWindow: ev.windowId || "hot_detail" };
    }
    return {};
  }
};
