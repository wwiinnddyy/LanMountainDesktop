// VoiceHub 校园歌单 (com.voicehub.landesktop)
// Displays public campus radio playlist schedule with caching and detail window.

var DEFAULT_API = "https://voicehub.lao-shui.top/api/songs/public";
var CACHE_KEY = "voicehub_songs_v1";
var UPDATED_KEY = "voicehub_updated_at";
var DATE_KEY = "voicehub_play_date";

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

function saveCache(songs, playDate) {
  host.storage.set(CACHE_KEY, JSON.stringify(songs));
  if (playDate) host.storage.set(DATE_KEY, String(playDate));
  var d = new Date(host.nowUnix() * 1000);
  var hh = d.getHours() < 10 ? "0" + d.getHours() : String(d.getHours());
  var mm = d.getMinutes() < 10 ? "0" + d.getMinutes() : String(d.getMinutes());
  host.storage.set(UPDATED_KEY, hh + ":" + mm);
}

function parsePlaylist(body) {
  var doc = JSON.parse(body);
  var rawList = [];
  if (Array.isArray(doc)) rawList = doc;
  else if (doc && Array.isArray(doc.data)) rawList = doc.data;
  else if (doc && Array.isArray(doc.schedules)) rawList = doc.schedules;
  else if (doc && Array.isArray(doc.songs)) rawList = doc.songs;

  var out = [];
  var displayDate = "";
  for (var i = 0; i < rawList.length; i++) {
    var item = rawList[i];
    if (!item) continue;
    var song = item.song || item;
    var title = song.title || item.title || "";
    if (!title) continue;
    var playDate = item.playDate || "";
    if (!displayDate && playDate) displayDate = playDate;
    out.push({
      seq: typeof item.sequence === "number" ? item.sequence : (i + 1),
      playDate: String(playDate),
      title: String(title),
      artist: String(song.artist || ""),
      requester: String(song.requester || ""),
      votes: typeof song.voteCount === "number" ? song.voteCount : 0
    });
  }
  out.sort(function (a, b) {
    if (a.playDate !== b.playDate) return a.playDate < b.playDate ? -1 : 1;
    return a.seq - b.seq;
  });
  return { songs: out, playDate: displayDate };
}

function fetchSongs(apiUrl) {
  var url = String(apiUrl || DEFAULT_API).trim();
  if (!url) url = DEFAULT_API;
  var resp = host.httpGet(url, { "Accept": "application/json" });
  if (!resp || resp.error || resp.status !== 200 || !resp.body) {
    var errMsg = (resp && resp.error) ? resp.error : ("HTTP " + (resp ? resp.status : 0));
    return { ok: false, error: errMsg, songs: loadCache() };
  }
  try {
    var parsed = parsePlaylist(resp.body);
    saveCache(parsed.songs, parsed.playDate);
    return { ok: true, songs: parsed.songs, playDate: parsed.playDate };
  } catch (e) {
    return { ok: false, error: String(e), songs: loadCache() };
  }
}

function isBoolCfg(cfg, key, defVal) {
  if (!cfg || cfg[key] === undefined || cfg[key] === "") return defVal;
  var v = String(cfg[key]).toLowerCase();
  return v !== "false" && v !== "0" && v !== "no";
}

function clampMax(cfg) {
  var n = parseInt((cfg && cfg.maxItems) || "7", 10);
  if (isNaN(n)) n = 7;
  if (n < 3) n = 3;
  if (n > 12) n = 12;
  return n;
}

