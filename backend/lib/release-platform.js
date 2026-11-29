export function releasePlatform(arch = process.arch, armVersion = process.config.variables.arm_version) {
	switch (arch) {
		case "x64": return "amd64";
		case "arm64": return "arm64";
		case "ia32": return "386";
		case "arm": return [6, 7].includes(Number(armVersion)) ? "armv" + Number(armVersion) : null;
		default: return null;
	}
}
