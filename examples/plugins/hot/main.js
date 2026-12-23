// 全网热榜 (com.lanmountain.hot) v2.0.0
// Multi-platform hot-list aggregator supporting 13 live public Chinese & tech feeds,
// per-source offline caching, quick widget switching, full hub window, and detail viewer.

var DEFAULT_UA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36";
var CACHE_PREFIX = "hot_cache_v2_";
var UPDATED_PREFIX = "hot_updated_v2_";
var MAX_ITEMS = 20;

var SOURCES = [
  { id: "zhihu", name: "知乎热榜", short: "知乎", icon: "book", group: "general", accent: "#2563eb", home: "https://www.zhihu.com/hot" },
  { id: "weibo", name: "微博热搜", short: "微博", icon: "flame", group: "social", accent: "#e11d48", home: "https://s.weibo.com/top/summary" },
  { id: "bilibili", name: "B站热搜", short: "B站", icon: "play", group: "social", accent: "#ec4899", home: "https://www.bilibili.com/" },
  { id: "bilibili_popular", name: "B站热门", short: "B站视频", icon: "video", group: "social", accent: "#fb7185", home: "https://www.bilibili.com/v/popular/all" },
  { id: "douyin", name: "抖音热榜", short: "抖音", icon: "music", group: "social", accent: "#f43f5e", home: "https://www.douyin.com/hot" },
  { id: "baidu", name: "百度热搜", short: "百度", icon: "search", group: "general", accent: "#2563eb", home: "https://top.baidu.com/board?tab=realtime" },
  { id: "toutiao", name: "今日头条", short: "头条", icon: "news", group: "general", accent: "#dc2626", home: "https://www.toutiao.com/" },
  { id: "tieba", name: "贴吧热议", short: "贴吧", icon: "message", group: "social", accent: "#3b82f6", home: "https://tieba.baidu.com/hottopic/browse/topicList?res_type=1" },
  { id: "thepaper", name: "澎湃新闻", short: "澎湃", icon: "file", group: "general", accent: "#0284c7", home: "https://www.thepaper.cn/" },
  { id: "tencent", name: "腾讯热点", short: "腾讯", icon: "globe", group: "general", accent: "#0ea5e9", home: "https://news.qq.com/" },
  { id: "juejin", name: "掘金热榜", short: "掘金", icon: "code", group: "tech", accent: "#1e80ff", home: "https://juejin.cn/hot/articles" },
  { id: "sspai", name: "少数派", short: "少数派", icon: "zap", group: "tech", accent: "#d7191a", home: "https://sspai.com/" },
  { id: "v2ex", name: "V2EX 热门", short: "V2EX", icon: "hash", group: "tech", accent: "#64748b", home: "https://www.v2ex.com/?tab=hot" }
];

var QUICK_SOURCE_IDS = ["zhihu", "weibo", "bilibili", "douyin", "baidu"];
var HUB_ROW_1 = ["zhihu", "weibo", "bilibili", "bilibili_popular", "douyin", "baidu", "toutiao"];
var HUB_ROW_2 = ["tieba", "thepaper", "tencent", "juejin", "sspai", "v2ex"];

function findSource(id) {
  for (var i = 0; i < SOURCES.length; i++) {
    if (SOURCES[i].id === id) return SOURCES[i];
  }
  return SOURCES[0];
}

function resolveWidgetSource(widgetId, cfg) {
  if (widgetId === "zhihu_hot") return "zhihu";
  var src = cfg && cfg.source;
  if (src) return findSource(src).id;
  if (widgetId === "hot_ticker") return "weibo";
  return "zhihu";
}

function cacheKey(srcId) { return CACHE_PREFIX + srcId; }
function updatedKey(srcId) { return UPDATED_PREFIX + srcId; }

function loadCache(srcId) {
  var raw = host.storage.get(cacheKey(srcId));
  if (!raw) return [];
  try {
    var arr = JSON.parse(raw);
    return Array.isArray(arr) ? arr : [];
  } catch (e) {
    return [];
  }
}

function saveCache(srcId, items) {
  host.storage.set(cacheKey(srcId), JSON.stringify(items));
  var d = new Date(host.nowUnix() * 1000);
  var hh = d.getHours() < 10 ? "0" + d.getHours() : String(d.getHours());
  var mm = d.getMinutes() < 10 ? "0" + d.getMinutes() : String(d.getMinutes());
  host.storage.set(updatedKey(srcId), hh + ":" + mm);
}

