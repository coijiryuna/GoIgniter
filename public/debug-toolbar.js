document.addEventListener("DOMContentLoaded", () => {
	const toolbar = document.getElementById("goigniter-debug-toolbar");
	const button = toolbar?.querySelector("button");
	const panel = document.getElementById("goigniter-debug-panel");

	if (!button || !panel) {
		return;
	}

	button.addEventListener("click", () => {
		const expanded = button.getAttribute("aria-expanded") === "true";
		button.setAttribute("aria-expanded", String(!expanded));
		panel.hidden = expanded;
	});
});
