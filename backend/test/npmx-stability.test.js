import assert from "node:assert/strict";
import test from "node:test";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { atomicWriteIfChanged, equalClusterRoots, reconcileClusterEntries, managedConfigDigest } from "../lib/npmx-stability.js";

function fixture(t) {
	const dir = fs.mkdtempSync(path.join(os.tmpdir(), "npmi-stability-"));
	t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
	return dir;
}
const file = (path, value) => ({path, type:"file", mode:0o640, data:Buffer.from(value).toString("base64")});

test("atomic publish preserves open readers and unchanged inode", t => {
	const dir = fixture(t), name = path.join(dir,"index.html");
	assert.equal(atomicWriteIfChanged(name,Buffer.from("old"),0o644),true);
	const inode = fs.statSync(name).ino;
	assert.equal(atomicWriteIfChanged(name,Buffer.from("old"),0o644),false);
	assert.equal(fs.statSync(name).ino,inode);
	const fd = fs.openSync(name,"r");
	try {
		assert.equal(atomicWriteIfChanged(name,Buffer.from("new"),0o644),true);
		assert.equal(fs.readFileSync(fd,"utf8"),"old");
		assert.equal(fs.readFileSync(name,"utf8"),"new");
	} finally {fs.closeSync(fd);}
	assert.deepEqual(fs.readdirSync(dir),["index.html"]);
});

test("snapshot equality ignores locally rendered HTML and entry order", () => {
	const a = {access:[file("1","abc"),file("2","def")],default_www:[]};
	const b = {default_www:[file("index.html","local")],access:[file("2","def"),file("1","abc")]};
	assert.equal(equalClusterRoots(a,b),true);
	b.access[0] = file("2","changed");
	assert.equal(equalClusterRoots(a,b),false);
});

test("reconciliation preserves unchanged credentials and certificate links", t => {
	const dir=fixture(t);
	const entries=[{path:"archive",type:"directory",mode:0o750},file("archive/cert1.pem","certificate"),
		{path:"live",type:"directory",mode:0o750},{path:"live/cert.pem",type:"symlink",mode:0o777,target:"../archive/cert1.pem"},
		file("acl","unchanged")];
	reconcileClusterEntries(dir,entries);
	const inode=fs.statSync(path.join(dir,"acl")).ino;
	fs.writeFileSync(path.join(dir,"obsolete"),"old");
	fs.writeFileSync(path.join(dir,".certbot.lock"),"lock");
	const next=[...entries];next[1]=file("archive/cert1.pem","new certificate");
	reconcileClusterEntries(dir,next);
	assert.equal(fs.statSync(path.join(dir,"acl")).ino,inode);
	assert.equal(fs.readFileSync(path.join(dir,"live/cert.pem"),"utf8"),"new certificate");
	assert.equal(fs.existsSync(path.join(dir,"obsolete")),false);
	assert.equal(fs.readFileSync(path.join(dir,".certbot.lock"),"utf8"),"lock");
});

test("invalid paths and symlink parents cannot mutate an existing root", t => {
	const dir=fixture(t), keep=path.join(dir,"keep");
	fs.writeFileSync(keep,"original");
	for(const entries of [[file("../escaped","x")],
		[{path:"link",type:"symlink",mode:0o777,target:"../outside"}],
		[{path:"link",type:"symlink",mode:0o777,target:"keep"},file("link/child","x")],
		[file("keep","x"),file("keep","y")]]) {
		assert.throws(()=>reconcileClusterEntries(dir,entries));
		assert.equal(fs.readFileSync(keep,"utf8"),"original");
	}
});

test("managed config digest changes only for effective conf content", t => {
	const dir=fixture(t), sub=path.join(dir,"proxy_host");
	fs.mkdirSync(sub);
	const conf=path.join(sub,"1.conf");
	fs.writeFileSync(conf,"server {}");
	const before=managedConfigDigest(dir,["proxy_host"]);
	fs.writeFileSync(path.join(sub,"1.conf.err"),"ignored");
	fs.utimesSync(conf,new Date(),new Date());
	assert.equal(managedConfigDigest(dir,["proxy_host"]),before);
	fs.writeFileSync(conf,"server { listen 81; }");
	assert.notEqual(managedConfigDigest(dir,["proxy_host"]),before);
});
