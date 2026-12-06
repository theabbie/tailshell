package web

// ScreenUI is the interactive phone view that ChatGPT renders inside the chat
// (an MCP Apps UI resource). It talks to the host over postMessage and calls the
// same phone tools the model uses.
const ScreenUI = `<!doctype html>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<style>
  :root { color-scheme: light dark; }
  body { margin: 0; font: 13px system-ui, sans-serif; background: transparent; }
  #wrap { display: flex; flex-direction: column; align-items: center; gap: 8px; padding: 8px; }
  #stage { position: relative; line-height: 0; touch-action: none; }
  #shot { display: block; width: 100%; max-width: 300px; height: auto; aspect-ratio: auto 9 / 20; object-fit: contain; border: 1px solid #8884; border-radius: 10px; background: #8882; cursor: crosshair; user-select: none; -webkit-user-drag: none; }
  #shot[hidden] { display: none; }
  #ph { box-sizing: border-box; width: 100%; max-width: 300px; aspect-ratio: 9 / 20; display: flex; align-items: center; justify-content: center; text-align: center; padding: 12px; color: #888; border: 1px solid #8884; border-radius: 10px; background: #8882; animation: pulse 1.4s ease-in-out infinite; }
  @keyframes pulse { 50% { opacity: .55; } }
  #dot { position: absolute; width: 20px; height: 20px; margin: -10px; border-radius: 50%; background: rgba(230,50,50,.55); pointer-events: none; display: none; }
  .bar { display: flex; gap: 6px; flex-wrap: wrap; justify-content: center; width: 100%; max-width: 560px; }
  button { font: inherit; padding: 5px 10px; border: 1px solid #8886; border-radius: 6px; background: #8881; color: inherit; cursor: pointer; }
  button:hover { background: #8883; }
  input { font: inherit; padding: 5px 8px; border: 1px solid #8886; border-radius: 6px; background: transparent; color: inherit; flex: 1; min-width: 120px; }
  input[type=checkbox] { flex: none; min-width: 0; width: auto; margin: 0 4px 0 0; }
  label { display: flex; align-items: center; }
  #st { color: #888; font-size: 12px; min-height: 16px; }
</style>
<div id="wrap">
  <div id="stage"><div id="ph">loading the screen…</div><img id="shot" alt="phone screen" draggable="false" hidden><div id="dot"></div></div>
  <div id="st">loading the screen…</div>
  <div class="bar">
    <button id="home">Home</button><button id="back">Back</button><button id="recents">Recents</button>
    <button id="wake">Wake</button><button id="refresh">Refresh</button><label><input type="checkbox" id="auto"> auto</label>
  </div>
  <div class="bar"><input id="text" placeholder="Type text into the focused field" autocomplete="off"><button id="type">Type</button><button id="enter">Enter</button></div>
</div>
<script>
(function () {
  var $ = function (id) { return document.getElementById(id); };
  var nextId = 1, pending = {}, busy = false, queue = [], started = false, timer = null;

  window.addEventListener("message", function (ev) {
    if (ev.source !== window.parent) return;
    var m = ev.data;
    if (!m || m.jsonrpc !== "2.0") return;
    if (m.id !== undefined && pending[m.id]) {
      var p = pending[m.id]; delete pending[m.id];
      if (m.error) p.rej(new Error(m.error.message || "error")); else p.res(m.result);
    } else if (m.method === "ui/notifications/tool-result") start();
  });
  function rpc(method, params) {
    return new Promise(function (res, rej) {
      var id = nextId++;
      pending[id] = { res: res, rej: rej };
      window.parent.postMessage({ jsonrpc: "2.0", id: id, method: method, params: params }, "*");
      setTimeout(function () { if (pending[id]) { delete pending[id]; rej(new Error("timed out")); } }, 60000);
    });
  }
  function note(method, params) { window.parent.postMessage({ jsonrpc: "2.0", method: method, params: params || {} }, "*"); }
  function callTool(name, args) {
    if (window.openai && window.openai.callTool) return window.openai.callTool(name, args);
    return rpc("tools/call", { name: name, arguments: args });
  }
  function imageOf(res) {
    var c = (res && (res.content || (res.result && res.result.content))) || [];
    for (var i = 0; i < c.length; i++) if (c[i].type === "image") return "data:" + (c[i].mimeType || "image/png") + ";base64," + c[i].data;
    var t = c.length && c[0].text; throw new Error(t || "no image in the result");
  }
  function say(s) { $("st").textContent = s; }

  function refresh() {
    return callTool("phone_screenshot", {}).then(function (r) {
      $("shot").src = imageOf(r);
      say("updated " + new Date().toLocaleTimeString());
    }).catch(function (e) {
      say("could not read the screen: " + e.message);
      if (!$("shot").naturalWidth) { $("ph").style.animation = "none"; $("ph").textContent = "could not read the screen"; }
    });
  }
  function run(job) {
    queue.push(job);
    if (busy) return;
    busy = true;
    (function next() {
      var j = queue.shift();
      if (!j) { busy = false; return; }
      j().then(function () { return new Promise(function (r) { setTimeout(r, 650); }); })
        .then(refresh).then(next);
    })();
  }
  function act(name, args, label) {
    run(function () {
      say(label + "…");
      return callTool(name, args).catch(function (e) { say(label + " failed: " + e.message); });
    });
  }
  function start() {
    if (started) return; started = true;
    refresh();
  }

  var img = $("shot"), dot = $("dot"), down = null;
  img.addEventListener("load", function () {
    img.hidden = false; $("ph").style.display = "none";
    // size from the real aspect ratio: wider for a landscape screen, never stretched
    var w = Math.min($("wrap").clientWidth - 16, img.naturalWidth > img.naturalHeight ? 480 : 300);
    img.style.width = Math.max(140, w) + "px"; img.style.height = "auto";
  });
  function pt(e) {
    var r = img.getBoundingClientRect();
    return { cx: e.clientX - r.left, cy: e.clientY - r.top,
             x: Math.round((e.clientX - r.left) * img.naturalWidth / r.width),
             y: Math.round((e.clientY - r.top) * img.naturalHeight / r.height) };
  }
  img.addEventListener("pointerdown", function (e) { if (!img.naturalWidth) return; img.setPointerCapture(e.pointerId); down = { p: pt(e), t: Date.now() }; e.preventDefault(); });
  img.addEventListener("pointerup", function (e) {
    if (!down) return;
    var a = down.p, b = pt(e), ms = Date.now() - down.t; down = null;
    var dist = Math.hypot(b.cx - a.cx, b.cy - a.cy);
    if (dist < 12) {
      dot.style.left = a.cx + "px"; dot.style.top = a.cy + "px"; dot.style.display = "block";
      setTimeout(function () { dot.style.display = "none"; }, 700);
      act("phone_tap", { x: a.x, y: a.y }, "tapping (" + a.x + ", " + a.y + ")");
    } else {
      act("phone_swipe", { x1: a.x, y1: a.y, x2: b.x, y2: b.y, duration_ms: Math.max(150, Math.min(800, ms)) }, "swiping");
    }
  });
  img.addEventListener("pointercancel", function () { down = null; });

  $("home").onclick = function () { act("phone_key", { key: "HOME" }, "Home"); };
  $("back").onclick = function () { act("phone_key", { key: "BACK" }, "Back"); };
  $("recents").onclick = function () { act("phone_key", { key: "APP_SWITCH" }, "Recents"); };
  $("wake").onclick = function () { act("phone_key", { key: "WAKEUP" }, "waking the screen"); };
  $("enter").onclick = function () { act("phone_key", { key: "ENTER" }, "Enter"); };
  $("type").onclick = function () { var t = $("text").value; if (t) { act("phone_type", { text: t }, "typing"); $("text").value = ""; } };
  $("text").addEventListener("keydown", function (e) { if (e.key === "Enter") $("type").onclick(); });
  $("refresh").onclick = function () { run(function () { return Promise.resolve(); }); };
  $("auto").onchange = function () {
    if (timer) { clearInterval(timer); timer = null; }
    if ($("auto").checked) timer = setInterval(function () { if (!busy) run(function () { return Promise.resolve(); }); }, 3000);
  };

  rpc("ui/initialize", { protocolVersion: "2025-11-21", appInfo: { name: "tailshell-screen", version: "1.0.0" }, appCapabilities: {} })
    .catch(function () {}).then(function () { note("ui/notifications/initialized"); });
  setTimeout(start, window.openai ? 0 : 1500);
})();
</script>
`
