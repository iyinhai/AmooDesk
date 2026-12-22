'use strict';
(() => {
  const $ = id => document.getElementById(id);
  const key = 'amoodesk.mobile.session';
  const picker = new Map();
  let tools = new Map();
  const samples = {
    script: '请为 Amoo 写一段 30 秒的中文演示口播，用日常语言介绍怎么从手机给电脑派任务。',
    plan: '请帮我列一份录制手机实操课的准备清单，按优先级排列，每项写清第一步怎么做。',
    edit: '请润色下面的文案，保留原意和事实，让表达简洁自然，适合口播。\n'
  };
  const labels = {pending:'待 Mac 确认', running:'执行中', done:'已完成', handed:'已交接 · 待粘贴', failed:'未完成', canceled:'已取消'};
  let token = '', code = '', selected = '', polling = false, sending = false;
  let version = 0, notice, online = false, requested = 0, lastJobs = [];
  const cards = new Map();

  function remember(value) {
    token = value;
    try {
      if (token) sessionStorage.setItem(key, token);
      else sessionStorage.removeItem(key);
    } catch { /* 禁用存储的浏览器仅在本页保留会话 */ }
  }

  function tell(text) {
    clearTimeout(notice);
    $('toast').textContent = text;
    $('toast').hidden = false;
    notice = setTimeout(() => { $('toast').hidden = true; }, 2400);
  }
  function message(id, text) {
    $(id).hidden = !text;
    $(id).textContent = text;
  }
  function connectLabel(text, state = '') {
    $('connection').textContent = text;
    $('connection').className = state;
    online = state === 'online';
    validate();
    checkChat();
  }
  function pairPage(title, detail, retry = false) {
    document.body.classList.remove('chatMode');
    $('workspace').hidden = true;
    $('pairPanel').hidden = false;
    $('pairTitle').textContent = title;
    $('pairDetail').textContent = detail;
    $('retry').hidden = !retry;
    $('toast').hidden = true;
  }
  function expired(reason) {
    version++;
    resetPairChat();
    remember('');
    code = '';
    $('jobs').replaceChildren();
    cards.clear();
    lastJobs = [];
    connectLabel('未连接', 'lost');
    pairPage('请重新扫码', reason || '请在 Mac 上重新生成二维码，再用手机扫描。');
  }

  async function api(path, body) {
    const stop = new AbortController();
    const timeout = setTimeout(() => stop.abort(), path === 'mobile-chat' ? 72000 : path === 'mobile-history' ? 32000 : 8500);
    const headers = {};
    if (token && path !== 'pair') headers.Authorization = 'Bearer ' + token;
    if (body) headers['Content-Type'] = 'application/json';
    let response, data;
    try {
      response = await fetch('/api/' + path, {
        method:body ? 'POST' : 'GET', headers, cache:'no-store', redirect:'error',
        body:body ? JSON.stringify(body) : undefined, signal:stop.signal
      });
      data = await response.json().catch(() => null);
    } catch {
      throw new Error(stop.signal.aborted ? '连接 Mac 超时' : '暂时连不上 Mac');
    } finally { clearTimeout(timeout); }
    if (!response.ok || !data || data.error) {
      const error = new Error(data?.error || '无法读取 Mac 返回的内容');
      error.status = response.status;
      throw error;
    }
    return data;
  }
  function authError(err) { return err.status === 401 || err.status === 403; }

  function validate() {
    const text = $('prompt').value;
    const size = Array.from(text).length;
    $('counter').textContent = size + ' / 8000';
    $('counter').classList.toggle('limit', size > 8000);
    $('submit').disabled = !online || !selected || !text.trim() || size > 8000 || sending;
    $('submit').querySelector('span').textContent = sending ? '正在发送' : '发送任务';
    $('prompt').readOnly = sending;
    for (const b of document.querySelectorAll('#examples button')) b.disabled = sending;
    for (const b of picker.values()) {
      b.disabled = sending || b.dataset.available !== 'yes';
      b.setAttribute('aria-pressed', String(selected === b.dataset.id));
    }
    const tool = tools.get(selected);
    const hint = !tool ? '' : tool.handoff
      ? '在 Mac 上确认后，任务会复制到剪贴板并打开 ' + tool.name + '。请手动粘贴发送，结果仅在电脑上查看。'
      : '在 Mac 上确认后开始执行，结果会自动返回这里。';
    if ($('mode').textContent !== hint) $('mode').textContent = hint;
  }

  function renderEngines(engines) {
    tools = new Map(engines.map(e => [e.id, e]));
    for (const [id, button] of picker) {
      if (!tools.has(id)) {
        button.remove();
        picker.delete(id);
      }
    }
    engines.forEach((e,i) => {
      let b = picker.get(e.id);
      if (!b) {
        b = $('engineTemplate').content.firstElementChild.cloneNode(true);
        b.dataset.id = e.id;
        b.addEventListener('click', () => {
          selected = b.dataset.id;
          message('issue', '');
          validate();
        });
        picker.set(e.id, b);
      }
      if ($('engines').children[i] !== b) $('engines').insertBefore(b, $('engines').children[i] || null);
      b.dataset.available = e.available ? 'yes' : 'no';
      b.title = e.info || '';
      b.querySelector('strong').textContent = e.name || e.id;
      b.querySelector('small').textContent = e.available ? (e.handoff ? '手动交接' : '自动执行') : '暂不可用';
    });
    if (!tools.get(selected)?.available) selected = engines.find(e => e.available)?.id || '';
    message('toolAlert', selected ? '' : '这台 Mac 暂无可用工具，请在电脑上检查应用是否已安装。');
    validate();
  }

  async function copy(text) {
    try {
      if (navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(text);
      } else {
        // 局域网 HTTP 页面通常没有异步剪贴板权限。
        const box = document.createElement('textarea');
        box.value = text;
        box.readOnly = true;
        box.className = 'clipboard';
        document.body.append(box);
        try {
          box.select();
          box.setSelectionRange(0, text.length);
          if (!document.execCommand('copy')) throw new Error();
        } finally { box.remove(); }
      }
      tell('结果已复制');
    } catch { tell('请长按结果文字复制'); }
  }
  function renderJobs(jobs) {
    lastJobs = jobs;
    const next = new Set(jobs.map(j => j.id));
    for (const [id, item] of cards) {
      if (!next.has(id)) { item.remove(); cards.delete(id); }
    }
    jobs.forEach((j,i) => {
      let item = cards.get(j.id);
      if (!item) {
        item = $('jobTemplate').content.firstElementChild.cloneNode(true);
        cards.set(j.id, item);
        item.querySelector('.copy').addEventListener('click', () => copy(item.querySelector('.result').textContent));
        item.querySelector('.backToAmoo').addEventListener('click', () => {
          if (!allowed || action) return;
          if (input.value.trim() && !confirm('用这个结果替换未发送的 Amoo 草稿？')) return;
          input.value = '请帮我核对这份 ' + item.querySelector('.appName').textContent +
            ' 的执行结果，给出下一步建议。\n\n' + item.querySelector('.result').textContent;
          input.dispatchEvent(new Event('input'));
          selectView('chat');
          input.focus();
        });
        item.querySelector('.promptText').textContent = j.prompt;
        const date = new Date(j.created);
        if (!Number.isNaN(date.getTime())) {
          item.querySelector('time').textContent = date.toLocaleString('zh-CN',{
            month:'numeric', day:'numeric', hour:'2-digit', minute:'2-digit', hour12:false
          });
        }
        item.querySelector('details').open = i === 0 && !!j.result;
      }
      if ($('jobs').children[i] !== item) $('jobs').insertBefore(item, $('jobs').children[i] || null);
      const engine = tools.get(j.engine);
      const name = engine?.name || j.engine || 'Mac';
      item.querySelector('.appName').textContent = name;
      const badge = item.querySelector('.badge');
      const status = Object.hasOwn(labels, j.status) ? j.status : 'pending';
      if (item.dataset.status !== status) {
        if (item.dataset.status && i === 0 && j.result) item.querySelector('details').open = true;
        item.dataset.status = status;
        badge.className = 'badge ' + status;
        badge.textContent = labels[status];
      }
      const result = item.querySelector('.result');
      const text = status === 'handed' ? '任务已复制到 Mac 剪贴板。请在 ' + name + ' 中粘贴并发送，结果不会自动返回手机。' :
        j.result || (status === 'pending' ? '请到 Mac 上确认这条任务。' :
        status === 'running' ? (engine?.handoff ? '正在 Mac 上打开 ' + name + '。' : 'Mac 正在执行，完成后会自动更新。') :
        status === 'canceled' ? '这条任务已取消。' : '没有返回文字。');
      if (result.textContent !== text) result.textContent = text;
      item.querySelector('.copy').hidden = !j.result || status === 'handed';
      const back = item.querySelector('.backToAmoo');
      back.hidden = !allowed || !j.result || status !== 'done';
      back.disabled = !!action;
    });
    $('empty').hidden = jobs.length > 0;
    $('count').textContent = jobs.length || '';
  }

  let view = '', allowed = false, hasChat = false, chatStamp = 0, action = '';
  let historyRequest = null, transcript = [], pendingTurn = null;
  const scroll = $('chatScroll'), input = $('chatPrompt');

  function resizeChat() {
    if (!document.body.classList.contains('chatMode')) return;
    if (window.visualViewport) document.body.style.setProperty('--screen', window.visualViewport.height + 'px');
    input.style.height = 'auto';
    input.style.height = input.scrollHeight + 'px';
  }

  function checkChat() {
    const text = input.value.trim(), tooLong = Array.from(text).length > 8000;
    $('chatSend').disabled = !online || !allowed || !text || tooLong || !!action;
    $('chatNew').disabled = !online || !hasChat || !!action;
    input.readOnly = !!action;
    if (tooLong) message('chatError', '每条消息最多 8000 字，请精简后再发送。');
    for (const button of document.querySelectorAll('[data-transfer]')) {
      button.disabled = sending || !tools.get(button.dataset.transfer)?.available;
    }
    for (const button of document.querySelectorAll('#jobs .backToAmoo')) button.disabled = !!action;
  }

  function showChat() {
    $('welcome').hidden = hasChat || !!action;
    message('pendingBubble', pendingTurn?.text || '');
    let status = '';
    if (action) status = action === 'new' ? '正在新建对话…' : '正在发送…';
    else if (pendingTurn) status = pendingTurn.queued ? '消息已排队，等待 Amoo 接收…' : '正在同步这条消息…';
    else if (hasChat && !transcript.length) status = '正在读取对话…';
    else if (transcript.at(-1)?.role === 'user') status = '等待 Amoo 回复…';
    message('chatStatus', status);
    checkChat();
  }

  function clearThread() {
    transcript = [];
    hasChat = false;
    pendingTurn = null;
    $('chatLog').replaceChildren();
    input.value = '';
    message('chatError', '');
    message('chatSyncError', '');
    showChat();
  }

  function resetPairChat() {
    view = action = '';
    allowed = false;
    chatStamp++;
    historyRequest = null;
    clearThread();
  }

  function selectView(name) {
    view = name;
    const chat = name === 'chat';
    $('chatPage').hidden = !chat;
    $('taskPage').hidden = chat;
    $('chatTab').setAttribute('aria-pressed', String(chat));
    $('taskTab').setAttribute('aria-pressed', String(!chat));
    $('chatLocked').hidden = allowed;
    $('chatRoom').hidden = !allowed;
    document.body.classList.toggle('chatMode', chat && allowed);
    window.scrollTo(0, 0);
    resizeChat();
    if (chat && allowed) {
      showChat();
      scroll.scrollTop = hasChat ? scroll.scrollHeight : 0;
      syncChat();
    }
  }

  function updateChatState(state, stamp) {
    $('chatDevice').textContent = '通过 ' + (state.machine || 'Mac') + ' 连接';
    const prev = allowed;
    allowed = state.amoo === true;
    if (!allowed && prev) resetPairChat();
    if (allowed && !action && stamp === chatStamp) {
      if (hasChat && state.hasChat === false) clearThread();
      hasChat = state.hasChat === true;
    }
    checkChat();
    if (!view || prev !== allowed) selectView(allowed ? 'chat' : 'tasks');
    else if (view === 'chat' && allowed) syncChat();
  }

  function transfer(id, text) {
    if (sending || !tools.get(id)?.available) return;
    const draft = $('prompt');
    if (draft.value.trim() && draft.value !== text && !confirm('用这条回答替换现有任务草稿？')) return;
    selected = id;
    draft.value = text;
    message('issue', Array.from(text).length > 8000 ? '回答超过 8000 字，请精简后再发送。' : '');
    validate();
    selectView('tasks');
    tell('已填入 ' + tools.get(id).name + ' 任务，请核对后发送');
  }

  function renderChat(lines) {
    if (!Array.isArray(lines)) throw new Error('暂时无法读取对话');
    const rows = lines.filter(m => ['user','assistant'].includes(m?.role) && typeof m.text === 'string' && m.text.trim());
    if (rows.length === transcript.length && rows.every((m,i) => m.role === transcript[i].role && m.text === transcript[i].text)) return;
    const follow = scroll.scrollHeight - scroll.scrollTop - scroll.clientHeight < 76;
    const log = $('chatLog');
    rows.forEach((m,i) => {
      if (transcript[i]?.role === m.role && transcript[i].text === m.text) return;
      const turn = $('turnTemplate').content.firstElementChild.cloneNode(true);
      turn.classList.add(m.role);
      turn.querySelector('.chatText').textContent = m.text;
      if (m.role === 'user') turn.querySelector('.answerActions').remove();
      else {
        turn.querySelector('.copyAnswer').addEventListener('click', () => copy(m.text));
        for (const b of turn.querySelectorAll('[data-transfer]')) {
          b.addEventListener('click', () => transfer(b.dataset.transfer, m.text));
        }
      }
      if (log.children[i]) log.children[i].replaceWith(turn);
      else log.append(turn);
    });
    while (log.children.length > rows.length) log.lastElementChild.remove();
    if (pendingTurn && rows.some((m,i) => m.role === 'user' && m.text.trim() === pendingTurn.text &&
        (transcript[i]?.role !== 'user' || transcript[i].text !== m.text))) pendingTurn = null;
    transcript = rows;
    showChat();
    if (follow) scroll.scrollTop = scroll.scrollHeight;
  }

  function syncChat() {
    if (!online || !allowed || !hasChat || action || historyRequest || view !== 'chat' || document.hidden) return;
    const epoch = version;
    historyRequest = api('mobile-history', {}).then(lines => {
      if (epoch !== version) return;
      renderChat(lines);
      message('chatSyncError', '');
    }).catch(err => {
      if (epoch !== version) return;
      if (authError(err)) return expired(err.message);
      message('chatSyncError', err.message + '。稍后自动刷新。');
    }).finally(() => {
      if (epoch === version) historyRequest = null;
    });
  }

  async function changeThread(kind) {
    const fresh = kind === 'new';
    if (action || !online || !allowed || (fresh ? $('chatNew') : $('chatSend')).disabled) return;
    if (fresh && !confirm('开始新对话？本页将切换到空白对话，手机上的原记录会保留。')) return;
    const epoch = version, text = input.value.trim();
    action = kind;
    chatStamp++;
    message('chatError', '');
    showChat();
    scroll.scrollTop = scroll.scrollHeight;
    try {
      // The Mac accepts only one read or write per paired conversation.
      await historyRequest;
      if (epoch !== version || !allowed) return;
      const ack = await api(fresh ? 'mobile-new' : 'mobile-chat', fresh ? {} : {prompt:text});
      if (epoch !== version) return;
      if (fresh) {
        if (ack.ok !== true) throw new Error('未收到新对话确认');
        clearThread();
      } else {
        if (typeof ack.queued !== 'boolean') throw new Error('未收到发送确认');
        input.value = '';
        hasChat = true;
        pendingTurn = {text, queued:ack.queued};
      }
    } catch (err) {
      if (epoch !== version) return;
      if (authError(err)) return expired(err.message);
      message('chatError', err.status ? err.message : err.message + '。请先核对对话，避免重复发送。');
    } finally {
      if (epoch === version) {
        action = '';
        chatStamp++;
        resizeChat();
        showChat();
        scroll.scrollTop = hasChat ? scroll.scrollHeight : 0;
        syncChat();
      }
    }
  }

  $('chatTab').addEventListener('click', () => selectView('chat'));
  $('taskTab').addEventListener('click', () => selectView('tasks'));
  $('backToTasks').addEventListener('click', () => selectView('tasks'));
  $('chatNew').addEventListener('click', () => changeThread('new'));
  $('chatComposer').addEventListener('submit', event => {
    event.preventDefault();
    changeThread('send');
  });
  input.addEventListener('input', () => {
    message('chatError', '');
    resizeChat();
    checkChat();
  });
  for (const b of document.querySelectorAll('[data-idea]')) b.addEventListener('click', () => {
    if (input.value.trim() && !Object.values(samples).includes(input.value) && !confirm('用示例替换当前内容？')) return;
    input.value = samples[b.dataset.idea];
    input.dispatchEvent(new Event('input'));
    input.focus();
  });
  window.visualViewport?.addEventListener('resize', resizeChat);

  async function refresh(manual = false) {
    if (!token || polling || sending) return;
    const epoch = version, seq = ++requested, stamp = chatStamp;
    polling = true;
    if (manual) $('refresh').classList.add('busy');
    try {
      const state = await api('state');
      if (epoch !== version || seq !== requested) return;
      connectLabel('已连接', 'online');
      $('machine').textContent = state.machine || 'Mac';
      $('pairPanel').hidden = true;
      $('workspace').hidden = false;
      message('offline', '');
      renderEngines(state.engines || []);
      updateChatState(state, stamp);
      renderJobs(state.jobs || []);
      if (manual) tell('任务已更新');
    } catch (err) {
      if (epoch !== version || seq !== requested) return;
      if (authError(err)) return expired(err.message);
      connectLabel('连接中断', 'lost');
      const hint = err.message + '。请检查同一 Wi-Fi 下的 Mac 是否已开启连接，稍后将自动重试。';
      if ($('workspace').hidden) pairPage('正在重新连接', hint, true);
      else message('offline', hint);
    } finally {
      if (epoch === version) {
        polling = false;
        $('refresh').classList.remove('busy');
      }
    }
  }

  async function start() {
    if (location.hash.length > 1) {
      code = location.hash.slice(1);
      history.replaceState(null, '', location.pathname);
      version++;
      resetPairChat();
      polling = false;
      remember('');
      cards.clear();
      lastJobs = [];
      selected = '';
      $('jobs').replaceChildren();
      $('prompt').value = '';
      message('issue', '');
    }
    if (code) {
      const epoch = version;
      connectLabel('正在配对');
      pairPage('正在连接 Mac', '请保持手机与 Mac 在同一局域网。');
      try {
        const result = await api('pair', {code});
        if (epoch !== version) return;
        if (!result.token) return expired();
        remember(result.token);
        code = '';
      } catch (err) {
        if (epoch !== version) return;
        if (authError(err)) return expired(err.message);
        connectLabel('未连接', 'lost');
        pairPage('暂时无法配对', err.message + '。请检查 Wi-Fi，或在电脑上重新生成二维码。', true);
        return;
      }
    }
    if (!token) {
      connectLabel('未连接');
      pairPage('扫码连接 Mac', '请将手机和 Mac 连到同一 Wi-Fi，再扫描 Amoo Desk 生成的二维码。');
      return;
    }
    await refresh();
  }

  for (const button of document.querySelectorAll('#examples button')) button.addEventListener('click', () => {
    const prompt = $('prompt');
    if (prompt.value.trim() && !Object.values(samples).includes(prompt.value) && !confirm('用示例替换当前内容？')) return;
    prompt.value = samples[button.dataset.sample];
    prompt.focus();
    validate();
  });
  $('prompt').addEventListener('input', validate);
  $('composer').addEventListener('submit', async event => {
    event.preventDefault();
    if ($('submit').disabled) return;
    const epoch = version;
    ++requested;
    sending = true;
    validate();
    message('issue','');
    try {
      const job = await api('jobs', {engine:selected, prompt:$('prompt').value.trim()});
      if (epoch !== version) return;
      $('prompt').value = '';
      $('prompt').blur();
      tell('任务已发送，请在 Mac 上确认');
      // Mac 已确认接收，即使后续轮询离线，也保留已提交的记录。
      if (job?.id) renderJobs([job, ...lastJobs.filter(j => j.id !== job.id)]);
    } catch (err) {
      if (epoch !== version) return;
      if (authError(err)) return expired(err.message);
      message('issue', err.status ? err.message : err.message + '。请先核对下方任务列表，避免重复发送。');
    } finally {
      sending = false;
      validate();
      if (epoch === version) refresh();
    }
  });
  $('refresh').addEventListener('click', () => refresh(true));
  $('retry').addEventListener('click', start);
  document.addEventListener('visibilitychange', () => { if (!document.hidden) refresh(); });
  window.addEventListener('hashchange', start);
  try { token = sessionStorage.getItem(key) || ''; } catch {}
  setInterval(() => { if (!document.hidden) refresh(); }, 3000);
  start();
})();
