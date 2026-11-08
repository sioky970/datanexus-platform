const { Client } = require("ssh2");
const conn = new Client();
conn.on("ready", () => {
  const script = `
echo "=== DNS 解析 ==="
dig +short www.namshop.life 2>&1
echo
echo "=== HTTPS domain ==="
curl -sk https://www.namshop.life/health 2>&1
echo
echo "=== HTTP domain ==="
curl -si http://www.namshop.life/health 2>&1 | head -10
echo "---DONE---"
`;
  const b64 = Buffer.from(script).toString("base64");
  conn.exec(`bash -lc "echo ${b64} | base64 -d | bash"`, (err, stream) => {
    if (err) { console.error(err); conn.end(); return; }
    stream.on("data", (d) => process.stdout.write(d));
    stream.stderr.on("data", (d) => process.stderr.write(d));
    stream.on("close", () => conn.end());
  });
}).connect({ host: "124.223.90.124", port: 22, username: "root", password: "h35ij55*56A" });
