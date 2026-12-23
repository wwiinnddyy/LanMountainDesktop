// 每日词典 (com.lanmountain.word)
// Daily English vocabulary card + live FreeDictionary online lookup window.

var LAST_KEY = "word_last_v1";
var HIST_KEY = "word_history_v1";
var IDX_KEY = "word_daily_idx";

var BUILTIN_WORDS = [
  { word: "serendipity", phonetic: "/ˌsɛrənˈdɪpɪti/", pos: "noun", def: "The occurrence of finding valuable or agreeable things by chance." },
  { word: "ephemeral", phonetic: "/ɪˈfɛmərəl/", pos: "adj.", def: "Lasting for a very short time; fleeting." },
  { word: "lucid", phonetic: "/ˈluːsɪd/", pos: "adj.", def: "Expressed clearly; easy to understand." },
  { word: "resilient", phonetic: "/rɪˈzɪliənt/", pos: "adj.", def: "Able to withstand or recover quickly from difficult conditions." },
  { word: "tranquil", phonetic: "/ˈtræŋkwɪl/", pos: "adj.", def: "Free from disturbance; calm and peaceful." },
  { word: "curate", phonetic: "/kjʊəˈreɪt/", pos: "verb", def: "Select, organize, and look after items in a thoughtful collection." },
  { word: "momentum", phonetic: "/məˈmɛntəm/", pos: "noun", def: "The impetus gained by steady progress and motion." }
];

function dailyIndex() {
  var saved = host.storage.get(IDX_KEY);
  if (saved !== null && saved !== undefined && saved !== "") {
    var n = parseInt(saved, 10);
    if (!isNaN(n) && n >= 0) return n % BUILTIN_WORDS.length;
  }
  var day = Math.floor(host.nowUnix() / 86400);
  return Math.abs(day) % BUILTIN_WORDS.length;
}

function currentWord() {
  var raw = host.storage.get(LAST_KEY);
  if (raw) {
    try {
      var obj = JSON.parse(raw);
      if (obj && obj.word && obj.def) return obj;
    } catch (e) {}
  }
  return BUILTIN_WORDS[dailyIndex()];
}

function loadHistory() {
  var raw = host.storage.get(HIST_KEY);
  if (!raw) return [];
  try {
    var arr = JSON.parse(raw);
    return Array.isArray(arr) ? arr : [];
  } catch (e) {
    return [];
  }
}

function saveWord(entry) {
  host.storage.set(LAST_KEY, JSON.stringify(entry));
  var hist = loadHistory();
  var next = [entry.word];
  for (var i = 0; i < hist.length && next.length < 6; i++) {
    if (String(hist[i]).toLowerCase() !== String(entry.word).toLowerCase()) {
      next.push(hist[i]);
    }
  }
  host.storage.set(HIST_KEY, JSON.stringify(next));
}

function lookupOnline(word) {
  var clean = String(word || "").trim().toLowerCase();
  if (!clean) return { ok: false, error: "请输入英文单词" };
  var url = "https://api.dictionaryapi.dev/api/v2/entries/en/" + encodeURIComponent(clean);
  var resp = host.httpGet(url, { "Accept": "application/json" });
  if (!resp || resp.error || resp.status !== 200 || !resp.body) {
    var code = resp ? resp.status : 0;
    if (code === 404) return { ok: false, error: "未找到词条：" + clean };
    return { ok: false, error: (resp && resp.error) ? resp.error : ("HTTP " + code) };
  }
  try {
    var arr = JSON.parse(resp.body);
    if (!Array.isArray(arr) || arr.length === 0) return { ok: false, error: "未找到释义" };
    var e = arr[0];
    var phonetic = e.phonetic || "";
    if (!phonetic && Array.isArray(e.phonetics)) {
      for (var i = 0; i < e.phonetics.length; i++) {
        if (e.phonetics[i] && e.phonetics[i].text) {
          phonetic = e.phonetics[i].text;
          break;
        }
      }
    }
    var pos = "";
    var def = "";
    if (Array.isArray(e.meanings) && e.meanings.length > 0) {
      var m = e.meanings[0];
      pos = m.partOfSpeech || "";
      if (Array.isArray(m.definitions) && m.definitions.length > 0) {
        def = m.definitions[0].definition || "";
      }
    }
    if (!def) return { ok: false, error: "暂无可展示释义" };
    var item = { word: e.word || clean, phonetic: phonetic, pos: pos, def: def };
    saveWord(item);
    return { ok: true, item: item };
  } catch (err) {
    return { ok: false, error: String(err) };
  }
}

function renderDaily(ctx) {
  var cfg = ctx.config || {};
  var title = cfg.title || "每日一词";
  var accent = cfg.accent || "#059669";
  var w = BUILTIN_WORDS[dailyIndex()];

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
            style: { align: "center", gap: 4 },
            children: [
              { type: "icon", icon: "book", style: { width: 12, color: accent } },
              { type: "text", text: title, style: { fontSize: 11, fontWeight: "semibold", color: accent, singleLine: true } }
            ]
          },
          { type: "text", text: w.pos, style: { fontSize: 10, color: "muted" } }
        ]
      },
      {
        type: "column",
        style: { gap: 3 },
        children: [
          { type: "text", text: w.word, style: { fontSize: 18, fontWeight: "bold", color: "primary", singleLine: true } },
          { type: "text", text: w.phonetic, style: { fontSize: 11, color: "muted", singleLine: true } },
          { type: "text", text: w.def, style: { fontSize: 11, color: "secondary" } }
        ]
      },
      {
        type: "row",
        style: { gap: 6, justify: "between" },
        children: [
          { type: "button", icon: "swap", text: "换一个", action: "next_daily" },
          { type: "button", icon: "search", text: "查词", action: "open_lookup" }
        ]
      }
    ]
  };
}

