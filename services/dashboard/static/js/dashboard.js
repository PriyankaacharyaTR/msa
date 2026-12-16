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

  const rateKey = Object.keys(byMetric).find(k => k.endsWith(':error_rate'));
  if (rateKey) {
    const data = byMetric[rateKey].slice().reverse();
    renderLineChart('chart-error-rate', data.map(m => formatTimeLabel(m.window_start)),
      data.map(m => m.avg), 'Error Rate (%)', '#ad1e30');
  }

  const failureCounters = new Set([
    'payment.errors', 'payment.failed', 'payment.timeout',
    'order.error.simulated', 'order.payment_failed', 'http.errors'
  ]);
  const errors = new Map();
  metricsData.data.filter(m => failureCounters.has(m.metric_name)).forEach(m => {
    errors.set(m.window_start, (errors.get(m.window_start) || 0) + m.sum);
  });
  const windows = [...errors.keys()].sort();
  renderBarChart('chart-errors', windows.map(formatTimeLabel),
    windows.map(start => errors.get(start)), 'Recorded failures', '#ad1e30');

  const requests = new Map();
  metricsData.data.filter(m => m.metric_name === 'request_count').forEach(m => {
    requests.set(m.window_start, (requests.get(m.window_start) || 0) + m.sum);
  });
  const requestWindows = [...requests.keys()].sort();
  renderBarChart('chart-requests', requestWindows.map(formatTimeLabel),
    requestWindows.map(start => requests.get(start)), 'Requests per window', '#2174d6');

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
  return new Date(ts).toLocaleTimeString(undefined, {hour: '2-digit', minute: '2-digit'});
}

// Keep filter controls and the current query intact while updating results.
const localDate = new Intl.DateTimeFormat(undefined, {
  year: 'numeric', month: 'short', day: 'numeric', hour: '2-digit',
  minute: '2-digit', second: '2-digit', timeZoneName: 'short'
});

function displayResults() {
  document.querySelectorAll('time[datetime]').forEach(el => {
    const date = new Date(el.dateTime);
    if (Number.isFinite(date.getTime())) el.textContent = localDate.format(date);
  });
  const metrics = document.getElementById('metrics-data');
  if (metrics && window.Chart) renderMetricsCharts(JSON.parse(metrics.textContent));
}

async function refreshDashboard() {
  if (document.hidden) return;
  const pill = document.getElementById('sse-status');
  try {
    const response = await fetch(location.href, {cache: 'no-store'});
    if (!response.ok) throw new Error(response.statusText);
    const page = new DOMParser().parseFromString(await response.text(), 'text/html');
    const results = page.getElementById('live-results');
    if (!results) throw new Error('Missing dashboard results');
    document.querySelectorAll('#live-results canvas').forEach(canvas => window.Chart?.getChart(canvas)?.destroy());
    document.getElementById('live-results').replaceWith(results);
    document.querySelector('.topbar time').replaceWith(page.querySelector('.topbar time'));
    displayResults();
    const alerts = await fetch('/api/alerts?status=open&limit=1', {cache: 'no-store'});
    if (!alerts.ok) throw new Error(alerts.statusText);
    const {total} = await alerts.json();
    const badge = document.getElementById('alert-count-badge');
    badge.textContent = total;
    badge.style.display = total ? 'inline-flex' : 'none';
    pill.textContent = 'Live';
    pill.className = 'sse-pill';
  } catch (err) {
    pill.textContent = 'Refresh failed, retrying';
    pill.className = 'sse-pill disconnected';
  }
}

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
  setupLogSearch();
  displayResults();
  async function poll() {
    await refreshDashboard();
    setTimeout(poll, 3000);
  }
  poll();
});
