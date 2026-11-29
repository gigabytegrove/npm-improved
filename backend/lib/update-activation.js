import fs from "node:fs";

export const activationPending = () => Boolean(process.env.NPMI_REPLACEMENT_ID || process.env.NPMI_LEGACY_TRANSITION_ID) && !fs.existsSync("/run/npm-improved/activation-ready");

export function afterActivation(callback) {
	if (!activationPending()) return callback();
	const timer = setInterval(() => {
		if (activationPending()) return;
		clearInterval(timer);
		callback();
	}, 500);
	timer.unref();
}
