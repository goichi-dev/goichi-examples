const said = document.querySelector("#said");

async function order(dish) {
  const res = await fetch("/api/orders", {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ dish, count: 1 }),
  });
  const answer = await res.json();
  said.textContent = res.ok ? `รับออเดอร์ ${answer.id} แล้ว` : answer.error;
}

async function show() {
  const dishes = await (await fetch("/api/dishes")).json();
  for (const { code, name, price } of dishes) {
    const item = document.createElement("li");
    const photo = new Image();
    photo.alt = "";
    photo.onerror = () => photo.remove();
    photo.src = `/photos/${encodeURIComponent(code)}`;
    const button = document.createElement("button");
    button.textContent = "สั่ง";
    button.onclick = () => order(code);
    item.append(photo, ` ${name} ${price / 100} บาท `, button);
    document.querySelector("#dishes").append(item);
  }
}

show();
