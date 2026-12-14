"use strict";

const $ = id => document.getElementById(id);
const icons = {
  spark: '<path d="M12 2C12 8 16 12 22 12C16 12 12 16 12 22C12 16 8 12 2 12C8 12 12 8 12 2Z" fill="currentColor"/><path d="M19 2v5M16.5 4.5h5"/>',
  server: '<rect x="3" y="3" width="18" height="8" rx="2"/><rect x="3" y="13" width="18" height="8" rx="2"/><path d="M7 7h.01M7 17h.01"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  search: '<circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/>',
  sidebar: '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M9 4v16"/>',
  chevron: '<path d="m6 9 6 6 6-6"/>',
  send: '<path d="M12 19V5m-6 6 6-6 6 6"/>',
  stop: '<rect x="6" y="6" width="12" height="12" rx="1" fill="currentColor"/>',
  file: '<path d="M13 3H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V10Zm0 0v7h7M8 14h8m-8 3h5"/>',
  terminal: '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="m7 9 3 3-3 3m6 0h4"/>',
  copy: '<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2"/>',
};
function decorate(element, name) {
  element.dataset.icon = name;
  element.setAttribute("aria-hidden", "true");
  element.innerHTML = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">' + icons[name] + '</svg>';
  return element;
}
const icon = name => decorate(document.createElement("span"), name);
for (const element of document.querySelectorAll("[data-icon]")) decorate(element, element.dataset.icon);
const compact = matchMedia("(max-width: 670px)");
function setSidebar(open) {
  document.querySelector(".app").toggleAttribute("data-collapsed", !open);
  $("toggle-nav").setAttribute("aria-expanded", String(open));
}
setSidebar(!compact.matches);
compact.addEventListener("change", () => setSidebar(!compact.matches));

function textElement(tag, text, className) {
  const node = document.createElement(tag);
  node.textContent = text;
  if (className) node.className = className;
  return node;
}

function appendInline(parent, text) {
  const pattern = /(`[^`\n]+`|\*\*[^*]+\*\*|\[[^\]\n]+\]\(https?:\/\/[^\s)]+\))/g;
  for (const part of text.split(pattern)) {
    if (part.startsWith("`") && part.endsWith("`") && part.length > 2) {
      parent.append(textElement("code", part.slice(1, -1)));
    } else if (part.startsWith("**") && part.endsWith("**") && part.length > 4) {
      parent.append(textElement("strong", part.slice(2, -2)));
    } else {
      const match = part.match(/^\[(.+)\]\((https?:\/\/[^\s)]+)\)$/);
      if (match) {
        const link = textElement("a", match[1]);
        link.href = match[2];
        link.target = "_blank";
        link.rel = "noopener noreferrer";
        parent.append(link);
      } else {
        parent.append(document.createTextNode(part));
      }
    }
  }
}

function renderMarkdown(article, text) {
  let paragraph = [], code = null, list = null;
  function flush() {
    if (!paragraph.length) return;
    const p = document.createElement("p");
    appendInline(p, paragraph.join(" "));
    article.append(p);
    paragraph = [];
  }
  function flushCode() {
    const pre = document.createElement("pre");
    pre.append(textElement("code", code.join("\n")));
    article.append(pre);
    code = null;
  }
  for (const line of text.split("\n")) {
    if (/^\s*```/.test(line)) {
      flush();
      list = null;
      if (code) flushCode();
      else code = [];
      continue;
    }
    if (code) { code.push(line); continue; }
    const heading = line.match(/^#{1,6}\s+(.+)/);
    const bullet = line.match(/^\s*([-*]|\d+\.)\s+(.+)/);
    if (heading) {
      flush();
      list = null;
      const h = document.createElement("h2");
      appendInline(h, heading[1]);
      article.append(h);
    } else if (bullet) {
      flush();
      const tag = /^\d/.test(bullet[1]) ? "OL" : "UL";
      if (list?.tagName !== tag) {
        list = document.createElement(tag.toLowerCase());
        article.append(list);
      }
      const li = document.createElement("li");
      appendInline(li, bullet[2]);
      list.append(li);
    } else if (!line.trim()) {
      flush();
      list = null;
    } else {
      list = null;
      paragraph.push(line);
    }
  }
  if (code) flushCode();
  flush();
}

function appendMessage(fragment, role, text) {
  const article = textElement("article", "", "message " + role);
  if (role === "user") article.append(textElement("p", text));
  else renderMarkdown(article, text);
  fragment.append(article);
  const actions = textElement("div", "", "message-actions " + (role === "user" ? "user-actions" : ""));
  const copy = textElement("button", "", "icon-button");
  copy.type = "button";
  copy.title = copy.ariaLabel = "复制消息";
  copy.append(icon("copy"));
  copy.onclick = async () => {
    try {
      await navigator.clipboard.writeText(text);
      copy.title = "已复制";
    } catch (error) {
      showError(error);
    }
  };
  actions.append(copy);
  fragment.append(actions);
}