function decodeEntities(str) {
  if (!str) return "";
  return String(str)
    .replace(/&amp;/g, "&")
    .replace(/&lt;/g, "<")
    .replace(/&gt;/g, ">")
    .replace(/&quot;/g, '"')
    .replace(/&#39;/g, "'")
    .replace(/&nbsp;/g, " ");
}

function clipText(str, maxLen) {
  var s = decodeEntities(str).replace(/\s+/g, " ").trim();
  if (maxLen > 0 && s.length > maxLen) {
    return s.substring(0, maxLen) + "…";
  }
  return s;
}

function formatHeat(val, unit) {
  if (val === undefined || val === null || val === "") return "";
  var num = Number(val);
  if (isNaN(num) || num <= 0) {
    return String(val);
  }
  var u = unit || "热度";
  if (num >= 100000000) {
    return (num / 100000000).toFixed(1) + " 亿" + u;
  }
  if (num >= 10000) {
    var w = num / 10000;
    return (w >= 100 ? Math.round(w) : w.toFixed(1)) + " 万" + u;
  }
  return Math.round(num) + " " + u;
}

function safeURL(u, fallback) {
  var s = decodeEntities(u || "").trim();
  if (s.indexOf("https://") === 0 || s.indexOf("http://") === 0) return s;
  return fallback;
}

function makeItem(rank, title, excerpt, heat, url, tag, fallbackURL) {
  var cleanTitle = clipText(title, 120);
  if (!cleanTitle) return null;
  return {
    rank: rank,
    title: cleanTitle,
    excerpt: clipText(excerpt || "", 260),
    heat: decodeEntities(heat || "").trim(),
    tag: clipText(tag || "", 12),
    url: safeURL(url, fallbackURL)
  };
}

function parseZhihu(body) {
  var doc = JSON.parse(body);
  var list = (doc && doc.data) || [];
  var out = [];
  for (var i = 0; i < list.length && out.length < MAX_ITEMS; i++) {
    var row = list[i] || {};
    var target = row.target || row;
    var title = (target.title_area && target.title_area.text) ||
      (target.titleArea && target.titleArea.text) ||
      target.title || "";
    var excerpt = (target.excerpt_area && target.excerpt_area.text) ||
      (target.excerptArea && target.excerptArea.text) ||
      target.excerpt || "";
    var heat = (target.metrics_area && target.metrics_area.text) ||
      (target.metricsArea && target.metricsArea.text) ||
      row.detail_text || "";
    var url = (target.link && target.link.url) || target.url || "";
    if (url.indexOf("api.zhihu.com/questions/") >= 0) {
      var parts = url.split("/questions/");
      if (parts.length > 1) {
        url = "https://www.zhihu.com/question/" + parts[1].split("?")[0];
      }
    }
    var tag = (target.text_tag_area && target.text_tag_area.text) || "";
    var it = makeItem(out.length + 1, title, excerpt, heat, url, tag, "https://www.zhihu.com/hot");
    if (it) out.push(it);
  }
  return out;
}

function parseWeibo(body) {
  var doc = JSON.parse(body);
  var list = (doc && doc.data && doc.data.realtime) || [];
  var out = [];
  for (var i = 0; i < list.length && out.length < MAX_ITEMS; i++) {
    var row = list[i] || {};
    if (row.is_ad || row.ad_channel) continue;
    var word = row.word || row.note || "";
    var scheme = row.word_scheme || ("#" + word + "#");
    var url = "https://s.weibo.com/weibo?q=" + encodeURIComponent(scheme);
    var it = makeItem(out.length + 1, word, "", formatHeat(row.num, "热度"), url, row.label_name || row.icon_desc || "", "https://s.weibo.com/top/summary");
    if (it) out.push(it);
  }
  return out;
}

function parseBilibili(body) {
  var doc = JSON.parse(body);
  var list = (doc && doc.data && doc.data.trending && doc.data.trending.list) || [];
  var out = [];
  for (var i = 0; i < list.length && out.length < MAX_ITEMS; i++) {
    var row = list[i] || {};
    var kw = row.keyword || row.show_name || "";
    var url = "https://search.bilibili.com/all?keyword=" + encodeURIComponent(kw);
    var it = makeItem(out.length + 1, row.show_name || kw, "", formatHeat(row.heat_score, "热度"), url, "", "https://www.bilibili.com/");
    if (it) out.push(it);
  }
  return out;
}

function parseBilibiliPopular(body) {
  var doc = JSON.parse(body);
  var list = (doc && doc.data && doc.data.list) || [];
  var out = [];
  for (var i = 0; i < list.length && out.length < MAX_ITEMS; i++) {
    var row = list[i] || {};
    var owner = (row.owner && row.owner.name) ? ("UP 主：" + row.owner.name) : "";
    var excerpt = row.desc ? (owner ? (owner + " · " + row.desc) : row.desc) : owner;
    var view = row.stat && row.stat.view;
    var url = row.short_link_v2 || (row.bvid ? ("https://www.bilibili.com/video/" + row.bvid) : "");
    var it = makeItem(out.length + 1, row.title, excerpt, formatHeat(view, "播放"), url, row.tname || "", "https://www.bilibili.com/v/popular/all");
    if (it) out.push(it);
  }
  return out;
}

function parseDouyin(body) {
  var doc = JSON.parse(body);
  var list = (doc && doc.word_list) || [];
  var out = [];
  for (var i = 0; i < list.length && out.length < MAX_ITEMS; i++) {
    var row = list[i] || {};
    var word = row.word || "";
    var url = "https://www.douyin.com/search/" + encodeURIComponent(word);
    var it = makeItem(out.length + 1, word, "", formatHeat(row.hot_value, "热度"), url, "", "https://www.douyin.com/hot");
    if (it) out.push(it);
  }
  return out;
}

function parseBaidu(body) {
  var doc = JSON.parse(body);
  var cards = (doc && doc.data && doc.data.cards) || [];
  var list = [];
  if (cards.length > 0 && cards[0] && Array.isArray(cards[0].content)) {
    var first = cards[0].content[0];
    if (first && Array.isArray(first.content)) {
      list = first.content;
    } else {
      list = cards[0].content;
    }
  }
  var out = [];
  for (var i = 0; i < list.length && out.length < MAX_ITEMS; i++) {
    var row = list[i] || {};
    var word = row.word || row.query || "";
    var heat = row.isTop ? "置顶" : formatHeat(row.hotScore, "热度");
    var tag = row.isTop ? "置顶" : (row.hotTag === "3" ? "热" : (row.hotTag === "1" ? "新" : ""));
    var url = row.url || ("https://www.baidu.com/s?wd=" + encodeURIComponent(word));
    var it = makeItem(out.length + 1, word, row.desc || "", heat, url, tag, "https://top.baidu.com/board?tab=realtime");
    if (it) out.push(it);
  }
  return out;
}

function parseToutiao(body) {
  var doc = JSON.parse(body);
  var list = (doc && doc.data) || [];
  var out = [];
  for (var i = 0; i < list.length && out.length < MAX_ITEMS; i++) {
    var row = list[i] || {};
    var it = makeItem(out.length + 1, row.Title, row.LabelDesc || "", formatHeat(row.HotValue, "热度"), row.Url, row.LabelDesc || "", "https://www.toutiao.com/");
    if (it) out.push(it);
  }
  return out;
}

function parseTieba(body) {
  var doc = JSON.parse(body);
  var list = (doc && doc.data && doc.data.bang_topic && doc.data.bang_topic.topic_list) || [];
  var out = [];
  for (var i = 0; i < list.length && out.length < MAX_ITEMS; i++) {
    var row = list[i] || {};
    var it = makeItem(out.length + 1, row.topic_name, row.topic_desc || "", formatHeat(row.discuss_num, "讨论"), row.topic_url, "", "https://tieba.baidu.com/hottopic/browse/topicList?res_type=1");
    if (it) out.push(it);
  }
  return out;
}

function parseThePaper(body) {
  var doc = JSON.parse(body);
  var list = (doc && doc.data && doc.data.hotNews) || [];
  var out = [];
  for (var i = 0; i < list.length && out.length < MAX_ITEMS; i++) {
    var row = list[i] || {};
    var url = row.contId ? ("https://www.thepaper.cn/newsDetail_forward_" + row.contId) : "https://www.thepaper.cn/";
    var excerpt = row.nodeName ? ("栏目：" + row.nodeName) : "";
    var it = makeItem(out.length + 1, row.name, excerpt, formatHeat(row.praiseTimes, "赞"), url, row.nodeName || "", "https://www.thepaper.cn/");
    if (it) out.push(it);
  }
  return out;
}

function parseTencent(body) {
  var doc = JSON.parse(body);
  var idlist = (doc && doc.idlist) || [];
  var list = (idlist.length > 0 && idlist[0] && idlist[0].newslist) || [];
  var out = [];
  for (var i = 0; i < list.length && out.length < MAX_ITEMS; i++) {
    var row = list[i] || {};
    if (!row.url || !row.title) continue;
    var score = row.hotEvent && row.hotEvent.hotScore;
    var it = makeItem(out.length + 1, row.title, row.abstract || "", formatHeat(score, "热度"), row.url, "", "https://news.qq.com/");
    if (it) out.push(it);
  }
  return out;
}

function parseJuejin(body) {
  var doc = JSON.parse(body);
  var list = (doc && doc.data) || [];
  var out = [];
  for (var i = 0; i < list.length && out.length < MAX_ITEMS; i++) {
    var row = list[i] || {};
    var c = row.content || {};
    var cc = row.content_counter || {};
    var author = (row.author && row.author.name) ? ("作者：" + row.author.name) : "";
    var heat = cc.view ? formatHeat(cc.view, "阅读") : formatHeat(cc.hot_rank, "热度");
    var url = c.content_id ? ("https://juejin.cn/post/" + c.content_id) : "https://juejin.cn/";
    var it = makeItem(out.length + 1, c.title, author, heat, url, "", "https://juejin.cn/hot/articles");
    if (it) out.push(it);
  }
  return out;
}

function parseSSPAI(body) {
  var doc = JSON.parse(body);
  var list = (doc && doc.data) || [];
  var out = [];
  for (var i = 0; i < list.length && out.length < MAX_ITEMS; i++) {
    var row = list[i] || {};
    var url = row.id ? ("https://sspai.com/post/" + row.id) : "https://sspai.com/";
    var it = makeItem(out.length + 1, row.title, row.summary || "", formatHeat(row.like_count, "赞"), url, "", "https://sspai.com/");
    if (it) out.push(it);
  }
  return out;
}

function parseV2EX(body) {
  var list = JSON.parse(body);
  if (!Array.isArray(list)) return [];
  var out = [];
  for (var i = 0; i < list.length && out.length < MAX_ITEMS; i++) {
    var row = list[i] || {};
    var nodeTitle = (row.node && row.node.title) || "";
    var it = makeItem(out.length + 1, row.title, row.content || "", formatHeat(row.replies, "回复"), row.url, nodeTitle, "https://www.v2ex.com/?tab=hot");
    if (it) out.push(it);
  }
  return out;
}

function parseBySource(srcId, body) {
  switch (srcId) {
    case "zhihu": return parseZhihu(body);
    case "weibo": return parseWeibo(body);
    case "bilibili": return parseBilibili(body);
    case "bilibili_popular": return parseBilibiliPopular(body);
    case "douyin": return parseDouyin(body);
    case "baidu": return parseBaidu(body);
    case "toutiao": return parseToutiao(body);
    case "tieba": return parseTieba(body);
    case "thepaper": return parseThePaper(body);
    case "tencent": return parseTencent(body);
    case "juejin": return parseJuejin(body);
    case "sspai": return parseSSPAI(body);
    case "v2ex": return parseV2EX(body);
    default: return [];
  }
}

function sourceEndpoints(srcId) {
  var base = {
    "Accept": "application/json, text/plain, */*",
    "Accept-Language": "zh-CN,zh;q=0.9,en;q=0.8",
    "User-Agent": DEFAULT_UA
  };
  switch (srcId) {
    case "zhihu":
      return [
        {
          url: "https://www.zhihu.com/api/v3/feed/topstory/hot-list-web?limit=30&desktop=true",
          headers: { "Accept": base.Accept, "Accept-Language": base["Accept-Language"], "User-Agent": DEFAULT_UA, "Referer": "https://www.zhihu.com/hot" }
        },
        {
          url: "https://api.zhihu.com/topstory/hot-list?limit=30",
          headers: { "Accept": base.Accept, "User-Agent": DEFAULT_UA }
        }
      ];
    case "weibo":
      return [{
        url: "https://weibo.com/ajax/side/hotSearch",
        headers: { "Accept": base.Accept, "Accept-Language": base["Accept-Language"], "User-Agent": DEFAULT_UA, "Referer": "https://weibo.com/", "X-Requested-With": "XMLHttpRequest" }
      }];
    case "bilibili":
      return [{
        url: "https://api.bilibili.com/x/web-interface/wbi/search/square?limit=20",
        headers: { "Accept": base.Accept, "User-Agent": DEFAULT_UA, "Referer": "https://www.bilibili.com/" }
      }];
    case "bilibili_popular":
      return [{
        url: "https://api.bilibili.com/x/web-interface/popular?ps=20&pn=1",
        headers: { "Accept": base.Accept, "User-Agent": DEFAULT_UA, "Referer": "https://www.bilibili.com/" }
      }];
    case "douyin":
      return [{
        url: "https://www.iesdouyin.com/web/api/v2/hotsearch/billboard/word/",
        headers: { "Accept": base.Accept, "User-Agent": DEFAULT_UA, "Referer": "https://www.douyin.com/" }
      }];
    case "baidu":
      return [{ url: "https://top.baidu.com/api/board?platform=wise&tab=realtime", headers: base }];
    case "toutiao":
      return [{
        url: "https://www.toutiao.com/hot-event/hot-board/?origin=toutiao_pc",
        headers: { "Accept": base.Accept, "User-Agent": DEFAULT_UA, "Referer": "https://www.toutiao.com/" }
      }];
    case "tieba":
      return [{ url: "https://tieba.baidu.com/hottopic/browse/topicList", headers: base }];
    case "thepaper":
      return [{
        url: "https://cache.thepaper.cn/contentapi/wwwIndex/rightSidebar",
        headers: { "Accept": base.Accept, "User-Agent": DEFAULT_UA, "Referer": "https://www.thepaper.cn/" }
      }];
    case "tencent":
      return [{
        url: "https://r.inews.qq.com/gw/event/hot_ranking_list?page_size=20",
        headers: { "Accept": base.Accept, "User-Agent": DEFAULT_UA, "Referer": "https://news.qq.com/" }
      }];
    case "juejin":
      return [{
        url: "https://api.juejin.cn/content_api/v1/content/article_rank?category_id=1&type=hot",
        headers: { "Accept": base.Accept, "User-Agent": DEFAULT_UA, "Referer": "https://juejin.cn/" }
      }];
    case "sspai":
      return [{
        url: "https://sspai.com/api/v1/article/tag/page/get?limit=20&offset=0&tag=%E7%83%AD%E9%97%A8%E6%96%87%E7%AB%A0&released=false",
        headers: { "Accept": base.Accept, "User-Agent": DEFAULT_UA, "Referer": "https://sspai.com/" }
      }];
    case "v2ex":
      return [{ url: "https://www.v2ex.com/api/topics/hot.json", headers: base }];
    default:
      return [];
  }
}

function fetchSource(srcId) {
  var eps = sourceEndpoints(srcId);
  var lastErr = "unsupported source";
  for (var i = 0; i < eps.length; i++) {
    var resp = host.httpGet(eps[i].url, eps[i].headers);
    if (!resp || resp.error || resp.status !== 200 || !resp.body) {
      lastErr = (resp && resp.error) ? resp.error : ("HTTP " + (resp ? resp.status : 0));
      continue;
    }
    try {
      var items = parseBySource(srcId, resp.body);
      if (items.length > 0) {
        saveCache(srcId, items);
        return { ok: true, items: items };
      }
      lastErr = "empty list";
    } catch (e) {
      lastErr = String(e);
    }
  }
  return { ok: false, error: lastErr, items: loadCache(srcId) };
}

function clampCount(cfg, fallback, minV, maxV) {
  var n = parseInt((cfg && cfg.count) || String(fallback), 10);
  if (isNaN(n)) n = fallback;
  if (n < minV) n = minV;
  if (n > maxV) n = maxV;
  return n;
}

function buildPill(src, active, action, shortLabel) {
  var st = { fontSize: 10 };
  if (active) {
    st.background = src.accent;
    st.color = "#ffffff";
  } else {
    st.color = "secondary";
  }
  return {
    type: "button",
    icon: src.icon || "flame",
    text: shortLabel || src.short,
    action: action,
    payload: src.id,
    style: st
  };
}

function renderHotRow(it, accent, showHeat, srcId, idx) {
  var rankColor = it.rank <= 3 ? accent : "muted";
  var rightNodes = [];
  if (showHeat && it.heat) {
    rightNodes.push({ type: "text", text: it.heat, style: { fontSize: 10, color: "muted", singleLine: true } });
  }
  rightNodes.push({ type: "button", icon: "eye", text: "详情", action: "open_item", payload: srcId + ":" + String(idx) });
  return {
    type: "row",
    style: { align: "center", justify: "between", gap: 10 },
    children: [
      {
        type: "row",
        style: { align: "center", gap: 6, grow: 1 },
        children: [
          { type: "text", text: String(it.rank), style: { width: 18, fontSize: 12, fontWeight: "bold", color: rankColor } },
          { type: "text", text: it.title, style: { fontSize: 12, color: "primary", singleLine: true } }
        ]
      },
      {
        type: "row",
        style: { align: "center", gap: 8 },
        children: rightNodes
      }
    ]
  };
}

function renderBoardWidget(ctx) {
  var cfg = ctx.config || {};
  var isZhihuOnly = ctx.widgetId === "zhihu_hot";
  var srcId = resolveWidgetSource(ctx.widgetId, cfg);
  var src = findSource(srcId);
  var title = (cfg.title && String(cfg.title).trim()) || src.name;
  var accent = (cfg.accent && String(cfg.accent).trim()) || src.accent;
  var maxCount = clampCount(cfg, 6, 3, 10);
  var items = loadCache(srcId);
  var updated = host.storage.get(updatedKey(srcId)) || "未刷新";
  var showHeat = (ctx.width || 0) >= 360;

  var header = {
    type: "row",
    style: { align: "center", justify: "between", gap: 6 },
    children: [
      {
        type: "row",
        style: { align: "center", gap: 6 },
        children: [
          { type: "icon", icon: src.icon || "flame", style: { width: 15, color: accent } },
          { type: "text", text: title, style: { fontSize: 14, fontWeight: "bold", color: "primary", singleLine: true } }
        ]
      },
      {
        type: "row",
        style: { align: "center", gap: 6 },
        children: [
          { type: "text", text: updated, style: { fontSize: 10, color: "muted" } },
          { type: "button", icon: "refresh", text: "刷新", action: "refresh", payload: srcId }
        ]
      }
    ]
  };

  var children = [header];

  if (!isZhihuOnly) {
    var tabs = [];
    for (var t = 0; t < QUICK_SOURCE_IDS.length; t++) {
      var ts = findSource(QUICK_SOURCE_IDS[t]);
      tabs.push(buildPill(ts, ts.id === srcId, "switch_source", ts.short));
    }
    var moreActive = QUICK_SOURCE_IDS.indexOf(srcId) < 0;
    tabs.push({
      type: "button",
      icon: moreActive ? (src.icon || "grid") : "grid",
      text: moreActive ? src.short : "更多",
      action: "open_hub",
      payload: srcId,
      style: moreActive ? { fontSize: 10, background: accent, color: "#ffffff" } : { fontSize: 10, color: "secondary" }
    });
    children.push({
      type: "row",
      style: { align: "center", gap: 4 },
      children: tabs
    });
  }

  children.push({ type: "divider" });

  var bodyNodes = [];
  if (items.length === 0) {
    bodyNodes.push({
      type: "column",
      style: { grow: 1, align: "center", justify: "center", gap: 6 },
      children: [
        { type: "icon", icon: src.icon || "flame", style: { width: 22, color: accent } },
        { type: "text", text: "暂无「" + src.name + "」缓存", style: { fontSize: 12, color: "primary" } },
        { type: "text", text: "点击右上角「刷新」拉取实时榜单", style: { fontSize: 11, color: "muted" } }
      ]
    });
  } else {
    for (var i = 0; i < items.length && i < maxCount; i++) {
      bodyNodes.push(renderHotRow(items[i], accent, showHeat, srcId, i));
    }
  }
  children.push({
    type: "column",
    style: { gap: 9, grow: 1 },
    children: bodyNodes
  });

  children.push({
    type: "row",
    style: { align: "center", justify: "between" },
    children: [
      { type: "text", text: items.length > 0 ? (src.name + " · 已缓存 " + items.length + " 条") : ("共支持 " + SOURCES.length + " 个热榜源"), style: { fontSize: 10, color: "muted", singleLine: true } },
      {
        type: "row",
        style: { gap: 6 },
        children: [
          { type: "button", icon: "grid", text: "聚合中心", action: "open_hub", payload: srcId },
          { type: "button", icon: "external", text: "网页", action: "open_home", payload: srcId }
        ]
      }
    ]
  });

  return {
    type: "column",
    style: { padding: 13, gap: 8, grow: 1, justify: "between" },
    children: children
  };
}

function renderTickerWidget(ctx) {
  var cfg = ctx.config || {};
  var srcId = resolveWidgetSource(ctx.widgetId, cfg);
  var src = findSource(srcId);
  var accent = src.accent;
  var maxCount = clampCount(cfg, 3, 2, 4);
  var items = loadCache(srcId);
  var updated = host.storage.get(updatedKey(srcId)) || "未刷新";

  var bodyNodes = [];
  if (items.length === 0) {
    bodyNodes.push({
      type: "column",
      style: { grow: 1, align: "center", justify: "center", gap: 4 },
      children: [
        { type: "text", text: "点击「刷新」获取「" + src.name + "」速览", style: { fontSize: 11, color: "muted" } }
      ]
    });
  } else {
    for (var i = 0; i < items.length && i < maxCount; i++) {
      var it = items[i];
      var rankColor = it.rank <= 3 ? accent : "muted";
      bodyNodes.push({
        type: "row",
        style: { align: "center", justify: "between", gap: 6 },
        children: [
          {
            type: "row",
            style: { align: "center", gap: 6, grow: 1 },
            children: [
              { type: "text", text: String(it.rank), style: { width: 14, fontSize: 11, fontWeight: "bold", color: rankColor } },
              { type: "text", text: it.title, style: { fontSize: 12, color: "primary", singleLine: true } }
            ]
          },
          it.heat ? { type: "text", text: it.heat, style: { fontSize: 10, color: "muted", singleLine: true } } : { type: "spacer", style: { width: 1 } }
        ]
      });
    }
  }

  return {
    type: "column",
    style: { padding: 12, gap: 6, grow: 1, justify: "between" },
    children: [
      {
        type: "row",
        style: { align: "center", justify: "between", gap: 6 },
        children: [
          {
            type: "row",
            style: { align: "center", gap: 5 },
            children: [
              { type: "icon", icon: src.icon || "flame", style: { width: 14, color: accent } },
              { type: "text", text: src.name, style: { fontSize: 13, fontWeight: "bold", color: "primary" } }
            ]
          },
          {
            type: "row",
            style: { align: "center", gap: 5 },
            children: [
              { type: "text", text: updated, style: { fontSize: 10, color: "muted" } },
              { type: "button", icon: "swap", text: "切源", action: "cycle_source", payload: srcId },
              { type: "button", icon: "refresh", text: "刷新", action: "refresh", payload: srcId },
              { type: "button", icon: "grid", text: "更多", action: "open_hub", payload: srcId }
            ]
          }
        ]
      },
      { type: "divider" },
      {
        type: "column",
        style: { gap: 5, grow: 1 },
        children: bodyNodes
      }
    ]
  };
}

function renderHubWindow(ctx) {
  var cfg = ctx.config || {};
  var srcId = findSource(cfg.source || "zhihu").id;
  var src = findSource(srcId);
  var items = loadCache(srcId);
  var updated = host.storage.get(updatedKey(srcId)) || "未刷新";

  var row1 = [];
  for (var i = 0; i < HUB_ROW_1.length; i++) {
    var s1 = findSource(HUB_ROW_1[i]);
    row1.push(buildPill(s1, s1.id === srcId, "hub_switch", s1.name));
  }
  var row2 = [];
  for (var j = 0; j < HUB_ROW_2.length; j++) {
    var s2 = findSource(HUB_ROW_2[j]);
    row2.push(buildPill(s2, s2.id === srcId, "hub_switch", s2.name));
  }

  var listNodes = [];
  if (items.length === 0) {
    listNodes.push({
      type: "column",
      style: { grow: 1, align: "center", justify: "center", gap: 8 },
      children: [
        { type: "icon", icon: src.icon || "flame", style: { width: 26, color: src.accent } },
        { type: "text", text: "暂未缓存「" + src.name + "」数据", style: { fontSize: 13, fontWeight: "semibold", color: "primary" } },
        { type: "button", icon: "refresh", text: "立即拉取最新榜单", action: "hub_refresh", payload: srcId, style: { background: src.accent, color: "#ffffff" } }
      ]
    });
  } else {
    for (var k = 0; k < items.length && k < 12; k++) {
      var it = items[k];
      var rankColor = it.rank <= 3 ? src.accent : "muted";
      listNodes.push({
        type: "row",
        style: { align: "center", justify: "between", gap: 8 },
        children: [
          {
            type: "row",
            style: { align: "center", gap: 8, grow: 1 },
            children: [
              { type: "text", text: String(it.rank), style: { width: 20, fontSize: 12, fontWeight: "bold", color: rankColor } },
              {
                type: "column",
                style: { grow: 1, gap: 1 },
                children: [
                  { type: "text", text: it.title, style: { fontSize: 12, fontWeight: "medium", color: "primary", singleLine: true } },
                  it.excerpt ? { type: "text", text: it.excerpt, style: { fontSize: 10, color: "muted", singleLine: true } } : { type: "spacer", style: { height: 0 } }
                ]
              }
            ]
          },
          {
            type: "row",
            style: { align: "center", gap: 6 },
            children: [
              it.heat ? { type: "text", text: it.heat, style: { fontSize: 10, color: "muted", singleLine: true } } : { type: "spacer", style: { width: 1 } },
              { type: "button", icon: "eye", text: "详情", action: "hub_open_item", payload: srcId + ":" + String(k) },
              { type: "button", icon: "external", text: "打开", action: "open_url", payload: it.url }
            ]
          }
        ]
      });
    }
  }

  return {
    type: "column",
    style: { gap: 10, grow: 1, justify: "between" },
    children: [
      {
        type: "column",
        style: { gap: 6 },
        children: [
          { type: "row", style: { align: "center", gap: 6 }, children: row1 },
          { type: "row", style: { align: "center", gap: 6 }, children: row2 }
        ]
      },
      { type: "divider" },
      {
        type: "row",
        style: { align: "center", justify: "between" },
        children: [
          {
            type: "row",
            style: { align: "center", gap: 8 },
            children: [
              { type: "icon", icon: src.icon || "flame", style: { width: 16, color: src.accent } },
              { type: "text", text: src.name, style: { fontSize: 15, fontWeight: "bold", color: "primary" } },
              { type: "text", text: "更新于 " + updated, style: { fontSize: 11, color: "muted" } }
            ]
          },
          {
            type: "row",
            style: { align: "center", gap: 6 },
            children: [
              { type: "button", icon: "refresh", text: "刷新当前榜单", action: "hub_refresh", payload: srcId, style: { background: src.accent, color: "#ffffff" } },
              { type: "button", icon: "external", text: "打开官网", action: "open_url", payload: src.home }
            ]
          }
        ]
      },
      {
        type: "column",
        style: { gap: 6, grow: 1 },
        children: listNodes
      }
    ]
  };
}

function renderDetailWindow(ctx) {
  var cfg = ctx.config || {};
  var src = findSource(cfg.source || "zhihu");
  var accent = cfg.accent || src.accent;
  var title = cfg.title || "话题详情";
  var heat = cfg.heat || "";
  var tag = cfg.tag || "";
  var excerpt = cfg.excerpt || "点击下方按钮在浏览器中阅读完整内容。";
  var url = cfg.url || src.home;

  var meta = [];
  meta.push({ type: "icon", icon: src.icon || "flame", style: { width: 13, color: accent } });
  meta.push({ type: "text", text: src.name, style: { fontSize: 11, fontWeight: "semibold", color: accent } });
  if (tag) meta.push({ type: "text", text: "· " + tag, style: { fontSize: 11, color: "secondary" } });
  if (heat) meta.push({ type: "text", text: "· " + heat, style: { fontSize: 11, color: "muted" } });

  return {
    type: "column",
    style: { gap: 12, grow: 1, justify: "between" },
    children: [
      {
        type: "column",
        style: { gap: 8 },
        children: [
          { type: "row", style: { align: "center", gap: 6 }, children: meta },
          { type: "text", text: title, style: { fontSize: 16, fontWeight: "bold", color: "primary" } },
          { type: "divider" },
          { type: "text", text: excerpt, style: { fontSize: 13, color: "secondary" } }
        ]
      },
      {
        type: "row",
        style: { gap: 8, justify: "end" },
        children: [
          { type: "button", icon: "close", text: "关闭", action: "close" },
          { type: "button", icon: "external", text: "在浏览器打开", action: "open_url", payload: url, style: { background: accent, color: "#ffffff" } }
        ]
      }
    ]
  };
}

function openItemDetail(srcId, idx) {
  var items = loadCache(srcId);
  if (isNaN(idx) || idx < 0 || idx >= items.length) return {};
  var it = items[idx];
  var src = findSource(srcId);
  return {
    openWindow: {
      id: "hot_detail",
      title: src.short + " #" + it.rank,
      width: 500,
      height: 330,
      config: {
        source: srcId,
        accent: src.accent,
        title: it.title,
        heat: it.heat,
        tag: it.tag || "",
        excerpt: it.excerpt,
        url: it.url
      }
    }
  };
}

function parseItemPayload(payload, fallbackSrcId) {
  var raw = String(payload || "");
  if (raw.indexOf(":") >= 0) {
    var parts = raw.split(":");
    return { srcId: findSource(parts[0]).id, idx: parseInt(parts[1] || "0", 10) };
  }
  return { srcId: findSource(fallbackSrcId).id, idx: parseInt(raw || "0", 10) };
}

function nextSourceID(curId) {
  for (var i = 0; i < SOURCES.length; i++) {
    if (SOURCES[i].id === curId) {
      return SOURCES[(i + 1) % SOURCES.length].id;
    }
  }
  return SOURCES[0].id;
}

module.exports = {
  render: function (ctx) {
    if (ctx.widgetId === "hot_ticker") return renderTickerWidget(ctx);
    return renderBoardWidget(ctx);
  },

  renderWindow: function (ctx) {
    if (ctx.windowId === "hot_hub") return renderHubWindow(ctx);
    return renderDetailWindow(ctx);
  },

  onAction: function (ev) {
    var curSrc = resolveWidgetSource(ev.widgetId, ev.config || {});
    if (ev.action === "refresh") {
      var targetSrc = ev.payload ? findSource(ev.payload).id : curSrc;
      var src = findSource(targetSrc);
      var res = fetchSource(targetSrc);
      if (res.ok) {
        return { refreshWidgets: true, toast: "已更新「" + src.name + "」" + res.items.length + " 条" };
      }
      return { toast: "拉取「" + src.name + "」失败（" + res.error + "）" };
    }
    if (ev.action === "switch_source") {
      var next = findSource(ev.payload).id;
      var patch = { source: next };
      var cached = loadCache(next);
      if (cached.length === 0) {
        var f = fetchSource(next);
        if (f.ok) {
          return { configPatch: patch, refreshWidgets: true, toast: "已切换至「" + findSource(next).name + "」" };
        }
        return { configPatch: patch, toast: "已切换至「" + findSource(next).name + "」，刷新失败（" + f.error + "）" };
      }
      return { configPatch: patch };
    }
    if (ev.action === "cycle_source") {
      var cyc = nextSourceID(ev.payload || curSrc);
      var cItems = loadCache(cyc);
      if (cItems.length === 0) {
        var cf = fetchSource(cyc);
        if (cf.ok) {
          return { configPatch: { source: cyc }, refreshWidgets: true, toast: "已切换至「" + findSource(cyc).name + "」" };
        }
      }
      return { configPatch: { source: cyc } };
    }
    if (ev.action === "open_hub") {
      var hubSrc = ev.payload ? findSource(ev.payload).id : curSrc;
      return {
        openWindow: {
          id: "hot_hub",
          title: "全网热榜中心",
          width: 780,
          height: 580,
          config: { source: hubSrc }
        }
      };
    }
    if (ev.action === "open_home") {
      var hs = findSource(ev.payload || curSrc);
      host.openURL(hs.home);
      return {};
    }
    if (ev.action === "open_item") {
      var ref = parseItemPayload(ev.payload, curSrc);
      return openItemDetail(ref.srcId, ref.idx);
    }
    return {};
  },

  onWindowAction: function (ev) {
    var cfg = ev.config || {};
    var curSrc = findSource(cfg.source || "zhihu").id;
    if (ev.action === "hub_switch") {
      var next = findSource(ev.payload).id;
      var cached = loadCache(next);
      if (cached.length === 0) {
        var f = fetchSource(next);
        if (f.ok) {
          return { configPatch: { source: next }, refreshWidgets: true, toast: "已加载「" + findSource(next).name + "」" + f.items.length + " 条" };
        }
        return { configPatch: { source: next }, toast: "拉取「" + findSource(next).name + "」失败（" + f.error + "）" };
      }
      return { configPatch: { source: next } };
    }
    if (ev.action === "hub_refresh") {
      var target = ev.payload ? findSource(ev.payload).id : curSrc;
      var r = fetchSource(target);
      var s = findSource(target);
      if (r.ok) {
        return { configPatch: { source: target }, refreshWidgets: true, toast: "已更新「" + s.name + "」" + r.items.length + " 条" };
      }
      return { toast: "拉取「" + s.name + "」失败（" + r.error + "）" };
    }
    if (ev.action === "hub_open_item") {
      var ref = parseItemPayload(ev.payload, curSrc);
      return openItemDetail(ref.srcId, ref.idx);
    }
    if (ev.action === "open_url") {
      host.openURL(ev.payload || findSource(curSrc).home);
      return {};
    }
    if (ev.action === "close") {
      return { closeWindow: ev.windowId || "hot_detail" };
    }
    return {};
  }
};
