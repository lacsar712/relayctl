async function fetchJSON(url, opts) {
  const res = await fetch(url, opts);
  return res.json();
}

function renderBays(reservoir) {
  const el = document.getElementById('bays');
  el.innerHTML = '';
  const bays = reservoir.bays || {};
  Object.entries(bays).forEach(([id, b]) => {
    const div = document.createElement('div');
    div.className = 'bay-card';
    div.textContent = `${id}: mean=${b.meanM?.toFixed(2)}m setpoint=${b.setpointM?.toFixed(2)}m sensors=${b.sensorN}`;
    el.appendChild(div);
  });
}

function renderAlarms(list) {
  const ul = document.getElementById('alarms');
  ul.innerHTML = '';
  (list || []).forEach(a => {
    const li = document.createElement('li');
    li.textContent = `[${a.severity}] ${a.code}: ${a.message}`;
    ul.appendChild(li);
  });
}

async function refresh() {
  const status = await fetchJSON('/v1/status');
  document.getElementById('status').textContent = JSON.stringify(status, null, 2);
  renderBays(status.reservoir);
  const alarms = await fetchJSON('/v1/alarms');
  renderAlarms(alarms);
}

document.getElementById('btn-refresh').addEventListener('click', refresh);
document.getElementById('btn-estop').addEventListener('click', async () => {
  await fetchJSON('/v1/estop', { method: 'POST' });
  refresh();
});
document.getElementById('btn-clear').addEventListener('click', async () => {
  await fetchJSON('/v1/estop/clear', { method: 'POST' });
  refresh();
});

refresh();