function appendTools(target, calls, results) {
  const group = textElement("details", "", "process");
  const summary = document.createElement("summary");
  summary.append(icon("chevron"), calls.length + " 次工具调用");
  const steps = textElement("div", "", "process-inner");
  for (const {id, function: fn} of calls) {
    const step = textElement("details", "", "tool-step");
    const label = document.createElement("summary");
    label.append(icon(fn.name === "search" ? "search" : "terminal"), fn.name, textElement("code", fn.arguments));
    const body = textElement("div", "", "tool-detail");
    body.append(textElement("small", "参数"), textElement("pre", fn.arguments),
      textElement("small", "结果"), textElement("pre", results.get(id)));
    step.append(label, body);
    steps.append(step);
  }
  group.append(summary, steps);
  target.append(group);
}

const promptBox = $("prompt");
const drafts = new Map(), pending = new Map(), failures = new Map();
const sessionPrefix = "agent-go.session.";
const storageKey = id => sessionPrefix + id;
// 保留升级前浏览器中的会话入口，旧索引留在本地供回退使用。
const legacyPrefix = "glow.live.session.";
for (const key of Object.keys(localStorage)) {
  if (!key.startsWith(legacyPrefix)) continue;
  const next = storageKey(key.slice(legacyPrefix.length));
  if (localStorage.getItem(next) === null) localStorage.setItem(next, localStorage.getItem(key));
}
const valid = id => /^[A-Za-z0-9_-]{1,64}$/.test(id);
const endpoint = id => "/api/sessions/" + id;
let sessionID, snapshot, timer, revision = 0;
const labels = new Map();
function renderSessions() {
  const query = $("session-search").value.trim().toLowerCase();
  const nav = $("sessions");
  nav.replaceChildren();
  labels.clear();
  for (const key of Object.keys(localStorage)) {
    if (!key.startsWith(sessionPrefix)) continue;
    const id = key.slice(sessionPrefix.length);
    if (valid(id)) labels.set(id, JSON.parse(localStorage.getItem(key)));
  }
  for (const [id, item] of [...labels].sort((a,b) => b[1].updated-a[1].updated)) {
    if (!item.title.toLowerCase().includes(query)) continue;
    const link = textElement("a", "", "session-link");
    link.href = "#" + id;
    const meta = textElement("span", "", "meta");
    const note = pending.has(id) ? "运行中" : failures.has(id) ? "未完成" : (item.count || 0)+" 轮";
    meta.append(document.createElement("i"), note+" · "+id.slice(0,6));
    link.append(textElement("span",item.title,"name"),meta);
    if (id === sessionID) link.setAttribute("aria-current","page");
    link.onclick = () => { if (compact.matches) setSidebar(false); };
    nav.append(link);
  }
}

function remember(id, title, count, fork = false) {
  const old = labels.get(id);
  const item = {title: (old?.fork || fork ? "分叉 · " : "") + title.slice(0,60),
    count, updated: Date.now(), fork: old?.fork || fork};
  if (old?.title !== item.title || old?.count !== count) {
    localStorage.setItem(storageKey(id), JSON.stringify(item));
  }
  renderSessions();
}

function welcome() {
  const box = textElement("section","","welcome");
  box.append(textElement("h2","今天想做点什么？"), textElement("p", "可以计算、检索模拟资料，或管理本会话的待办。"));
  for (const [name, example] of [["terminal","帮我算一下 123 × 456"],["search","搜索 SQLite 的用途"],["file","帮我把提交周报加入待办"]]) {
    const button = document.createElement("button");
    button.append(icon(name),example,textElement("span","↗"));
    button.onclick = () => { promptBox.value=example; promptBox.focus(); };
    box.append(button);
  }
  return box;
}

function showError(error) {
  $("error").textContent = error?.message || "";
  $("error").hidden = !error;
}

function render() {
  const {model, turns, active} = snapshot;
  const input = active?.input || pending.get(sessionID);
  const title = turns[0]?.[0].content || input;
  if (title) remember(sessionID,title,turns.length);
  $("title").textContent = labels.get(sessionID)?.title || "新建会话";
  $("model-label").textContent = model;
  $("session-menu").hidden = !turns.length || !!input;
  $("status").textContent = input ? "运行中" : "就绪";
  $("status-dot").dataset.state = input ? "running" : "idle";
  $("cancel").hidden = !active;
  $("cancel").disabled = false;
  $("send").hidden = !!active;
  $("send").disabled = !!input;
  showError(failures.get(sessionID));
  const scroll = $("scroll"), conversation = $("conversation");
  const atEnd = scroll.scrollHeight - scroll.scrollTop - scroll.clientHeight < 60;
  const oldTop = scroll.scrollTop;
  const expanded = Array.from(conversation.querySelectorAll("details"), node => node.open);
  const target = document.createDocumentFragment();
  if (!title) target.append(welcome());
  for (const turn of turns) {
    for (let i=0; i<turn.length; i++) {
      const msg = turn[i];
      if (msg.role === "tool") continue;
      if (msg.content) appendMessage(target, msg.role, msg.content);
      if (msg.tool_calls?.length) {
        // ID 只在本批内配对，避免不同轮次重复使用同一 ID 时串结果。
        const results = turn.slice(i+1,i+1+msg.tool_calls.length);
        appendTools(target,msg.tool_calls,new Map(results.map(m=>[m.tool_call_id,m.content])));
      }
    }
  }
  if (input) appendMessage(target,"user",input);
  target.querySelectorAll("details").forEach((node,i) => { node.open = !!expanded[i]; });
  conversation.replaceChildren(target);
  scroll.scrollTop = atEnd ? scroll.scrollHeight : oldTop;
}

