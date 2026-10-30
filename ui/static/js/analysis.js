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
