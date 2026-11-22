// Draws the home page's line charts, one point per day, week, or month, from
// each canvas's data-chart. It's a file, not inline, because the CSP blocks
// inline scripts.
const css = getComputedStyle(document.documentElement);
const color = (name) => css.getPropertyValue(name).trim();

// Past this many points the numbers crowd, so only the tooltip shows them
const maxLabels = 12;

function format(v, percent) {
	return percent ? v.toFixed(1) + "%" : Math.round(v).toLocaleString();
}

// totals writes each point's number above it
const totals = {
	id: "totals",
	afterDatasetsDraw(chart) {
		const dataset = chart.data.datasets[0];
		if (dataset.data.length > maxLabels) {
			return;
		}
		const { ctx } = chart;
		const points = chart.getDatasetMeta(0).data;
		ctx.save();
		ctx.font = "600 13px system-ui, sans-serif";
		ctx.fillStyle = color("--fg");
		ctx.textAlign = "center";
		ctx.textBaseline = "bottom";
		dataset.data.forEach((v, i) => {
			if (v !== null) {
				ctx.fillText(format(v, dataset.percent), points[i].x, points[i].y - 8);
			}
		});
		ctx.restore();
	},
};

for (const canvas of document.querySelectorAll("canvas[data-chart]")) {
	const c = JSON.parse(canvas.dataset.chart);
	new Chart(canvas, {
		type: "line",
		data: {
			labels: c.labels,
			datasets: [{
				data: c.values,
				percent: c.percent,
				borderColor: color("--accent"),
				pointBackgroundColor: color("--accent"),
				pointRadius: 3,
			}],
		},
		options: {
			maintainAspectRatio: false,
			animation: false,
			layout: { padding: { top: 24, left: 24, right: 24 } },
			interaction: { mode: "index", intersect: false },
			plugins: {
				legend: { display: false },
				tooltip: {
					displayColors: false,
					callbacks: { label: (item) => format(item.raw, c.percent) },
				},
			},
			scales: {
				y: { display: false, grace: "15%" },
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