async function request(path, options) {
  const response = await fetch(path,options);
  if (!response.ok) throw Error((await response.text()).trim());
  if (response.status !== 204) return response.json();
}

// 延迟响应只能更新发起请求时的会话。轮次进行中才轮询，终态从服务端快照恢复。
async function refresh() {
  clearTimeout(timer);
  const id = sessionID, version = ++revision;
  try {
    const view = await request(endpoint(id));
    if (version !== revision) return;
    const unchanged = snapshot && view.active?.id && view.active.id === snapshot.active?.id;
    snapshot = view;
    if (!unchanged) render();
    if (view.active || pending.has(id)) timer = setTimeout(refresh, 900);
  } catch (error) {
    if (version !== revision) return;
    showError(error);
    timer = setTimeout(refresh, 3000);
  }
}

function navigate() {
  const hash = location.hash.slice(1);
  if (sessionID) {
    drafts.set(sessionID,promptBox.value);
    if (!labels.has(sessionID) && promptBox.value.trim()) remember(sessionID,"未发送草稿",0);
  }
  sessionID = valid(hash) ? hash : crypto.randomUUID();
  history.replaceState(null,"","#"+sessionID);
  snapshot = null;
  promptBox.value = drafts.get(sessionID) || "";
  $("session-menu").open = false;
  $("session-menu").hidden = $("cancel").hidden = true;
  $("status-dot").dataset.state = "idle";
  $("send").hidden = false;
  $("send").disabled = true;
  $("conversation").replaceChildren();
  $("title").textContent = labels.get(sessionID)?.title || "新建会话";
  showError(null);
  if (compact.matches) setSidebar(false);
  renderSessions();
  refresh();
  if (!compact.matches) promptBox.focus();
}

$("composer").onsubmit = async event => {
  event.preventDefault();
  const id = sessionID, message = promptBox.value.trim();
  if (!message || !snapshot || pending.has(id) || snapshot.active) return;
  pending.set(id,message);
  failures.delete(id);
  promptBox.value = "";
  clearTimeout(timer);
  ++revision;
  render();
  timer = setTimeout(refresh,250);
  try {
    await request(endpoint(id), {method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({message})});
  } catch (error) {
    failures.set(id,error);
    if (id===sessionID && !promptBox.value) promptBox.value=message;
    if (id!==sessionID && !drafts.get(id)) drafts.set(id,message);
  } finally {
    pending.delete(id);
    renderSessions();
    if (id===sessionID) refresh();
  }
};
$("cancel").onclick = async () => {
  const id = sessionID, turn = snapshot?.active;
  if (!turn) return;
  $("cancel").disabled = true;
  try {
    await request(endpoint(id)+"/cancel/"+turn.id,{method:"POST"});
    if (id===sessionID && !promptBox.value) promptBox.value=turn.input;
  }
  catch(error) { if (id===sessionID) showError(error); }
  if (id===sessionID) refresh();
};
$("fork").onclick = async () => {
  const id = sessionID, turns = snapshot.turns;
  $("session-menu").open = false;
  $("fork").disabled = true;
  try {
    const fork = await request(endpoint(id)+"/fork",{method:"POST"});
    remember(fork.id,turns[0][0].content,turns.length,true);
    if (id===sessionID) location.hash=fork.id;
  } catch(error) { if (id===sessionID) showError(error); }
  finally { $("fork").disabled = false; }
};
promptBox.onkeydown = event => {
  if (event.key==="Enter" && !event.shiftKey && !event.isComposing) {
    event.preventDefault();
    $("composer").requestSubmit();
  }
};
$("toggle-nav").onclick = () => setSidebar($("toggle-nav").getAttribute("aria-expanded")!=="true");
$("new").onclick = () => { $("session-search").value=""; location.hash=crypto.randomUUID(); };
$("session-search").oninput = renderSessions;
window.addEventListener("hashchange",navigate);
window.addEventListener("storage",event => {
  renderSessions();
  if (event.key===storageKey(sessionID)) refresh();
});
$("conversation").addEventListener("click", event => {
  const detail = event.target.closest("summary")?.parentElement;
  if (detail && !detail.open) requestAnimationFrame(() => detail.scrollIntoView({block:"nearest"}));
});
window.addEventListener("focus",refresh);
navigate();
