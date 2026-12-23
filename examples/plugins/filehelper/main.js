// 微信文件传输助手 (com.lanmountain.filehelper)
// Embeds the unmodified native WebView of https://filehelper.weixin.qq.com/
// with persistent login session, real file downloads, and pop-out large window.

var FILEHELPER_URL = "https://filehelper.weixin.qq.com/";

function renderToolbar(title, showPopout, closeAction) {
  var rightBtns = [
    { type: "button", icon: "refresh", text: "刷新", action: "reload_web", payload: showPopout ? "filehelper_web" : "filehelper_large" },
    { type: "button", icon: "folder", text: "下载目录", action: "open_downloads" }
  ];
  if (showPopout) {
    rightBtns.push({ type: "button", icon: "expand", text: "放大窗口", action: "open_large" });
  } else if (closeAction) {
    rightBtns.push({ type: "button", icon: "close", text: "关闭", action: closeAction });
  }

  return {
    type: "row",
    style: { align: "center", justify: "between", gap: 6, paddingX: 8, paddingY: 6 },
    children: [
      {
        type: "row",
        style: { align: "center", gap: 6 },
        children: [
          { type: "icon", icon: "folder", style: { width: 13, color: "#07c160" } },
          { type: "text", text: title, style: { fontSize: 12, fontWeight: "semibold", color: "primary", singleLine: true } }
        ]
      },
      {
        type: "row",
        style: { align: "center", gap: 5 },
        children: rightBtns
      }
    ]
  };
}

module.exports = {
  render: function (ctx) {
    var cfg = ctx.config || {};
    var title = cfg.title || "文件传输助手";
    return {
      type: "column",
      style: { grow: 1, gap: 0 },
      children: [
        renderToolbar(title, true, ""),
        { type: "divider" },
        {
          type: "webview",
          action: "filehelper_web",
          url: FILEHELPER_URL,
          style: { grow: 1 }
        }
      ]
    };
  },

  renderWindow: function () {
    return {
      type: "column",
      style: { grow: 1, gap: 6 },
      children: [
        renderToolbar("微信文件传输助手", false, "close_large"),
        {
          type: "webview",
          action: "filehelper_large",
          url: FILEHELPER_URL,
          style: { grow: 1, radius: 10 }
        }
      ]
    };
  },

  onAction: function (ev) {
    if (ev.action === "reload_web") {
      host.reloadWebView(ev.payload || "filehelper_web");
      return { toast: "正在刷新文件传输助手…" };
    }
    if (ev.action === "open_downloads") {
      host.openDownloads();
      return {};
    }
    if (ev.action === "open_large") {
      return {
        openWindow: {
          id: "filehelper_large",
          title: "微信文件传输助手",
          width: 900,
          height: 680
        }
      };
    }
    return {};
  },

  onWindowAction: function (ev) {
    if (ev.action === "reload_web") {
      host.reloadWebView(ev.payload || "filehelper_large");
      return { toast: "正在刷新…" };
    }
    if (ev.action === "open_downloads") {
      host.openDownloads();
      return {};
    }
    if (ev.action === "close_large") {
      return { closeWindow: ev.windowId || "filehelper_large" };
    }
    return {};
  }
};
