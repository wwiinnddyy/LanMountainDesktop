function readCount() {
  if (!host.hasPermission("storage")) return 0;
  var raw = host.storage.get("count");
  var n = parseInt(raw || "0", 10);
  return isNaN(n) || n < 0 ? 0 : n;
}

function saveCount(n) {
  if (host.hasPermission("storage")) {
    host.storage.set("count", String(n));
  }
}

module.exports = {
  render: function (ctx) {
    var cfg = ctx.config || {};
    var title = cfg.title || "今日专注";
    var goal = parseInt(cfg.goal || "6", 10);
    if (isNaN(goal) || goal < 1) goal = 6;
    var accent = cfg.accent || "accent";
    var count = readCount();
    var ratio = count / goal;
    if (ratio > 1) ratio = 1;

    return {
      type: "column",
      style: { padding: 11, gap: 6, grow: 1, justify: "between" },
      children: [
        {
          type: "row",
          style: { align: "center", justify: "between" },
          children: [
            {
              type: "row",
              style: { align: "center", gap: 5 },
              children: [
                { type: "icon", icon: "zap", style: { width: 13, color: accent } },
                { type: "text", text: title, style: { fontSize: 12, fontWeight: "semibold", color: "secondary", singleLine: true } }
              ]
            },
            { type: "text", text: "JS", style: { fontSize: 10, fontWeight: "bold", color: "muted" } }
          ]
        },
        {
          type: "column",
          style: { gap: 4 },
          children: [
            { type: "text", text: count + " / " + goal, style: { fontSize: 22, fontWeight: "bold", color: "primary" } },
            { type: "progress", value: ratio, style: { height: 6, color: accent } }
          ]
        },
        {
          type: "row",
          style: { gap: 6, align: "center", justify: "between" },
          children: [
            { type: "button", icon: "plus", text: "记录 1 次", action: "inc" },
            { type: "button", icon: "rotate", text: "重置", action: "reset" }
          ]
        }
      ]
    };
  },

  onAction: function (ev) {
    if (ev.action === "inc") {
      var next = readCount() + 1;
      saveCount(next);
      host.log("focus count -> " + next);
      return { toast: "已完成第 " + next + " 次专注" };
    }
    if (ev.action === "reset") {
      saveCount(0);
      return { toast: "计数已清零" };
    }
    return {};
  }
};
