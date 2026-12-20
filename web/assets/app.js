/* Weather Big Screen frontend — vanilla JS, no external dependencies. */
(function () {
  'use strict';

  const $ = (sel, root = document) => root.querySelector(sel);
  const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));

  const ICON_GROUPS = new Set([
    'sunny', 'clear-night', 'partly-cloudy', 'partly-cloudy-night', 'cloudy',
    'fog', 'drizzle', 'rain', 'heavy-rain', 'snow', 'thunder',
  ]);
  const LEVEL_LABELS = { severe: '严重', warning: '警示', watch: '关注', info: '提示' };
  const WEEKDAYS = ['周日', '周一', '周二', '周三', '周四', '周五', '周六'];
  const REFRESH_FALLBACK_SECONDS = 600;

  const state = {
    city: null,
    cities: [],
    defaultCity: 'wenzhou',
    data: null,
    sources: null,
    settings: null,
    activeSource: null,
    selectedDate: null,
    sourceFilter: null,
    drawerSelected: null,
    drawerTimer: null,
    drawerReturnFocus: null,
    loading: false,
    requestSeq: 0,
    refreshing: false,
    refreshTimer: null,
    nextRefreshAt: 0,
    chartGeom: null,
    resizeRaf: 0,
  };

  const el = {};

  document.addEventListener('DOMContentLoaded', init);

  function init() {
    cacheElements();
    bindEvents();
    startClock();
    setupResize();

    const params = new URLSearchParams(window.location.search);
    state.sourceFilter = params.get('source');
    state.city = params.get('city') || safeStorageGet('wb_city') || null;

    bootstrap();
  }

  function cacheElements() {
    const ids = [
      'screen', 'brandCity', 'clockTime', 'clockDate', 'sourceBtn', 'sourceDot',
      'sourceChipName', 'citySelect', 'refreshBtn', 'fullscreenBtn', 'fullscreenIcon',
      'todayLabel', 'todayIcon', 'todayTemp', 'todayCond', 'todaySub',
      'dataNotice', 'heroHeadline', 'heroRhythm',
      'statMax', 'statMaxSub', 'statMin', 'statMinSub', 'statPop', 'statPopSub', 'statUV', 'statUVSub',
      'dayCards', 'chartSub', 'chartBody', 'trendChart', 'chartEmpty',
      'updatedShort', 'forecastRows', 'riskSub', 'riskList',
      'attributionText', 'cacheState', 'nextRefresh',
      'loadingVeil', 'loadingSub', 'errorVeil', 'errorMessage', 'errorAttempts', 'errorRetryBtn', 'errorMockBtn',
      'drawerOverlay', 'drawerClose', 'drawerCancel', 'drawerApply', 'sourceList', 'configForm',
      'drawerFallback', 'storageNote', 'drawerError', 'drawerPickedName', 'toastStack', 'chartTip',
    ];
    ids.forEach((id) => { el[id] = document.getElementById(id); });
  }

  function bindEvents() {
    el.sourceBtn.addEventListener('click', openDrawer);
    el.refreshBtn.addEventListener('click', manualRefresh);
    el.fullscreenBtn.addEventListener('click', toggleFullscreen);
    el.citySelect.addEventListener('change', changeCity);

    el.dayCards.addEventListener('click', (evt) => {
      const card = evt.target.closest('.day-card');
      if (card) selectDate(card.dataset.date);
    });
    el.forecastRows.addEventListener('click', (evt) => {
      const row = evt.target.closest('.ft-row');
      if (row) selectDate(row.dataset.date);
    });
    el.forecastRows.addEventListener('keydown', (evt) => {
      if (evt.key !== 'Enter' && evt.key !== ' ') return;
      const row = evt.target.closest('.ft-row');
      if (row) { evt.preventDefault(); selectDate(row.dataset.date); }
    });

    el.chartBody.addEventListener('pointermove', onChartPointerMove);
    el.chartBody.addEventListener('pointerleave', onChartPointerLeave);
    el.chartBody.addEventListener('click', onChartClick);

    el.drawerClose.addEventListener('click', closeDrawer);
    el.drawerCancel.addEventListener('click', closeDrawer);
    el.drawerOverlay.addEventListener('click', (evt) => {
      if (evt.target === el.drawerOverlay) closeDrawer();
    });
    el.drawerApply.addEventListener('click', applySettings);
    el.sourceList.addEventListener('click', (evt) => {
      const card = evt.target.closest('.source-card');
      if (card) selectDrawerSource(card.dataset.id);
    });
    el.sourceList.addEventListener('keydown', (evt) => {
      if (evt.key !== 'Enter' && evt.key !== ' ') return;
      const card = evt.target.closest('.source-card');
      if (card) { evt.preventDefault(); selectDrawerSource(card.dataset.id); }
    });
    el.configForm.addEventListener('input', () => { el.drawerError.hidden = true; });
    el.configForm.addEventListener('change', () => { el.drawerError.hidden = true; });
    document.addEventListener('keydown', (evt) => {
      if (el.drawerOverlay.hidden) return;
      if (evt.key === 'Escape') closeDrawer();
      else if (evt.key === 'Tab') trapDrawerFocus(evt);
    });

    el.errorRetryBtn.addEventListener('click', () => { el.errorVeil.hidden = true; bootstrap(); });
    el.errorMockBtn.addEventListener('click', useDemoData);

    document.addEventListener('fullscreenchange', syncFullscreenButton);
    document.addEventListener('visibilitychange', () => {
      if (!document.hidden && state.data && state.nextRefreshAt && Date.now() >= state.nextRefreshAt && !state.loading) {
        loadWeather({ force: true, reason: 'auto' }).catch(() => {});
      }
    });
  }

  /* ------------------------------------------------------------------ API */

  async function api(path, options = {}) {
    const controller = new AbortController();
    const timer = window.setTimeout(() => controller.abort(), 60000);
    try {
      const response = await fetch(path, {
        ...options,
        signal: controller.signal,
        headers: { Accept: 'application/json', ...(options.headers || {}) },
      });
      const text = await response.text();
      let payload = null;
      if (text) {
        try { payload = JSON.parse(text); } catch (_) { payload = null; }
      }
      if (!response.ok) {
        const info = payload && payload.error ? payload.error : null;
        const err = new Error((info && info.message) || `请求失败（HTTP ${response.status}）`);
        err.code = info && info.code;
        err.details = info && info.details;
        err.status = response.status;
        throw err;
      }
      if (payload === null) throw new Error('服务返回了无法解析的数据');
      return payload;
    } catch (err) {
      if (err && err.name === 'AbortError') throw new Error('请求超时，请稍后重试');
      throw err;
    } finally {
      window.clearTimeout(timer);
    }
  }

  /* -------------------------------------------------------------- Bootstrap */

  async function bootstrap() {
    showLoading(true);
    el.errorVeil.hidden = true;
    try {
      const [citiesResp, sourcesResp] = await Promise.all([
        api('/api/v1/cities'),
        api('/api/v1/sources'),
      ]);
      state.cities = Array.isArray(citiesResp.items) ? citiesResp.items : [];
      state.defaultCity = citiesResp.default || 'wenzhou';
      state.sources = sourcesResp;
      if (!state.city || !state.cities.some((c) => c.id === state.city)) {
        state.city = state.defaultCity;
      }
      if (state.sourceFilter) {
        const wanted = (state.sources.items || []).find((i) => i.id === state.sourceFilter);
        if (!wanted || !wanted.configured) {
          state.sourceFilter = null;
          removeUrlParam('source');
        }
      }
      populateCitySelect();
      await loadWeather({ force: false, reason: 'init', hardError: true });
    } catch (err) {
      showError(err);
    } finally {
      showLoading(false);
      el.loadingSub.textContent = '首次加载可能需要几秒，请稍候…';
    }
  }

  async function loadWeather({ force = false, reason = 'init', hardError = false } = {}) {
    if (state.loading && !['city', 'source', 'init'].includes(reason)) return null;
    const seq = ++state.requestSeq;
    state.loading = true;
    if (['manual', 'source', 'auto'].includes(reason)) setRefreshing(true);
    try {
      const params = new URLSearchParams({ city: state.city, days: '7' });
      if (state.sourceFilter) params.set('source', state.sourceFilter);
      if (force) params.set('refresh', '1');
      const data = await api('/api/v1/weather?' + params.toString());
      if (seq !== state.requestSeq) return null;
      if (!data || !Array.isArray(data.days) || data.days.length === 0) {
        throw new Error('数据源返回了空的预报结果');
      }
      state.data = data;
      state.activeSource = data.meta.active_source || data.source.id;
      const dates = data.days.map((d) => d.date);
      if (!state.selectedDate || !dates.includes(state.selectedDate)) {
        const today = data.days.find((d) => d.is_today) || data.days[0];
        state.selectedDate = today ? today.date : null;
      }
      el.errorVeil.hidden = true;
      renderAll();
      scheduleAutoRefresh();
      if (reason === 'manual') toast(`已更新 · ${data.source.name}`, 'success');
      return data;
    } catch (err) {
      if (seq !== state.requestSeq) return null;
      if (hardError || !state.data || reason === 'init' || reason === 'city') {
        showError(err);
      } else {
        toast('刷新失败：' + err.message, 'error');
        scheduleAutoRefresh(120);
      }
      throw err;
    } finally {
      if (seq === state.requestSeq) {
        state.loading = false;
        setRefreshing(false);
      }
    }
  }

  function manualRefresh() {
    if (state.loading) return;
    clearTimeout(state.refreshTimer);
    loadWeather({ force: true, reason: 'manual' }).catch(() => {});
  }

  async function changeCity() {
    const next = el.citySelect.value;
    if (!next || next === state.city) return;
    state.city = next;
    state.selectedDate = null;
    safeStorageSet('wb_city', next);
    setUrlParam('city', next);
    clearTimeout(state.refreshTimer);
    showLoading(true);
    el.loadingSub.textContent = '正在切换城市并获取最新预报…';
    try {
      await loadWeather({ force: false, reason: 'city', hardError: true });
    } catch (_) {
      // showError has already surfaced the failure.
    } finally {
      showLoading(false);
      el.loadingSub.textContent = '首次加载可能需要几秒，请稍候…';
    }
  }

  async function useDemoData() {
    el.errorMockBtn.disabled = true;
    try {
      await api('/api/v1/source', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ source: 'mock' }),
      });
      state.sourceFilter = null;
      removeUrlParam('source');
      el.errorVeil.hidden = true;
      await bootstrap();
    } catch (err) {
      toast('切换演示数据失败：' + err.message, 'error');
    } finally {
      el.errorMockBtn.disabled = false;
    }
  }

  /* ---------------------------------------------------------------- Render */

  function renderAll() {
    if (!state.data) return;
    renderHeader();
    renderToday();
    renderHeroCopy();
    renderStats();
    renderDayCards();
    renderTable();
    renderRisk();
    renderFooter();
    renderSourceChip();
    updateChartSub();
    state.chartGeom = null;
    window.requestAnimationFrame(() => {
      if (state.data) drawChart(true);
    });
  }

  function renderHeader() {
    const loc = state.data.location;
    el.brandCity.textContent = loc.name;
    document.title = `${loc.name} · 未来七天天气`;
    if (state.cities.some((c) => c.id === state.city)) el.citySelect.value = state.city;
  }

  function renderToday() {
    const data = state.data;
    const today = data.days.find((d) => d.is_today) || data.days[0];
    const cur = data.current;
    let temp, cond, icon, sub;
    if (cur) {
      temp = cur.temp_c;
      cond = cur.condition || today.condition;
      icon = cur.icon || today.icon;
      sub = `体感 ${fmtTemp(cur.feels_like_c)}° · 今日 ${fmtTemp(today.temp_max_c)}° / ${fmtTemp(today.temp_min_c)}° · 湿度 ${Math.round(cur.humidity_pct)}%`;
    } else {
      temp = today.temp_max_c;
      cond = today.condition;
      icon = today.icon;
      sub = `最低 ${fmtTemp(today.temp_min_c)}° · 降水 ${fmtPop(today.precip_prob)} · ${today.wind_dir} ${today.wind_scale}`;
    }
    el.todayLabel.textContent = `今日天气 · ${cnDate(today.date)} ${today.weekday}`;
    el.todayIcon.innerHTML = weatherIcon(icon);
    el.todayTemp.textContent = fmtTemp(temp);
    el.todayCond.textContent = cond;
    el.todayCond.title = cond;
    el.todaySub.textContent = sub;
    el.todaySub.title = sub;
  }

  function renderHeroCopy() {
    const sum = state.data.summary;
    const meta = state.data.meta;
    el.heroHeadline.textContent = sum.headline || '本周天气概览';
    el.heroHeadline.title = sum.headline || '';
    el.heroRhythm.textContent = sum.rhythm || '';
    el.heroRhythm.title = sum.rhythm || '';

    let notice = '';
    if (meta.fallback) notice = `已回退 · ${state.data.source.name}`;
    else if (meta.stale) notice = `缓存数据 · ${state.data.source.name}`;
    else if (meta.cached) notice = '缓存命中';
    el.dataNotice.hidden = !notice;
    el.dataNotice.textContent = notice;
    el.dataNotice.title = meta.warning || (meta.cached ? `缓存于 ${formatAge(meta.cache_age_seconds)}前` : '');
  }

  function renderStats() {
    const stats = state.data.summary.stats;
    const days = state.data.days;
    el.statMax.textContent = `${fmtTemp(stats.max_temp_c)}°`;
    el.statMaxSub.textContent = `${shortDate(stats.max_temp_date)} ${weekdayOf(stats.max_temp_date, days)}`;
    el.statMin.textContent = `${fmtTemp(stats.min_temp_c)}°`;
    el.statMinSub.textContent = `${shortDate(stats.min_temp_date)} ${weekdayOf(stats.min_temp_date, days)}`;

    if (stats.max_precip_prob >= 0) {
      el.statPop.textContent = `${stats.max_precip_prob}%`;
      el.statPopSub.textContent = `${shortDate(stats.max_precip_date)} · ${stats.rainy_days} 天有雨`;
    } else {
      el.statPop.textContent = '—';
      el.statPopSub.textContent = `未提供概率 · ${stats.rainy_days} 天有雨`;
    }
    if (stats.max_uv >= 0) {
      el.statUV.textContent = fmtUV(stats.max_uv);
      el.statUVSub.textContent = `${shortDate(stats.max_uv_date)} · ${uvText(stats.max_uv)}`;
    } else {
      el.statUV.textContent = '—';
      el.statUVSub.textContent = '数据源未提供紫外线';
    }
  }

  function renderDayCards() {
    const days = state.data.days;
    el.dayCards.innerHTML = days.map((d, i) => {
      const selected = d.date === state.selectedDate;
      const classes = ['day-card'];
      if (d.is_today) classes.push('today');
      if (selected) classes.push('selected');
      const weekText = d.is_today ? `${d.weekday} · 今天` : d.weekday;
      const popText = d.precip_prob >= 0 ? `降水 ${d.precip_prob}%` : '降水 —';
      const uvTextDay = d.uv_index >= 0 ? `UV ${fmtUV(d.uv_index)}` : 'UV —';
      return `<li class="day-item"><button type="button" class="${classes.join(' ')}" data-date="${escapeAttr(d.date)}" style="--i:${i}" aria-pressed="${selected}">
        <span class="day-date">${shortDate(d.date)}</span>
        <span class="day-week">${escapeHTML(weekText)}</span>
        <span class="day-icon">${weatherIcon(d.icon)}</span>
        <span class="day-cond">${escapeHTML(d.condition)}</span>
        <span class="day-temp"><span class="hi">${fmtTemp(d.temp_max_c)}°</span><span class="sep">/</span><span class="lo">${fmtTemp(d.temp_min_c)}°</span></span>
        <span class="day-meta">${escapeHTML(popText)} · ${escapeHTML(uvTextDay)}</span>
      </button></li>`;
    }).join('');
  }

  function renderTable() {
    const days = state.data.days;
    el.forecastRows.innerHTML = days.map((d, i) => {
      const selected = d.date === state.selectedDate;
      const popPct = Math.max(0, Math.min(100, Number(d.precip_prob)));
      const popCell = d.precip_prob >= 0
        ? `<span class="pop-track" aria-hidden="true"><i style="width:${popPct}%"></i></span><span class="pop-num">${d.precip_prob}%</span>`
        : '<span class="pop-num none">—</span>';
      const uvClass = uvKey(d.uv_index);
      const uvLabel = d.uv_index >= 0 ? `${fmtUV(d.uv_index)} · ${uvText(d.uv_index)}` : '—';
      const dateLabel = `${d.weekday}${d.is_today ? ' · 今天' : ''}`;
      const windMain = `${d.wind_dir || ''}${d.wind_scale || ''}`.trim();
      const windSub = d.wind_speed_kmh > 0 ? `风速 ${Math.round(d.wind_speed_kmh)} km/h` : '';
      const cloth = d.clothing_advice || '—';
      const sun = d.sunscreen_advice || d.uv_advice || '—';
      return `<div class="ft-row${selected ? ' selected' : ''}" role="row" tabindex="0" aria-selected="${selected}" data-date="${escapeAttr(d.date)}" style="--i:${i}">
        <div class="ft-cell ft-date" role="cell"><b>${shortDate(d.date)}</b><small>${escapeHTML(dateLabel)}</small></div>
        <div class="ft-cell ft-weather" role="cell">${weatherIcon(d.icon)}<span class="cond">${escapeHTML(d.condition)}</span></div>
        <div class="ft-cell ft-temp" role="cell"><span class="hi">${fmtTemp(d.temp_max_c)}°</span><span class="slash">/</span><span class="lo">${fmtTemp(d.temp_min_c)}°</span></div>
        <div class="ft-cell ft-wind" role="cell"><span class="wind-main">${escapeHTML(windMain || '—')}</span>${windSub ? `<small>${escapeHTML(windSub)}</small>` : ''}</div>
        <div class="ft-cell ft-pop${d.precip_prob < 0 ? ' none' : ''}" role="cell">${popCell}</div>
        <div class="ft-cell ft-uv" role="cell" title="${escapeAttr(d.uv_advice || '')}"><span class="uv-badge uv-${uvClass}">${uvLabel}</span></div>
        <div class="ft-cell ft-cloth" role="cell"><span class="m-label">穿衣</span><span class="advice">${escapeHTML(cloth)}</span></div>
        <div class="ft-cell ft-sun" role="cell"><span class="m-label">防晒</span><span class="advice">${escapeHTML(sun)}</span></div>
      </div>`;
    }).join('');
  }

  function renderRisk() {
    const alerts = Array.isArray(state.data.summary.alerts) ? state.data.summary.alerts : [];
    el.riskSub.textContent = `共 ${alerts.length} 项 · 非官方预警`;
    el.riskSub.title = '风险提示根据预报数据自动识别；如有官方预警会优先展示。请以当地气象台发布为准。';
    if (!alerts.length) {
      el.riskList.innerHTML = '<div class="risk-empty">暂无风险提示</div>';
      return;
    }
    el.riskList.innerHTML = alerts.map((a) => {
      const level = ['severe', 'warning', 'watch', 'info'].includes(a.level) ? a.level : 'info';
      const badge = LEVEL_LABELS[level] || '提示';
      return `<div class="risk-item level-${level}">
        <span class="badge">${badge}</span>
        <p><b>${escapeHTML(a.title)}${a.official ? ' · 官方' : ''}：</b>${escapeHTML(a.text)}</p>
      </div>`;
    }).join('');
  }

  function renderFooter() {
    const data = state.data;
    const meta = data.meta;
    el.attributionText.textContent = `数据来源：${data.source.attribution || data.source.provider}`;
    el.attributionText.title = el.attributionText.textContent;
    let cacheText;
    if (meta.stale) cacheText = '缓存数据（已过期）';
    else if (meta.cached) cacheText = `缓存命中 · ${formatAge(meta.cache_age_seconds)}前`;
    else cacheText = `实时获取 · ${meta.latency_ms}ms`;
    if (meta.fallback) cacheText += ' · 已回退';
    el.cacheState.textContent = cacheText;
    el.updatedShort.textContent = `更新于 ${formatHMS(data.meta.fetched_at)}`;
  }

  function renderSourceChip() {
    const data = state.data;
    const meta = data.meta;
    const src = data.source;
    el.sourceChipName.textContent = src.name;
    el.sourceBtn.dataset.state = (meta.fallback || meta.stale) ? 'warn' : 'ok';
    const parts = [
      `数据源：${src.name}（${src.provider}）`,
      meta.cached ? `缓存 ${formatAge(meta.cache_age_seconds)}前` : `延迟 ${meta.latency_ms}ms`,
    ];
    if (meta.fallback) parts.push('已从首选源自动回退');
    if (meta.warning) parts.push(meta.warning);
    parts.push('点击设置数据源');
    el.sourceBtn.title = parts.join(' · ');
  }

  function updateChartSub() {
    const days = state.data.days;
    const selected = days.find((d) => d.date === state.selectedDate);
    if (selected) {
      el.chartSub.textContent = `已选 ${shortDate(selected.date)} ${selected.weekday} · ${selected.condition} · ${fmtTemp(selected.temp_max_c)}° / ${fmtTemp(selected.temp_min_c)}°`;
    } else {
      el.chartSub.textContent = '最高 / 最低气温（℃）与降水概率（%）';
    }
  }

  /* ----------------------------------------------------------- Interactions */

  function selectDate(date) {
    if (!state.data) return;
    const dates = state.data.days.map((d) => d.date);
    if (!dates.includes(date)) return;
    state.selectedDate = date;
    $$('.day-card', el.dayCards).forEach((card) => {
      const on = card.dataset.date === date;
      card.classList.toggle('selected', on);
      card.setAttribute('aria-pressed', on ? 'true' : 'false');
    });
    $$('.ft-row', el.forecastRows).forEach((row) => {
      const on = row.dataset.date === date;
      row.classList.toggle('selected', on);
      row.setAttribute('aria-selected', on ? 'true' : 'false');
    });
    updateChartSub();
    drawChart(false);
  }

  function toggleFullscreen() {
    if (!document.fullscreenElement) {
      const req = document.documentElement.requestFullscreen && document.documentElement.requestFullscreen();
      if (req && req.catch) req.catch(() => toast('浏览器阻止了全屏请求，可按 F11 进入全屏', 'error'));
    } else if (document.exitFullscreen) {
      document.exitFullscreen().catch(() => {});
    }
  }

  function syncFullscreenButton() {
    const on = !!document.fullscreenElement;
    if (el.fullscreenIcon) el.fullscreenIcon.setAttribute('href', on ? '#ui-compress' : '#ui-fullscreen');
    el.fullscreenBtn.title = on ? '退出全屏' : '进入全屏';
    el.fullscreenBtn.setAttribute('aria-label', on ? '退出全屏' : '全屏');
    if (state.data) window.requestAnimationFrame(() => drawChart(false));
  }

  function populateCitySelect() {
    el.citySelect.innerHTML = state.cities.map((c) => {
      const label = c.province && c.province !== c.name ? `${c.name} · ${c.province}` : c.name;
      return `<option value="${escapeAttr(c.id)}">${escapeHTML(label)}</option>`;
    }).join('');
    if (state.cities.some((c) => c.id === state.city)) el.citySelect.value = state.city;
  }

  /* ------------------------------------------------------- Settings drawer */

  async function openDrawer() {
    let settings;
    try {
      settings = await api('/api/v1/settings');
    } catch (err) {
      toast('无法读取数据源设置：' + err.message, 'error');
      return;
    }
    state.settings = settings;
    const visible = drawerSources(settings);
    state.drawerSelected = visible.some((i) => i.id === settings.active_source)
      ? settings.active_source
      : (visible[0] && visible[0].id) || null;
    state.drawerReturnFocus = document.activeElement;
    renderDrawer();
    clearTimeout(state.drawerTimer);
    el.drawerOverlay.hidden = false;
    document.body.classList.add('drawer-open');
    if ('inert' in el.screen) el.screen.inert = true;
    else el.screen.setAttribute('aria-hidden', 'true');
    window.requestAnimationFrame(() => {
      el.drawerOverlay.classList.add('open');
      el.drawerClose.focus({ preventScroll: true });
    });
  }

  function closeDrawer() {
    if (el.drawerOverlay.hidden) return;
    el.drawerOverlay.classList.remove('open');
    document.body.classList.remove('drawer-open');
    if ('inert' in el.screen) el.screen.inert = false;
    else el.screen.removeAttribute('aria-hidden');
    const target = state.drawerReturnFocus && document.contains(state.drawerReturnFocus)
      ? state.drawerReturnFocus : el.sourceBtn;
    state.drawerReturnFocus = null;
    if (target && target.focus) target.focus({ preventScroll: true });
    clearTimeout(state.drawerTimer);
    state.drawerTimer = window.setTimeout(() => { el.drawerOverlay.hidden = true; }, 220);
  }

  function trapDrawerFocus(evt) {
    const focusables = $$('button, select, input, [href], [tabindex]:not([tabindex="-1"])', el.drawerOverlay)
      .filter((node) => !node.disabled && !node.hidden && node.offsetParent !== null);
    if (!focusables.length) return;
    const first = focusables[0];
    const last = focusables[focusables.length - 1];
    if (evt.shiftKey && document.activeElement === first) {
      evt.preventDefault();
      last.focus();
    } else if (!evt.shiftKey && document.activeElement === last) {
      evt.preventDefault();
      first.focus();
    }
  }

  // The offline demo adapter remains in the server-side fallback chain, but is
  // not offered as a selectable data source in the settings drawer.
  function drawerSources(settings) {
    return (Array.isArray(settings && settings.sources) ? settings.sources : [])
      .filter((item) => item && item.id !== 'mock');
  }

  function selectDrawerSource(id) {
    const item = drawerSources(state.settings).find((i) => i.id === id);
    if (!item) return;
    state.drawerSelected = id;
    $$('.source-card', el.sourceList).forEach((card) => {
      const on = card.dataset.id === id;
      card.classList.toggle('selected', on);
      card.setAttribute('aria-checked', on ? 'true' : 'false');
    });
    $$('.source-form', el.configForm).forEach((form) => {
      form.hidden = form.dataset.source !== id;
    });
    el.drawerPickedName.textContent = item.name;
    el.drawerError.hidden = true;
  }

  function renderDrawer() {
    const s = state.settings;
    if (!s) return;
    const fields = Array.isArray(s.fields) ? s.fields : [];
    const bySource = new Map();
    fields.forEach((f) => {
      if (!bySource.has(f.source)) bySource.set(f.source, []);
      bySource.get(f.source).push(f);
    });
    const sources = drawerSources(s);

    el.sourceList.innerHTML = sources.map((item) => {
      const selected = state.drawerSelected === item.id;
      const tags = [];
      if (item.active) tags.push('<span class="tag current">当前生效</span>');
      if (item.demo) tags.push('<span class="tag demo">演示数据</span>');
      else if (item.requires_key) tags.push('<span class="tag key">需密钥</span>');
      else tags.push('<span class="tag free">免密钥</span>');
      if (!item.configured) tags.push('<span class="tag locked">待配置</span>');
      const health = sourceHealthInfo(item);
      return `<div class="source-card${selected ? ' selected' : ''}" role="radio" aria-checked="${selected}" tabindex="0" data-id="${escapeAttr(item.id)}">
        <span class="radio"></span>
        <div class="source-main">
          <div class="source-name-row"><b>${escapeHTML(item.name)}</b>${tags.join('')}</div>
          <p class="source-desc">${escapeHTML(item.description)}</p>
          <div class="source-health ${health.cls}"><span class="dot"></span><span>${escapeHTML(health.text)}</span></div>
        </div>
      </div>`;
    }).join('');

    el.configForm.innerHTML = sources.map((item) => {
      const itemFields = bySource.get(item.id) || [];
      let body;
      if (!itemFields.length) {
        body = '<p class="form-empty">该数据源没有可编辑的配置项。</p>';
      } else {
        body = itemFields.map(renderField).join('');
      }
      const badge = item.configured
        ? '<span class="form-badge ok">已配置</span>'
        : '<span class="form-badge warn">待配置</span>';
      const desc = item.description || item.config_hint || '';
      return `<div class="source-form" data-source="${escapeAttr(item.id)}"${state.drawerSelected === item.id ? '' : ' hidden'}>
        <div class="form-title-row"><b>${escapeHTML(item.name)}</b>${badge}</div>
        <p class="form-desc">${escapeHTML(desc)}</p>
        ${body}
      </div>`;
    }).join('');

    el.drawerFallback.checked = !!s.fallback_enabled;
    el.storageNote.textContent = s.persistent
      ? `设置保存在 ${s.settings_file || '本地设置文件'}，重启容器后仍然生效。`
      : '当前未启用设置持久化（WEATHER_SETTINGS_FILE 为空或为 none），重启后恢复为环境变量默认值。';
    el.drawerError.hidden = true;
    el.drawerError.textContent = '';

    const picked = sources.find((i) => i.id === state.drawerSelected);
    el.drawerPickedName.textContent = picked ? picked.name : '—';
    el.drawerApply.disabled = !picked;
    el.drawerApply.textContent = '保存并应用';
  }

  function renderField(f) {
    const inputId = 'field-' + String(f.flat_key).replace(/[^a-zA-Z0-9]+/g, '-');
    const required = f.required ? '<span class="req" title="必填">*</span>' : '';
    const help = f.help ? `<div class="field-help">${escapeHTML(f.help)}</div>` : '';
    if (f.secret) {
      const saved = f.has_value ? '<span class="saved-tag">已保存</span>' : '';
      const placeholder = f.has_value ? '已保存，留空保持不变' : (f.placeholder || '请输入');
      const clear = f.has_value
        ? `<label class="clear-row"><input type="checkbox" data-clear-key="${escapeAttr(f.flat_key)}">清除已保存的值</label>`
        : '';
      return `<div class="field">
        <label class="field-label" for="${inputId}">${escapeHTML(f.label)}${required}${saved}</label>
        <input class="field-input" id="${inputId}" data-flat-key="${escapeAttr(f.flat_key)}" data-secret="1" type="password" value="" placeholder="${escapeAttr(placeholder)}" autocomplete="new-password" spellcheck="false">
        ${help}${clear}
      </div>`;
    }
    return `<div class="field">
      <label class="field-label" for="${inputId}">${escapeHTML(f.label)}${required}</label>
      <input class="field-input" id="${inputId}" data-flat-key="${escapeAttr(f.flat_key)}" type="${f.type === 'url' ? 'url' : 'text'}" value="${escapeAttr(f.value || '')}" placeholder="${escapeAttr(f.placeholder || '')}" autocomplete="off" spellcheck="false">
      ${help}
    </div>`;
  }

  function sourceHealthInfo(item) {
    if (!item.configured) return { cls: '', text: '填写下方配置并保存后启用' };
    const h = item.health || {};
    if (h.status === 'ok') {
      const when = h.last_success ? ` · 上次成功 ${formatHMS(h.last_success)}` : '';
      return { cls: 'ok', text: `状态正常 · ${h.latency_ms || 0}ms${when}` };
    }
    if (h.status === 'error') {
      return { cls: 'error', text: `最近请求失败：${h.message || '未知错误'}` };
    }
    return { cls: '', text: '尚未请求 · 首次加载后更新健康状态' };
  }

  function collectSettingsPayload() {
    const fields = {};
    const clearSecrets = [];
    const cleared = {};
    $$('input[data-clear-key]', el.configForm).forEach((cb) => {
      if (cb.checked) cleared[cb.dataset.clearKey] = true;
    });
    $$('.field-input', el.configForm).forEach((input) => {
      const key = input.dataset.flatKey;
      const value = input.value.trim();
      if (input.dataset.secret === '1') {
        if (cleared[key]) { clearSecrets.push(key); return; }
        if (value !== '') fields[key] = value;
        return;
      }
      fields[key] = value;
    });
    Object.keys(cleared).forEach((key) => {
      if (!clearSecrets.includes(key)) clearSecrets.push(key);
    });
    return {
      active_source: state.drawerSelected,
      fallback_enabled: !!el.drawerFallback.checked,
      fields,
      clear_secrets: clearSecrets,
    };
  }

  async function applySettings() {
    if (!state.settings || !state.drawerSelected) return;
    el.drawerApply.disabled = true;
    el.drawerApply.textContent = '保存中…';
    el.drawerError.hidden = true;
    try {
      const res = await api('/api/v1/settings', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(collectSettingsPayload()),
      });
      state.settings = res.settings;
      state.sourceFilter = null;
      removeUrlParam('source');
      closeDrawer();
      clearTimeout(state.refreshTimer);
      toast(res.message || '设置已保存并生效', 'success');
      loadWeather({ force: true, reason: 'source', hardError: false }).catch(() => {});
    } catch (err) {
      el.drawerError.textContent = (err && err.message) || '保存失败，请检查配置后重试';
      el.drawerError.hidden = false;
      if (el.drawerError.scrollIntoView) el.drawerError.scrollIntoView({ block: 'nearest' });
    } finally {
      el.drawerApply.disabled = false;
      el.drawerApply.textContent = '保存并应用';
    }
  }

  /* ------------------------------------------------------------------ Chart */

  function setupResize() {
    const redraw = () => {
      window.cancelAnimationFrame(state.resizeRaf);
      state.resizeRaf = window.requestAnimationFrame(() => {
        if (!state.data) return;
        const g = state.chartGeom;
        const w = Math.round(el.chartBody.clientWidth);
        const h = Math.round(el.chartBody.clientHeight);
        if (g && g.W === w && g.H === h) return;
        drawChart(false);
      });
    };
    if (window.ResizeObserver) {
      const ro = new ResizeObserver(redraw);
      ro.observe(el.chartBody);
    }
    window.addEventListener('resize', redraw);
  }

  function niceStep(raw) {
    if (!(raw > 0)) return 1;
    const pow = Math.pow(10, Math.floor(Math.log10(raw)));
    const candidates = [1, 2, 2.5, 3, 4, 5, 6, 8, 10];
    for (const c of candidates) {
      if (c * pow >= raw) return c * pow;
    }
    return 10 * pow;
  }

  function smoothPath(pts) {
    if (!pts.length) return '';
    const f = (n) => n.toFixed(1);
    if (pts.length === 1) return `M${f(pts[0].x)},${f(pts[0].y)}`;
    let d = `M${f(pts[0].x)},${f(pts[0].y)}`;
    for (let i = 0; i < pts.length - 1; i++) {
      const p0 = pts[i - 1] || pts[i];
      const p1 = pts[i];
      const p2 = pts[i + 1];
      const p3 = pts[i + 2] || p2;
      const c1x = p1.x + (p2.x - p0.x) / 6;
      const c1y = p1.y + (p2.y - p0.y) / 6;
      const c2x = p2.x - (p3.x - p1.x) / 6;
      const c2y = p2.y - (p3.y - p1.y) / 6;
      d += ` C${f(c1x)},${f(c1y)} ${f(c2x)},${f(c2y)} ${f(p2.x)},${f(p2.y)}`;
    }
    return d;
  }

  function drawChart(animate) {
    const days = (state.data && state.data.days) || [];
    const svg = el.trendChart;
    el.chartTip.hidden = true;
    if (!days.length) {
      svg.innerHTML = '';
      el.chartEmpty.hidden = false;
      state.chartGeom = null;
      return;
    }
    const W = Math.round(el.chartBody.clientWidth);
    const H = Math.round(el.chartBody.clientHeight);
    if (W < 80 || H < 80) { state.chartGeom = null; return; }
    el.chartEmpty.hidden = true;

    const compact = W < 620;
    const padL = compact ? 34 : 44;
    const padR = compact ? 32 : 44;
    const padT = 24;
    const padB = compact ? 42 : 44;
    const plotW = W - padL - padR;
    const plotH = H - padT - padB;
    const baseY = padT + plotH;
    const highs = days.map((d) => d.temp_max_c);
    const lows = days.map((d) => d.temp_min_c);
    const step = niceStep((Math.max(...highs) - Math.min(...lows) + 3) / 4);
    const tMin = Math.floor((Math.min(...lows) - 1.5) / step) * step;
    const tMax = Math.ceil((Math.max(...highs) + 1.5) / step) * step;
    const ticks = [];
    for (let v = tMin; v <= tMax + 1e-6; v += step) ticks.push(Math.round(v * 100) / 100);

    let hiIdx = 0, loIdx = 0, popIdx = -1;
    highs.forEach((v, i) => { if (v > highs[hiIdx]) hiIdx = i; });
    lows.forEach((v, i) => { if (v < lows[loIdx]) loIdx = i; });
    days.forEach((d, i) => { if (d.precip_prob >= 0 && (popIdx < 0 || d.precip_prob > days[popIdx].precip_prob)) popIdx = i; });
    let chartLabel = `未来七天最高温、最低温与降水概率走势图：最高 ${fmtTemp(highs[hiIdx])}°（${shortDate(days[hiIdx].date)}），最低 ${fmtTemp(lows[loIdx])}°（${shortDate(days[loIdx].date)}）`;
    if (popIdx >= 0) chartLabel += `，降水概率最高 ${days[popIdx].precip_prob}%（${shortDate(days[popIdx].date)}）`;
    svg.setAttribute('aria-label', chartLabel);

    const n = days.length;
    const xs = days.map((_, i) => (n === 1 ? padL + plotW / 2 : padL + (plotW * i) / (n - 1)));
    const yT = (v) => padT + ((tMax - v) / (tMax - tMin)) * plotH;
    const popH = Math.min(plotH * 0.34, 96);
    const yPop = (p) => baseY - (Math.max(0, Math.min(100, p)) / 100) * popH;
    const selectedIdx = Math.max(0, days.findIndex((d) => d.date === state.selectedDate));
    const f = (v) => v.toFixed(1);

    let s = `<defs>
      <linearGradient id="chartLineHigh" x1="0" y1="0" x2="1" y2="0"><stop offset="0" stop-color="#dd7a5c"/><stop offset="1" stop-color="#c2410c"/></linearGradient>
      <linearGradient id="chartLineLow" x1="0" y1="0" x2="1" y2="0"><stop offset="0" stop-color="#5a9bd0"/><stop offset="1" stop-color="#1a6aa8"/></linearGradient>
      <linearGradient id="chartAreaHigh" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#c2410c" stop-opacity=".10"/><stop offset="1" stop-color="#c2410c" stop-opacity="0"/></linearGradient>
      <linearGradient id="chartAreaLow" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#1a6aa8" stop-opacity=".08"/><stop offset="1" stop-color="#1a6aa8" stop-opacity="0"/></linearGradient>
      <linearGradient id="chartBarGrad" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#6aa5ec" stop-opacity=".72"/><stop offset="1" stop-color="#6aa5ec" stop-opacity=".12"/></linearGradient>
    </defs>`;

    ticks.forEach((t) => {
      const y = yT(t);
      s += `<line class="grid-line" x1="${padL}" y1="${f(y)}" x2="${W - padR}" y2="${f(y)}"/>`;
      s += `<text class="axis-label" x="${padL - (compact ? 18 : 22)}" y="${f(y + 4)}" text-anchor="end">${fmtAxisTemp(t)}°</text>`;
    });
    [0, 50, 100].forEach((p) => {
      s += `<text class="axis-label pop-axis" x="${W - padR + (compact ? 13 : 17)}" y="${f(yPop(p) + 4)}" text-anchor="start">${p}%</text>`;
    });

    const barW = compact ? 16 : 22;
    days.forEach((d, i) => {
      if (d.precip_prob < 0) return;
      const h = baseY - yPop(d.precip_prob);
      if (h <= 0) return;
      const bh = Math.max(h, 2);
      s += `<rect class="pop-bar" x="${f(xs[i] - barW / 2)}" y="${f(baseY - bh)}" width="${barW}" height="${f(bh)}" rx="${Math.min(7, barW / 2)}" fill="url(#chartBarGrad)" style="--d:${i * 55}ms"/>`;
    });

    s += `<line class="selected-guide" x1="${f(xs[selectedIdx])}" y1="${padT - 5}" x2="${f(xs[selectedIdx])}" y2="${baseY}"/>`;

    const highPts = days.map((d, i) => ({ x: xs[i], y: yT(d.temp_max_c) }));
    const lowPts = days.map((d, i) => ({ x: xs[i], y: yT(d.temp_min_c) }));
    const highPath = smoothPath(highPts);
    const lowPath = smoothPath(lowPts);
    const areaHigh = `${highPath} L${f(xs[n - 1])},${f(baseY)} L${f(xs[0])},${f(baseY)} Z`;
    const areaLow = `${lowPath} L${f(xs[n - 1])},${f(baseY)} L${f(xs[0])},${f(baseY)} Z`;
    s += `<path class="area" d="${areaHigh}" fill="url(#chartAreaHigh)"/>`;
    s += `<path class="area" d="${areaLow}" fill="url(#chartAreaLow)"/>`;
    s += `<path class="trend-line" d="${highPath}" pathLength="1" stroke="url(#chartLineHigh)" style="--d:150ms"/>`;
    s += `<path class="trend-line" d="${lowPath}" pathLength="1" stroke="url(#chartLineLow)" style="--d:260ms"/>`;

    days.forEach((d, i) => {
      const sel = i === selectedIdx;
      s += `<text class="point-label hi${sel ? ' is-selected' : ''}" x="${f(xs[i])}" y="${f(yT(d.temp_max_c) - 11)}" text-anchor="middle">${fmtTemp(d.temp_max_c)}°</text>`;
      s += `<text class="point-label lo${sel ? ' is-selected' : ''}" x="${f(xs[i])}" y="${f(Math.min(yT(d.temp_min_c) + 20, baseY + 12))}" text-anchor="middle">${fmtTemp(d.temp_min_c)}°</text>`;
    });

    days.forEach((d, i) => {
      const sel = i === selectedIdx;
      const baseR = compact ? 4 : 4.6;
      const r = sel ? baseR + 1.8 : baseR;
      s += `<circle class="chart-point" data-idx="${i}" data-r="${r}" cx="${f(xs[i])}" cy="${f(yT(d.temp_max_c))}" r="${r}" fill="#ffffff" stroke="#c2410c" stroke-width="2.8"/>`;
      s += `<circle class="chart-point" data-idx="${i}" data-r="${r}" cx="${f(xs[i])}" cy="${f(yT(d.temp_min_c))}" r="${r}" fill="#ffffff" stroke="#1a6aa8" stroke-width="2.8"/>`;
    });

    s += `<line class="hover-line" x1="0" y1="${padT - 5}" x2="0" y2="${baseY}" hidden/>`;

    days.forEach((d, i) => {
      const sel = i === selectedIdx;
      s += `<text class="x-label${sel ? ' is-selected' : ''}" x="${f(xs[i])}" y="${H - 19}" text-anchor="middle">${shortDate(d.date)}</text>`;
      s += `<text class="x-sub${sel ? ' is-selected' : ''}" x="${f(xs[i])}" y="${H - 4}" text-anchor="middle">${d.is_today ? '今天' : escapeHTML(d.weekday)}</text>`;
    });

    svg.setAttribute('viewBox', `0 0 ${W} ${H}`);
    svg.setAttribute('width', W);
    svg.setAttribute('height', H);
    svg.classList.toggle('animate', !!animate);
    svg.innerHTML = s;

    state.chartGeom = { W, H, padL, padR, padT, padB, plotW, plotH, baseY, xs, n, selectedIdx };
  }

  function chartIndexFromEvent(evt) {
    const g = state.chartGeom;
    if (!g) return -1;
    const rect = el.trendChart.getBoundingClientRect();
    if (!rect.width) return -1;
    const vx = ((evt.clientX - rect.left) / rect.width) * g.W;
    if (g.n === 1) return 0;
    const idx = Math.round(((vx - g.padL) / g.plotW) * (g.n - 1));
    return Math.max(0, Math.min(g.n - 1, idx));
  }

  function highlightChart(idx) {
    const g = state.chartGeom;
    if (!g) return;
    const svg = el.trendChart;
    const line = svg.querySelector('.hover-line');
    if (line) {
      if (idx >= 0) {
        line.setAttribute('x1', g.xs[idx].toFixed(1));
        line.setAttribute('x2', g.xs[idx].toFixed(1));
        line.removeAttribute('hidden');
      } else {
        line.setAttribute('hidden', '');
      }
    }
    $$('.chart-point', svg).forEach((p) => {
      const i = Number(p.dataset.idx);
      const base = Number(p.dataset.r);
      let r = base;
      if (i === idx) r = base + 2;
      if (i === g.selectedIdx) r = Math.max(r, base + 1);
      p.setAttribute('r', r);
    });
  }

  function onChartPointerMove(evt) {
    if (!state.data || !state.chartGeom) return;
    const idx = chartIndexFromEvent(evt);
    if (idx < 0) return;
    highlightChart(idx);
    showChartTip(idx, evt.clientX, evt.clientY);
  }

  function onChartPointerLeave() {
    highlightChart(-1);
    el.chartTip.hidden = true;
  }

  function onChartClick(evt) {
    if (!state.data || !state.chartGeom) return;
    const idx = chartIndexFromEvent(evt);
    if (idx < 0) return;
    const day = state.data.days[idx];
    if (!day) return;
    selectDate(day.date);
    highlightChart(idx);
    showChartTip(idx, evt.clientX, evt.clientY);
  }

  function showChartTip(idx, clientX, clientY) {
    const day = state.data && state.data.days[idx];
    if (!day) return;
    el.chartTip.innerHTML = `<div class="tip-date"><span>${shortDate(day.date)} ${escapeHTML(day.weekday)}${day.is_today ? ' · 今天' : ''}</span><small>${escapeHTML(day.condition)}</small></div>
      <div class="tip-row"><span>最高 / 最低</span><b><span class="hi">${fmtTemp(day.temp_max_c)}°</span> / <span class="lo">${fmtTemp(day.temp_min_c)}°</span></b></div>
      <div class="tip-row"><span>降水概率</span><b class="pop">${fmtPop(day.precip_prob)}</b></div>
      <div class="tip-row"><span>风力风向</span><b>${escapeHTML(day.wind_dir)} ${escapeHTML(day.wind_scale)}</b></div>
      <div class="tip-row"><span>紫外线</span><b>${day.uv_index >= 0 ? fmtUV(day.uv_index) + ' · ' + uvText(day.uv_index) : '—'}</b></div>`;
    el.chartTip.hidden = false;
    const tw = el.chartTip.offsetWidth;
    const th = el.chartTip.offsetHeight;
    let left = clientX + 18;
    let top = clientY - th / 2;
    if (left + tw > window.innerWidth - 12) left = clientX - tw - 18;
    if (left < 12) left = 12;
    top = Math.max(12, Math.min(window.innerHeight - th - 12, top));
    el.chartTip.style.left = `${left}px`;
    el.chartTip.style.top = `${top}px`;
  }

  /* -------------------------------------------------------------- Feedback */

  function showLoading(show) {
    el.loadingVeil.classList.toggle('is-hidden', !show);
    el.screen.setAttribute('aria-busy', show ? 'true' : 'false');
  }

  function setRefreshing(on) {
    state.refreshing = on;
    el.refreshBtn.classList.toggle('spinning', on);
    el.refreshBtn.disabled = on;
  }

  function showError(err) {
    const message = (err && err.message) || '未知错误';
    el.errorMessage.textContent = message;
    const attempts = err && err.details && Array.isArray(err.details.attempts) ? err.details.attempts : [];
    if (attempts.length) {
      el.errorAttempts.hidden = false;
      el.errorAttempts.innerHTML = attempts.map((a) => {
        const src = (state.sources && (state.sources.items || []).find((i) => i.id === a.source));
        const name = src ? src.name : a.source;
        return `<li><b>${escapeHTML(name)}</b>：${escapeHTML(a.error || '请求失败')}</li>`;
      }).join('');
    } else {
      el.errorAttempts.hidden = true;
      el.errorAttempts.innerHTML = '';
    }
    el.errorVeil.hidden = false;
    showLoading(false);
    window.requestAnimationFrame(() => {
      if (el.errorRetryBtn && el.errorRetryBtn.focus) el.errorRetryBtn.focus({ preventScroll: true });
    });
  }

  function toast(message, type = 'info') {
    const node = document.createElement('div');
    node.className = `toast ${type}`;
    node.innerHTML = `<span class="dot"></span><span>${escapeHTML(message)}</span>`;
    while (el.toastStack.children.length >= 3) el.toastStack.firstElementChild.remove();
    el.toastStack.appendChild(node);
    window.setTimeout(() => {
      node.classList.add('out');
      window.setTimeout(() => node.remove(), 260);
    }, 3600);
  }

  /* ------------------------------------------------------------------ Clock */

  function startClock() {
    tickClock();
    window.setInterval(tickClock, 1000);
  }

  function tickClock() {
    const now = new Date();
    el.clockTime.textContent = `${pad2(now.getHours())}:${pad2(now.getMinutes())}:${pad2(now.getSeconds())}`;
    el.clockDate.textContent = `${now.getFullYear()}.${pad2(now.getMonth() + 1)}.${pad2(now.getDate())} ${WEEKDAYS[now.getDay()]}`;
    if (!state.data || !state.nextRefreshAt) {
      el.nextRefresh.textContent = '自动刷新 --:--';
    } else if (state.loading) {
      el.nextRefresh.textContent = '正在刷新…';
    } else {
      el.nextRefresh.textContent = `自动刷新 ${formatHMS(state.nextRefreshAt)}`;
    }
  }

  function scheduleAutoRefresh(seconds) {
    window.clearTimeout(state.refreshTimer);
    let ttl = seconds;
    if (ttl === undefined || ttl === null) {
      const meta = state.data && state.data.meta;
      ttl = meta && meta.refresh_after_seconds > 0 ? meta.refresh_after_seconds : REFRESH_FALLBACK_SECONDS;
    }
    const waitMs = Math.max(30, ttl) * 1000;
    state.nextRefreshAt = Date.now() + waitMs;
    state.refreshTimer = window.setTimeout(() => {
      if (!state.loading) loadWeather({ force: true, reason: 'auto' }).catch(() => {});
    }, waitMs);
  }

  /* ---------------------------------------------------------------- Helpers */

  function weatherIcon(group) {
    const g = ICON_GROUPS.has(group) ? group : 'cloudy';
    return `<svg class="wicon" aria-hidden="true" focusable="false"><use href="#wi-${g}"></use></svg>`;
  }

  function fmtTemp(v) {
    if (v === null || v === undefined || Number.isNaN(Number(v))) return '--';
    const r = Math.round(Number(v) * 10) / 10;
    return Number.isInteger(r) ? String(r) : r.toFixed(1);
  }

  function fmtAxisTemp(v) {
    const r = Math.round(Number(v) * 10) / 10;
    return Number.isInteger(r) ? String(r) : r.toFixed(1);
  }

  function fmtPop(p) {
    if (p === null || p === undefined || Number(p) < 0) return '—';
    return `${Math.round(Number(p))}%`;
  }

  function fmtUV(v) {
    if (v === null || v === undefined || Number(v) < 0) return '—';
    const n = Number(v);
    return Number.isInteger(n) ? String(n) : n.toFixed(1);
  }

  function uvText(v) {
    const n = Number(v);
    if (n < 0) return '无';
    if (n <= 2) return '弱';
    if (n <= 5) return '中';
    if (n <= 7) return '高';
    if (n <= 10) return '强';
    return '极';
  }

  function uvKey(v) {
    const n = Number(v);
    if (n < 0) return 'none';
    if (n <= 2) return 'low';
    if (n <= 5) return 'mid';
    if (n <= 7) return 'high';
    if (n <= 10) return 'veryhigh';
    return 'extreme';
  }

  function shortDate(dateStr) {
    const parts = String(dateStr || '').split('-');
    if (parts.length !== 3) return dateStr || '—';
    return `${parseInt(parts[1], 10)}/${parseInt(parts[2], 10)}`;
  }

  function cnDate(dateStr) {
    const parts = String(dateStr || '').split('-');
    if (parts.length !== 3) return dateStr || '—';
    return `${parseInt(parts[1], 10)}月${parseInt(parts[2], 10)}日`;
  }

  function weekdayOf(dateStr, days) {
    const hit = (days || []).find((d) => d.date === dateStr);
    if (hit) return hit.weekday;
    const d = new Date(`${dateStr}T00:00:00`);
    return Number.isNaN(d.getTime()) ? '' : WEEKDAYS[d.getDay()];
  }

  function formatHMS(value) {
    const d = value instanceof Date ? value : new Date(value);
    if (Number.isNaN(d.getTime())) return '--:--';
    return `${pad2(d.getHours())}:${pad2(d.getMinutes())}:${pad2(d.getSeconds())}`;
  }

  function formatAge(seconds) {
    const s = Math.max(0, Math.round(Number(seconds) || 0));
    if (s < 60) return `${s} 秒`;
    if (s < 3600) return `${Math.floor(s / 60)} 分钟`;
    return `${Math.floor(s / 3600)} 小时`;
  }

  function pad2(n) {
    return String(n).padStart(2, '0');
  }

  function escapeHTML(value) {
    return String(value === null || value === undefined ? '' : value).replace(/[&<>"']/g, (ch) => ({
      '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
    }[ch]));
  }

  function escapeAttr(value) {
    return escapeHTML(value);
  }

  function safeStorageGet(key) {
    try { return window.localStorage.getItem(key); } catch (_) { return null; }
  }

  function safeStorageSet(key, value) {
    try { window.localStorage.setItem(key, value); } catch (_) { /* ignore */ }
  }

  function setUrlParam(key, value) {
    try {
      const url = new URL(window.location.href);
      url.searchParams.set(key, value);
      window.history.replaceState(null, '', url.toString());
    } catch (_) { /* ignore */ }
  }

  function removeUrlParam(key) {
    try {
      const url = new URL(window.location.href);
      url.searchParams.delete(key);
      window.history.replaceState(null, '', url.toString());
    } catch (_) { /* ignore */ }
  }
})();