function renderList(ctx) {
  var cfg = ctx.config || {};
  var title = cfg.title || "声动校园歌单";
  var accent = cfg.accent || "#7c3aed";
  var showReq = isBoolCfg(cfg, "showRequester", true);
  var maxItems = clampMax(cfg);
  var songs = loadCache();
  var updated = host.storage.get(UPDATED_KEY) || "未刷新";
  var playDate = host.storage.get(DATE_KEY) || "";

  var rows = [];
  if (songs.length === 0) {
    rows.push({
      type: "column",
      style: { grow: 1, align: "center", justify: "center", gap: 6 },
      children: [
        { type: "icon", icon: "radio", style: { width: 22, color: "muted" } },
        { type: "text", text: "点击「刷新」获取公开歌单", style: { fontSize: 12, color: "muted" } }
      ]
    });
  } else {
    for (var i = 0; i < songs.length && i < maxItems; i++) {
      var s = songs[i];
      var sub = s.artist || "";
      if (showReq && s.requester) {
        sub = sub ? (sub + " · " + s.requester) : ("点歌：" + s.requester);
      }
      rows.push({
        type: "row",
        style: { align: "center", justify: "between", gap: 6 },
        children: [
          {
            type: "row",
            style: { align: "center", gap: 6, grow: 1 },
            children: [
              { type: "text", text: String(i + 1), style: { width: 14, fontSize: 11, fontWeight: "bold", color: i < 3 ? accent : "muted" } },
              {
                type: "column",
                style: { gap: 1, grow: 1 },
                children: [
                  { type: "text", text: s.title, style: { fontSize: 12, fontWeight: "semibold", color: "primary", singleLine: true } },
                  sub ? { type: "text", text: sub, style: { fontSize: 10, color: "muted", singleLine: true } } : { type: "spacer", style: { height: 1 } }
                ]
              }
            ]
          },
          { type: "button", icon: "eye", text: "详情", action: "open_song", payload: String(i) }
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
              { type: "icon", icon: "radio", style: { width: 15, color: accent } },
              { type: "text", text: title, style: { fontSize: 13, fontWeight: "bold", color: "primary", singleLine: true } }
            ]
          },
          { type: "button", icon: "refresh", text: "刷新", action: "refresh" }
        ]
      },
      { type: "divider" },
      {
        type: "column",
        style: { gap: 6, grow: 1 },
        children: rows
      },
      {
        type: "row",
        style: { align: "center", justify: "between" },
        children: [
          { type: "text", text: playDate ? (playDate + " · " + updated) : ("更新：" + updated), style: { fontSize: 10, color: "muted" } },
          { type: "text", text: songs.length + " 首", style: { fontSize: 10, fontWeight: "semibold", color: accent } }
        ]
      }
    ]
  };
}

function renderSongWindow(ctx) {
  var cfg = ctx.config || {};
  var accent = "#7c3aed";
  return {
    type: "column",
    style: { gap: 10, grow: 1, justify: "between" },
    children: [
      {
        type: "column",
        style: { gap: 6 },
        children: [
          { type: "text", text: cfg.title || "未知曲目", style: { fontSize: 18, fontWeight: "bold", color: "primary" } },
          { type: "text", text: cfg.artist || "未知歌手", style: { fontSize: 13, color: "secondary" } },
          { type: "divider" },
          { type: "row", style: { align: "center", gap: 6 }, children: [{ type: "icon", icon: "user", style: { width: 13, color: "muted" } }, { type: "text", text: "点歌人：" + (cfg.requester || "匿名"), style: { fontSize: 12, color: "secondary" } }] },
          { type: "row", style: { align: "center", gap: 6 }, children: [{ type: "icon", icon: "calendar", style: { width: 13, color: "muted" } }, { type: "text", text: "排期日期：" + (cfg.playDate || "今日"), style: { fontSize: 12, color: "muted" } }] },
          { type: "row", style: { align: "center", gap: 6 }, children: [{ type: "icon", icon: "heart", style: { width: 13, color: accent } }, { type: "text", text: "热度票数：" + (cfg.votes || "0"), style: { fontSize: 12, fontWeight: "semibold", color: accent } }] }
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
    return renderList(ctx);
  },
  renderWindow: function (ctx) {
    return renderSongWindow(ctx);
  },
  onAction: function (ev) {
    if (ev.action === "refresh") {
      var res = fetchSongs((ev.config && ev.config.apiUrl) || DEFAULT_API);
      if (res.ok) {
        return { refreshWidgets: true, toast: "已同步 " + res.songs.length + " 首歌曲" };
      }
      return { toast: "获取歌单失败（" + res.error + "）" };
    }
    if (ev.action === "open_song") {
      var songs = loadCache();
      var idx = parseInt(ev.payload || "0", 10);
      if (isNaN(idx) || idx < 0 || idx >= songs.length) return {};
      var s = songs[idx];
      return {
        openWindow: {
          id: "song_detail",
          title: "歌曲详情",
          width: 400,
          height: 270,
          config: {
            title: s.title,
            artist: s.artist,
            requester: s.requester,
            playDate: s.playDate,
            votes: String(s.votes || 0)
          }
        }
      };
    }
    return {};
  },
  onWindowAction: function (ev) {
    if (ev.action === "close") return { closeWindow: ev.windowId || "song_detail" };
    return {};
  }
};
