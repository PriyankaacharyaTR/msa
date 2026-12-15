/**
 * dashboard.js — Platform-level JS for the Observability Dashboard
 * Works alongside Datastar for reactive updates and chart rendering.
 */

// ============================================================
// SSE Connection Management
// ============================================================
const SSE_URL = '/api/sse';
let sseSource = null;
let sseRetries = 0;
const MAX_RETRIES = 10;

function connectSSE() {
  if (sseSource) sseSource.close();

  sseSource = new EventSource(SSE_URL);
  const pill = document.getElementById('sse-status');

  sseSource.onopen = () => {
    sseRetries = 0;
    if (pill) { pill.textContent = '● Live'; pill.className = 'sse-pill'; }
    console.log('[SSE] connected');
  };

  sseSource.onerror = () => {
    if (pill) { pill.textContent = '○ Disconnected'; pill.className = 'sse-pill disconnected'; }
    sseSource.close();
    if (sseRetries < MAX_RETRIES) {
      sseRetries++;
      setTimeout(connectSSE, Math.min(1000 * sseRetries, 30000));
    }
  };

  // overview event: update stat cards
  sseSource.addEventListener('overview', e => {
    try {
      const data = JSON.parse(e.data);
      updateOverviewCards(data);
    } catch (_) {}
  });

  // alerts event: refresh alert count badge
  sseSource.addEventListener('alerts', e => {
    try {
      const data = JSON.parse(e.data);
      const badge = document.getElementById('alert-count-badge');
      if (badge && data.total !== undefined) {
        badge.textContent = data.total;
        badge.style.display = data.total > 0 ? 'inline-flex' : 'none';
      }
    } catch (_) {}
  });
}

function updateOverviewCards(data) {
  const setVal = (id, val) => {
    const el = document.getElementById(id);
    if (el) el.textContent = val;
  };
  if (!data) return;
  setVal('stat-services',    data.TotalServices   || 0);
  setVal('stat-healthy',     data.HealthyServices || 0);
  setVal('stat-unhealthy',   data.UnhealthyServices || 0);
  setVal('stat-open-alerts', data.OpenAlerts      || 0);
  setVal('stat-critical',    data.CriticalAlerts  || 0);
  setVal('stat-avg-rt',      data.AvgResponseMs ? Math.round(data.AvgResponseMs) + ' ms' : '— ms');
}

// ============================================================
// Chart Utilities (Chart.js — loaded via CDN in layout)
// ============================================================
const CHART_DEFAULTS = {
  borderColor: '#ff6427',
  backgroundColor: 'rgba(255,100,39,0.08)',
  pointBackgroundColor: '#ff6427',
  tension: 0.4,
  fill: true,
};

const CHART_OPTIONS = {
  responsive: true,
  maintainAspectRatio: false,
  plugins: {
    legend: { display: false },
    tooltip: {
      backgroundColor: '#ffffff',
      borderColor: '#e2e6ed',
      borderWidth: 1,
      titleColor: '#151e31',
      bodyColor: '#5c6779',
    }
  },
  scales: {
    x: {
      grid: { color: '#eceff4' },
      ticks: { color: '#5c6779', maxTicksLimit: 8 }
    },
    y: {
      grid: { color: '#eceff4' },
      ticks: { color: '#5c6779' }
    }
  }
};

/**
 * Render a line chart on a canvas element.
 * @param {string} canvasId
 * @param {string[]} labels
 * @param {number[]} values
 * @param {string} label
 * @param {string} color
 */
function renderLineChart(canvasId, labels, values, label = '', color = '#ff6427') {
  const canvas = document.getElementById(canvasId);
  if (!canvas) return;
  const existing = Chart.getChart(canvasId);
  if (existing) existing.destroy();

  new Chart(canvas, {
    type: 'line',
    data: {
      labels,
      datasets: [{
        label,
        data: values,
        borderColor: color,
        backgroundColor: color.replace(')', ',0.1)').replace('rgb', 'rgba'),
        pointBackgroundColor: color,
        tension: 0.4,
        fill: true,
        pointRadius: 3,
      }]
    },
    options: { ...CHART_OPTIONS }
  });
}

/**
 * Render a bar chart.
 */
function renderBarChart(canvasId, labels, values, label = '', color = '#ff6427') {
  const canvas = document.getElementById(canvasId);
  if (!canvas) return;
  const existing = Chart.getChart(canvasId);
  if (existing) existing.destroy();

  new Chart(canvas, {
    type: 'bar',
    data: {
      labels,
      datasets: [{
        label,
        data: values,
        backgroundColor: color + '99',
        borderColor: color,
        borderWidth: 1,
        borderRadius: 3,
      }]
    },
    options: {
      ...CHART_OPTIONS,
      plugins: { ...CHART_OPTIONS.plugins, legend: { display: false } }
    }
  });
}

