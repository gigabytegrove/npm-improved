import fs from "node:fs";
import path from "node:path";
import crypto from "node:crypto";
import { isDeepStrictEqual } from "node:util";

const lstat = (file) => {
	try { return fs.lstatSync(file); }
	catch (err) { if (err.code === "ENOENT") return null; throw err; }
};
const modeOf = (stat) => stat.mode & 0o777;

// Write adjacent temporary files and rename only after a complete write.
// Existing worker requests see either the old file or the completed new file.
export function atomicWriteIfChanged(file, data, mode = 0o640) {
	const current = lstat(file);
	if (current?.isFile() && fs.readFileSync(file).equals(data)) {
		if (modeOf(current) !== mode) { fs.chmodSync(file, mode); return true; }
		return false;
	}
	if (current && !current.isFile()) throw new Error("Refusing to replace nonregular file: " + file);
	const temp = path.join(path.dirname(file), ".npmi-" + crypto.randomUUID() + ".tmp");
	try {
		fs.writeFileSync(temp, data, { flag: "wx", mode });
		fs.chmodSync(temp, mode);
		fs.renameSync(temp, file);
	} finally { fs.rmSync(temp, { force: true }); }
	return true;
}

export function equalClusterRoots(left, right) {
	const normalize = (roots) => Object.fromEntries(Object.entries(roots)
		.filter(([name]) => name !== "default_www")
		.map(([name, entries]) => [name, [...entries].sort((a,b) => a.path.localeCompare(b.path))]));
	return isDeepStrictEqual(normalize(left), normalize(right));
}

function safeRelative(value) {
	if (typeof value !== "string" || !value || value.includes("\\") ||
		value.split("/").some(part => !part || part === "." || part === "..") ||
		path.posix.isAbsolute(value)) throw new Error("Unsafe cluster asset path");
	return value;
}

export function reconcileClusterEntries(root, entries) {
	const desired = new Map();
	for (const entry of entries) {
		const relative = safeRelative(entry.path);
		if (desired.has(relative) || !["directory", "file", "symlink"].includes(entry.type)) throw new Error("Invalid duplicate cluster asset");
		if (!Number.isInteger(entry.mode) || entry.mode < 0 || entry.mode > 0o777) throw new Error("Invalid cluster asset mode");
		if (entry.type === "symlink") {
			const target = path.resolve(root, path.dirname(relative), entry.target);
			if (target !== root && !target.startsWith(root + path.sep)) throw new Error("Cluster symlink escapes root");
		}
		desired.set(relative, entry);
	}
	// Validate every parent before touching any file; symlinks are never
	// traversed to write descendants.
	for (const relative of desired.keys()) {
		for (let parent = path.posix.dirname(relative); parent !== "."; parent = path.posix.dirname(parent)) {
			if (desired.get(parent)?.type !== "directory") throw new Error("Cluster asset parent is not a declared directory");
		}
	}
	fs.mkdirSync(root, { recursive: true, mode: 0o750 });
	if (!lstat(root)?.isDirectory()) throw new Error("Invalid cluster asset root");
	const ordered = [...desired].sort(([a],[b]) => a.split("/").length - b.split("/").length);
	for (const [relative, entry] of ordered) {
		const file = path.join(root, relative);
		const current = lstat(file);
		if (entry.type === "directory") {
			if (current && !current.isDirectory()) throw new Error("Unsafe cluster asset type change: " + relative);
			if (!current) fs.mkdirSync(file, { mode: entry.mode });
			if (modeOf(lstat(file)) !== entry.mode) fs.chmodSync(file, entry.mode);
		} else if (entry.type === "file") {
			atomicWriteIfChanged(file, Buffer.from(entry.data, "base64"), entry.mode);
		} else {
			if (current?.isSymbolicLink() && fs.readlinkSync(file) === entry.target) continue;
			if (current && !current.isSymbolicLink()) throw new Error("Unsafe cluster link type change: " + relative);
			const temp = path.join(path.dirname(file), ".npmi-" + crypto.randomUUID() + ".tmp");
			try { fs.symlinkSync(entry.target, temp); fs.renameSync(temp, file); }
			finally { fs.rmSync(temp, { force: true }); }
		}
	}
	const prune = (directory, prefix = "") => {
		for (const name of fs.readdirSync(directory)) {
			if (name === ".certbot.lock") continue;
			const relative = prefix + name;
			const file = path.join(directory, name);
			if (!desired.has(relative)) fs.rmSync(file, { recursive: true, force: true });
			else if (desired.get(relative).type === "directory") prune(file, relative + "/");
		}
	};
	prune(root);
}

export function managedConfigDigest(root, dirs) {
	const hash = crypto.createHash("sha256");
	for (const dir of dirs) {
		const full = path.join(root, dir);
		if (!fs.existsSync(full)) continue;
		for (const name of fs.readdirSync(full).sort()) {
			if (!name.endsWith(".conf")) continue;
			const data = fs.readFileSync(path.join(full, name));
			hash.update(JSON.stringify([dir, name, data.length]) + "\n");
			hash.update(data);
		}
	}
	return hash.digest("hex");
}
