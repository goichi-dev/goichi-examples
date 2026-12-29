const [state, login, notify, orders] = ["#state", "#login", "#notify", "#orders"].map((id) => document.querySelector(id));

const known = new Map();

function show(list) {
  for (const order of list) known.set(order.id, order);
  const newest = [...known.values()].sort((a, b) => b.id - a.id).slice(0, 50);
  orders.replaceChildren(
    ...newest.map(({ id, name, count }) => {
      const item = document.createElement("li");
      item.textContent = `#${id} ${count} x ${name}`;
      return item;
    }),
  );
}

// The board loads the orders again after every connect: what was sent while it was away is
// not sent twice.
async function open() {
  const res = await fetch("/api/staff/orders");
  login.hidden = res.status !== 401;
  notify.hidden = !res.ok || !("PushManager" in window);
  if (!res.ok) return;
  const socket = new WebSocket(`${location.origin.replace("http", "ws")}/api/staff/live`);
  socket.onopen = async () => {
    state.textContent = "● สด";
    show(await (await fetch("/api/staff/orders")).json());
  };
  socket.onmessage = (event) => event.data !== "pong" && show([JSON.parse(event.data)]);
  const alive = setInterval(() => socket.readyState === WebSocket.OPEN && socket.send("ping"), 30_000);
  socket.onclose = () => {
    clearInterval(alive);
    state.textContent = "○ ต่อใหม่";
    setTimeout(open, 3000);
  };
}

login.onsubmit = async (event) => {
  event.preventDefault();
  await fetch("/api/login", { method: "POST", headers: { "x-api-key": login.key.value } });
  login.reset();
  open();
};

notify.onclick = async () => {
  if ((await Notification.requestPermission()) !== "granted") return;
  const worker = await navigator.serviceWorker.register("/sw.js");
  await navigator.serviceWorker.ready;
  const applicationServerKey = await (await fetch("/api/staff/push-key")).text();
  const subscription = await worker.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey });
  const res = await fetch("/api/staff/subscriptions", {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify(subscription),
  });
  notify.textContent = res.ok ? "เปิดแจ้งเตือนแล้ว" : "เปิดไม่ได้";
};

open();
