// Partner search on the Analysis page: type a username (the datalist
// suggests matches), then Enter or pick a suggestion to check that partner's
// box. It's a file, not inline, because the CSP blocks inline scripts.
const search = document.getElementById("partner-search");

if (search) {
	const boxes = [...document.querySelectorAll('.partners input[type="checkbox"]')];

	// An exact match wins, otherwise the first username that starts with it
	function find(text) {
		const t = text.trim().replace(/^@/, "").toLowerCase();
		if (t === "") {
			return null;
		}
		return boxes.find((b) => b.value.toLowerCase() === t) ||
			boxes.find((b) => b.value.toLowerCase().startsWith(t));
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
const categories = [...document.querySelectorAll('.picker .category input')];

if (categories.length > 0) {
	const boxes = new Map(
		[...document.querySelectorAll('.partners input[type="checkbox"]')].map((b) => [b.value, b]),
	);
	const members = (c) => c.dataset.members.split(" ");

	function sync() {
		for (const c of categories) {
			c.checked = members(c).every((m) => boxes.get(m)?.checked);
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
