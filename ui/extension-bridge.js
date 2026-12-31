// This script runs in the managed extension's own service-worker context.
const ALARM_NAME = "__extensionsync";
let running = false;

async function ensureAlarm() {
  try {
    const existing = await chrome.alarms.get(ALARM_NAME);
    if (!existing) {
      chrome.alarms.create(ALARM_NAME, { periodInMinutes: 1 });
    }
  } catch (error) {
    chrome.alarms.create(ALARM_NAME, { periodInMinutes: 1 });
  }
}

async function send(action, storage) {
  const response = await fetch(config.url, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${config.token}`,
    },
    body: JSON.stringify({ action, revision: config.revision, storage }),
    signal: AbortSignal.timeout(15000),
  });
  if (!response.ok) throw new Error(`AddonBridge ${response.status}`);
  return response.json();
}
async function readStorage() {
  return {
    local: await chrome.storage.local.get(null),
    sync: await chrome.storage.sync.get(null),
  };
}
async function synchronize() {
  if (running) return;
  running = true;
  try {
    await ensureAlarm();
    let response = await send("hello");
    if (response.remove) {
      await chrome.runtime.uninstallSelf({ showConfirmDialog: false });
      return;
    }
    if (response.inactive) {
      try {
        await chrome.alarms.clear(ALARM_NAME);
      } catch (_) {}
      return;
    }
    if (response.settings) {
      response = await send("exchange", await readStorage());
      if (response.storage) {
        for (const area of ["local", "sync"]) {
          const changes = response.storage[area];
          if (Object.keys(changes.values).length)
            await chrome.storage[area].set(changes.values);
          if (changes.removed.length)
            await chrome.storage[area].remove(changes.removed);
        }
        await send("ack", await readStorage());
      }
    }
    if (response.revision && response.revision !== config.revision)
      chrome.runtime.reload();
  } catch (error) {
    // The tray may be stopped or updating files. Retry on the next alarm.
    console.debug("AddonBridge:", error.message);
  } finally {
    running = false;
  }
}
ensureAlarm();
// Re-check alarm after host extension initialization in case it calls chrome.alarms.clearAll().
setTimeout(ensureAlarm, 5000);
chrome.alarms.onAlarm.addListener((alarm) => {
  if (alarm.name === ALARM_NAME) synchronize();
});
chrome.runtime.onStartup.addListener(synchronize);
chrome.runtime.onInstalled.addListener(synchronize);
synchronize();
