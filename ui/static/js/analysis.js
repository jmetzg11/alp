// Partner search on the Analysis page: type a username (the datalist
// suggests matches), then Enter or pick a suggestion to check that partner's
// box. It's a file, not inline, because the CSP blocks inline scripts.
const search = document.getElementById("partner-search");

if (search) {
  const boxes = [
    ...document.querySelectorAll('.partners input[type="checkbox"]'),
  ];

  // An exact match wins, otherwise the first username that starts with it
  function find(text) {
    const t = text.trim().replace(/^@/, "").toLowerCase();
    if (t === "") {
      return null;
    }
    return (
      boxes.find((b) => b.value.toLowerCase() === t) ||
      boxes.find((b) => b.value.toLowerCase().startsWith(t))
    );
  }

  function pick() {
    const box = find(search.value);
    if (!box) {
      return;
    }
    box.checked = true;
    // Setting checked doesn't fire change, so tell the categories
    box.dispatchEvent(new Event("change", { bubbles: true }));
    box.closest("label").scrollIntoView({ block: "nearest" });
    search.value = "";
  }

  search.addEventListener("keydown", (e) => {
    if (e.key === "Enter") {
      // Enter would otherwise submit the form
      e.preventDefault();
      pick();
    }
  });

  // Picking a suggestion fires input without typing (inputType is missing
  // or insertReplacementText, depending on the browser)
  search.addEventListener("input", (e) => {
    if (!e.inputType || e.inputType === "insertReplacementText") {
      pick();
    }
  });
}

// Category toggles: checking one checks all its members' partner boxes, and
// unchecking it unchecks them, except members of another checked category.
// A category shows as checked while all its members are.
const categories = [...document.querySelectorAll(".picker .category input")];

if (categories.length > 0) {
  const boxes = new Map(
    [...document.querySelectorAll('.partners input[type="checkbox"]')].map(
      (b) => [b.value, b],
    ),
  );
  const members = (c) => c.dataset.members.split(" ");

  function sync() {
    for (const c of categories) {
      c.checked = members(c)
        .filter((m) => boxes.has(m))
        .every((m) => boxes.get(m).checked);
    }
  }

  for (const c of categories) {
    c.addEventListener("change", () => {
      const others = categories.filter((o) => o !== c && o.checked);
      for (const m of members(c)) {
        const box = boxes.get(m);
        if (!box) {
          continue;
        }
        if (c.checked) {
          box.checked = true;
        } else if (!others.some((o) => members(o).includes(m))) {
          box.checked = false;
        }
      }
      sync();
    });
  }

  // Ticking partners by hand can complete or break a category
  document.querySelector(".partners").addEventListener("change", sync);
}

// The Collab partners box: keep its picked count current, and remember
// whether it was open and how tall it was dragged, so Apply doesn't reset
// them. Storage can throw (private windows), and then it just doesn't stick.
const box = document.querySelector(".partners-box");

if (box) {
  const list = box.querySelector(".partners");
  const picked = box.querySelector(".picked");

  function count() {
    const n = list.querySelectorAll("input:checked").length;
    picked.textContent = n === 0 ? "(none picked = everyone)" : `(${n} picked)`;
  }
  // Category toggles change boxes without firing change on them, so listen
  // on the whole form
  box.closest("form").addEventListener("change", count);

  box.querySelector(".clear").addEventListener("click", (e) => {
    // A click inside summary would otherwise open or close the box
    e.preventDefault();
    for (const b of list.querySelectorAll("input:checked")) {
      b.checked = false;
    }
    list.dispatchEvent(new Event("change", { bubbles: true }));
  });

  try {
    if (localStorage.getItem("partnersOpen") === "true") {
      box.open = true;
    }
    const height = localStorage.getItem("partnersHeight");
    if (height) {
      list.style.height = height;
    }
  } catch {}

  box.addEventListener("toggle", () => {
    try {
      localStorage.setItem("partnersOpen", box.open);
    } catch {}
  });

  // Fires on drag, and on open with the same height, which is harmless
  new ResizeObserver(() => {
    if (box.open) {
      try {
        localStorage.setItem("partnersHeight", list.style.height || "");
      } catch {}
    }
  }).observe(list);
}