// ============================================================
// Metrics Page Charts
// ============================================================
function renderMetricsCharts(metricsData) {
  if (!metricsData || !metricsData.data || metricsData.data.length === 0) return;

  const byMetric = {};
  metricsData.data.forEach(m => {
    const key = (m.service_name || 'platform') + ':' + m.metric_name;
    if (!byMetric[key]) byMetric[key] = [];
    byMetric[key].push(m);
  });

  // Response time chart
  const rtKey = Object.keys(byMetric).find(k => k.includes('response_time'));
  if (rtKey) {
    const data = byMetric[rtKey].slice().reverse();
    renderLineChart(
      'chart-response-time',
      data.map(m => formatTimeLabel(m.window_start)),
      data.map(m => m.avg),
      'Avg Response Time (ms)',
      '#2174d6'
    );
    renderLineChart(
      'chart-response-p95',
      data.map(m => formatTimeLabel(m.window_start)),
      data.map(m => m.p95),
      'P95 Response Time (ms)',
      '#7a48c8'
    );
  }

  // Error rate chart
  const errKey = Object.keys(byMetric).find(k => k.includes('error_rate') || k.includes('error'));
  if (errKey) {
    const data = byMetric[errKey].slice().reverse();
    renderLineChart(
      'chart-error-rate',
      data.map(m => formatTimeLabel(m.window_start)),
      data.map(m => m.avg),
      'Error Rate (%)',
      '#ad1e30'
    );
  }

  // CPU chart
  const cpuKey = Object.keys(byMetric).find(k => k.includes('cpu'));
  if (cpuKey) {
    const data = byMetric[cpuKey].slice().reverse();
    renderLineChart(
      'chart-cpu',
      data.map(m => formatTimeLabel(m.window_start)),
      data.map(m => m.avg),
      'CPU Utilization (%)',
      '#ff6427'
    );
  }

  // Memory chart
  const memKey = Object.keys(byMetric).find(k => k.includes('memory'));
  if (memKey) {
    const data = byMetric[memKey].slice().reverse();
    renderLineChart(
      'chart-memory',
      data.map(m => formatTimeLabel(m.window_start)),
      data.map(m => m.avg),
      'Memory Utilization (%)',
      '#a97b06'
    );
  }
}

function formatTimeLabel(ts) {
  if (!ts) return '';
  const d = new Date(ts);
  return d.getUTCHours().toString().padStart(2,'0') + ':' +
         d.getUTCMinutes().toString().padStart(2,'0');
}

// ============================================================
// Auto-refresh for pages that don't use SSE fragments
// ============================================================
function setupAutoRefresh(intervalMs, refreshFn) {
  refreshFn();
  return setInterval(refreshFn, intervalMs);
}

// ============================================================
// Alert actions
// ============================================================
async function updateAlertStatus(alertId, status) {
  try {
    const resp = await fetch(`/api/alerts/${alertId}/status`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ status })
    });
    if (resp.ok) {
      // Reload the alerts table
      const row = document.getElementById(`alert-row-${alertId}`);
      if (row) {
        const statusCell = row.querySelector('.alert-status');
        if (statusCell) {
          statusCell.innerHTML = `<span class="badge status-${status === 'acknowledged' ? 'ack' : status}">${status}</span>`;
        }
        const actionsCell = row.querySelector('.alert-actions');
        if (actionsCell && status === 'resolved') {
          actionsCell.innerHTML = '<span class="text-muted text-xs">Resolved</span>';
        }
      }
    }
  } catch (e) {
    console.error('Failed to update alert:', e);
  }
}

// ============================================================
// Logs page — live search with debounce
// ============================================================
function setupLogSearch() {
  const searchInput = document.getElementById('log-search');
  if (!searchInput) return;

  let debounceTimer;
  searchInput.addEventListener('input', () => {
    clearTimeout(debounceTimer);
    debounceTimer = setTimeout(() => {
      const form = searchInput.closest('form');
      if (form) form.submit();
    }, 400);
  });
}

// ============================================================
// Init
// ============================================================
document.addEventListener('DOMContentLoaded', () => {
  connectSSE();
  setupLogSearch();

  // Render charts if on metrics page
  const metricsDataEl = document.getElementById('metrics-data');
  if (metricsDataEl) {
    try {
      const data = JSON.parse(metricsDataEl.textContent);
      renderMetricsCharts(data);
    } catch (_) {}
  }
});