function renderLookupCard(ctx) {
  var cfg = ctx.config || {};
  var title = cfg.title || "单词速查";
  var accent = cfg.accent || "#059669";
  var cur = currentWord();

  return {
    type: "column",
    style: { padding: 13, gap: 6, grow: 1, justify: "between" },
    children: [
      {
        type: "row",
        style: { align: "center", justify: "between" },
        children: [
          {
            type: "row",
            style: { align: "center", gap: 6 },
            children: [
              { type: "icon", icon: "search", style: { width: 13, color: accent } },
              { type: "text", text: title, style: { fontSize: 12, fontWeight: "semibold", color: "secondary" } }
            ]
          },
          { type: "button", icon: "expand", text: "打开查词", action: "open_lookup" }
        ]
      },
      {
        type: "column",
        style: { gap: 3 },
        children: [
          {
            type: "row",
            style: { align: "center", gap: 8 },
            children: [
              { type: "text", text: cur.word, style: { fontSize: 20, fontWeight: "bold", color: "primary", singleLine: true } },
              { type: "text", text: cur.phonetic || "", style: { fontSize: 12, color: "muted", singleLine: true } },
              { type: "text", text: cur.pos || "", style: { fontSize: 11, fontWeight: "semibold", color: accent } }
            ]
          },
          { type: "text", text: cur.def, style: { fontSize: 12, color: "secondary" } }
        ]
      },
      {
        type: "row",
        style: { justify: "between", align: "center" },
        children: [
          { type: "text", text: "FreeDictionary 在线词源", style: { fontSize: 10, color: "muted" } },
          { type: "button", icon: "swap", text: "随机一词", action: "next_daily" }
        ]
      }
    ]
  };
}

function renderLookupWindow(ctx) {
  var cfg = ctx.config || {};
  var inputs = ctx.inputs || {};
  var cur = currentWord();
  var hist = loadHistory();
  var accent = "#059669";
  var status = cfg.status || "";

  var histNodes = [];
  for (var i = 0; i < hist.length; i++) {
    histNodes.push({ type: "button", text: hist[i], action: "pick_word", payload: hist[i] });
  }

  return {
    type: "column",
    style: { gap: 10, grow: 1, justify: "between" },
    children: [
      {
        type: "column",
        style: { gap: 8 },
        children: [
          {
            type: "row",
            style: { gap: 8, align: "center" },
            children: [
              { type: "column", style: { grow: 1 }, children: [{ type: "input", action: "query", text: inputs.query || "", placeholder: "输入英文单词，如 lucid / resilient" }] },
              { type: "button", icon: "search", text: "查询", action: "do_lookup", style: { background: accent, color: "#ffffff" } }
            ]
          },
          status ? { type: "text", text: status, style: { fontSize: 11, color: "muted" } } : { type: "spacer", style: { height: 2 } },
          {
            type: "column",
            style: { padding: 12, gap: 4, radius: 10, background: "raised" },
            children: [
              {
                type: "row",
                style: { gap: 8, align: "center" },
                children: [
                  { type: "text", text: cur.word, style: { fontSize: 18, fontWeight: "bold", color: "primary" } },
                  { type: "text", text: cur.phonetic || "", style: { fontSize: 12, color: "muted" } },
                  { type: "text", text: cur.pos || "", style: { fontSize: 11, fontWeight: "semibold", color: accent } }
                ]
              },
              { type: "text", text: cur.def, style: { fontSize: 13, color: "secondary" } }
            ]
          },
          histNodes.length > 0 ? {
            type: "column",
            style: { gap: 4 },
            children: [
              { type: "text", text: "最近查询", style: { fontSize: 11, color: "muted" } },
              { type: "row", style: { gap: 6 }, children: histNodes }
            ]
          } : { type: "spacer", style: { height: 2 } }
        ]
      },
      {
        type: "row",
        style: { justify: "end" },
        children: [{ type: "button", icon: "close", text: "关闭", action: "close" }]
      }
    ]
  };
}

module.exports = {
  render: function (ctx) {
    if (ctx.widgetId === "word_lookup") return renderLookupCard(ctx);
    return renderDaily(ctx);
  },

  renderWindow: function (ctx) {
    return renderLookupWindow(ctx);
  },

  onAction: function (ev) {
    if (ev.action === "next_daily") {
      var next = (dailyIndex() + 1) % BUILTIN_WORDS.length;
      host.storage.set(IDX_KEY, String(next));
      saveWord(BUILTIN_WORDS[next]);
      return { refreshWidgets: true, toast: "已切换：" + BUILTIN_WORDS[next].word };
    }
    if (ev.action === "open_lookup") {
      return {
        openWindow: {
          id: "word_lookup",
          title: "查词窗口",
          width: 460,
          height: 360
        }
      };
    }
    return {};
  },

  onWindowAction: function (ev) {
    if (ev.action === "close") {
      return { closeWindow: ev.windowId || "word_lookup" };
    }
    if (ev.action === "do_lookup" || ev.action === "query_submit" || ev.action === "pick_word") {
      var q = ev.action === "pick_word" ? ev.payload : ((ev.inputs && ev.inputs.query) || "");
      var res = lookupOnline(q);
      if (res.ok) {
        return {
          refreshWidgets: true,
          configPatch: { status: "已更新词条：" + res.item.word },
          toast: "已查到：" + res.item.word
        };
      }
      return { configPatch: { status: res.error }, toast: res.error };
    }
    return {};
  }
};
