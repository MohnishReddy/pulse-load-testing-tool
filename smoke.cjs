const fs = require("fs");
const assert = require("assert");
const path = require("path");
const { spawnSync } = require("child_process");

for (const name of ["Pulse.exe", "PulseSetup.exe"]) {
  const exe = path.resolve("dist", name);
  const bytes = fs.readFileSync(exe);
  const pe = bytes.readUInt32LE(60);
  assert.equal(bytes.readUInt32LE(pe), 0x4550);
  assert.equal(bytes.readUInt16LE(pe + 4), 0x8664, "Expected x64");
  assert.equal(bytes.readUInt16LE(pe + 24 + 68), 2, "Expected Windows GUI");
  const child = spawnSync(exe, ["generator"], {
    input: JSON.stringify({ code: "return input * 2", input: 21, seed: 1 }),
    windowsHide: true,
    timeout: 5000,
    encoding: "utf8",
  });
  assert.equal(child.status, 0, String(child.error || child.stderr));
  assert.equal(JSON.parse(child.stdout).value, 42);
  console.log(name, "Windows GUI and generator passed");
}
