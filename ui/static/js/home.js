// Draws the home page's bar charts, the previous period next to this one, from
// each canvas's data-chart. It's a file, not inline, because the CSP blocks
// inline scripts.
const css = getComputedStyle(document.documentElement);
const color = (name) => css.getPropertyValue(name).trim();

function format(v, percent) {
	if (v === null) {
		return "—";
	}
	return percent ? v.toFixed(1) + "%" : Math.round(v).toLocaleString();
}

// totals writes each bar's number above it (below it when negative)
const totals = {
	id: "totals",
	afterDatasetsDraw(chart) {
		const { ctx, scales } = chart;
		const dataset = chart.data.datasets[0];
		ctx.save();
		ctx.font = "600 15px system-ui, sans-serif";
		ctx.fillStyle = color("--fg");
		ctx.textAlign = "center";
		dataset.data.forEach((v, i) => {
			const x = scales.x.getPixelForValue(i);
			const y = scales.y.getPixelForValue(v ?? 0);
			ctx.textBaseline = v < 0 ? "top" : "bottom";
			ctx.fillText(format(v, dataset.percent), x, v < 0 ? y + 6 : y - 6);
		});
		ctx.restore();
	},
};

for (const canvas of document.querySelectorAll("canvas[data-chart]")) {
	const c = JSON.parse(canvas.dataset.chart);
	new Chart(canvas, {
		type: "bar",
		data: {
			labels: c.labels,
			datasets: [{
				data: c.values,
				percent: c.percent,
				backgroundColor: [color("--bar-previous"), color("--accent")],
				borderRadius: 6,
				maxBarThickness: 72,
			}],
		},
		options: {
			maintainAspectRatio: false,
			animation: false,
			layout: { padding: { top: 28, bottom: 8 } },
			plugins: { legend: { display: false }, tooltip: { enabled: false } },
			scales: {
				y: { display: false, beginAtZero: true, grace: "5%" },
				x: {
					grid: { display: false },
					border: { display: false },
					ticks: { color: color("--muted") },
				},
			},
		},
		plugins: [totals],
	});
}
