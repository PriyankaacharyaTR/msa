// Each run is scoped to requests sent from this panel.
const simulationPanel = document.getElementById('simulation-panel');
if (simulationPanel) setupSimulations(simulationPanel);

// Keep the live platform status list current without a page refresh.
async function refreshComponentStatus() {
  const list = document.getElementById('component-status');
  if (!list || document.hidden) return;
  try {
    const response = await fetch('/api/components', {cache: 'no-store'});
    if (!response.ok) throw new Error(response.statusText);
    const components = await response.json();
    for (const item of components) {
      const row = list.querySelector(`[data-component="${item.name}"]`);
      if (!row) continue;
      const badge = row.querySelector('strong');
      badge.className = item.up ? 'status-confirmed' : 'status-failed';
      badge.textContent = item.status;
      row.querySelector('.sim-status-detail').textContent = item.detail;
    }
  } catch (_) { /* retried on the next interval */ }
}

function setupSimulations(panel) {
  const test = panel.querySelector('#request-test');
  const status = panel.querySelector('#sim-result');
  const results = panel.querySelector('#run-log');
  const stop = panel.querySelector('#stop-batch');
  const controls = panel.querySelectorAll('fieldset');
  let stopping = false;

  function configure() {
    const scenario = test.elements.scenario.value;
    panel.querySelector('#slow-settings').hidden = scenario !== 'slow_db';
    panel.querySelector('#failure-settings').hidden = scenario !== 'payment_failure';
    test.elements.percent.disabled = scenario !== 'payment_failure';
  }
  test.addEventListener('change', configure);
  configure();

  stop.addEventListener('click', () => {
    stopping = true;
    stop.disabled = true;
    status.textContent = 'Stopping after the current request...';
  });

  function showResult(data) {
    const row = document.createElement('li');
    const badge = document.createElement('strong');
    badge.className = data.code >= 400 ? 'status-failed' : 'status-confirmed';
    badge.textContent = 'HTTP ' + data.code;
    const completed = new Date();
    const timestamp = document.createElement('time');
    timestamp.dateTime = completed.toISOString();
    timestamp.textContent = completed.toLocaleTimeString(undefined, {timeZoneName: 'short'});
    row.append(timestamp, ' ', badge, ' ' + data.message + ' (' + data.duration_ms + ' ms)');
    if (data.trace_id) {
      const link = document.createElement('a');
      link.href = 'http://localhost:8085/traces?trace_id=' + encodeURIComponent(data.trace_id);
      link.target = '_blank';
      link.rel = 'noopener';
      link.textContent = 'View trace ' + data.trace_id.slice(0, 8);
      const logs = link.cloneNode(false);
      logs.href = 'http://localhost:8085/logs?trace_id=' + encodeURIComponent(data.trace_id);
      logs.textContent = 'View request logs';
      row.append(' ', logs, ' ', link);
    }
    results.append(row);
  }

  async function run(event) {
    event.preventDefault();
    const form = event.currentTarget;
    const input = new FormData(form);
    const total = Number(event.submitter?.value) || 1;
    if (input.get('scenario') === 'slow_db') {
      input.set('scenario', panel.querySelector('#slow-target').value);
    }
    const label = input.get('scenario').replaceAll('_', ' ');
    stopping = false;
    stop.disabled = false;
    stop.hidden = total === 1;
    controls.forEach(group => { group.disabled = true; });
    results.replaceChildren();
    if (form !== test) status.scrollIntoView({block: 'center'});
    let completed = 0;
    let failed = 0;
    try {
      while (completed < total && !stopping) {
        status.textContent = 'Running ' + label + ' (' + (completed + 1) + '/' + total + ')...';
        const response = await fetch('/api/simulate', {method: 'POST', body: input});
        const data = await response.json();
        if (!response.ok) throw new Error(data.message);
        showResult(data);
        completed++;
        if (data.code >= 400) failed++;
      }
      status.textContent = label + ' · ' + completed + '/' + total + ' completed' +
        (failed ? ' · ' + failed + ' failed' : '') +
        (completed < total ? ' · Stopped' : '');
    } catch (err) {
      status.textContent = 'Test stopped. ' + err.message;
    } finally {
      controls.forEach(group => { group.disabled = false; });
      stop.hidden = true;
    }
  }

  panel.querySelectorAll('form').forEach(form => form.addEventListener('submit', run));
  refreshComponentStatus();
  setInterval(refreshComponentStatus, 10000);
}
