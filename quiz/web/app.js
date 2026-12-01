"use strict";
const $ = (id) => document.getElementById(id);
const gate = $("gate"),
  working = $("working"),
  lockButton = $("lock"),
  login = $("login"),
  problem = $("problem");
const storageKey = "n3-practice-attempt-v1";
let token = "",
  exam = null,
  pos = 0,
  item = null,
  selected = new Set();
let busy = false,
  version = 0,
  sheetOpen = matchMedia("(min-width: 801px)").matches;
function el(type, cls, text) {
  const n = document.createElement(type);
  if (cls) n.className = cls;
  if (text !== undefined) n.textContent = text;
  return n;
}
function btn(text, cls, act) {
  const n = el("button", cls, text);
  n.type = "button";
  n.addEventListener("click", act);
  return n;
}
function readSaved() {
  try {
    return JSON.parse(localStorage.getItem(storageKey)) || {};
  } catch {
    return {};
  }
}
function remember() {
  if (exam)
    try {
      localStorage.setItem(storageKey, JSON.stringify({ id: exam.id, pos }));
    } catch {}
}
function forget() {
  try {
    localStorage.removeItem(storageKey);
  } catch {}
}
function resetGate(revoke = false) {
  version++;
  if (revoke && token)
    fetch("/api/logout", {
      method: "POST",
      headers: { Authorization: "Bearer " + token },
      keepalive: true,
    }).catch(() => {});
  token = "";
  exam = item = null;
  selected.clear();
  working.replaceChildren();
  gate.hidden = false;
  working.hidden = true;
  lockButton.hidden = true;
  clearProblem();
  $("secret").value = "";
  $("secret").type = "password";
  $("show-secret").textContent = "显示";
  $("show-secret").setAttribute("aria-pressed", "false");
  $("login-error").hidden = true;
  busy = false;
  login.querySelector("[type=submit]").disabled = false;
}
function clearProblem() {
  problem.replaceChildren();
  problem.hidden = true;
}
function message(error, retry) {
  problem.replaceChildren(
    document.createTextNode(error.message || "网络连接失败，请重试。"),
  );
  if (retry) problem.append(btn("重试", "quiet", retry));
  problem.hidden = false;
}
async function request(path, method = "GET", payload) {
  const auth = token,
    headers = {};
  if (auth) headers.Authorization = "Bearer " + auth;
  if (payload !== undefined) headers["Content-Type"] = "application/json";
  let r;
  try {
    r = await fetch(path, {
      method,
      headers,
      cache: "no-store",
      body: payload === undefined ? undefined : JSON.stringify(payload),
    });
  } catch {
    throw new Error("网络连接中断，已提交的答案会保留。");
  }
  if (!r.ok) {
    let data = {};
    try {
      data = await r.json();
    } catch {}
    const e = new Error(data.error || "服务暂时不可用，请重试。");
    e.status = r.status;
    if (r.status === 401 && auth && auth === token) {
      resetGate();
      $("login-error").textContent = e.message;
      $("login-error").hidden = false;
    }
    throw e;
  }
  return r.json();
}
const examURL = () => "/api/exams/" + exam.id;
const itemURL = () => examURL() + "/items/" + (pos + 1);
function waiting(text) {
  working.replaceChildren(el("p", "loading", text));
}
function labels(s) {
  return Array.from(s).join("、");
}
async function navigate(next, scroll = true) {
  if (!exam || next < 0 || next >= exam.marks.length) return;
  const transaction = ++version;
  busy = true;
  clearProblem();
  pos = next;
  remember();
  item = null;
  waiting("正在读取题目…");
  try {
    const url = itemURL(),
      q = await request(url);
    if (transaction !== version) return;
    item = q;
    selected = new Set(q.feedback?.pick || "");
    busy = false;
    drawItem("question");
    if (scroll) window.scrollTo({ top: 0, behavior: "instant" });
  } catch (e) {
    if (transaction === version && token) {
      busy = false;
      waiting("题目未加载完成。");
      message(e, () => navigate(next));
    }
  }
}
function drawSheet() {
  const aside = el("aside");
  const details = el("details", "sheet");
  details.open = sheetOpen;
  details.addEventListener("toggle", () => {
    if (details.isConnected) sheetOpen = details.open;
  });
  const count = exam.marks.filter(Boolean).length,
    heading = el("summary", null, "答题卡");
  heading.append(el("span", null, count + " / " + exam.marks.length));
  details.append(heading);
  const bar = el("div", "bar"),
    fill = el("i");
  fill.style.width = (count / exam.marks.length) * 100 + "%";
  bar.append(fill);
  details.append(bar);
  const grid = el("div", "grid");
  exam.marks.forEach((m, i) => {
    const b = btn(
      String(i + 1),
      (m || "unanswered") + (i === pos ? " here" : ""),
      () => {
        if (!busy) navigate(i);
      },
    );
    b.setAttribute(
      "aria-label",
      "第 " +
        (i + 1) +
        " 题，" +
        ({ right: "已答对", wrong: "已答错" }[m] || "未答"),
    );
    if (i === pos) b.setAttribute("aria-current", "true");
    grid.append(b);
  });
  details.append(grid, el("p", "key", "✓ 答对　× 答错　空白为未答"));
  aside.append(details);
  return aside;
}
function drawFeedback(f) {
  const box = el("div", "feedback" + (f.right ? "" : " wrong"));
  box.setAttribute("role", "status");
  const heading = el("strong", null, f.right ? "回答正确" : "回答错误");
  heading.tabIndex = -1;
  box.append(heading);
  if (!f.right) {
    box.append(
      el(
        "p",
        null,
        "你的答案 " + labels(f.pick) + "　正确答案 " + labels(f.answer),
      ),
    );
    if (item.kind === "multi") {
      const missed = Array.from(f.answer).filter((l) => !f.pick.includes(l)),
        extra = Array.from(f.pick).filter((l) => !f.answer.includes(l));
      const differences = [
        missed.length && "漏选 " + missed.join("、"),
        extra.length && "错选 " + extra.join("、"),
      ]
        .filter(Boolean)
        .join("　");
      if (differences) box.append(el("p", null, differences));
    }
    box.append(el("div", "note-title", "原题解析"));
    box.append(el("p", "note-text", f.note));
  }
  return box;
}
function drawItem(focus) {
  const paper = el("article", "paper");
  const top = el("div", "paper-top");
  top.append(
    el("strong", null, exam.mode === "retry" ? "错题重练" : "本卷练习"),
  );
  const index = el("span", "number");
  index.append(
    el("b", null, String(pos + 1)),
    document.createTextNode(" / " + exam.marks.length),
  );
  top.append(index);
  paper.append(top);
  const multi = item.kind === "multi",
    f = item.feedback;
  const tags = el("div", "tags");
  tags.append(
    el("span", "type", multi ? "多选题" : "单选题"),
    el("span", null, item.subject),
  );
  paper.append(tags);
  const title = el("h1", "stem", item.stem);
  title.tabIndex = -1;
  paper.append(title);
  if (multi && !f)
    paper.append(el("p", "fine", "可选择多项，选好后确认答案。"));
  const options = el("div", "choices");
  item.options.forEach((field, i) => {
    const l = String.fromCharCode(65 + i),
      chosen = selected.has(l),
      ok = f?.answer.includes(l),
      err = f && chosen && !ok;
    const c = btn(
      "",
      "choice" +
        (multi ? " multi" : "") +
        (f ? (ok ? " good" : err ? " bad" : "") : chosen ? " selected" : ""),
      () => {
        if (busy || item.feedback) return;
        if (multi) {
          if (selected.has(l)) selected.delete(l);
          else selected.add(l);
          drawItem();
          working
            .querySelector('[data-letter="' + l + '"]')
            ?.focus({ preventScroll: true });
        } else submit(l);
      },
    );
    c.dataset.letter = l;
    c.disabled = !!f || busy;
    if (multi) {
      c.setAttribute("role", "checkbox");
      c.setAttribute("aria-checked", String(chosen));
    }
    c.append(el("span", "letter", l), el("span", "option-text", field));
    if (f && !f.right && (ok || err))
      c.append(
        el(
          "em",
          null,
          err ? "错选" : !multi ? "正确答案" : chosen ? "选对" : "漏选",
        ),
      );
    options.append(c);
  });
  paper.append(options);
  if (f) paper.append(drawFeedback(f));
  const actions = el("div", "actions");
  if (multi && !f) {
    const confirm = btn("确认答案", "primary", () =>
      submit(Array.from(selected).sort().join("")),
    );
    confirm.disabled = !selected.size || busy;
    actions.append(confirm);
  }
  if (f) {
    if (exam.closed) {
      if (pos < exam.marks.length - 1)
        actions.append(btn("下一题", "primary", () => navigate(pos + 1)));
      actions.append(btn("返回成绩", "secondary", results));
    } else if (exam.marks.every(Boolean)) {
      actions.append(btn("交卷看成绩", "primary", finish));
    } else {
      let next = (pos + 1) % exam.marks.length;
      while (exam.marks[next]) next = (next + 1) % exam.marks.length;
      actions.append(
        btn(next === pos + 1 ? "下一题" : "继续未答题", "primary", () => {
          if (!busy) navigate(next);
        }),
      );
    }
  }
  if (pos > 0) {
    const prev = btn("上一题", "secondary", () => {
      if (!busy) navigate(pos - 1);
    });
    prev.disabled = busy;
    actions.append(prev);
  }
  paper.append(actions);
  paper.append(
    el(
      "span",
      "source",
      "原题 " +
        (multi ? "多选" : "单选") +
        " " +
        item.number +
        " · PDF 第 " +
        item.page +
        (item.endPage !== item.page ? "–" + item.endPage : "") +
        " 页",
    ),
  );
  const space = el("section", "workspace");
  space.append(paper, drawSheet());
  working.replaceChildren(space);
  if (focus === "question") title.focus({ preventScroll: true });
  if (focus === "feedback") paper.querySelector(".feedback strong")?.focus();
}
async function submit(choice) {
  if (busy || !choice || !item || item.feedback) return;
  const transaction = version;
  busy = true;
  clearProblem();
  drawItem();
  try {
    const url = itemURL(),
      q = await request(url, "POST", { choice });
    if (transaction !== version) return;
    item.feedback = q.feedback;
    selected = new Set(q.feedback.pick);
    exam.marks[pos] = q.feedback.right ? "right" : "wrong";
    busy = false;
    drawItem("feedback");
  } catch (e) {
    if (transaction === version && token) {
      busy = false;
      drawItem();
      message(e, () => navigate(pos, false));
    }
  }
}
async function finish() {
  if (busy) return;
  const transaction = version;
  busy = true;
  clearProblem();
  try {
    const state = await request(examURL() + "/finish", "POST");
    if (transaction !== version) return;
    exam = state;
    busy = false;
    results();
  } catch (e) {
    if (transaction === version && token) {
      busy = false;
      message(e, finish);
    }
  }
}
function results() {
  ++version;
  busy = false;
  clearProblem();
  item = null;
  const r = el("article", "result"),
    heading = el(
      "h1",
      null,
      exam.mode === "retry" ? "错题练习成绩" : "本卷成绩",
    );
  heading.tabIndex = -1;
  r.append(heading);
  const score = el("div", "score", String(exam.score));
  score.append(el("small", null, "/ 100 分"));
  r.append(score);
  const stats = el("dl", "spec");
  for (const [name, correct, total] of [
    ["单选答对", exam.singleRight, exam.single],
    ["多选答对", exam.multiRight, exam.multi],
  ]) {
    const cell = el("div");
    cell.append(el("dt", null, name), el("dd", null, correct + " / " + total));
    stats.append(cell);
  }
  r.append(
    stats,
    el(
      "p",
      "fine",
      "原始得分 " +
        (exam.singleRight + 2 * exam.multiRight) +
        " / " +
        (exam.single + 2 * exam.multi) +
        "，按百分制折算。",
    ),
  );
  const actions = el("div", "actions"),
    misses = exam.marks
      .map((m, i) => (m === "wrong" ? i : -1))
      .filter((i) => i >= 0);
  if (misses.length)
    actions.append(btn("重练本卷错题", "primary", () => start(true)));
  actions.append(
    btn("再练一卷", misses.length ? "secondary" : "primary", () =>
      start(false),
    ),
    btn("回看本卷", "quiet", () => navigate(0)),
  );
  r.append(actions);
  if (misses.length) {
    const list = el("div", "misses");
    list.append(el("h2", null, "本卷错题 · " + misses.length + " 题"));
    misses.forEach((i) =>
      list.append(btn("第 " + (i + 1) + " 题", "", () => navigate(i))),
    );
    r.append(list);
  }
  working.replaceChildren(r);
  heading.focus({ preventScroll: true });
  window.scrollTo({ top: 0, behavior: "instant" });
}
async function start(retry = false) {
  if (busy) return;
  const transaction = ++version;
  busy = true;
  clearProblem();
  try {
    const next = await request(
      retry ? examURL() + "/retry" : "/api/exams",
      "POST",
    );
    if (transaction !== version) return;
    exam = next;
    pos = 0;
    remember();
    busy = false;
    await navigate(0);
  } catch (e) {
    if (transaction === version && token) {
      busy = false;
      message(e, () => start(retry));
    }
  }
}
async function enter() {
  const transaction = ++version;
  busy = true;
  clearProblem();
  waiting("正在读取练习进度…");
  const saved = readSaved();
  if (typeof saved.id === "string" && /^[a-f0-9]{48}$/.test(saved.id)) {
    try {
      const existing = await request("/api/exams/" + saved.id);
      if (transaction !== version) return;
      exam = existing;
      busy = false;
      if (exam.closed) {
        results();
        return;
      }
      const next =
        Number.isInteger(saved.pos) &&
        saved.pos >= 0 &&
        saved.pos < exam.marks.length
          ? saved.pos
          : Math.max(
              0,
              exam.marks.findIndex((m) => !m),
            );
      await navigate(next, false);
      return;
    } catch (e) {
      if (transaction !== version || !token) return;
      if (e.status !== 404) {
        busy = false;
        message(e, enter);
        return;
      }
      forget();
    }
  }
  busy = false;
  await start();
}
login.addEventListener("submit", async (e) => {
  e.preventDefault();
  if (busy) return;
  busy = true;
  login.querySelector("[type=submit]").disabled = true;
  $("login-error").hidden = true;
  const transaction = version;
  try {
    const data = await request("/api/login", "POST", {
      password: $("secret").value,
    });
    if (transaction !== version) return;
    token = data.token;
    $("secret").value = "";
    gate.hidden = true;
    working.hidden = false;
    lockButton.hidden = false;
    busy = false;
    await enter();
  } catch (error) {
    if (transaction === version) {
      $("login-error").textContent = error.message;
      $("login-error").hidden = false;
      $("secret").focus();
      $("secret").select();
    }
  } finally {
    if (!gate.hidden || transaction === version) {
      login.querySelector("[type=submit]").disabled = false;
      if (!token) busy = false;
    }
  }
});
$("show-secret").addEventListener("click", () => {
  const i = $("secret"),
    show = i.type === "password";
  i.type = show ? "text" : "password";
  $("show-secret").textContent = show ? "隐藏" : "显示";
  $("show-secret").setAttribute("aria-pressed", String(show));
});
lockButton.addEventListener("click", () => {
  resetGate(true);
  $("secret").focus();
});
window.addEventListener("pagehide", () => resetGate(true));
window.addEventListener("pageshow", (e) => {
  if (e.persisted) resetGate();
});
resetGate();