// Post table: totals follow the checked rows (all rows when none are), and a
// click on a header sorts by it. Rows carry their raw numbers as data-*
// attributes, empty when Meta didn't send one.
const table = document.querySelector(".table");

if (table) {
  const rows = () => [...table.querySelectorAll("details.post")];
  const counts = ["likes", "comments", "views", "saves", "shares", "reposts"];
  const engaged = ["likes", "comments", "saves", "shares", "reposts"];
  const totals = document.querySelector(".totals");
  const fmt = new Intl.NumberFormat("en-US");

  const num = (row, field) => Number(row.dataset[field] || 0);

  // Same rule as models.Sum: the rate only counts posts with views
  function update() {
    const picked = rows().filter((r) => r.querySelector(".pick").checked);
    const use = picked.length > 0 ? picked : rows();

    const sum = Object.fromEntries(counts.map((f) => [f, 0]));
    let engagement = 0;
    let rateEngagement = 0;
    let rateViews = 0;

    for (const r of use) {
      for (const f of counts) {
        sum[f] += num(r, f);
      }
      const e = engaged.reduce((n, f) => n + num(r, f), 0);
      engagement += e;
      if (num(r, "views") > 0) {
        rateEngagement += e;
        rateViews += num(r, "views");
      }
    }

    for (const f of counts) {
      totals.querySelector(`[data-total="${f}"]`).textContent = fmt.format(
        sum[f],
      );
    }
    totals.querySelector('[data-total="engagement"]').textContent =
      fmt.format(engagement);
    totals.querySelector('[data-total="rate"]').textContent =
      rateViews > 0
        ? `${((rateEngagement / rateViews) * 100).toFixed(1)}%`
        : "—";
    totals.querySelector(".label").textContent =
      picked.length > 0 ? "Selected" : "Total";
    totals.querySelector('[data-total="posts"]').textContent = fmt.format(
      use.length,
    );
  }

  // Checked when every row is, a dash when only some are
  const pickAll = table.querySelector(".pick-all");

  function syncPickAll() {
    const boxes = rows().map((r) => r.querySelector(".pick"));
    const n = boxes.filter((b) => b.checked).length;
    pickAll.checked = n > 0 && n === boxes.length;
    pickAll.indeterminate = n > 0 && n < boxes.length;
  }

  table.addEventListener("change", (e) => {
    if (e.target === pickAll) {
      for (const r of rows()) {
        r.querySelector(".pick").checked = pickAll.checked;
      }
    }
    if (e.target === pickAll || e.target.matches(".pick")) {
      syncPickAll();
      update();
    }
  });

  const head = table.querySelector(".row.head");
  let sortKey = "date";
  let desc = true;

  // Empty values go last whichever way it's sorted
  function compare(a, b) {
    const x = a.dataset[sortKey];
    const y = b.dataset[sortKey];
    if (x === "" || y === "") {
      return (x === "") - (y === "");
    }
    const order =
      sortKey === "partner" ? x.localeCompare(y) : Number(x) - Number(y);
    return desc ? -order : order;
  }

  head.addEventListener("click", (e) => {
    const key = e.target.dataset.sort;
    if (!key) {
      return;
    }
    desc = key === sortKey ? !desc : true;
    sortKey = key;
    // append moves the rows, so they land after the head
    table.append(...rows().sort(compare));
    for (const r of rows()) {
      r.open = false;
    }

    for (const s of head.querySelectorAll("[data-sort]")) {
      s.dataset.dir = s.dataset.sort === key ? (desc ? "desc" : "asc") : "";
    }
  });
}
